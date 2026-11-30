package download_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/about/appinfo"
	"msime/settings-nsgo/internal/pages/about/supporttest"
	"msime/settings-nsgo/internal/pages/download"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func start(t *testing.T, platformName string, answer func(release string) (any, error)) *supporttest.Fixture {
	return supporttest.Start(t, supporttest.Options{Platform: platformName, Can: []platform.Capability{platform.CanOpenURL}}, func(c *rusttest.Core) {
		c.Handle(rust.Method{Name: "account", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope", Store: true},
			func(raw json.RawMessage) (any, error) {
				var req struct {
					Action struct{ Operation, Platform string } `json:"action"`
				}
				if err := json.Unmarshal(raw, &req); err != nil || req.Action.Operation != "download_link" {
					t.Errorf("account request %s", raw)
				}
				return answer(req.Action.Platform)
			})
	}, download.New)
}

func TestAComputerLinkIsMailedOnceAndSaysWhereTo(t *testing.T) {
	f := start(t, hostenv.PlatformAndroid, func(string) (any, error) { return map[string]any{"sent_to": "u***@example.com"}, nil })
	f.App.Press("send-windows-button")
	f.WaitText(t, "send-windows-status", "链接已发送到 u***@example.com")
	f.App.Find("send-windows-button >> text:已发送")
	if f.App.Enabled("send-windows-button") {
		t.Error("a sent link can be sent again")
	}
	var req struct {
		Directory string            `json:"directory"`
		Action    map[string]string `json:"action"`
	}
	f.Params(t, "account", 0, &req)
	if req.Action["platform"] != "windows" || req.Directory != "" {
		t.Errorf("request %+v", req)
	}
	f.App.Find("get-android >> text:当前设备")
	f.App.Press("get-ios-button")
	f.App.WaitUntil(5*time.Second, func() bool { return len(f.Shell.URLs()) == 1 })
	if f.Shell.URLs()[0] != download.PageURL("ios") {
		t.Errorf("opened %v", f.Shell.URLs())
	}
	f.App.Press("copy-link")
	if f.App.Clipboard != appinfo.DownloadURL {
		t.Errorf("copied %q", f.App.Clipboard)
	}
}

func TestAFailedMailSaysWhatToDoInstead(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{rusttest.Failf("account_no_verified_email", nil), "账号还没有验证过的邮箱，请改用「复制链接」"},
		{rusttest.Failf("account_rate_limited", map[string]any{"retry_after_seconds": 90}), "发送得太频繁了，请约 2 分钟后再试"},
		{rusttest.Failf("account_rate_limited", nil), "发送得太频繁了，请稍后再试"},
		{rusttest.Failf("account_unauthorized", nil), "登录后才能发到邮箱，也可以改用「复制链接」"},
		{rusttest.Failf("account_strange", nil), "没有发送成功，请改用「复制链接」"},
	} {
		f := start(t, hostenv.PlatformIOS, func(string) (any, error) { return nil, tc.err })
		f.App.Press("send-macos-button")
		f.WaitText(t, "send-macos-problem", tc.want)
		if !f.App.Enabled("send-macos-button") {
			t.Errorf("%s: the send cannot be retried", tc.want)
		}
	}
}

func TestOnIOSTheIPhoneIsThisDevice(t *testing.T) {
	f := start(t, hostenv.PlatformIOS, func(string) (any, error) { return nil, nil })
	f.App.Find("get-ios >> text:当前设备")
	f.App.Find("get-android-button")
	f.App.Find("get-ipados-button")
}
