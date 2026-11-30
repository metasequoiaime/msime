package developer_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/about/supporttest"
	"msime/settings-nsgo/internal/pages/developer"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

var noParams = rust.Method{Shape: "void", Ret: "envelope"}

func method(name string, args ...rust.Arg) rust.Method {
	m := noParams
	m.Name = name
	if len(args) > 0 {
		m.Shape, m.Args = "multi", args
	}
	return m
}

func linux(t *testing.T, prepare func(*rusttest.Core)) *supporttest.Fixture {
	return supporttest.Start(t, supporttest.Options{Platform: hostenv.PlatformLinux,
		Host:        map[string]any{"restart_input_method": true},
		Preferences: map[string]any{"diagnostic_log": map[string]any{"tsf": true}}}, prepare, developer.New)
}

func status(prepared, outdated bool) map[string]any {
	return map[string]any{"prepared": prepared, "stateDirectory": "/home/u/.config/msime-client", "directoryOccupied": false,
		"setupAvailable": true, "dictionaryOutdated": outdated, "registration": nil, "notes": []string{}}
}

func TestTheFirstSetupStreamsItsOutputLineByLine(t *testing.T) {
	release := make(chan struct{})
	printed := make(chan struct{})
	f := linux(t, func(c *rusttest.Core) {
		c.Handle(method(developer.MethodSetupStatus), func(json.RawMessage) (any, error) { return status(false, false), nil })
		c.HandleJob(method(developer.MethodRunSetup, rust.Arg{Name: "download", Enc: rust.EncBool}, rust.Arg{Name: "cloud_candidates", Enc: rust.EncBool}),
			func(job *rusttest.Job, _ json.RawMessage) (any, error) {
				job.Emit(rust.EventLinuxSetupStage, map[string]string{"stage": "verify"})
				job.Emit(rust.EventLinuxSetupOutput, map[string]any{"line": "词库已校验", "error": false})
				job.Emit(rust.EventLinuxSetupOutput, map[string]any{"line": "warning: tray", "error": true})
				close(printed)
				<-release
				job.Emit(rust.EventLinuxSetupStage, map[string]string{"stage": "register"})
				s := status(true, false)
				s["registration"] = map[string]any{"host": "fcitx5", "registered": false}
				s["notes"] = []string{"提示：Fcitx5 托盘"}
				return s, nil
			})
		c.Handle(method(developer.MethodFcitx5Config), func(json.RawMessage) (any, error) { return nil, nil })
	})
	f.App.WaitFor("setup-button", 5*time.Second)
	f.App.Press("setup-cloud-switch")
	f.App.Press("setup-button")
	<-printed
	// The lines show while the script still runs.
	f.App.WaitFor("setup-progress", 5*time.Second)
	f.App.WaitUntil(5*time.Second, func() bool { return strings.HasSuffix(f.Text("setup-progress-status"), "% · 正在校验词库…") })
	f.App.Press("setup-output-switch")
	f.WaitText(t, "setup-line-0", "词库已校验")
	f.WaitText(t, "setup-line-1", "warning: tray")
	f.App.Advance(2 * time.Second)
	if bar := f.App.Find("setup-progress"); !strings.Contains(strings.Join(f.App.Texts(), "|"), "正在配置") || bar == nil {
		t.Errorf("no progress shows: %v", f.App.Texts())
	}
	close(release)
	f.App.WaitFor("setup-notice", 5*time.Second)
	f.App.Find("setup >> text:配置完成")
	if s := f.Text("setup-notice-status"); !strings.Contains(s, "提示：Fcitx5 托盘") || !strings.Contains(s, "1. 点「打开 Fcitx5 配置」。") {
		t.Errorf("the notice says %q", s)
	}
	f.App.Press("open-fcitx5")
	f.App.WaitUntil(5*time.Second, func() bool { return len(f.Core.CallsTo(developer.MethodFcitx5Config)) == 1 })
	var start struct {
		Method string          `json:"method"`
		Params map[string]bool `json:"params"`
	}
	f.Params(t, "job.start", 0, &start)
	if start.Method != developer.MethodRunSetup || start.Params["download"] || !start.Params["cloud_candidates"] {
		t.Errorf("job.start %+v", start)
	}
}

func TestAnOutdatedDictionaryIsUpdatedAndAFailureSaysWhy(t *testing.T) {
	fail := true
	f := linux(t, func(c *rusttest.Core) {
		c.Handle(method(developer.MethodSetupStatus), func(json.RawMessage) (any, error) { return status(true, true), nil })
		c.HandleJob(method(developer.MethodDictionaryUpdate), func(job *rusttest.Job, _ json.RawMessage) (any, error) {
			job.Emit(rust.EventLinuxSetupOutput, map[string]any{"line": "下载失败", "error": true})
			if fail {
				return nil, rusttest.Failf("resources_not_ready", nil)
			}
			return status(true, false), nil
		})
	})
	f.App.WaitFor("setup >> text:词库需要更新", 5*time.Second)
	f.App.Find("setup-button >> text:立即更新")
	if f.App.Exists("setup-cloud") || f.App.Exists("setup-manual") {
		t.Error("first-setup choices show for an update")
	}
	f.App.Press("setup-button")
	f.WaitText(t, "setup-problem", "运行资源仍未通过校验，修复没有生效。请展开下面的「显示详细输出」查看原因，或在终端运行 msime-linux-setup --update --download。")
	// The output opens by itself after a failure.
	f.WaitText(t, "setup-line-0", "下载失败")
	f.App.Find("setup-button >> text:重试")
	fail = false
	f.App.Press("setup-button")
	f.App.WaitFor("setup >> text:词库已更新", 5*time.Second)
	if f.App.Exists("setup-button") {
		t.Error("the update can be started again once done")
	}
}

func TestAPreparedSetupOnlySaysWhereItLives(t *testing.T) {
	f := linux(t, func(c *rusttest.Core) {
		c.Handle(method(developer.MethodSetupStatus), func(json.RawMessage) (any, error) { return status(true, false), nil })
	})
	f.WaitText(t, "setup-status", "配置目录：/home/u/.config/msime-client")
	if f.App.Exists("setup-button") {
		t.Error("a prepared setup offers to run again")
	}
}

func TestTheManualDownloadListIsReadOnlyWhenOpened(t *testing.T) {
	f := linux(t, func(c *rusttest.Core) {
		c.Handle(method(developer.MethodSetupStatus), func(json.RawMessage) (any, error) { return status(false, false), nil })
		c.Handle(method(developer.MethodDownloads), func(json.RawMessage) (any, error) {
			return map[string]any{"directory": "/home/u/.local/share/msime/resources", "artifacts": []map[string]any{
				{"name": "a.db", "url": "https://example.invalid/a.db", "mirrorUrl": nil, "size": 12, "sha256": "ab"}}}, nil
		})
	})
	f.App.WaitFor("setup-manual", 5*time.Second)
	if len(f.Core.CallsTo(developer.MethodDownloads)) != 0 {
		t.Fatal("the list is read before it is opened")
	}
	f.App.Press("setup-manual-switch")
	f.App.WaitFor("artifact-0", 5*time.Second)
	f.App.Press("copy-all")
	if f.App.Clipboard != "https://example.invalid/a.db" {
		t.Errorf("copied %q", f.App.Clipboard)
	}
}

func TestTheDataDirectoryMovesAfterAConfirmationAndTheWindowCloses(t *testing.T) {
	target := t.TempDir()
	f := linux(t, func(c *rusttest.Core) {
		c.Handle(method(developer.MethodDataDirectoryStatus), func(json.RawMessage) (any, error) {
			return map[string]any{"path": "/home/u/.config/msime-client", "isDefault": true}, nil
		})
		c.HandleJob(rust.Method{Name: developer.MethodDataDirectoryMove, Shape: "multi", Args: []rust.Arg{{Name: "target", Enc: rust.EncText}}, Ret: "envelope", Job: rust.JobRequired},
			func(_ *rusttest.Job, raw json.RawMessage) (any, error) {
				var p map[string]string
				_ = json.Unmarshal(raw, &p)
				return map[string]any{"path": p["target"], "isDefault": false, "retainedOldData": false, "inputMethodRestarted": false}, nil
			})
	})
	f.WaitText(t, "data-directory-status", "/home/u/.config/msime-client（默认）")
	f.App.PickDirectories = func(core.DirectoriesRequest) []core.Directory { return []core.Directory{{Name: "data", Path: target}} }
	f.App.Press("data-directory-button")
	alerts := f.App.Alerts()
	if len(alerts) != 1 || !strings.Contains(alerts[0].Message, target) {
		t.Fatalf("alerts %+v", alerts)
	}
	f.App.Answer(1)
	f.WaitText(t, "data-note", "数据已移动。输入法未能自动重启，请手动重启输入法后再继续输入。设置窗口即将关闭，请重新打开后继续使用。")
	f.WaitText(t, "data-directory-status", target)
	var start struct {
		Method string            `json:"method"`
		Params map[string]string `json:"params"`
	}
	f.Params(t, "job.start", 0, &start)
	if start.Method != developer.MethodDataDirectoryMove || start.Params["target"] != target {
		t.Errorf("job.start %+v", start)
	}
	f.App.Advance(4 * time.Second)
	if f.App.Quits != 0 {
		t.Error("the window closed before the restart note could be read")
	}
	f.App.Advance(2 * time.Second)
	if f.App.Quits != 1 {
		t.Errorf("%d quits after the move", f.App.Quits)
	}
}

func TestARefusedMoveSaysWhyAndCancellingMovesNothing(t *testing.T) {
	f := linux(t, func(c *rusttest.Core) {
		c.Handle(method(developer.MethodDataDirectoryStatus), func(json.RawMessage) (any, error) {
			return map[string]any{"path": "/data", "isDefault": false}, nil
		})
		c.HandleJob(rust.Method{Name: developer.MethodDataDirectoryMove, Shape: "multi", Args: []rust.Arg{{Name: "target", Enc: rust.EncText}}, Ret: "envelope", Job: rust.JobRequired},
			func(*rusttest.Job, json.RawMessage) (any, error) {
				return nil, rusttest.Failf("data_directory_busy", nil)
			})
	})
	f.WaitText(t, "data-directory-status", "/data")
	f.App.PickDirectories = func(core.DirectoriesRequest) []core.Directory { return []core.Directory{{Path: "/elsewhere"}} }
	f.App.Press("data-directory-button")
	f.App.Answer(0)
	if len(f.Core.CallsTo("job.start")) != 0 {
		t.Fatal("a cancelled move started")
	}
	f.App.Press("data-directory-button")
	f.App.Answer(1)
	f.WaitText(t, "data-directory-problem", "输入法仍在使用数据目录，请稍后重试。")
}

func TestLinuxRestartsItsInputMethodAndLogsAreLocalPreferences(t *testing.T) {
	f := linux(t, func(c *rusttest.Core) {
		c.HandleJob(method(developer.MethodLinuxRestart), func(*rusttest.Job, json.RawMessage) (any, error) { return nil, nil })
	})
	f.App.Press("restart-button")
	f.WaitText(t, "restart-status", "已请求重启输入法服务。")
	f.App.Find("text:输入法宿主日志")
	f.App.Press("server-log-switch")
	f.App.WaitUntil(5*time.Second, func() bool { return f.Prefs.Get(developer.ServerLogKey) == true })
	if f.Prefs.Get(developer.TSFLogKey) != true {
		t.Error("switching one log lost the other")
	}
	if f.App.Exists("tsf-log") || f.App.Exists("log-file") || f.App.Exists("settings-file") || f.App.Exists("uninstall") {
		t.Error("rows of other platforms show on Linux")
	}
	f.App.Find("label:命令行查询候选的说明")
	f.App.Press("cli-candidates-switch")
	f.App.WaitUntil(5*time.Second, func() bool { return f.Prefs.Get(developer.CLICandidatesKey) == true })
}

func TestMacOSKeepsItsInstallFlowsInTheLegacySettings(t *testing.T) {
	f := supporttest.Start(t, supporttest.Options{Platform: hostenv.PlatformMacOS, Host: map[string]any{"restart_input_method": true},
		Can: []platform.Capability{platform.CanOpenLegacy, platform.CanOpenDirectory}, Preferences: map[string]any{}}, nil, developer.New)
	for _, button := range []string{"repair-button", "data-directory-button", "uninstall-button"} {
		f.App.Press(button)
	}
	f.App.WaitUntil(5*time.Second, func() bool { return len(f.Shell.Legacy()) == 3 })
	for _, route := range f.Shell.Legacy() {
		if route != "settings:developer" {
			t.Errorf("legacy opened on %s", route)
		}
	}
	f.App.Press("log-file-button")
	f.App.WaitUntil(5*time.Second, func() bool { return len(f.Shell.Folders()) == 1 })
	if f.Shell.Folders()[0] != supporttest.StateDirectory {
		t.Errorf("opened %v", f.Shell.Folders())
	}
	if f.App.Exists("setup-group") {
		t.Error("the Linux setup shows on macOS")
	}
}

func TestWindowsExportsAndImportsTheSettingsFile(t *testing.T) {
	f := supporttest.Start(t, supporttest.Options{Platform: hostenv.PlatformWindows, Preferences: map[string]any{"scheme": "quanpin"}}, func(c *rusttest.Core) {
		c.Handle(rust.Method{Name: developer.MethodExportSettings, Shape: "buf", Args: []rust.Arg{{Name: "directory", Enc: rust.EncText}}, Ret: "envelope"},
			func(json.RawMessage) (any, error) { return `{"format":"app.msime.client.preferences"}`, nil })
		c.Handle(rust.Method{Name: developer.MethodImportSettings, Shape: "multi", Args: []rust.Arg{{Name: "directory", Enc: rust.EncText}, {Name: "expected_revision", Enc: rust.EncU64}, {Name: "document", Enc: rust.EncText}}, Ret: "envelope", WritesPreferences: true},
			func(raw json.RawMessage) (any, error) {
				var p struct {
					Document string `json:"document"`
				}
				_ = json.Unmarshal(raw, &p)
				if strings.Contains(p.Document, "macos") {
					return nil, rusttest.Failf("settings_document_macos", nil)
				}
				return nil, nil
			})
	}, developer.New)
	saved := filepath.Join(t.TempDir(), "settings.json")
	f.App.SaveFile = func(core.SaveRequest) string { return saved }
	f.App.Press("export-button")
	f.WaitText(t, "settings-file-note", "设置已导出到 "+saved+"。")
	if data, err := os.ReadFile(saved); err != nil || string(data) != `{"format":"app.msime.client.preferences"}` {
		t.Errorf("exported %q %v", data, err)
	}
	source := filepath.Join(t.TempDir(), "in.json")
	if err := os.WriteFile(source, []byte(`{"from":"macos"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	f.App.PickFiles = func(core.FilesRequest) []core.File { return []core.File{{Name: "in.json", Path: source}} }
	f.App.Press("import-button")
	f.WaitText(t, "import-problem", "无法导入这个文件：它是 macOS 版设置窗口导出的文件，其中的设置 Windows 版无法读取。")
	var req struct {
		Directory        string `json:"directory"`
		ExpectedRevision uint64 `json:"expected_revision"`
		Document         string `json:"document"`
	}
	f.Params(t, developer.MethodImportSettings, 0, &req)
	if req.Directory != supporttest.PreferencesDirectory || req.ExpectedRevision != 1 || req.Document != `{"from":"macos"}` {
		t.Errorf("import request %+v", req)
	}
	if err := os.WriteFile(source, []byte(`{"from":"windows"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	f.App.Press("import-button")
	f.WaitText(t, "settings-file-note", "设置已导入并立即生效。本机的服务配置与密钥、诊断日志、使用统计和剪贴板历史开关保持不变。")
	f.App.Find("text:Server 端日志")
	f.App.Find("tsf-log")
}

func TestPhonesKeepTheirOwnMaintenancePage(t *testing.T) {
	f := supporttest.Start(t, supporttest.Options{Platform: hostenv.PlatformAndroid, Can: []platform.Capability{platform.CanOpenLegacy}}, nil, developer.New)
	f.App.Find("legacy-developer")
}

func TestTheSetupBannerLeadsToThisPage(t *testing.T) {
	f := linux(t, func(c *rusttest.Core) {
		c.Handle(method(developer.MethodSetupStatus), func(json.RawMessage) (any, error) { return status(true, true), nil })
	})
	f.App.WaitFor("setup-group", 5*time.Second)
	g := supporttest.Start(t, supporttest.Options{Platform: hostenv.PlatformLinux}, func(c *rusttest.Core) {
		c.Handle(method(developer.MethodSetupStatus), func(json.RawMessage) (any, error) { return status(true, true), nil })
	}, func(cx *core.Scope) core.Node {
		return core.View{Children: []core.Node{developer.SetupBanner(cx, "about")}}
	})
	g.App.WaitFor("setup-banner", 5*time.Second)
	g.App.Find("setup-banner >> text:词库需要更新")
}

func TestTheProgressCreepsWithinAStageAndNeverPassesIt(t *testing.T) {
	p := 0.0
	for i := 0; i < 2000; i++ {
		p = developer.NextProgress(p, "download")
	}
	if p < 47.9 || p > 48 {
		t.Errorf("download stops at %v", p)
	}
	if developer.NextProgress(p, "prepare") != 52 || developer.NextProgress(99, "verify") != 99 {
		t.Error("a new stage does not jump to its floor, or the bar moves back")
	}
}

func TestThePageMethodsMatchTheirDescription(t *testing.T) {
	f := linux(t, func(c *rusttest.Core) {
		c.Handle(rust.Method{Name: developer.MethodExportSettings, Shape: "buf", Args: []rust.Arg{{Name: "directory", Enc: rust.EncText}}, Ret: "envelope"}, func(json.RawMessage) (any, error) { return "", nil })
		c.Handle(rust.Method{Name: developer.MethodImportSettings, Shape: "multi", Args: []rust.Arg{{Name: "directory", Enc: rust.EncText}, {Name: "expected_revision", Enc: rust.EncU64}, {Name: "document", Enc: rust.EncText}}, Ret: "envelope"}, func(json.RawMessage) (any, error) { return nil, nil })
		c.HandleJob(rust.Method{Name: developer.MethodDataDirectoryMove, Shape: "multi", Args: []rust.Arg{{Name: "target", Enc: rust.EncText}}, Ret: "envelope", Job: rust.JobRequired}, func(*rusttest.Job, json.RawMessage) (any, error) { return nil, nil })
		c.HandleJob(method(developer.MethodRunSetup, rust.Arg{Name: "download", Enc: rust.EncBool}, rust.Arg{Name: "cloud_candidates", Enc: rust.EncBool}), func(*rusttest.Job, json.RawMessage) (any, error) { return nil, nil })
	})
	if err := rust.CheckMethods(f.Describe(t),
		rust.Spec{Name: developer.MethodExportSettings, Args: []rust.Arg{{Name: "directory", Enc: rust.EncText}}},
		rust.Spec{Name: developer.MethodImportSettings, Args: []rust.Arg{{Name: "directory", Enc: rust.EncText}, {Name: "expected_revision", Enc: rust.EncU64}, {Name: "document", Enc: rust.EncText}}},
		rust.Spec{Name: developer.MethodDataDirectoryMove, Args: []rust.Arg{{Name: "target", Enc: rust.EncText}}, Job: rust.JobRequired},
		rust.Spec{Name: developer.MethodRunSetup, Args: []rust.Arg{{Name: "download", Enc: rust.EncBool}, {Name: "cloud_candidates", Enc: rust.EncBool}}},
	); err != nil {
		t.Fatal(err)
	}
}
