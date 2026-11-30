package prefs

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"
)

func portBLegacyWithout(t *testing.T, s *PreferencesStore, keys ...string) []byte {
	t.Helper()
	v := portObject(t, DefaultPreferencesSnapshot())
	p := portSection(t, v, "preferences")
	for _, key := range keys {
		delete(p, key)
	}
	data := portMarshal(t, v)
	portWrite(t, s.Path(), data)
	return data
}

func portBUnchanged(t *testing.T, s *PreferencesStore, data []byte) {
	t.Helper()
	if !bytes.Equal(portRead(t, s.Path()), data) {
		t.Error("读取改写了旧文档")
	}
}

func portBRejectRead(t *testing.T, v any) {
	t.Helper()
	if _, err := portFrom[Preferences](v); err == nil {
		t.Error("非法文档被接受")
	}
}

func portBNoFile(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("文件应不存在: %v", err)
	}
}

func TestPortBPluginValidation(t *testing.T) {
	// rust: preferences/tests.rs::plugin_preferences_are_validated
	invalid := []func(*PluginPreferences){
		func(p *PluginPreferences) { p.KeySound.Volume = 101 },
		func(p *PluginPreferences) { p.EffectIntensity = 101 },
		func(p *PluginPreferences) { p.Music.Volume = 255 },
		func(p *PluginPreferences) { p.KeySound.Pack = "../default" },
		func(p *PluginPreferences) { p.Melody.Pack = "Twinkle" },
		func(p *PluginPreferences) { p.Music.Pack = "rain/.." },
		func(p *PluginPreferences) { p.EffectPack = "../neon" },
		func(p *PluginPreferences) { p.CommandTables = []string{"sig", "sig"} },
		func(p *PluginPreferences) { p.CommandTables = []string{""} },
		func(p *PluginPreferences) {
			for i := 0; i <= PluginMaxCommandTables; i++ {
				p.CommandTables = append(p.CommandTables, fmt.Sprintf("table%d", i))
			}
		},
		func(p *PluginPreferences) { p.PhraseTables = []string{"office", "office"} },
		func(p *PluginPreferences) { p.PhraseTables = []string{""} },
		func(p *PluginPreferences) { p.PhraseTables = []string{"../office"} },
		func(p *PluginPreferences) {
			for i := 0; i <= PluginMaxPhraseTables; i++ {
				p.PhraseTables = append(p.PhraseTables, fmt.Sprintf("phrases%d", i))
			}
		},
		func(p *PluginPreferences) { p.HelpcodePackQuanpin = "Radicals" },
		func(p *PluginPreferences) { p.HelpcodePackShuangpin = "../strokes" },
		func(p *PluginPreferences) { p.PluginOrder = []string{"command_table/sig", "command_table/sig"} },
		func(p *PluginPreferences) { p.PluginOrder = []string{"command_table"} },
	}
	for i, change := range invalid {
		p := DefaultPreferences()
		change(&p.Plugins)
		portKind(t, p.Validate(), PreferencesInvalidPlugins, fmt.Sprint(i))
	}
	p := DefaultPreferences()
	p.Plugins.KeySound.Pack = ""
	p.Plugins.Melody.Pack = ""
	for i := 0; i < PluginMaxCommandTables; i++ {
		p.Plugins.CommandTables = append(p.Plugins.CommandTables, fmt.Sprintf("table%d", i))
	}
	portKind(t, p.Validate(), 0, "空包和上限")
}

func TestPortBGameDefaults(t *testing.T) {
	// rust: preferences/tests.rs::game_compatibility_defaults_on_and_stays_out_of_the_document
	d := DefaultGameCompatibilityPreferences()
	if !d.CandidateOverlay || len(d.OverlayProcesses) != 0 || len(d.ExcludedProcesses) != 0 {
		t.Errorf("默认值: %+v", d)
	}
	portExpectEqual(t, DefaultPreferences().GameCompatibility, d, "默认段落")
	v := portObject(t, DefaultPreferences())
	if portHas(v, "game_compatibility") {
		t.Error("默认段落写出")
	}
	s := portStore(t)
	data := portWriteLegacy(t, s)
	portExpectEqual(t, portLoad(t, s).Preferences.GameCompatibility, d, "旧文档")
	portBUnchanged(t, s, data)
	partial := portCloneObject(v)
	partial["game_compatibility"] = map[string]any{"overlay_processes": []string{"game.exe"}}
	g := portMust[Preferences](t, partial).GameCompatibility
	if !g.CandidateOverlay || len(g.ExcludedProcesses) != 0 {
		t.Errorf("部分段落: %+v", g)
	}
	portExpectEqual(t, g.OverlayProcesses, []string{"game.exe"}, "部分列表")
	p := DefaultPreferences()
	p.GameCompatibility = GameCompatibilityPreferences{CandidateOverlay: false, OverlayProcesses: []string{"Game.EXE", "my game.exe"}, ExcludedProcesses: []string{"launcher.exe"}, OverlayAnchorTop: true}
	if !portSameJSON(t, portAt(portObject(t, p), "game_compatibility"), map[string]any{"candidate_overlay": false, "overlay_processes": []string{"Game.EXE", "my game.exe"}, "excluded_processes": []string{"launcher.exe"}, "overlay_anchor_top": true}) {
		t.Error("序列化段落不符")
	}
	saved := portSave(t, s, 0, p)
	portExpectEqual(t, saved.Preferences.GameCompatibility, p.GameCompatibility, "保存")
	portExpectEqual(t, portLoad(t, s).Preferences.GameCompatibility, p.GameCompatibility, "重读")
	portExpectEqual(t, p.RestoredToDefaults().GameCompatibility, d, "恢复")
	unknown := portCloneObject(v)
	unknown["game_compatibility"] = map[string]any{"auto_rules": true}
	portExpectEqual(t, portUnknownPaths(t, unknown), [][]string{{"game_compatibility", "auto_rules"}}, "未知键")
	v["game_compatibility"] = map[string]any{"candidate_overlay": "yes"}
	portBRejectRead(t, v)
}

func TestPortBGameProcessNames(t *testing.T) {
	// rust: preferences/tests.rs::game_compatibility_process_names_are_validated
	invalid := []func(*GameCompatibilityPreferences){}
	for _, name := range []string{"", "game", "game.exe.bak", "game.ex", `C:\Games\game.exe`, "games/game.exe", "c:game.exe", "*.exe", "game?.exe", `"game".exe`} {
		invalid = append(invalid, func(p *GameCompatibilityPreferences) { p.OverlayProcesses = []string{name} })
	}
	for _, name := range []string{"<game>.exe", "a|b.exe", "game\n.exe", "game\x7f.exe"} {
		invalid = append(invalid, func(p *GameCompatibilityPreferences) { p.ExcludedProcesses = []string{name} })
	}
	invalid = append(invalid, func(p *GameCompatibilityPreferences) { p.OverlayProcesses = []string{strings.Repeat("a", 61) + ".exe"} }, func(p *GameCompatibilityPreferences) { p.OverlayProcesses = []string{"game.exe", "game.exe"} }, func(p *GameCompatibilityPreferences) {
		p.OverlayProcesses = []string{"Game.exe"}
		p.ExcludedProcesses = []string{"GAME.EXE"}
	}, func(p *GameCompatibilityPreferences) {
		for i := 0; i < GameCompatibilityMaxProcesses/2; i++ {
			p.OverlayProcesses = append(p.OverlayProcesses, fmt.Sprintf("overlay%d.exe", i))
		}
		for i := 0; i <= GameCompatibilityMaxProcesses/2; i++ {
			p.ExcludedProcesses = append(p.ExcludedProcesses, fmt.Sprintf("excluded%d.exe", i))
		}
	})
	for i, change := range invalid {
		p := DefaultPreferences()
		change(&p.GameCompatibility)
		portKind(t, p.Validate(), PreferencesInvalidGameCompatibility, fmt.Sprint(i))
	}
	p := DefaultPreferences()
	p.GameCompatibility.OverlayProcesses = []string{strings.Repeat("a", 60) + ".exe", strings.Repeat("游", 60) + ".exe", "League of Legends.EXE"}
	for i := 3; i < GameCompatibilityMaxProcesses; i++ {
		p.GameCompatibility.ExcludedProcesses = append(p.GameCompatibility.ExcludedProcesses, fmt.Sprintf("excluded%d.exe", i))
	}
	portKind(t, p.Validate(), 0, "边界")
	p = DefaultPreferences()
	p.GameCompatibility.OverlayProcesses = []string{"Ä.exe"}
	p.GameCompatibility.ExcludedProcesses = []string{"ä.exe"}
	portKind(t, p.Validate(), 0, "非ASCII大小写")
	s := portStore(t)
	p = DefaultPreferences()
	p.GameCompatibility.OverlayProcesses = []string{"game"}
	_, err := s.Save(0, p)
	portKind(t, err, PreferencesInvalidGameCompatibility, "拒绝保存")
	portBNoFile(t, s.Path())
}

func TestPortBAppRulesRoundtrip(t *testing.T) {
	// rust: preferences/tests.rs::app_input_mode_rules_stay_out_of_the_document_until_written
	v := portObject(t, DefaultPreferences())
	if portHas(v, "app_input_mode_rules") || len(DefaultPreferences().AppInputModeRules) != 0 {
		t.Error("默认表应空且不写")
	}
	s := portStore(t)
	p := DefaultPreferences()
	p.AppInputModeRules = map[string]AppInputModeRule{"com.apple.Terminal": AppInputModeEnglish, "code.exe": AppInputModeEnglish, "wechat.exe": AppInputModeChinese}
	if !portSameJSON(t, portAt(portObject(t, p), "app_input_mode_rules"), map[string]string{"code.exe": "english", "com.apple.Terminal": "english", "wechat.exe": "chinese"}) {
		t.Error("规则序列化")
	}
	portSave(t, s, 0, p)
	portExpectEqual(t, portLoad(t, s).Preferences.AppInputModeRules, p.AppInputModeRules, "重读")
	if len(p.RestoredToDefaults().AppInputModeRules) != 0 {
		t.Error("恢复未清空")
	}
	v["app_input_mode_rules"] = map[string]string{"code.exe": "global"}
	portBRejectRead(t, v)
}

func TestPortBAppRulesValidation(t *testing.T) {
	// rust: preferences/tests.rs::app_input_mode_rule_identifiers_are_validated
	invalid := []map[string]AppInputModeRule{}
	for _, id := range []string{"", " code.exe", `C:\Program Files\code.exe`, "apps/code", "code\n.exe", strings.Repeat("a", MaxAppInputModeRuleIDBytes+1)} {
		invalid = append(invalid, map[string]AppInputModeRule{id: AppInputModeEnglish})
	}
	invalid = append(invalid, map[string]AppInputModeRule{"Code.exe": AppInputModeEnglish, "code.exe": AppInputModeChinese})
	many := map[string]AppInputModeRule{}
	for i := 0; i <= MaxAppInputModeRules; i++ {
		many[fmt.Sprintf("app%d.exe", i)] = AppInputModeEnglish
	}
	invalid = append(invalid, many)
	for i, rules := range invalid {
		p := DefaultPreferences()
		p.AppInputModeRules = rules
		portKind(t, p.Validate(), PreferencesInvalidAppInputModeRules, fmt.Sprint(i))
	}
	p := DefaultPreferences()
	p.AppInputModeRules = map[string]AppInputModeRule{}
	for i := 0; i < MaxAppInputModeRules-2; i++ {
		p.AppInputModeRules[fmt.Sprintf("app%d.exe", i)] = AppInputModeChinese
	}
	p.AppInputModeRules[strings.Repeat("a", MaxAppInputModeRuleIDBytes)] = AppInputModeEnglish
	p.AppInputModeRules["微信 beta.exe"] = AppInputModeEnglish
	portKind(t, p.Validate(), 0, "边界")
	s := portStore(t)
	p = DefaultPreferences()
	p.AppInputModeRules = map[string]AppInputModeRule{"apps/code": AppInputModeEnglish}
	_, err := s.Save(0, p)
	portKind(t, err, PreferencesInvalidAppInputModeRules, "拒绝保存")
	portBNoFile(t, s.Path())
}

func TestPortBVimAppsRoundtrip(t *testing.T) {
	// rust: preferences/tests.rs::vim_mode_apps_stay_out_of_the_document_until_written
	v := portObject(t, DefaultPreferences())
	if portHas(v, "vim_mode_apps") || len(DefaultPreferences().VimModeApps) != 0 {
		t.Error("默认名单应空且不写")
	}
	s := portStore(t)
	p := DefaultPreferences()
	p.VimModeApps = []string{"com.apple.Terminal", "code.exe", "nvim.exe"}
	if !portSameJSON(t, portAt(portObject(t, p), "vim_mode_apps"), p.VimModeApps) {
		t.Error("名单序列化")
	}
	portSave(t, s, 0, p)
	portExpectEqual(t, portLoad(t, s).Preferences.VimModeApps, p.VimModeApps, "重读")
	if len(p.RestoredToDefaults().VimModeApps) != 0 {
		t.Error("恢复未清空")
	}
	v["vim_mode_apps"] = map[string]bool{"code.exe": true}
	portBRejectRead(t, v)
}

func TestPortBVimAppsValidation(t *testing.T) {
	// rust: preferences/tests.rs::vim_mode_app_identifiers_are_validated
	invalid := [][]string{}
	for _, id := range []string{"", " code.exe", `C:\Program Files\code.exe`, "apps/code", "code\n.exe", strings.Repeat("a", MaxAppInputModeRuleIDBytes+1)} {
		invalid = append(invalid, []string{id})
	}
	invalid = append(invalid, []string{"Code.exe", "code.exe"})
	many := []string{}
	for i := 0; i <= MaxAppInputModeRules; i++ {
		many = append(many, fmt.Sprintf("app%d.exe", i))
	}
	invalid = append(invalid, many)
	for i, apps := range invalid {
		p := DefaultPreferences()
		p.VimModeApps = apps
		portKind(t, p.Validate(), PreferencesInvalidVimModeApps, fmt.Sprint(i))
	}
	p := DefaultPreferences()
	for i := 0; i < MaxAppInputModeRules-2; i++ {
		p.VimModeApps = append(p.VimModeApps, fmt.Sprintf("app%d.exe", i))
	}
	p.VimModeApps = append(p.VimModeApps, strings.Repeat("a", MaxAppInputModeRuleIDBytes), "终端 beta.app")
	portKind(t, p.Validate(), 0, "边界")
	s := portStore(t)
	p = DefaultPreferences()
	p.VimModeApps = []string{"apps/code"}
	_, err := s.Save(0, p)
	portKind(t, err, PreferencesInvalidVimModeApps, "拒绝保存")
	portBNoFile(t, s.Path())
}
