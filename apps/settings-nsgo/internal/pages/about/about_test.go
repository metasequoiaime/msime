package about_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/about"
	"msime/settings-nsgo/internal/pages/about/appinfo"
	"msime/settings-nsgo/internal/pages/about/supporttest"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/shell"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

// pressCheck presses 检查更新 once it takes input: the button stays disabled until the page has read the recorded update state.
func pressCheck(app *nsgotest.App) {
	app.WaitUntil(5*time.Second, func() bool { return app.Exists("check-update") && app.Enabled("check-update") })
	app.Press("check-update")
}

const digest = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func release(version, channel string, run any) map[string]any {
	tag := "linux-v" + version
	if channel == "nightly" {
		tag = "nightly"
	}
	return map[string]any{
		"version":          map[string]any{"display": version, "parts": []int{1, 2, 0}},
		"release_url":      appinfo.ReleasesPageURL + "/tag/" + tag,
		"installer_name":   "msime-linux_" + version + "_amd64.deb",
		"installer_sha256": digest,
		"signed":           false,
		"channel":          channel,
		"build_run":        run,
	}
}

var (
	updateCheck   = rust.Method{Name: about.MethodUpdateCheck, Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope", Job: rust.JobAllowed}
	updatePending = rust.Method{Name: about.MethodUpdatePending, Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope"}
)

type linuxCore struct {
	release chan struct{}
	answer  func() (any, error)
	pending any
}

func startLinux(t *testing.T, l *linuxCore, opts ...func(*supporttest.Options)) *supporttest.Fixture {
	o := supporttest.Options{Platform: hostenv.PlatformLinux, Version: "0.16.1", ReleaseDate: "2026-10-19",
		Can:         []platform.Capability{platform.CanOpenURL},
		Host:        map[string]any{"arch": "x86_64", "os_version": "Ubuntu 24.04", "kernel_version": "6.8.0", "desktop_session": "GNOME (Wayland)", "input_method_framework": "Fcitx5"},
		Preferences: map[string]any{"scheme": "quanpin", "update_channel": "stable"}}
	for _, opt := range opts {
		opt(&o)
	}
	return supporttest.Start(t, o, func(c *rusttest.Core) {
		c.HandleJob(updateCheck, func(job *rusttest.Job, _ json.RawMessage) (any, error) {
			if l.release != nil {
				<-l.release
			}
			return l.answer()
		})
		c.Handle(updatePending, func(json.RawMessage) (any, error) { return l.pending, nil })
	}, about.New)
}

func TestASlowUpdateCheckLeavesThePageUsable(t *testing.T) {
	l := &linuxCore{release: make(chan struct{}), answer: func() (any, error) {
		return map[string]any{"status": "available", "update": release("1.2.0", "stable", 77)}, nil
	}}
	f := startLinux(t, l)
	f.WaitText(t, "current-version-status", "v0.16.1（2026-10-19 发布）")
	pressCheck(f.App)
	f.App.WaitFor("check-update >> text:正在检查…", 5*time.Second)
	if f.App.Enabled("check-update") {
		t.Error("a second check can start while one runs")
	}
	// The check is a job off the graph: the page keeps answering, as it would through a 30 s network wait.
	f.App.Press("tab-system")
	f.App.WaitFor("copy-system", 5*time.Second)
	f.App.Press("tab-version")
	f.App.WaitFor("check-update >> text:正在检查…", 5*time.Second)
	// The job starts off the graph goroutine, so the button can say 正在检查… before job.start arrives.
	f.App.WaitUntil(5*time.Second, func() bool { return len(f.Core.CallsTo("job.start")) > 0 })
	if got := f.Core.CallsTo("job.start"); len(got) != 1 {
		t.Fatalf("%d job starts", len(got))
	}
	close(l.release)
	f.WaitText(t, "current-version-status", "v0.16.1（2026-10-19 发布）\n发现新版本 v1.2.0")
	status := f.Text("found-status")
	for _, want := range []string{"水杉 IME v1.2.0 已发布。", "该软件包未签名，请务必核对下面的校验值。", "SHA256：" + digest, "核对命令：sha256sum msime-linux_1.2.0_amd64.deb"} {
		if !strings.Contains(status, want) {
			t.Errorf("the release says %q, missing %q", status, want)
		}
	}
	var start struct {
		Method string             `json:"method"`
		Params about.CheckRequest `json:"params"`
	}
	f.Params(t, "job.start", 0, &start)
	want := about.CheckRequest{Platform: "linux", CurrentVersion: "0.16.1", Arch: "x86_64", Channel: "stable"}
	if start.Method != about.MethodUpdateCheck || start.Params != want {
		t.Errorf("job.start %+v, want %+v", start, want)
	}
	f.App.Press("mirror")
	// Each press opens its link off the graph goroutine, so the second waits for the first to keep the order checkable.
	f.App.WaitUntil(5*time.Second, func() bool { return len(f.Shell.URLs()) == 1 })
	f.App.Press("download")
	f.App.WaitUntil(5*time.Second, func() bool { return len(f.Shell.URLs()) == 2 })
	urls := f.Shell.URLs()
	if urls[0] != appinfo.DownloadMirrorPrefix+"https://github.com/metasequoiaime/msime/releases/download/linux-v1.2.0/msime-linux_1.2.0_amd64.deb" || urls[1] != appinfo.DownloadURL {
		t.Errorf("opened %v", urls)
	}
}

func TestTheCheckSaysWhenNothingIsNewerOrNothingIsOut(t *testing.T) {
	for _, tc := range []struct {
		answer func() (any, error)
		want   string
	}{
		{func() (any, error) {
			return map[string]any{"status": "current", "update": release("0.16.1", "stable", nil)}, nil
		}, "已是最新版本"},
		{func() (any, error) { return map[string]any{"status": "none"}, nil }, "暂无可用发行版"},
		{func() (any, error) { return nil, rusttest.Failf("update_unavailable", nil) }, "检查失败，请稍后重试"},
		{func() (any, error) {
			u := release("1.0.0", "stable", nil)
			u["release_url"] = "https://example.invalid/tag/x"
			return map[string]any{"status": "available", "update": u}, nil
		}, "检查失败，请稍后重试"},
	} {
		f := startLinux(t, &linuxCore{answer: tc.answer})
		pressCheck(f.App)
		f.WaitText(t, "current-version-status", "v0.16.1（2026-10-19 发布）\n"+tc.want)
		if f.App.Exists("found") {
			t.Errorf("%s: a release shows", tc.want)
		}
	}
}

func TestTheRecordedNightlyShowsWithoutItsInstallerDetails(t *testing.T) {
	l := &linuxCore{answer: func() (any, error) { return map[string]any{"status": "none"}, nil },
		pending: map[string]any{"status": "available", "update": release("1.3.0", "nightly", 4242)}}
	f := startLinux(t, l, func(o *supporttest.Options) { o.Preferences["update_channel"] = "nightly" })
	f.WaitText(t, "current-version-status", "v0.16.1（2026-10-19 发布）\n发现新版本 每日构建 v1.3.0（构建 4242）")
	if status := f.Text("found-status"); strings.Contains(status, digest) || !strings.Contains(status, "后台检查时找到的版本") {
		t.Errorf("the stale record says %q", status)
	}
	if f.App.Exists("mirror") {
		t.Error("the mirror of a stale record is offered")
	}
	f.App.Find("download >> text:前往发布页")
	var pending about.CheckRequest
	f.Params(t, about.MethodUpdatePending, 0, &pending)
	if pending.Directory != supporttest.StateDirectory || pending.Channel != "nightly" || pending.Platform != "linux" {
		t.Errorf("update_pending %+v", pending)
	}
}

func TestChangingTheChannelSavesItAndReadsTheRecordAgain(t *testing.T) {
	l := &linuxCore{answer: func() (any, error) { return nil, nil }}
	f := startLinux(t, l)
	f.App.WaitUntil(5*time.Second, func() bool { return len(f.Core.CallsTo(about.MethodUpdatePending)) == 1 })
	f.App.Press("channel-select")
	f.App.Press("role:option 测试版")
	f.App.WaitUntil(5*time.Second, func() bool { return f.Prefs.Get(about.ChannelKey) == "beta" })
	f.App.WaitUntil(5*time.Second, func() bool { return len(f.Core.CallsTo(about.MethodUpdatePending)) == 2 })
	var pending about.CheckRequest
	f.Params(t, about.MethodUpdatePending, 1, &pending)
	if pending.Channel != "beta" {
		t.Errorf("re-read with %+v", pending)
	}
}

func TestMacOSChecksInTheLegacySettings(t *testing.T) {
	f := supporttest.Start(t, supporttest.Options{Platform: hostenv.PlatformMacOS, Version: "0.59.4",
		Can: []platform.Capability{platform.CanOpenLegacy, platform.CanOpenURL}, Preferences: map[string]any{}}, nil, about.New)
	f.App.Find("label:当前版本的说明")
	pressCheck(f.App)
	f.App.WaitUntil(5*time.Second, func() bool { return len(f.Shell.Legacy()) == 1 })
	if got := f.Shell.Legacy()[0]; got != "settings:about" {
		t.Errorf("legacy opened on %s", got)
	}
	if len(f.Core.CallsTo("job.start")) != 0 {
		t.Error("macOS checked through update_check")
	}
	f.App.Find("channel")
	f.App.Press("tab-privacy")
	f.App.Find("copyright")
}

func TestWindowsChecksWithoutAChannel(t *testing.T) {
	l := &linuxCore{answer: func() (any, error) { return map[string]any{"status": "none"}, nil }}
	f := startLinux(t, l, func(o *supporttest.Options) { o.Platform = hostenv.PlatformWindows })
	if f.App.Exists("channel") {
		t.Error("Windows offers the update channel")
	}
	pressCheck(f.App)
	f.WaitText(t, "current-version-status", "v0.16.1（2026-10-19 发布）\n暂无可用发行版")
	var start struct {
		Params about.CheckRequest `json:"params"`
	}
	f.Params(t, "job.start", 0, &start)
	if start.Params.Channel != "" || start.Params.Platform != "windows" {
		t.Errorf("request %+v", start.Params)
	}
	if len(f.Core.CallsTo(about.MethodUpdatePending)) != 0 {
		t.Error("Windows reads a background record it has none of")
	}
}

func TestSystemInformationIsCopiedLineByLine(t *testing.T) {
	f := startLinux(t, &linuxCore{answer: func() (any, error) { return nil, nil }}, func(o *supporttest.Options) {
		o.Host["edition"] = map[string]any{"id": "wubi", "display_name": "水杉五笔"}
	})
	f.App.Press("tab-system")
	// The app's version and release date are read on a goroutine; until then the entry says what the binary was built as.
	f.WaitText(t, "system-value-a", "v0.16.1（水杉五笔，2026-10-19 发布）")
	f.App.Press("copy-system-button")
	want := strings.Join([]string{"水杉 IME 系统信息", "应用版本：v0.16.1（水杉五笔，2026-10-19 发布）", "系统：Linux Ubuntu 24.04", "内核：6.8.0",
		"桌面环境：GNOME (Wayland)", "输入法框架：Fcitx5", "处理器架构：x86_64", "输入方案：全拼"}, "\n")
	if f.App.Clipboard != want {
		t.Errorf("copied %q, want %q", f.App.Clipboard, want)
	}
	f.App.Find("copy-system-button >> text:已复制")
}

func TestUsageReportingIsAPreferenceAndItsDetailsAPage(t *testing.T) {
	f := startLinux(t, &linuxCore{answer: func() (any, error) { return nil, nil }})
	f.App.Press("tab-privacy")
	f.App.Find("telemetry")
	f.App.Press("telemetry-switch")
	f.App.WaitUntil(5*time.Second, func() bool { return f.Prefs.Get(about.TelemetryKey) == false })
	if f.App.Exists("copyright") {
		t.Error("the copyright row shows on Linux")
	}
	f.App.Press("cantonese-button")
	alerts := f.App.Alerts()
	if len(alerts) != 1 || alerts[0].Message == "" || len(alerts[0].Actions) != 2 {
		t.Fatalf("alerts %+v", alerts)
	}
	f.App.Answer(1)
	f.App.WaitUntil(5*time.Second, func() bool { return len(f.Shell.URLs()) == 1 })
	if f.Shell.URLs()[0] != about.CantoneseRepository {
		t.Errorf("opened %v", f.Shell.URLs())
	}
}

func TestTheFeedbackRouteOpensItsTab(t *testing.T) {
	shell.RequestTab(about.ID, about.TabFeedback)
	f := startLinux(t, &linuxCore{answer: func() (any, error) { return nil, nil }})
	f.App.Find("report")
	f.App.Find("channels")
}

func TestPhonesListThePanelsWithoutFeedback(t *testing.T) {
	f := supporttest.Start(t, supporttest.Options{Platform: hostenv.PlatformIOS, Version: "0.54.0", Preferences: map[string]any{}}, nil, about.New)
	f.App.Find("version")
	f.App.Find("system")
	f.App.Find("privacy-group")
	if f.App.Exists("report") || f.App.Exists("tab-version") || f.App.Exists("check-update") || f.App.Exists("other-platforms") {
		t.Error("desktop parts show on a phone")
	}
}

func TestNoticesShowAboveThePagesAndADismissalSticks(t *testing.T) {
	f := supporttest.Start(t, supporttest.Options{Platform: hostenv.PlatformLinux, Version: "0.16.1"}, func(c *rusttest.Core) {
		c.Handle(rust.Method{Name: about.MethodNotices, Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope", Job: rust.JobAllowed},
			func(json.RawMessage) (any, error) {
				return map[string]any{"items": []map[string]any{
					{"id": "n1", "title": "维护通知", "body": "今晚 **22:00** 维护", "html": "", "targets": []string{}, "channels": []string{"app"}, "published_at": "2026-11-14T08:00:00Z"},
					{"id": "n2", "title": "新版本", "body": "v1", "html": "", "targets": []string{}, "channels": []string{"app"}, "published_at": "bad"},
				}}, nil
			})
		c.Handle(rust.Method{Name: about.MethodNoticeDismiss, Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope"},
			func(json.RawMessage) (any, error) { return nil, nil })
	}, func(cx *core.Scope) core.Node {
		return core.View{Children: []core.Node{about.NoticeBanner(cx)}}
	})
	f.App.WaitFor("notice-n1", 5*time.Second)
	f.App.Find("notice-n1 >> text:维护通知")
	f.App.Find("notice-n2")
	f.App.Press("notice-dismiss-n1")
	f.App.WaitForGone("notice-n1", 5*time.Second)
	f.App.WaitUntil(5*time.Second, func() bool { return len(f.Core.CallsTo(about.MethodNoticeDismiss)) == 1 })
	var dismissed map[string]string
	f.Params(t, about.MethodNoticeDismiss, 0, &dismissed)
	if dismissed["id"] != "n1" || dismissed["directory"] != supporttest.StateDirectory {
		t.Errorf("notice_dismiss %v", dismissed)
	}
	var asked map[string]string
	f.Params(t, about.MethodNotices, 0, &asked)
	if asked["platform"] != "linux" || asked["directory"] != supporttest.StateDirectory {
		t.Errorf("notices %v", asked)
	}
}

func TestReleasesAreShownOnlyWhenTheyCanBeTrusted(t *testing.T) {
	name, sha, yes, no := "MetasequoiaIME-Full_Setup_v1.2.0.exe", digest, true, false
	h := &about.HostUpdate{ReleaseURL: appinfo.ReleasesPageURL + "/tag/windows-v1.2.0", InstallerName: &name, InstallerSHA256: &sha, Signed: &no, Channel: "beta", BuildRun: json.RawMessage("12")}
	h.Version.Display = "v1.2.0-beta"
	u, ok := about.FromHost(h)
	if !ok || u.Version != "1.2.0" || u.Channel != "beta" || !u.HasRun || u.BuildRun != 12 {
		t.Fatalf("FromHost %+v %v", u, ok)
	}
	if got := about.MirrorURL(u); got != appinfo.DownloadMirrorPrefix+"https://github.com/metasequoiaime/msime/releases/download/windows-v1.2.0/"+name {
		t.Errorf("mirror %s", got)
	}
	messages := about.TrustMessages{UnsignedLinux: "L", UnsignedLinuxNoDigest: "LN", UnsignedWindows: "W", UnsignedWindowsVerify: "+V",
		UnsignedWindowsNoDigest: func(n string) string { return "+N " + n }, VersionPlaceholder: "<版本>"}
	if tr := about.InstallerTrust(u, hostenv.PlatformWindows, "", messages); tr.Warning != "W+V" || tr.Command != `Get-FileHash .\`+name+" -Algorithm SHA256" {
		t.Errorf("windows trust %+v", tr)
	}
	u.InstallerName, u.InstallerSHA256 = "", ""
	if tr := about.InstallerTrust(u, hostenv.PlatformWindows, "wubi", messages); tr.Warning != "W+N MetasequoiaIME-Wubi_Setup_v<版本>.exe" || tr.SHA256 != "" {
		t.Errorf("windows trust without a digest %+v", tr)
	}
	u.Signed = &yes
	if tr := about.InstallerTrust(u, hostenv.PlatformLinux, "", messages); tr != (about.Trust{}) {
		t.Errorf("signed linux trust %+v", tr)
	}
	for _, bad := range []string{"https://example.invalid/tag/x", appinfo.ReleasesPageURL + "/tag/a b", appinfo.ReleasesPageURL + "/tag/x&y"} {
		h.ReleaseURL = bad
		if _, ok := about.FromHost(h); ok {
			t.Errorf("%s is shown", bad)
		}
	}
	h.ReleaseURL = appinfo.ReleasesPageURL + "/tag/ok"
	bogus := "../evil"
	h.InstallerName = &bogus
	if u, ok := about.FromHost(h); !ok || u.InstallerName != "" {
		t.Errorf("an unsafe installer name is kept: %+v", u)
	}
	if about.ChannelOf("weekly") != "stable" || about.ChannelOf("nightly") != "nightly" {
		t.Error("channel fallback")
	}
}

func TestThePageMethodsMatchTheirDescription(t *testing.T) {
	f := startLinux(t, &linuxCore{answer: func() (any, error) { return nil, nil }})
	if err := rust.CheckMethods(f.Describe(t),
		rust.Spec{Name: about.MethodUpdateCheck, Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Job: rust.JobAllowed},
		rust.Spec{Name: about.MethodUpdatePending, Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}},
		rust.Spec{Name: appinfo.MethodAppInfo},
	); err != nil {
		t.Fatal(err)
	}
}
