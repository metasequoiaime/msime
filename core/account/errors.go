// Package account 提供独立于界面与宿主的账号协议和会话状态。
package account

import (
	"strconv"
	"strings"

	"msime/core/base/serde"
)

// Error 保留旧账号与社区接口各自的错误分类。
type Error string

const (
	Invalid              Error = "invalid account request"
	Unauthorized         Error = "account authorization is required"
	Forbidden            Error = "account operation is forbidden"
	Conflict             Error = "account data changed"
	NotFound             Error = "account resource was not found"
	RateLimited          Error = "account request was rate limited"
	Unavailable          Error = "account service is unavailable"
	Storage              Error = "secure account storage is unavailable"
	Cancelled            Error = "account operation was cancelled"
	BlockedContent       Error = "content contains words that may not be published"
	ScreeningUnavailable Error = "content screening is temporarily unavailable"
	Banned               Error = "account is banned"
)

func (e Error) Error() string { return string(e) }

func (e Error) Code() string {
	switch e {
	case Invalid:
		return "account_invalid"
	case Unauthorized, Forbidden:
		return "account_unauthorized"
	case RateLimited:
		return "account_rate_limited"
	case Storage:
		return "account_storage"
	case Cancelled:
		return "account_cancelled"
	case Conflict:
		return "account_conflict"
	case BlockedContent:
		return "account_blocked_content"
	case ScreeningUnavailable:
		return "account_screening_unavailable"
	case Banned:
		return "account_banned"
	default:
		return "account_unavailable"
	}
}

func (e Error) CommunityCode() string {
	switch e {
	case Invalid:
		return "community_invalid"
	case Unauthorized:
		return "community_unauthorized"
	case Forbidden:
		return "community_forbidden"
	case NotFound:
		return "community_not_found"
	case RateLimited:
		return "community_rate_limited"
	case Cancelled:
		return "community_cancelled"
	case Storage:
		return "community_storage"
	case Conflict:
		return "community_conflict"
	case BlockedContent:
		return "community_blocked_content"
	case ScreeningUnavailable:
		return "community_screening_unavailable"
	case Banned:
		return "community_account_banned"
	default:
		return "community_unavailable"
	}
}

func (e Error) ModerationMessage() *string {
	var message string
	switch e {
	case BlockedContent:
		message = "内容包含不允许发布的词语，请修改后再提交"
	case ScreeningUnavailable:
		message = "审核服务暂时不可用，请稍后重试"
	case Banned:
		message = "该账号已被封禁，暂时无法使用账号相关功能"
	default:
		return nil
	}
	return &message
}

func ErrorFromHTTPResponse(status uint16, body []byte) Error {
	switch responseErrorCode(body) {
	case "blocked_content":
		return BlockedContent
	case "screening_unavailable":
		return ScreeningUnavailable
	case "account_banned":
		return Banned
	}
	switch status {
	case 400:
		return Invalid
	case 401:
		return Unauthorized
	case 403:
		return Forbidden
	case 404:
		return NotFound
	case 409:
		return Conflict
	case 429:
		return RateLimited
	default:
		return Unavailable
	}
}

// Failure 为新接口保留响应状态、服务端码和重试时间，旧接口仍只使用 Err.Code。
type Failure struct {
	Err               Error
	Status            *uint16
	ServerCode        *string
	RetryAfterSeconds *uint64
	NetworkFailure    bool
}

func (f Failure) Error() string { return f.Err.Error() }

func NetworkFailure() Failure { return Failure{Err: Unavailable, NetworkFailure: true} }

func TooLarge() Failure { return localFailure(Invalid, "request_too_large") }

func IdentityChanged() Failure { return localFailure(Cancelled, "identity_changed") }

func Busy() Failure { return localFailure(Conflict, "request_busy") }

func localFailure(err Error, code string) Failure { return Failure{Err: err, ServerCode: &code} }

func FailureFromHTTPResponse(status uint16, body []byte, retryAfter *string) Failure {
	f := Failure{Err: ErrorFromHTTPResponse(status, body), Status: &status}
	if code := responseErrorCode(body); code != "" && len(code) <= 64 {
		f.ServerCode = &code
	}
	if retryAfter != nil {
		f.RetryAfterSeconds = parseRetryAfter(*retryAfter)
	}
	return f
}

func (f Failure) Code() string {
	if f.NetworkFailure {
		return "account_network"
	}
	var server string
	if f.ServerCode != nil {
		server = *f.ServerCode
	}
	switch server {
	case "unsupported_email_domain", "recent_login_required", "identity_changed", "no_verified_email", "qq_link_code_not_found", "qq_link_limit":
		return "account_" + server
	case "request_busy":
		return "account_busy"
	case "feedback_too_large", "screenshot_too_large", "snapshot_too_large", "request_too_large":
		return "account_too_large"
	}
	if f.Status != nil {
		switch *f.Status {
		case 413:
			return "account_too_large"
		case 404:
			return "account_not_found"
		case 429:
			return "account_rate_limited"
		case 503:
			if server == "server_busy" {
				return "account_rate_limited"
			}
		}
	}
	return f.Err.Code()
}

func (f Failure) IsUnauthorized() bool { return f.Err == Unauthorized }

func responseErrorCode(body []byte) string {
	var envelope struct {
		_     serde.Serde `serde:"Envelope"`
		Error struct {
			_    serde.Serde `serde:"Detail"`
			Code string      `serde:"code"`
		} `serde:"error"`
	}
	if serde.Parse(body, &envelope) != nil {
		return ""
	}
	return envelope.Error.Code
}

func parseRetryAfter(value string) *uint64 {
	value = strings.TrimSpace(value)
	// Rust 的无符号整数接受一个前导加号，不接受负号或非 ASCII 数字。
	if len(value) > 0 && value[0] == '+' {
		value = value[1:]
	}
	seconds, err := strconv.ParseUint(value, 10, 64)
	if err != nil {
		return nil
	}
	return &seconds
}
