package tools_test

import (
	"errors"
	"strings"
	"testing"

	"msime/settings-nsgo/internal/pages/tools"
	"msime/settings-nsgo/internal/pages/tools/locales"
	"msime/settings-nsgo/internal/rust"
)

var m = locales.In("zh-Hans")

func TestLimitsFallBackToFifty(t *testing.T) {
	for in, want := range map[int64]int64{50: 50, 200: 200, 1000: 1000, 0: 50, 70: 50, -1: 50} {
		if got := tools.Limit(in); got != want {
			t.Errorf("Limit(%d) = %d, want %d", in, got, want)
		}
	}
}

func TestRelayAddressesFollowRustsRule(t *testing.T) {
	cases := map[string]string{
		"https://relay.example.com/msime":      "",
		"http://127.0.0.1:8080":                "",
		"http://localhost/x":                   "",
		"http://[::1]:9000":                    "",
		"":                                     "请填写中继地址。",
		"relay.example.com":                    "请填写以 https:// 开头的完整中继地址。",
		"https:///path":                        "请填写以 https:// 开头的完整中继地址。",
		"ftp://relay.example.com":              "请填写以 https:// 开头的完整中继地址。",
		"https://u:p@relay.example.com":        "中继地址不能包含用户名或密码，令牌请填在下面。",
		"https://relay.example.com/?":          "中继地址不能带查询串或片段。",
		"https://relay.example.com/#":          "中继地址不能带查询串或片段。",
		"http://relay.example.com":             "中继必须使用 HTTPS；HTTP 只支持本机回环地址（127.0.0.1、localhost）。",
		"https://relay\x01.example.com":        "中继地址不能包含控制字符。",
		"https://" + strings.Repeat("a", 2048): "中继地址过长。",
	}
	for in, want := range cases {
		if got := tools.RelayURLIssue(m, in); got != want {
			t.Errorf("RelayURLIssue(%q) = %q, want %q", in, got, want)
		}
	}
	if got := tools.WebDavURLIssue(m, "http://dav.example.com"); got != "WebDAV 服务器必须使用 HTTPS；HTTP 只支持本机回环地址（127.0.0.1、localhost）。" {
		t.Errorf("WebDAV insecure %q", got)
	}
}

func TestCredentialsAreChecked(t *testing.T) {
	if got := tools.RelayTokenIssue(m, ""); got != "请填写中继令牌。" {
		t.Errorf("empty token %q", got)
	}
	if got := tools.RelayTokenIssue(m, "abcdefgh ijklmnopq"); got != "中继令牌只能包含可打印的 ASCII 字符，不能有空格。" {
		t.Errorf("token with a space %q", got)
	}
	if got := tools.RelayTokenIssue(m, "short"); got != "中继令牌应为 16 到 256 个字符。" {
		t.Errorf("short token %q", got)
	}
	if got := tools.RelayTokenIssue(m, strings.Repeat("x", 16)); got != "" {
		t.Errorf("valid token %q", got)
	}
	if got := tools.WebDavUsernameIssue(m, "a:b"); got != "网盘账号不能包含冒号。" {
		t.Errorf("username with a colon %q", got)
	}
	if got := tools.WebDavUsernameIssue(m, "a\u0085b"); got != "网盘账号不能包含控制字符。" {
		t.Errorf("username with C1 %q", got)
	}
	if got := tools.WebDavPasswordIssue(m, strings.Repeat("p", 257)); got != "应用密码过长。" {
		t.Errorf("long password %q", got)
	}
	if got := tools.WebDavPasswordIssue(m, " spaced password "); got != "" {
		t.Errorf("a password with spaces %q", got)
	}
}

func TestFailuresAreClassified(t *testing.T) {
	cases := map[string]tools.Availability{
		"relay_unauthorized": tools.RelayUnauthorized, "relay_unsupported": tools.RelayUnsupported, "account_unauthorized": tools.SignedOut,
		"unauthorized": tools.SignedOut, "clipboard_device_pending": tools.Pending, "clipboard_sync_disabled": tools.Disabled, "account_unavailable": tools.Unavailable,
	}
	for code, want := range cases {
		if got := tools.Failure(&rust.Error{Code: code}); got != want {
			t.Errorf("Failure(%s) = %s, want %s", code, got, want)
		}
	}
	if tools.Failure(errors.New("transport")) != tools.Unavailable {
		t.Error("a transport failure is not unavailable")
	}
	if got := tools.CloudErrorMessage(m, &rust.Error{Code: "clipboard_full"}, "x"); got != m.CloudFull() {
		t.Errorf("full %q", got)
	}
	if got := tools.CloudErrorMessage(m, &rust.Error{Code: "other"}, "fallback"); got != "fallback" {
		t.Errorf("unknown code %q", got)
	}
	if got := tools.ProbeMessage(m, &rust.Error{Code: "relay_unauthorized"}); got != m.ProbeUnauthorized() {
		t.Errorf("probe %q", got)
	}
	if got := tools.AvailabilityNote(m, tools.Ready); got != "" {
		t.Errorf("ready explains %q", got)
	}
}

func TestCopyableText(t *testing.T) {
	if tools.CopyableText("") || tools.CopyableText("a\x00b") || tools.CopyableText(strings.Repeat("字", 4001)) || !tools.CopyableText("你好") {
		t.Error("CopyableText does not follow the desktop copy's rule")
	}
}
