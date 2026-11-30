package plugins_test

import (
	"encoding/json"
	"slices"
	"sync"
	"testing"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/plugins"
	"msime/settings-nsgo/internal/pages/plugins/pluginkit"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
)

func phraseTable(id, name string) pluginkit.Package {
	return pluginkit.Package{ID: id, Name: name, Version: "1.0.0", License: "CC0-1.0", Kind: pluginkit.KindPhraseTable,
		Phrases: []pluginkit.Phrase{{Key: "dz", Text: "北京市"}}}
}

func builtinSound() pluginkit.Package {
	return pluginkit.Package{ID: "default", Name: "默认", Version: "1.0.0", License: "CC0-1.0", Kind: pluginkit.KindSound, Mode: "keys", Builtin: true}
}

func scriptPack() pluginkit.Package {
	return pluginkit.Package{ID: "spacer", Name: "中英空格", Version: "0.2.0", License: "MIT", Kind: pluginkit.KindScript, ContentHash: "abcdef0123456789abcdef",
		Hooks: []string{"before_commit"}, Permissions: []string{pluginkit.CapReadComposition, pluginkit.CapReadCommit, pluginkit.CapRewriteCommit, pluginkit.CapPersistData}}
}

func TestTheCatalogIsListedByKindWithWhatEachPackDoes(t *testing.T) {
	f := start(t, options{
		doc: map[string]any{"scheme": "quanpin", "plugins": map[string]any{"key_sound": map[string]any{"enabled": true}, "phrase_tables": []any{"home"}},
			"local_modes": map[string]any{"quick_phrase": true}},
		setup: func(s *store) {
			s.packs = []pluginkit.Package{builtinSound(), phraseTable("home", "地址")}
			s.issues = []pluginkit.Issue{{Kind: pluginkit.KindMusic, Folder: "broken", Reason: "缺少曲目"}}
		},
	})
	f.app.WaitFor("pack-sound-default", wait)
	if got := f.app.Find("pack-sound-default-marker").Text; got != "使用中" {
		t.Errorf("the playing sound pack is marked %q", got)
	}
	if got := f.app.Find("pack-phrase_table-home-marker").Text; got != "已启用 · 第 1 位" {
		t.Errorf("the enabled phrase table is marked %q", got)
	}
	f.app.Find("text:音乐包 broken 无法载入：缺少曲目")
	f.app.Find("open-sound-effects")
	f.app.Find("open-mentions")
	f.app.Find("import-folder")
	// The request names the state root and, on a host that runs scripts, the grant page.
	req := f.store.ops("catalog")[0]
	if req["state_root"] != f.dir || req["script_page"] != true {
		t.Errorf("catalog request %v", req)
	}
}

func TestDraggingAPackReordersTheListAndSavesTheOrder(t *testing.T) {
	f := start(t, options{setup: func(s *store) {
		s.packs = []pluginkit.Package{phraseTable("a", "甲"), phraseTable("b", "乙"), phraseTable("c", "丙")}
	}})
	f.app.WaitFor("order-phrase_table-handle-phrase_table/a", wait)
	// Two rows down: the first pack goes last.
	f.app.Pan("order-phrase_table-handle-phrase_table/a", core.Point{Y: 40}, core.Point{Y: 82})
	f.waitPref(t, "plugins.plugin_order", equals("phrase_table/b", "phrase_table/c", "phrase_table/a"))
	f.app.WaitFor("order-phrase_table-up-phrase_table/b", wait)
	// The buttons move one place, for keyboards and screen readers.
	f.app.Press("order-phrase_table-up-phrase_table/a")
	f.waitPref(t, "plugins.plugin_order", equals("phrase_table/b", "phrase_table/a", "phrase_table/c"))
	if f.app.Enabled("order-phrase_table-up-phrase_table/b") {
		t.Error("the first row moves up")
	}
}

func TestTheEnableSwitchOfATableWritesItsPlace(t *testing.T) {
	f := start(t, options{setup: func(s *store) {
		s.packs = []pluginkit.Package{phraseTable("a", "甲"), phraseTable("b", "乙")}
	}})
	f.app.WaitFor("pack-phrase_table-b-enable", wait)
	f.app.Press("pack-phrase_table-b-enable")
	f.waitPref(t, "plugins.phrase_tables", equals("b"))
	f.app.Press("pack-phrase_table-a-enable")
	f.waitPref(t, "plugins.phrase_tables", equals("b", "a"))
	f.app.WaitFor("text:已启用 · 第 2 位", wait)
}

func TestRemovingAPackAsksAndDropsWhatSelectedIt(t *testing.T) {
	f := start(t, options{
		doc: map[string]any{"plugins": map[string]any{"phrase_tables": []any{"a"}, "plugin_order": []any{"phrase_table/a"}}},
		setup: func(s *store) {
			s.packs = []pluginkit.Package{phraseTable("a", "甲")}
		}})
	f.app.Press("pack-phrase_table-a")
	f.app.WaitFor("pack-detail", wait)
	f.app.Press("remove-button")
	f.app.WaitFor("confirm", wait)
	f.app.Press("confirm-ok")
	f.app.WaitFor("plugin-list", wait)
	f.waitPref(t, "plugins.phrase_tables", equals())
	f.waitPref(t, "plugins.plugin_order", equals())
	if a := f.store.last(t, "remove"); a["kind"] != pluginkit.KindPhraseTable || a["id"] != "a" {
		t.Errorf("remove %v", a)
	}
}

func TestAMissingSelectionIsListedAndCanBeDropped(t *testing.T) {
	f := start(t, options{
		doc: map[string]any{"plugins": map[string]any{"key_sound": map[string]any{"pack": "gone"}}},
		setup: func(s *store) {
			s.packs = []pluginkit.Package{builtinSound()}
		}})
	f.app.WaitFor("missing-sound-gone", wait)
	f.app.Find("text:当前音效包，已不在本机")
	f.app.Press("missing-sound-gone")
	f.app.WaitFor("missing-detail", wait)
	f.app.Press("drop")
	f.waitPref(t, "plugins.key_sound.pack", is("default"))
}

func TestImportingAZipInstallsItAndListsIt(t *testing.T) {
	f := start(t, options{setup: func(s *store) {
		s.imports["/picked/signature.zip"] = pluginkit.Package{ID: "sig", Name: "签名", Version: "2.0", License: "MIT", Kind: pluginkit.KindCommandTable,
			Commands: []pluginkit.Command{{Trigger: "sig", Title: "签名", Template: "张三"}}}
	}})
	f.app.PickFiles = func(r core.FilesRequest) []core.File {
		return []core.File{{Name: "signature.zip", Path: "/picked/signature.zip"}}
	}
	f.app.Press("import-zip")
	f.app.WaitFor("text:已导入指令表「签名」2.0。", wait)
	f.app.WaitFor("pack-command_table-sig", wait)
	if pick := f.app.FilePicks[0]; !slices.Contains(pick.Types, ".zip") {
		t.Errorf("the picker offers %v", pick.Types)
	}
	// A pack that is not one says why.
	f.app.PickFiles = func(core.FilesRequest) []core.File { return []core.File{{Name: "x.zip", Path: "/picked/x.zip"}} }
	f.app.Press("import-zip")
	f.app.WaitFor("text:插件不符合要求（缺少 plugin.toml）。", wait)
}

func TestTouchPagesListOnlyWhatTheKeyboardUses(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformAndroid,
		host: map[string]any{"touch_plugin_packs": true, "plugin_triggers": false, "key_sound": false},
		setup: func(s *store) {
			s.packs = []pluginkit.Package{builtinSound(), phraseTable("a", "甲"),
				{ID: "fx", Name: "火花", Version: "1", License: "MIT", Kind: pluginkit.KindEffect}}
		}})
	f.app.WaitFor("pack-sound-default", wait)
	if len(f.app.Query("pack-phrase_table-a")) != 0 || len(f.app.Query("import-folder")) != 0 {
		t.Error("a touch page lists what its keyboard cannot use, or imports folders")
	}
	f.app.Find("text:另有 2 个已安装的插件（短语表、特效包）在这台设备上用不到，没有列出。")
	if f.store.ops("catalog")[0]["script_page"] != nil {
		t.Error("a phone asks for the script page")
	}
}

func TestSoundEffectsWriteTheirSwitchesAndPickAMusicPack(t *testing.T) {
	f := start(t, options{setup: func(s *store) {
		s.packs = []pluginkit.Package{builtinSound(), {ID: "msime-music-lofi", Name: "Lo-fi", Version: "1", License: "CC0-1.0", Kind: pluginkit.KindMusic, Builtin: true}}
	}})
	f.app.Press("open-sound-effects")
	f.app.WaitFor("sound-view", wait)
	f.app.Press("key-sound-switch")
	f.waitPref(t, "plugins.key_sound.enabled", is(true))
	// Turning on music with no pack chosen picks the bundled one, else nothing would play.
	f.app.Press("music-switch")
	f.waitPref(t, "plugins.music.pack", is("msime-music-lofi"))
	f.waitPref(t, "plugins.music.enabled", is(true))
	// macOS fixes the effect intensity, so it offers none.
	if len(f.app.Query("effect-intensity")) != 0 {
		t.Error("a fixed-intensity host offers 效果强度")
	}
}

func TestMentionsAreCheckedBeforeSaving(t *testing.T) {
	f := start(t, options{setup: func(s *store) {
		s.mentions = []plugins.Mention{{Text: "张三", Key: "zhang'san", Phone: "13800000000"}}
	}})
	f.app.Press("open-mentions")
	f.app.WaitFor("mentions-view", wait)
	f.app.Find("text:@ 名字与地点（「输入 → 快捷模式」里的开关）已关闭，名单里的名字不会出候选。")
	f.app.Press("mention-add")
	f.app.Type("mention-text-2", "张三 ")
	f.app.WaitFor("text:「张三」重复了。", wait)
	if f.app.Enabled("mention-save") {
		t.Fatal("a duplicate can be saved")
	}
	f.app.Clear("mention-text-2")
	f.app.Type("mention-text-2", " 李四 ")
	f.app.Type("mention-key-2", "Li")
	f.app.WaitFor("mention-issue", wait)
	f.app.Clear("mention-key-2")
	f.app.Press("mention-save")
	f.app.WaitUntil(wait, func() bool { return len(f.store.ops("save_mentions")) == 1 })
	entries := f.store.last(t, "save_mentions")["entries"].([]any)
	first, second := entries[0].(map[string]any), entries[1].(map[string]any)
	if first["phone"] != "13800000000" || second["text"] != "李四" {
		t.Errorf("saved %v", entries)
	}
	f.app.Press("enable-mention-mode")
	f.waitPref(t, "local_modes", func(v any) bool { m, _ := v.(map[string]any); return m["mention"] == true && m["quick_phrase"] == true })
}

func TestAHostRefusalIsWorded(t *testing.T) {
	f := start(t, options{setup: func(s *store) {
		s.refuse["catalog"] = rusttest.Failf("plugin_storage", nil)
	}})
	f.app.WaitFor("text:插件目录不可用，请检查数据目录的权限。", wait)
	f.app.Find("catalog-failed")
}

func TestAWordBookOpensInVocabulary(t *testing.T) {
	var mu sync.Mutex
	var actions []map[string]any
	f := start(t, options{hostOptions: "/opt/msime/runtime-options.json",
		setup: func(s *store) {
			s.packs = []pluginkit.Package{{ID: "toefl", Name: "托福", Version: "1", License: "MIT", Kind: pluginkit.KindWordbook, First: []string{"apple"}}}
		},
		handle: func(c *rusttest.Core) {
			c.Handle(rust.Method{Name: "vocabulary.review", Ret: "envelope"}, func(params json.RawMessage) (any, error) {
				var req map[string]any
				_ = json.Unmarshal(params, &req)
				mu.Lock()
				actions = append(actions, req)
				mu.Unlock()
				return map[string]any{"settings": map[string]any{"wordbook": "cet4", "newPerDay": 20, "sessionLimit": 50}}, nil
			})
		}})
	f.app.Press("pack-wordbook-toefl")
	f.app.WaitFor("open-wordbook", wait)
	f.app.Find("text:单词（1）")
	f.app.Press("open-wordbook")
	f.app.WaitUntil(wait, func() bool { mu.Lock(); defer mu.Unlock(); return len(actions) == 2 })
	mu.Lock()
	defer mu.Unlock()
	set := actions[1]["action"].(map[string]any)
	if set["operation"] != "set_settings" || set["wordbook"] != "pack-toefl" || set["new_per_day"] != float64(20) || set["session_limit"] != float64(50) {
		t.Errorf("set %v", set)
	}
	if actions[1]["host_options"] != "/opt/msime/runtime-options.json" {
		t.Errorf("request %v", actions[1])
	}
}
