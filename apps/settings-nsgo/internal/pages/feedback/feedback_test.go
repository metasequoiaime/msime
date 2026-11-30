package feedback_test

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/about/appinfo"
	"msime/settings-nsgo/internal/pages/about/supporttest"
	"msime/settings-nsgo/internal/pages/feedback"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func desktop(t *testing.T, can ...platform.Capability) *supporttest.Fixture {
	return supporttest.Start(t, supporttest.Options{Platform: hostenv.PlatformLinux, Can: can, Version: "0.16.1",
		Host:        map[string]any{"os_version": "Ubuntu 24.04"},
		Preferences: map[string]any{"scheme": "shuangpin"}}, nil, feedback.New)
}

func TestTheReportCarriesTheKindTheDescriptionAndTheEnvironment(t *testing.T) {
	f := desktop(t, platform.CanOpenURL)
	f.WaitText(t, "attached-status", "水杉 IME 0.16.1\nLinux Ubuntu 24.04\n输入方案：双拼")
	f.App.Press("kind-select")
	f.App.Press("role:option 候选词不对")
	f.App.Type("detail-input", "nihao 没有出现你好")
	f.App.Press("copy-report")
	want := "### 类型\n候选词不对\n\n### 描述\nnihao 没有出现你好\n\n### 环境\n水杉 IME 0.16.1\nLinux Ubuntu 24.04\n输入方案：双拼\n"
	if f.App.Clipboard != want {
		t.Fatalf("clipboard %q, want %q", f.App.Clipboard, want)
	}
	f.App.Find("copy-report >> text:已复制报告")
	f.App.Advance(2 * time.Second)
	f.App.Find("copy-report >> text:复制报告")

	f.App.Press("submit-github")
	f.App.WaitUntil(5*time.Second, func() bool { return len(f.Shell.URLs()) == 1 })
	opened, err := url.Parse(f.Shell.URLs()[0])
	if err != nil || !strings.HasPrefix(f.Shell.URLs()[0], appinfo.IssuesURL+"/new?") {
		t.Fatalf("opened %s", f.Shell.URLs()[0])
	}
	if opened.Query().Get("title") != "候选词不对" || opened.Query().Get("body") != want {
		t.Errorf("issue query %v", opened.Query())
	}
}

func TestWithoutURLsOnlyTheCopyIsOffered(t *testing.T) {
	f := desktop(t)
	f.App.Find("copy-report")
	if f.App.Exists("submit-github") || f.App.Exists("channel-github-button") || f.App.Exists("channel-telegram-button") {
		t.Error("buttons that open URLs show where URLs cannot open")
	}
	f.App.Press("channel-qq-button")
	if f.App.Clipboard != appinfo.QQGroup {
		t.Errorf("clipboard %q", f.App.Clipboard)
	}
	f.App.Find("channel-qq-button >> text:已复制")
}

func TestAFailedOpenSaysSo(t *testing.T) {
	f := desktop(t, platform.CanOpenURL)
	f.Shell.Fail = platform.ErrUnavailable
	f.App.Press("channel-telegram-button")
	f.WaitText(t, "channel-telegram-problem", "无法打开外部链接，请稍后重试。")
}

func TestALongReportIsCutToTheURLLimitOnWholeCharacters(t *testing.T) {
	report := strings.Repeat("长 %描述", 3000)
	u := feedback.IssueURL(appinfo.IssuesURL, "功能异常", report)
	if len(u) > feedback.MaxURLLength {
		t.Fatalf("url is %d bytes", len(u))
	}
	parsed, err := url.Parse(u)
	if err != nil {
		t.Fatal(err)
	}
	body := parsed.Query().Get("body")
	if !utf8.ValidString(body) || !strings.HasPrefix(report, body) || len(body) == 0 {
		t.Fatalf("body is not a prefix of the report: %q", body)
	}
	// One more character would not fit.
	longer := []rune(report)[:len([]rune(body))+1]
	if len(appinfo.IssuesURL+"/new?title="+url.QueryEscape("功能异常")+"&body="+url.QueryEscape(string(longer))) <= feedback.MaxURLLength {
		t.Error("the report was cut shorter than the limit")
	}
	if short := feedback.IssueURL(appinfo.IssuesURL, "其他", "短"); !strings.HasSuffix(short, "&body="+url.QueryEscape("短")) {
		t.Errorf("a short report is cut: %s", short)
	}
}

type submitted struct {
	Directory string              `json:"directory"`
	Action    feedback.Submission `json:"action"`
}

func phone(t *testing.T, answer func() error) *supporttest.Fixture {
	return supporttest.Start(t, supporttest.Options{Platform: hostenv.PlatformAndroid, Version: "0.7.4",
		Can:         []platform.Capability{platform.CanCallNative, platform.CanOpenURL},
		Host:        map[string]any{"os_version": "15", "edition": map[string]any{"id": "full"}},
		Preferences: map[string]any{"scheme": "quanpin", "touch_keyboard_layout": "qwerty", "global_theme": "spring"}},
		func(c *rusttest.Core) {
			c.Handle(rust.Method{Name: "account", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope", Store: true},
				func(json.RawMessage) (any, error) {
					if err := answer(); err != nil {
						return nil, err
					}
					return map[string]any{"id": "f1", "status": "received"}, nil
				})
		}, feedback.New)
}

func TestThePhoneReportIsSentThroughTheAccountService(t *testing.T) {
	f := phone(t, func() error { return nil })
	f.Shell.OnNative(func(name string, _ any) (any, error) {
		return map[string]any{"enabled": true, "current": false}, nil
	})
	if f.App.Enabled("form-submit") {
		t.Fatal("an empty report can be sent")
	}
	f.App.Type("form-input", "  候选不对  ")
	f.WaitText(t, "form-detail-status", "8 / 500")
	f.App.Press("form-kind-select")
	f.App.Press("role:option 词库纠错")
	f.App.Press("form-attach-switch")
	f.App.Press("form-submit")
	f.App.WaitFor("form-result", 5*time.Second)
	f.App.Find("form-submit >> text:已提交")
	if f.App.Enabled("form-submit") {
		t.Error("a sent report can be sent again unchanged")
	}
	var req submitted
	f.Params(t, "account", 0, &req)
	want := feedback.Submission{Operation: "feedback", Type: "dictionary", Text: "候选不对", Platform: "android", AppVersion: "0.7.4", Edition: "full",
		Diagnostics: map[string]string{"os": "Android 15", "app_version": "0.7.4", "edition": "full", "scheme": "quanpin",
			"keyboard_layout": "qwerty", "skin": "spring", "ime_enabled": "true", "ime_default": "false"}}
	if req.Directory != "" {
		t.Errorf("a phone names an account directory: %q", req.Directory)
	}
	got, _ := json.Marshal(req.Action)
	expected, _ := json.Marshal(want)
	if string(got) != string(expected) {
		t.Errorf("action %s, want %s", got, expected)
	}
	f.App.Type("form-input", "!")
	if !f.App.Enabled("form-submit") {
		t.Error("an edited report cannot be sent again")
	}
}

func TestAReportWithoutDiagnosticsSendsNone(t *testing.T) {
	f := phone(t, func() error { return nil })
	f.App.Type("form-input", "建议")
	f.App.Press("form-submit")
	f.App.WaitFor("form-result", 5*time.Second)
	var req submitted
	f.Params(t, "account", 0, &req)
	if req.Action.Diagnostics != nil || req.Action.Type != "bug" {
		t.Errorf("action %+v", req.Action)
	}
	if len(f.Shell.Native()) != 0 {
		t.Errorf("asked the host %v without diagnostics", f.Shell.Native())
	}
}

func TestAFailedReportSaysWhyAndStaysEditable(t *testing.T) {
	for code, text := range map[string]string{
		"account_rate_limited": "提交得太频繁了，请过一会儿再试",
		"account_unauthorized": "登录账号后才能提交，也可以改用下面的渠道",
		"account_unavailable":  "反馈服务暂时连不上，请稍后重试，或改用下面的渠道",
		"account_invalid":      "没有提交成功，请稍后重试",
	} {
		f := phone(t, func() error { return rusttest.Failf(code, nil) })
		f.App.Type("form-input", "问题")
		f.App.Press("form-submit")
		f.WaitText(t, "form-detail-problem", text)
		if !f.App.Enabled("form-submit") {
			t.Errorf("%s: the report cannot be retried", code)
		}
	}
}

func TestATooLongReportCannotBeSent(t *testing.T) {
	f := phone(t, func() error { return nil })
	f.App.Type("form-input", strings.Repeat("字", feedback.MaxSubmission))
	f.WaitText(t, "form-detail-status", "500 / 500")
	if !f.App.Enabled("form-submit") {
		t.Error("a report at the limit cannot be sent")
	}
	if feedback.UTF16Length("😀") != 2 {
		t.Error("an astral character is not two UTF-16 units")
	}
}

func TestThePageMethodsMatchTheirDescription(t *testing.T) {
	f := phone(t, func() error { return nil })
	if err := rust.CheckMethods(f.Describe(t), rust.Spec{Name: "account", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}}); err != nil {
		t.Fatal(err)
	}
}
