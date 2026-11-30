package plugins_test

import (
	"slices"
	"testing"

	"msime/settings-nsgo/internal/pages/plugins/pluginkit"
	"msime/settings-nsgo/internal/rust/rusttest"
)

func granted(a map[string]any) []string {
	var out []string
	for _, x := range a["granted"].([]any) {
		out = append(out, x.(string))
	}
	return out
}

func TestEnablingAScriptGoesThroughTheGrantDialog(t *testing.T) {
	f := start(t, options{setup: func(s *store) {
		s.packs = []pluginkit.Package{scriptPack()}
	}})
	f.app.WaitFor("pack-script-spacer", wait)
	if got := f.app.Find("pack-script-spacer-marker").Text; got != "未授权" {
		t.Errorf("an ungranted script is marked %q", got)
	}
	f.app.Find("text:在 macOS 上，以你的身份运行的其他程序可以不经过这个页面，直接写入授权，让脚本插件读取或改写你输入的文字。只安装你信任的脚本插件。")
	f.app.Press("pack-script-spacer")
	f.app.WaitFor("script-detail", wait)
	f.app.Find("text:还没有授权，不会运行。")
	f.app.Press("script-enable-switch")
	f.app.WaitFor("grant-dialog", wait)
	// Nothing is checked in advance, 长期保存数据 least of all.
	for _, c := range []string{pluginkit.CapReadComposition, pluginkit.CapReadCommit, pluginkit.CapRewriteCommit, pluginkit.CapPersistData} {
		f.app.Find("cap-" + c)
	}
	// Checking 修改输入的文字 checks what it needs and locks out what it excludes.
	f.app.Press("cap-" + pluginkit.CapRewriteCommit)
	if got := f.app.WaitFor("cap-note-"+pluginkit.CapReadComposition, wait).Text; got != "不能和「修改输入的文字」同时授予。" {
		t.Errorf("an excluded capability says %q", got)
	}
	if f.app.Enabled("cap-"+pluginkit.CapReadComposition) || f.app.Enabled("cap-"+pluginkit.CapPersistData) {
		t.Error("an excluded capability can still be checked")
	}
	// The host refuses: the dialog stays and says why.
	f.store.mu.Lock()
	f.store.refuse["set_script_grant"] = rusttest.Failf("plugin_script_limit", nil)
	f.store.mu.Unlock()
	f.app.Press("grant-confirm")
	f.app.WaitFor("text:最多同时启用 8 个脚本插件，先停用一个再试。", wait)
	f.app.Find("grant-dialog")
	f.app.Press("grant-confirm")
	f.app.WaitForGone("grant-dialog", wait)
	a := f.store.last(t, "set_script_grant")
	if a["id"] != "spacer" || a["hash"] != "abcdef0123456789abcdef" || a["enabled"] != true ||
		!slices.Equal(granted(a), []string{pluginkit.CapReadCommit, pluginkit.CapRewriteCommit}) {
		t.Errorf("grant %v", a)
	}
	f.app.WaitFor("text:已启用。", wait)
	f.app.Find("adjust-grant")
}

func TestAGrantThatDropsStoredDataAsksAgain(t *testing.T) {
	p := scriptPack()
	f := start(t, options{setup: func(s *store) {
		s.packs = []pluginkit.Package{p}
		s.grants = pluginkit.Grants{Revision: 3, Plugins: []pluginkit.Grant{{ID: p.ID, Hash: p.ContentHash, Enabled: true,
			Granted: []string{pluginkit.CapReadCommit, pluginkit.CapPersistData}}}}
		s.state[p.ID] = &pluginkit.ScriptState{ID: p.ID, Values: map[string]any{}, StorageBytes: 3000}
	}})
	f.app.Press("pack-script-spacer")
	f.app.WaitUntil(wait, func() bool {
		v := f.app.Query("stored-data-value")
		return len(v) == 1 && v[0].Text == "3 KB"
	})
	f.app.Press("adjust-grant")
	f.app.WaitFor("grant-dialog", wait)
	// Unchecking 长期保存数据 deletes what the plugin keeps: the first confirmation only says so.
	f.app.Press("cap-" + pluginkit.CapPersistData)
	f.app.Press("grant-confirm")
	f.app.WaitFor("grant-deletes", wait)
	if len(f.store.ops("set_script_grant")) != 0 {
		t.Fatal("the grant was written before the deletion was confirmed")
	}
	f.app.Find("text:删除数据并授权")
	f.app.Press("grant-confirm")
	f.app.WaitForGone("grant-dialog", wait)
	if got := granted(f.store.last(t, "set_script_grant")); !slices.Equal(got, []string{pluginkit.CapReadCommit}) {
		t.Errorf("granted %v", got)
	}
	// The grants moved, so the state is read again: the storage is gone.
	f.app.WaitUntil(wait, func() bool { return len(f.app.Query("stored-data")) == 0 })
}

func TestRevokingAPersistingScriptConfirmsTheDeletion(t *testing.T) {
	p := scriptPack()
	f := start(t, options{setup: func(s *store) {
		s.packs = []pluginkit.Package{p}
		s.grants = pluginkit.Grants{Revision: 1, Plugins: []pluginkit.Grant{{ID: p.ID, Hash: p.ContentHash, Enabled: true, Granted: []string{pluginkit.CapPersistData}}}}
	}})
	f.app.Press("pack-script-spacer")
	f.app.WaitFor("script-enable-switch", wait)
	f.app.Press("script-enable-switch")
	f.app.WaitFor("confirm", wait)
	f.app.Press("confirm-ok")
	f.app.WaitUntil(wait, func() bool { return len(f.store.ops("set_script_grant")) == 1 })
	a := f.store.last(t, "set_script_grant")
	if a["enabled"] != false || len(granted(a)) != 0 {
		t.Errorf("revoke %v", a)
	}
	f.app.WaitFor("text:已停用，不会运行。", wait)
}

func TestAChangedScriptReadsItsContentAgain(t *testing.T) {
	p := scriptPack()
	f := start(t, options{setup: func(s *store) { s.packs = []pluginkit.Package{p} }})
	f.app.Press("pack-script-spacer")
	f.app.WaitFor("script-enable-switch", wait)
	// The pack is replaced on disk after the page read it.
	f.store.mu.Lock()
	f.store.packs[0].ContentHash = "fedcba9876543210"
	f.store.mu.Unlock()
	f.app.Press("script-enable-switch")
	f.app.Press("grant-confirm")
	f.app.WaitFor("text:这个插件的内容在你打开之后变了，页面已经重新读取，请看过现在的内容再试。", wait)
	f.app.Press("grant-cancel")
	f.app.WaitFor("text:fedcba987654", wait)
}

func TestRunningScriptsMoveInTheExecutionOrder(t *testing.T) {
	a, b := scriptPack(), scriptPack()
	b.ID, b.Name, b.ContentHash = "emoji", "表情联想", "1234"
	f := start(t, options{setup: func(s *store) {
		s.packs = []pluginkit.Package{a, b}
		s.grants = pluginkit.Grants{Revision: 1, Plugins: []pluginkit.Grant{{ID: a.ID, Hash: a.ContentHash, Enabled: true, Granted: []string{}},
			{ID: b.ID, Hash: b.ContentHash, Enabled: true, Granted: []string{}}}}
	}})
	f.app.WaitFor("text:已启用 · 第 2 位", wait)
	f.app.Press("pack-script-emoji")
	f.app.WaitFor("text:第 2 位，共 2 个。", wait)
	if f.app.Enabled("move-later") {
		t.Error("the last script moves later")
	}
	f.app.Press("move-earlier")
	f.app.WaitFor("text:第 1 位，共 2 个。", wait)
	order := f.store.last(t, "reorder_scripts")["ids"].([]any)
	if order[0] != "emoji" || order[1] != "spacer" {
		t.Errorf("order %v", order)
	}
}

func TestScriptSettingsSaveAndSayWhichValueWasRefused(t *testing.T) {
	p := scriptPack()
	p.Settings = []pluginkit.Setting{
		{Key: "level", Title: "强度", Type: "number", Default: float64(1), Min: 0, Max: 9},
		{Key: "quiet", Title: "安静", Type: "bool", Default: false},
	}
	f := start(t, options{setup: func(s *store) { s.packs = []pluginkit.Package{p} }})
	f.app.Press("pack-script-spacer")
	f.app.WaitFor("setting-level-input", wait)
	f.app.Clear("setting-level-input")
	f.app.Type("setting-level-input", "12")
	f.app.WaitFor("text:请填 0 到 9 之间的整数。", wait)
	if f.app.Enabled("settings-save") {
		t.Fatal("an out of range value can be saved")
	}
	f.app.Clear("setting-level-input")
	f.app.Type("setting-level-input", "7")
	f.app.Press("settings-save")
	f.app.WaitFor("text:设置没有保存：值不符合插件的要求（设置项 level 的值不合规）。", wait)
	f.app.Clear("setting-level-input")
	f.app.Type("setting-level-input", "3")
	f.app.Press("setting-quiet-switch")
	f.app.Press("settings-save")
	f.app.WaitFor("settings-saved", wait)
	values := f.store.last(t, "set_script_settings")["values"].(map[string]any)
	if values["level"] != float64(3) || values["quiet"] != true {
		t.Errorf("saved %v", values)
	}
}
