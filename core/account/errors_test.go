package account

import (
	"encoding/json"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestAccountErrorsSharedContract(t *testing.T) {
	data, err := os.ReadFile("../../shared/contracts/account-errors/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var contract struct {
		Cases []struct {
			Code  string
			Retry *uint64 `json:"retry_after_seconds"`
			From  []struct {
				Status     uint16
				ServerCode string  `json:"server_code"`
				RetryAfter *string `json:"retry_after"`
				Network    bool
				Local      string
			}
		}
	}
	if err := json.Unmarshal(data, &contract); err != nil {
		t.Fatal(err)
	}
	for _, c := range contract.Cases {
		for _, from := range c.From {
			var failure Failure
			switch {
			case from.Network:
				failure = NetworkFailure()
			case from.Local != "":
				switch from.Local {
				case "storage":
					failure = Failure{Err: Storage}
				case "cancelled":
					failure = Failure{Err: Cancelled}
				case "too_large":
					failure = TooLarge()
				case "identity_changed":
					failure = IdentityChanged()
				case "busy":
					failure = Busy()
				default:
					t.Fatalf("unknown shared local failure %q", from.Local)
				}
			default:
				body, err := json.Marshal(map[string]any{"error": map[string]string{"code": from.ServerCode}})
				if err != nil {
					t.Fatal(err)
				}
				failure = FailureFromHTTPResponse(from.Status, body, from.RetryAfter)
			}
			if failure.Code() != c.Code || !reflect.DeepEqual(failure.RetryAfterSeconds, c.Retry) {
				t.Errorf("shared %s: %+v", c.Code, failure)
			}
		}
	}
}

func TestErrorContracts(t *testing.T) {
	for _, c := range []struct {
		err                Error
		account, community string
	}{
		{Invalid, "account_invalid", "community_invalid"},
		{Unauthorized, "account_unauthorized", "community_unauthorized"},
		{Forbidden, "account_unauthorized", "community_forbidden"},
		{Conflict, "account_conflict", "community_conflict"},
		{NotFound, "account_unavailable", "community_not_found"},
		{RateLimited, "account_rate_limited", "community_rate_limited"},
		{Unavailable, "account_unavailable", "community_unavailable"},
		{Storage, "account_storage", "community_storage"},
		{Cancelled, "account_cancelled", "community_cancelled"},
		{BlockedContent, "account_blocked_content", "community_blocked_content"},
		{ScreeningUnavailable, "account_screening_unavailable", "community_screening_unavailable"},
		{Banned, "account_banned", "community_account_banned"},
	} {
		if c.err.Code() != c.account || c.err.CommunityCode() != c.community || c.err.Error() == "" {
			t.Errorf("%v: %s / %s", c.err, c.err.Code(), c.err.CommunityCode())
		}
	}
	for _, c := range []struct {
		err Error
		msg string
	}{
		{BlockedContent, "内容包含不允许发布的词语，请修改后再提交"},
		{ScreeningUnavailable, "审核服务暂时不可用，请稍后重试"},
		{Banned, "该账号已被封禁，暂时无法使用账号相关功能"},
	} {
		if msg := c.err.ModerationMessage(); msg == nil || *msg != c.msg {
			t.Errorf("%v: %v", c.err, msg)
		}
	}
	if Invalid.ModerationMessage() != nil {
		t.Fatal("non-moderation error has a message")
	}
}

func TestFailedResponseEnvelope(t *testing.T) {
	for _, c := range []struct {
		status uint16
		body   string
		err    Error
	}{
		{400, "", Invalid}, {401, "null", Unauthorized}, {403, "{}", Forbidden},
		{404, "{}", NotFound}, {409, "{}", Conflict}, {429, "{}", RateLimited},
		{503, "{}", Unavailable}, {0, "{}", Unavailable}, {65535, "{}", Unavailable},
		{200, `{"error":{"code":"blocked_content"}}`, BlockedContent},
		{400, `{"error":{"code":"screening_unavailable"}}`, ScreeningUnavailable},
		{65535, `{"error":{"code":"account_banned"}}`, Banned},
		{403, `{"extra":1,"extra":2,"error":{"extra":0,"code":"blocked_content"}}`, BlockedContent},
		{403, `{"error":{"code":"blocked_content","code":"account_banned"}}`, Forbidden},
		{403, `{"error":{"code":"blocked_content"},"error":{"code":"account_banned"}}`, Forbidden},
		{403, `{"error":{"code":null}}`, Forbidden},
		{403, `{"error":{"code":"blocked_content"}} true`, Forbidden},
		{403, `[["blocked_content"]]`, BlockedContent},
	} {
		if err := ErrorFromHTTPResponse(c.status, []byte(c.body)); err != c.err {
			t.Errorf("%d %s: got %v, want %v", c.status, c.body, err, c.err)
		}
	}
}

func TestFailureCodePrecedence(t *testing.T) {
	for _, c := range []struct {
		status uint16
		server string
		code   string
	}{
		{403, "recent_login_required", "account_recent_login_required"},
		{413, "unsupported_email_domain", "account_unsupported_email_domain"},
		{404, "identity_changed", "account_identity_changed"},
		{429, "request_busy", "account_busy"},
		{413, "no_verified_email", "account_no_verified_email"},
		{400, "qq_link_code_not_found", "account_qq_link_code_not_found"},
		{400, "qq_link_limit", "account_qq_link_limit"},
		{400, "feedback_too_large", "account_too_large"},
		{400, "screenshot_too_large", "account_too_large"},
		{400, "snapshot_too_large", "account_too_large"},
		{400, "request_too_large", "account_too_large"},
		{413, "blocked_content", "account_too_large"},
		{404, "blocked_content", "account_not_found"},
		{503, "server_busy", "account_rate_limited"},
		{503, "other", "account_unavailable"},
		{429, "", "account_rate_limited"},
		{403, "account_banned", "account_banned"},
	} {
		body := []byte(`{"error":{"code":"` + c.server + `"}}`)
		retry := " +12 "
		f := FailureFromHTTPResponse(c.status, body, &retry)
		if f.Code() != c.code || f.Status == nil || *f.Status != c.status || f.RetryAfterSeconds == nil || *f.RetryAfterSeconds != 12 || f.NetworkFailure {
			t.Errorf("%d %q: %+v (%s)", c.status, c.server, f, f.Code())
		}
		if (f.ServerCode == nil) != (c.server == "") {
			t.Errorf("server code presence: %+v", f)
		}
		f.NetworkFailure = true
		if f.Code() != "account_network" {
			t.Fatal("network failure did not take precedence")
		}
	}
	for _, c := range []struct {
		f    Failure
		code string
	}{
		{TooLarge(), "account_too_large"}, {IdentityChanged(), "account_identity_changed"}, {Busy(), "account_busy"}, {NetworkFailure(), "account_network"},
	} {
		if c.f.Code() != c.code || c.f.Status != nil {
			t.Errorf("local failure: %+v", c.f)
		}
	}
	for _, size := range []int{64, 65} {
		f := FailureFromHTTPResponse(400, []byte(`{"error":{"code":"`+strings.Repeat("x", size)+`"}}`), nil)
		if (f.ServerCode != nil) != (size == 64) {
			t.Errorf("server code length %d: %+v", size, f)
		}
	}
	if !FailureFromHTTPResponse(401, nil, nil).IsUnauthorized() || FailureFromHTTPResponse(403, nil, nil).IsUnauthorized() {
		t.Fatal("refresh eligibility changed")
	}
}

func TestRetryAfter(t *testing.T) {
	for _, c := range []struct {
		value string
		want  uint64
	}{{"0", 0}, {"+12", 12}, {"\u0085\t42\u3000", 42}, {"18446744073709551615", math.MaxUint64}, {"0008", 8}} {
		if actual := parseRetryAfter(c.value); actual == nil || *actual != c.want {
			t.Errorf("%q: %v", c.value, actual)
		}
	}
	for _, value := range []string{"", "+", "++1", "-0", "1_0", "1.0", "0x10", "１２", "18446744073709551616", "Wed, 21 Oct 2015 07:28:00 GMT", "\ufeff1"} {
		if actual := parseRetryAfter(value); actual != nil {
			t.Errorf("accepted %q: %d", value, *actual)
		}
	}
}
