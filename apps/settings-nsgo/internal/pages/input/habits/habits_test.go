package habits_test

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/input"
	"msime/settings-nsgo/internal/pages/input/habits"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
)

func TestNormalizingApplicationIdentifiers(t *testing.T) {
	for _, c := range []struct{ raw, platform, want string }{
		{"  com.apple.Terminal ", hostenv.PlatformMacOS, "com.apple.Terminal"},
		{`"C:\Program Files\Microsoft VS Code\Code.EXE"`, hostenv.PlatformWindows, "code.exe"},
		{"D:/tools/Vim.exe　", hostenv.PlatformWindows, "vim.exe"},
		{"/usr/bin/Firefox", hostenv.PlatformLinux, "Firefox"},
		{" kitty ", hostenv.PlatformLinux, "kitty"},
	} {
		if got := habits.NormalizeAppID(c.raw, c.platform); got != c.want {
			t.Errorf("NormalizeAppID(%q, %s) = %q, want %q", c.raw, c.platform, got, c.want)
		}
	}
}

func TestApplicationIdentifierProblems(t *testing.T) {
	full := make([]string, habits.MaxAppRules)
	for i := range full {
		full[i] = "app" + string(rune('a'+i%26)) + string(rune('a'+i/26))
	}
	for _, c := range []struct {
		id       string
		existing []string
		platform string
		want     string
	}{
		{"", nil, hostenv.PlatformMacOS, "empty"},
		{"code", nil, hostenv.PlatformWindows, "not_exe"},
		{"a/b", nil, hostenv.PlatformMacOS, "invalid_character"},
		{"a\u0085b", nil, hostenv.PlatformMacOS, "invalid_character"},
		{string(make([]byte, 65)), nil, hostenv.PlatformMacOS, "too_long"},
		{"Code.exe", []string{"code.exe"}, hostenv.PlatformWindows, "duplicate"},
		{"com.example.new", full, hostenv.PlatformMacOS, "too_many"},
		{"com.apple.Terminal", []string{"com.apple.Safari"}, hostenv.PlatformMacOS, ""},
	} {
		if got := habits.AppIDProblem(c.id, c.existing, c.platform); got != c.want {
			t.Errorf("AppIDProblem(%q) = %q, want %q", c.id, got, c.want)
		}
	}
}

func TestChineseOutputChoices(t *testing.T) {
	if got := habits.ChineseOutputForm(true, "s2twp", false); got != "s2t" {
		t.Errorf("a host without variants shows %q", got)
	}
	if got := habits.ChineseOutputForm(true, "s2twp", true); got != "s2twp" {
		t.Errorf("form = %q", got)
	}
	if got := habits.ChineseOutputPatch("simplified", "s2tw", true); len(got) != 1 || got["traditional_chinese_output"] != false {
		t.Errorf("simplified writes %v", got)
	}
	if got := habits.ChineseOutputPatch("s2twp", "s2tw", false); len(got) != 1 {
		t.Errorf("a host without variants writes %v", got)
	}
	if got := habits.ChineseOutputPatch("s2twp", "s2t", true); got["traditional_chinese_variant"] != "s2twp" || got["traditional_chinese_output"] != true {
		t.Errorf("variant change writes %v", got)
	}
}

func TestLocalModeDefaultsAndDisabling(t *testing.T) {
	modes := map[string]any{"mention": false, "date_time_inline": false, "shift_letter_entry": false}
	for _, c := range []struct {
		key                   string
		shift                 bool
		checked, wantDisabled bool
	}{
		{"symbol", true, true, true},
		{"chaizi", true, false, true},
		{"chaizi", false, true, false},
		{"mention_places", true, false, true},
		{"date_time_menu", false, true, true},
		{"command", true, false, false},
	} {
		checked, disabled := habits.LocalModeState(modes, c.key, c.shift)
		if checked != c.checked || disabled != c.wantDisabled {
			t.Errorf("%s (switch %v): checked %v disabled %v, want %v %v", c.key, c.shift, checked, disabled, c.checked, c.wantDisabled)
		}
	}
}

func TestFrequencyValuesKeepALargerSavedValue(t *testing.T) {
	if got := habits.FrequencyValues(9); len(got) != 7 || got[6] != 9 {
		t.Errorf("values = %v", got)
	}
	if got := habits.FrequencyValues(3); len(got) != 6 {
		t.Errorf("values = %v", got)
	}
}

func TestFormattingDownloadSizes(t *testing.T) {
	for n, want := range map[int64]string{0: "未知", 380_000_000: "380 MB", 1_500_000_000: "1.5 GB", 400: "1 KB", 39_400_000: "39 MB"} {
		if got := habits.FormatBytes(n); got != want {
			t.Errorf("FormatBytes(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestTheInputPageShowsTheHabitTabs(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformMacOS}, input.New)
	for _, id := range []string{"tab-mode", "tab-selection", "tab-candidates", "tab-output", "tab-advanced"} {
		f.app.Find(id)
	}
	f.app.Press("tab-advanced")
	f.app.WaitFor("habits-advanced", 5*time.Second)
	f.app.Find("text:拼音方案调频")
}

func TestTheDefaultModeIsSaved(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformMacOS, host: map[string]any{"ime_mode_scope": true, "input_mode_hud": true}}, habits.Mode)
	f.chooseOption("default-mode-select", "英文")
	f.saved("default_ime_mode", "english")
	f.chooseOption("mode-scope-select", "全局统一")
	f.saved("ime_mode_scope", "global")
	f.app.Press("mode-hud-switch")
	f.saved("input_mode_hud", false)
	if f.app.Exists("mode-corner-hud") || f.app.Exists("app-rules-group") {
		t.Error("rows of other hosts show on macOS")
	}
}

// macApps serves the two macOS application methods: Terminal is an application, anything else is not.
func macApps(c *rusttest.Core) {
	c.Handle(rust.Method{Name: habits.MethodApplicationInfo}, func(params json.RawMessage) (any, error) {
		var p struct{ Path string }
		_ = json.Unmarshal(params, &p)
		if p.Path != "/Applications/Utilities/Terminal.app" {
			return nil, rusttest.Failf("not_application", nil)
		}
		return map[string]string{"bundle_identifier": "com.apple.Terminal", "display_name": "终端"}, nil
	})
	c.Handle(rust.Method{Name: habits.MethodApplicationNames}, func(params json.RawMessage) (any, error) {
		var p struct {
			BundleIdentifiers []string `json:"bundle_identifiers"`
		}
		_ = json.Unmarshal(params, &p)
		names := map[string]string{}
		for _, id := range p.BundleIdentifiers {
			if id == "com.apple.Safari" {
				names[id] = "Safari 浏览器"
			}
		}
		return map[string]any{"names": names}, nil
	})
}

func TestAMacAppExceptionIsPickedChangedAndRemovedByBundleID(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformMacOS, host: map[string]any{"app_input_mode_rules": true}, core: macApps}, habits.Mode)
	f.app.Find("app-rules-group-note")
	var mu sync.Mutex
	var picks []core.FilesRequest
	f.app.PickFiles = func(r core.FilesRequest) []core.File {
		mu.Lock()
		picks = append(picks, r)
		mu.Unlock()
		return []core.File{{Path: "/Applications/Utilities/Terminal.app"}}
	}
	f.app.Press("app-rules-pick")
	f.saved("app_input_mode_rules", map[string]string{"com.apple.Terminal": "chinese"})
	f.app.WaitFor("app-rules-app-com.apple.Terminal >> text:终端", 5*time.Second)
	if !f.app.Exists("app-rules-app-com.apple.Terminal >> text:com.apple.Terminal") {
		t.Error("the bundle id does not show under the name")
	}
	if len(picks) != 1 || len(picks[0].Types) != 1 || picks[0].Types[0] != ".app" {
		t.Errorf("picks %+v", picks)
	}
	if calls := f.core.CallsTo(habits.MethodApplicationInfo); len(calls) != 1 || string(calls[0].Params) != `{"path":"/Applications/Utilities/Terminal.app"}` {
		t.Errorf("application_info calls %v", calls)
	}
	f.chooseOption("app-rules-mode-com.apple.Terminal", "英文")
	f.saved("app_input_mode_rules", map[string]string{"com.apple.Terminal": "english"})
	f.app.Press("app-rules-remove-com.apple.Terminal")
	f.saved("app_input_mode_rules", map[string]string{})
	f.app.WaitForGone("app-rules-app-com.apple.Terminal", 5*time.Second)
}

func TestPickingSomethingElseIsNoAppException(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformMacOS, host: map[string]any{"app_input_mode_rules": true}, core: macApps}, habits.Mode)
	f.app.PickFiles = func(core.FilesRequest) []core.File { return []core.File{{Path: "/Users/someone/Documents"}} }
	f.app.Press("app-rules-pick")
	f.waitText("app-rules-add-problem", "所选项目不是应用程序，无法加入应用例外。")
	if got := f.prefs.Get("app_input_mode_rules"); got != nil {
		t.Errorf("rules = %v", got)
	}
}

func TestCancellingThePickerAddsNothing(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformMacOS, host: map[string]any{"app_input_mode_rules": true}, core: macApps}, habits.Mode)
	f.app.Press("app-rules-pick")
	f.app.Settle()
	if len(f.core.CallsTo(habits.MethodApplicationInfo)) != 0 || !f.app.Enabled("app-rules-pick") {
		t.Error("a cancelled pick asked the core or left the button busy")
	}
}

func TestSavedRulesShowInstalledApplicationsByName(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformMacOS, host: map[string]any{"app_input_mode_rules": true, "vim_mode_apps": true}, core: macApps,
		doc: map[string]any{"app_input_mode_rules": map[string]any{"com.apple.Safari": "english", "com.example.gone": "chinese"},
			"vim_mode_apps": []any{"com.apple.Safari"}}}, habits.Mode)
	f.app.WaitFor("app-rules-app-com.apple.Safari >> text:Safari 浏览器", 5*time.Second)
	f.app.WaitFor("vim-apps-app-com.apple.Safari >> text:Safari 浏览器", 5*time.Second)
	if !f.app.Exists("app-rules-app-com.example.gone >> text:com.example.gone") {
		t.Error("an application not installed here does not show by its id")
	}
	f.app.Press("vim-apps-remove-com.apple.Safari")
	f.saved("vim_mode_apps", []string{})
}

func TestLinuxTypesProgramNames(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformLinux, host: map[string]any{"app_input_mode_rules": true, "input_mode_hud": true}}, habits.Mode)
	f.app.Find("mode-corner-hud")
	f.app.Find("mode-focus-hud")
	if f.app.Exists("app-rules-pick") {
		t.Fatal("Linux offers a picker")
	}
	f.app.Press("app-rules-add-button")
	f.waitText("app-rules-add-problem", "请填写程序名，例如 firefox。")
	f.app.Type("app-rules-typed", "/usr/bin/firefox")
	f.app.Submit("app-rules-typed")
	f.saved("app_input_mode_rules", map[string]string{"firefox": "chinese"})
	f.app.Type("app-rules-typed", "Firefox")
	f.app.Press("app-rules-add-button")
	f.waitText("app-rules-add-problem", "这个应用已经有例外了")
}

func TestWindowsPicksAnExecutable(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformWindows, host: map[string]any{"app_input_mode_rules": true}}, habits.Mode)
	f.app.PickFiles = func(r core.FilesRequest) []core.File {
		if len(r.Types) != 1 || r.Types[0] != ".exe" {
			t.Errorf("types %v", r.Types)
		}
		return []core.File{{Path: `C:\Program Files\Microsoft VS Code\Code.exe`}}
	}
	f.app.Press("app-rules-pick")
	f.saved("app_input_mode_rules", map[string]string{"code.exe": "chinese"})
	f.app.WaitFor("app-rules-app-code.exe >> text:Code", 5*time.Second)
}

func TestTurningOnAPagingKeyGivesWayToWordToCharacter(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformLinux, doc: map[string]any{"word_character": map[string]any{"enabled": true, "keys": "brackets"}}}, habits.Selection)
	f.app.Press("paging-brackets")
	f.saved("navigation.brackets", true)
	f.saved("word_character", map[string]any{"enabled": false, "keys": "brackets"})
	if f.prefs.Get("navigation.minus_equal") != true || f.prefs.Get("navigation.left_right") != true {
		t.Errorf("navigation = %v", f.prefs.Get("navigation"))
	}
	f.app.Find("paging-help")
}

func TestWordToCharacterCannotTakeAPagingKeyGroup(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformMacOS, host: map[string]any{"tab_page_paging_switches": false}}, habits.Selection)
	if f.app.Exists("paging-tab") || f.app.Exists("paging-page_up_down") {
		t.Error("fixed paging keys are listed")
	}
	f.waitText("paging-status", "始终翻页")
	f.app.Press("word-character-select")
	if f.app.Enabled(`role:option "- / ="`) {
		t.Error("- / = is offered while it pages")
	}
	f.app.Press(`role:option "关闭"`)
	f.saved("word_character", map[string]any{"enabled": false, "keys": "brackets"})
}

func TestSecondThirdCandidateWritesItsKeys(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformMacOS}, habits.Selection)
	f.app.Press("second-third-switch")
	f.saved("second_third_candidate", map[string]any{"enabled": true, "keys": "semicolon_quote"})
}

func TestMixedInputSwitchesFollowTheMasterSwitch(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformMacOS, host: map[string]any{"mixed_input_minimum_prefix": false}}, habits.Candidates)
	if f.app.Exists("mixed-prefix") {
		t.Error("a fixed trigger length is offered")
	}
	f.app.Press("mixed-enabled-switch")
	f.saved("mixed_input", map[string]any{"enabled": false, "english": true, "minimum_prefix": 5, "emoji": true, "kaomoji": false})
	f.app.WaitUntil(5*time.Second, func() bool { return !f.app.Enabled("mixed-english-switch") })
	f.app.Press("mixed-enabled-switch")
	f.saved("mixed_input.enabled", true)
	f.chooseOption("mixed-first-page-select", "3")
	f.saved("mixed_input.first_page_count", 3)
}

func TestTheCloudServiceIsSavedWhole(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformMacOS}, habits.Candidates)
	f.waitText("cloud-status", "Google input-tools")
	f.chooseOption("cloud-source-select", "自定义 HTTP 接口")
	f.app.Type("cloud-endpoint-input", "https://cloud.example.com/c?q={query}")
	f.app.Type("cloud-timeout-input", "50")
	f.app.WaitFor("cloud-timeout-problem", 5*time.Second)
	if f.app.Enabled("cloud-save-button") {
		t.Fatal("an out-of-range timeout can be saved")
	}
	f.app.Clear("cloud-timeout-input")
	f.app.Type("cloud-timeout-input", "3000")
	f.app.WaitForGone("cloud-timeout-problem", 5*time.Second)
	f.app.Press("cloud-save-button")
	f.saved("cloud_candidate_provider.endpoint", "https://cloud.example.com/c?q={query}")
	f.saved("cloud_candidate_provider.timeout_ms", 3000)
	if f.prefs.Get("cloud_candidate_provider.source") != "custom" || f.prefs.Get("cloud_candidate_provider.method") != "GET" {
		t.Errorf("provider = %v", f.prefs.Get("cloud_candidate_provider"))
	}
	f.waitText("cloud-status", "cloud.example.com")
}

func TestTurningOnTheDesktopModelDownloadsIt(t *testing.T) {
	var mu sync.Mutex
	var installs []json.RawMessage
	release := make(chan struct{})
	f := start(t, setup{platform: hostenv.PlatformMacOS, doc: map[string]any{"voice_input": map[string]any{"asr_model_mirror": "https://mirror.example/"}},
		core: func(c *rusttest.Core) {
			installed := false
			c.Handle(packList, func(json.RawMessage) (any, error) {
				mu.Lock()
				defer mu.Unlock()
				state := "missing"
				if installed {
					state = "installed"
				}
				return []map[string]any{{"id": habits.PackSettledModel, "state": state, "size": 120_000_000, "schemes": []string{}}}, nil
			})
			c.HandleJob(rust.Method{Name: habits.MethodResourcePackInstall, Job: rust.JobRequired}, func(j *rusttest.Job, params json.RawMessage) (any, error) {
				mu.Lock()
				installs = append(installs, params)
				mu.Unlock()
				j.Progress(map[string]any{"phase": "download", "done": 60_000_000, "total": 120_000_000})
				<-release
				mu.Lock()
				installed = true
				mu.Unlock()
				return map[string]string{"path": "/prefs/resource-packs/settled-model"}, nil
			})
		}}, habits.Candidates)
	f.app.WaitFor("neural-desktop", 5*time.Second)
	f.app.Press("neural-desktop-switch")
	f.saved("sentence_association.neural_desktop", true)
	f.app.WaitFor("pack-settled-model-progress", 5*time.Second)
	f.waitText("pack-settled-model-status", "50%")
	mu.Lock()
	if len(installs) != 1 || mustJSON(t, json.RawMessage(installs[0])) != `{"pack":"settled-model","sources":["https://mirror.example/"],"state_root":"/prefs"}` {
		t.Errorf("installs %s", installs)
	}
	mu.Unlock()
	close(release)
	f.app.WaitForGone("pack-settled-model", 5*time.Second)
}

func TestAFailedDownloadSaysWhy(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformMacOS, doc: map[string]any{"sentence_association": map[string]any{"neural_desktop": true}},
		core: func(c *rusttest.Core) {
			c.Handle(packList, func(json.RawMessage) (any, error) {
				return []map[string]any{{"id": habits.PackSettledModel, "state": "missing", "size": 1000}}, nil
			})
			c.HandleJob(rust.Method{Name: habits.MethodResourcePackInstall, Job: rust.JobRequired}, func(*rusttest.Job, json.RawMessage) (any, error) {
				return nil, rusttest.Failf("local_model_network: connection refused", nil)
			})
		}}, habits.Candidates)
	f.app.WaitFor("pack-settled-model-install", 5*time.Second)
	f.app.Press("pack-settled-model-install")
	f.waitText("pack-settled-model-problem", "无法连接下载服务器")
}

func TestADownloadOutlivesTheRowThatStartedIt(t *testing.T) {
	var mu sync.Mutex
	installed := false
	release := make(chan struct{})
	f := start(t, setup{platform: hostenv.PlatformMacOS, doc: map[string]any{"sentence_association": map[string]any{"grammar_model": "wanxiang"}},
		core: func(c *rusttest.Core) {
			c.Handle(packList, func(json.RawMessage) (any, error) {
				mu.Lock()
				defer mu.Unlock()
				state := "missing"
				if installed {
					state = "installed"
				}
				return []map[string]any{
					{"id": "grammar-model-wanxiang", "state": state, "size": 380_000_000},
					{"id": "grammar-model-baguwen", "state": "missing", "size": 197_000_000},
				}, nil
			})
			c.HandleJob(rust.Method{Name: habits.MethodResourcePackInstall, Job: rust.JobRequired}, func(j *rusttest.Job, _ json.RawMessage) (any, error) {
				j.Progress(map[string]any{"phase": "download", "done": 190_000_000, "total": 380_000_000})
				<-release
				mu.Lock()
				installed = true
				mu.Unlock()
				return map[string]string{"path": "/prefs/resource-packs/grammar-model-wanxiang"}, nil
			})
		}}, habits.Candidates)
	f.app.WaitFor("pack-grammar-model-wanxiang-install", 5*time.Second)
	f.app.Press("pack-grammar-model-wanxiang-install")
	f.waitText("pack-grammar-model-wanxiang-status", "50%")
	// Choosing another model while the download runs takes its row away; the download goes on.
	f.chooseOption("grammar-select", "八股文·词级（约 197MB，LGPL-3.0）")
	f.saved("sentence_association.grammar_model", "baguwen_word")
	f.app.WaitForGone("pack-grammar-model-wanxiang", 5*time.Second)
	f.app.WaitFor("pack-grammar-model-baguwen-install", 5*time.Second)
	lists := len(f.core.CallsTo(habits.MethodResourcePacks))
	close(release)
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.core.CallsTo(habits.MethodResourcePacks)) > lists })
	f.chooseOption("grammar-select", "万象 LTS（约 380MB，CC-BY-4.0）")
	f.app.WaitFor("pack-grammar-model-wanxiang-remove", 5*time.Second)
	f.waitText("pack-grammar-model-wanxiang-status", "已安装")
	if f.app.Exists("pack-grammar-model-wanxiang-progress") || f.app.Exists("pack-grammar-model-wanxiang-cancel") {
		t.Error("the finished download still shows as running")
	}
}

// startGate holds job.start until hold is closed, so a press lands before the job is known.
type startGate struct {
	*rusttest.Core
	hold chan struct{}
}

func (g startGate) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	if method == "job.start" {
		<-g.hold
	}
	return g.Core.Call(ctx, method, params)
}

// 取消 shows as soon as 下载 is pressed, before job.start answers; a press then still cancels the download once it is known.
func TestCancellingADownloadBeforeItStartedStillStopsIt(t *testing.T) {
	hold := make(chan struct{})
	release := sync.OnceFunc(func() { close(hold) })
	f := start(t, setup{platform: hostenv.PlatformMacOS, doc: map[string]any{"sentence_association": map[string]any{"grammar_model": "wanxiang"}},
		core: func(c *rusttest.Core) {
			c.Handle(packList, func(json.RawMessage) (any, error) {
				return []map[string]any{{"id": "grammar-model-wanxiang", "state": "missing", "size": 380_000_000}}, nil
			})
			c.HandleJob(rust.Method{Name: habits.MethodResourcePackInstall, Job: rust.JobRequired}, func(j *rusttest.Job, _ json.RawMessage) (any, error) {
				<-j.Cancelled()
				return nil, rusttest.Failf("local_model_cancelled", nil)
			})
		},
		transport: func(c *rusttest.Core) rust.Transport { return startGate{Core: c, hold: hold} }}, habits.Candidates)
	t.Cleanup(release)
	f.app.WaitFor("pack-grammar-model-wanxiang-install", 5*time.Second)
	f.app.Press("pack-grammar-model-wanxiang-install")
	f.app.Press("pack-grammar-model-wanxiang-cancel")
	release()
	f.app.WaitFor("pack-grammar-model-wanxiang-install", 5*time.Second)
	if n := len(f.core.CallsTo("job.cancel")); n != 1 {
		t.Fatalf("%d job.cancel calls", n)
	}
}

func TestPacksListWhatThisInstallOffers(t *testing.T) {
	var mu sync.Mutex
	installs := 0
	f := start(t, setup{platform: hostenv.PlatformMacOS, hostOptions: "/opt/msime/runtime-options.json",
		host: map[string]any{"edition": map[string]any{"id": "japanese", "temporary_japanese": true}},
		core: func(c *rusttest.Core) {
			// The Japanese edition has no Chinese sentence decoding, so the list offers neither the desktop model nor a grammar model.
			c.Handle(packList, func(json.RawMessage) (any, error) { return []map[string]any{}, nil })
			c.HandleJob(rust.Method{Name: habits.MethodResourcePackInstall, Job: rust.JobRequired}, func(*rusttest.Job, json.RawMessage) (any, error) {
				mu.Lock()
				installs++
				mu.Unlock()
				return nil, nil
			})
		}}, habits.Candidates)
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.core.CallsTo(habits.MethodResourcePacks)) > 0 })
	if got := string(f.core.CallsTo(habits.MethodResourcePacks)[0].Params); got != `{"edition":"japanese","host_options_path":"/opt/msime/runtime-options.json","state_root":"/prefs"}` {
		t.Errorf("list params %s", got)
	}
	f.app.Press("neural-desktop-switch")
	f.saved("sentence_association.neural_desktop", true)
	f.chooseOption("grammar-select", "万象 LTS（约 380MB，CC-BY-4.0）")
	f.saved("sentence_association.grammar_model", "wanxiang")
	if f.app.Exists("pack-settled-model") || f.app.Exists("pack-grammar-model-wanxiang") {
		t.Error("a pack this install does not offer shows a download row")
	}
	mu.Lock()
	defer mu.Unlock()
	if installs != 0 {
		t.Errorf("%d downloads of packs this install does not offer", installs)
	}
}

func TestTheGrammarCheckAsksTheSavedChannel(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformMacOS, doc: map[string]any{"update_channel": "beta", "sentence_association": map[string]any{"grammar_model": "wanxiang"}},
		core: func(c *rusttest.Core) {
			c.Handle(packList, func(json.RawMessage) (any, error) {
				return []map[string]any{{"id": "grammar-model-wanxiang", "state": "installed", "size": 380_000_000}}, nil
			})
			c.HandleJob(rust.Method{Name: habits.MethodResourcePackInstall, Job: rust.JobRequired}, func(*rusttest.Job, json.RawMessage) (any, error) {
				return nil, rusttest.Failf("local_model_network", nil)
			})
			c.Handle(rust.Method{Name: habits.MethodGrammarUpdates, Job: rust.JobAllowed}, func(json.RawMessage) (any, error) {
				return []map[string]any{{"pack": "grammar-model-wanxiang", "source_commit": "0123abcd", "size": 381_000_000}}, nil
			})
		}}, habits.Candidates)
	f.app.WaitFor("grammar-updates-button", 5*time.Second)
	f.app.Press("grammar-updates-button")
	f.waitText("grammar-updates-status", "发现可选更新")
	f.app.WaitFor("grammar-update-button", 5*time.Second)
	if calls := f.core.CallsTo(habits.MethodGrammarUpdates); len(calls) != 1 || string(calls[0].Params) != `{"channel":"beta","state_root":"/prefs"}` {
		t.Errorf("grammar update checks %v", calls)
	}
}

func TestMultilingualLanguagesWriteTheirList(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformMacOS, host: map[string]any{"edition": map[string]any{"temporary_japanese": false, "input_schemes": []string{"quanpin"}}}}, habits.Candidates)
	f.app.Press("label:更多选项")
	f.app.WaitFor("multilingual", 5*time.Second)
	if f.app.Exists("multilingual-japanese") || f.app.Exists("mixed-japanese") {
		t.Error("Japanese rows show in an edition without temporary Japanese")
	}
	f.app.Press("multilingual-switch")
	f.saved("multilingual_input.enabled", true)
	f.app.Press("multilingual-english-switch")
	f.saved("multilingual_input.languages", []string{"chinese", "japanese"})
}

func TestTraditionalOutputKeepsTheVariant(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformMacOS, host: map[string]any{"traditional_chinese_variants": true},
		doc: map[string]any{"scheme": "cantonese", "traditional_chinese_variant": "s2tw"}}, habits.Output)
	f.waitText("chinese-output-status", "粤拼与注音直接输出繁体")
	f.chooseOption("chinese-output-select", "台湾用词")
	f.saved("traditional_chinese_output", true)
	f.saved("traditional_chinese_variant", "s2twp")
	f.chooseOption("chinese-output-select", "简体")
	f.saved("traditional_chinese_output", false)
	if f.prefs.Get("traditional_chinese_variant") != "s2twp" {
		t.Error("choosing simplified dropped the variant")
	}
}

func TestCrossCommitExclusionsOnMac(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformMacOS, core: macApps}, habits.Output)
	if f.app.Exists("cross-commit-apps") {
		t.Fatal("the exclusions show while cross-commit spacing is off")
	}
	f.app.Press("cross-commit-switch")
	f.saved("cross_commit_spacing", true)
	f.app.PickFiles = func(core.FilesRequest) []core.File {
		return []core.File{{Path: "/Applications/Utilities/Terminal.app"}}
	}
	f.app.WaitFor("cross-commit-apps-pick", 5*time.Second)
	f.app.Press("cross-commit-apps-pick")
	f.saved("cross_commit_spacing_excluded_apps", []string{"com.apple.Terminal"})
	f.app.Press("full-width-switch")
	f.saved("character_width", "fullwidth")
}

func TestFuzzyPinyinTogglesWriteTheRules(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformMacOS, host: map[string]any{"fuzzy_pinyin": true}}, habits.Advanced)
	if f.app.Exists("fuzzy-z-zh") {
		t.Fatal("the rules show while fuzzy pinyin is off")
	}
	f.app.Press("fuzzy-switch")
	all := []string{"z-zh", "c-ch", "s-sh", "n-l", "f-h", "r-l", "an-ang", "en-eng", "in-ing", "ian-iang", "uan-uang"}
	f.saved("fuzzy_pinyin", map[string]any{"enabled": true, "rules": all, "seeded": true})
	f.app.Press("fuzzy-n-l")
	f.saved("fuzzy_pinyin.rules", []string{"an-ang", "c-ch", "en-eng", "f-h", "ian-iang", "in-ing", "r-l", "s-sh", "uan-uang", "z-zh"})
	f.app.Press("fuzzy-switch")
	f.saved("fuzzy_pinyin.enabled", false)
	f.app.WaitForGone("fuzzy-n-l", 5*time.Second)
	f.app.Press("fuzzy-switch")
	f.saved("fuzzy_pinyin.enabled", true)
	if got := f.prefs.Get("fuzzy_pinyin.rules"); mustJSON(t, got) == mustJSON(t, all) {
		t.Error("turning fuzzy pinyin on again seeded the rules again")
	}
	f.app.WaitFor("fuzzy-n-l", 5*time.Second)
	f.app.Press("fuzzy-n-l")
	f.saved("fuzzy_pinyin.rules", []string{"an-ang", "c-ch", "en-eng", "f-h", "ian-iang", "in-ing", "n-l", "r-l", "s-sh", "uan-uang", "z-zh"})
}

func TestResettingFuzzyPinyinAsksFirst(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformMacOS, host: map[string]any{"fuzzy_pinyin": true},
		doc: map[string]any{"fuzzy_pinyin": map[string]any{"enabled": true, "rules": []string{"z-zh"}, "seeded": true}}}, habits.Advanced)
	f.app.Press("fuzzy-reset-button")
	f.app.Answer(0)
	f.app.Settle()
	if f.prefs.Revision() != 1 {
		t.Fatal("cancelling the reset saved")
	}
	f.app.Press("fuzzy-reset-button")
	if alerts := f.app.Alerts(); len(alerts) != 1 || alerts[0].Title != "关闭模糊音" {
		t.Fatalf("alerts %+v", alerts)
	}
	f.app.Answer(1)
	f.saved("fuzzy_pinyin", map[string]any{"enabled": false, "rules": []string{}, "seeded": true})
}

func TestQuickModesUnderTheMasterSwitch(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformMacOS, host: map[string]any{"shift_letter_entry_switch": true, "plugin_triggers": true}}, habits.Advanced)
	f.app.Find("shift-letter-entry")
	if f.app.Exists("mode-unicode") {
		t.Fatal("the per-mode switches are not folded")
	}
	f.app.Press("label:更多选项")
	f.app.WaitFor("mode-unicode", 5*time.Second)
	f.app.Find("mode-command")
	if f.app.Exists("mode-mention") {
		t.Error("@ shows without a name list to edit")
	}
	f.app.Press("mode-unicode-switch")
	f.saved("local_modes.unicode", false)
	if f.prefs.Get("local_modes.quick_phrase") != true {
		t.Error("the defaults were not written with the change")
	}
	f.app.Press("shift-letter-entry-switch")
	f.saved("local_modes.shift_letter_entry", false)
	f.app.WaitUntil(5*time.Second, func() bool { return !f.app.Enabled("mode-emoji-switch") })
	if !f.app.Enabled("mode-command-switch") {
		t.Error("the master switch holds the / mode")
	}
}

func TestAutocorrectionFollowsTheScheme(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformWindows, doc: map[string]any{"scheme": "shuangpin"}}, habits.Advanced)
	f.app.Find("text:双拼纠错")
	f.app.Press("autocorrect-neighbor-switch")
	f.saved("quanpin.autocorrect_neighbor", false)
	f.prefs.Write("scheme", "wubi")
	f.app.WaitForGone("autocorrect-group", 5*time.Second)
}

func TestFrequencyRowsFollowTheMode(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformMacOS, doc: map[string]any{"frequency": map[string]any{"mode": "promote", "trigger_count": 9, "linear_step": 1}}}, habits.Advanced)
	f.app.Find("frequency-trigger-count")
	if f.app.Exists("frequency-linear-step") {
		t.Error("the step shows for promote")
	}
	f.chooseOption("frequency-mode-select", "线性调频")
	f.saved("frequency.mode", "linear")
	f.app.WaitFor("frequency-linear-step", 5*time.Second)
	f.chooseOption("frequency-linear-step-select", "4")
	f.saved("frequency", map[string]any{"mode": "linear", "trigger_count": 9, "linear_step": 4})
	f.prefs.Write("learning", false)
	f.app.WaitForGone("frequency-group", 5*time.Second)
}
