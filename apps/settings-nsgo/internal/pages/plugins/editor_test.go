package plugins_test

import (
	"testing"

	"msime/settings-nsgo/internal/pages/plugins"
	"msime/settings-nsgo/internal/pages/plugins/pluginkit"
)

func TestBulkAddFillsAPhraseTableThatSavesAndOpens(t *testing.T) {
	f := start(t, options{})
	f.app.Press("create-button")
	f.app.WaitFor("create-phrase_table-button", wait)
	f.app.Press("create-phrase_table-button")
	f.app.WaitFor("field-name", wait)
	f.app.Type("field-name", "常用地址")
	// A line without a space is not a phrase: nothing is added and the line is named.
	f.app.Type("bulk-text", "dz 北京市 海淀区\nyouxiang")
	f.app.Press("bulk-add")
	f.app.WaitFor("text:第 2 行要写成「编码 文字」，中间用空格隔开。", wait)
	if len(f.app.Query("phrase-row-2")) != 0 {
		t.Fatal("a bad paste added rows")
	}
	f.app.Clear("bulk-text")
	f.app.Type("bulk-text", "dz 北京市 海淀区\n\nyx  me@example.com")
	f.app.Press("bulk-add")
	// The single blank row is replaced, not kept before the pasted ones.
	f.app.WaitFor("phrase-row-2", wait)
	if len(f.app.Query("phrase-row-3")) != 0 {
		t.Error("the blank row stayed")
	}
	f.app.Find("text:短语（2）")
	f.app.Press("save-button")
	f.app.WaitFor("pack-detail", wait)
	a := f.store.last(t, "authoring_save")
	pack := a["pack"].(map[string]any)
	phrases := pack["phrases"].([]any)
	if a["replace"] != false || pack["id"] != nil || pack["name"] != "常用地址" || pack["license"] != plugins.DefaultLicense || len(phrases) != 2 {
		t.Fatalf("saved %v", a)
	}
	if p := phrases[0].(map[string]any); p["key"] != "dz" || p["text"] != "北京市 海淀区" {
		t.Errorf("first phrase %v", p)
	}
	if p := phrases[1].(map[string]any); p["key"] != "yx" || p["text"] != "me@example.com" {
		t.Errorf("second phrase %v", p)
	}
	// Saved, not yet enabled: the detail says what is left.
	f.app.Find("text:已保存。打开下面的「启用」后，按 Shift+K 再输入编码就能用到这些短语。")
	f.app.Press("plugin-back")
	f.app.WaitFor("text:已保存短语表「常用地址」。", wait)
	f.app.Find("pack-phrase_table-my-1a2b3c4d")
}

func TestBulkAddReadsWordsFromASpreadsheet(t *testing.T) {
	f := start(t, options{})
	f.app.Press("create-button")
	f.app.Press("create-wordbook-button")
	f.app.WaitFor("field-name", wait)
	f.app.Type("field-name", "托福核心")
	f.app.Type("bulk-text", "# 标题\napple\t苹果\nbanana\t/bəˈnɑːnə/\t香蕉")
	f.app.Press("bulk-add")
	f.app.WaitFor("word-row-2", wait)
	f.app.Press("save-button")
	f.app.WaitFor("pack-detail", wait)
	words := f.store.last(t, "authoring_save")["pack"].(map[string]any)["words"].([]any)
	if len(words) != 2 {
		t.Fatalf("words %v", words)
	}
	if w := words[0].(map[string]any); w["word"] != "apple" || w["phonetic"] != nil || w["gloss"] != "苹果" {
		t.Errorf("first word %v", w)
	}
	if w := words[1].(map[string]any); w["phonetic"] != "/bəˈnɑːnə/" {
		t.Errorf("second word %v", w)
	}
}

func TestEditingAPackReplacesItAndLeavingAsksFirst(t *testing.T) {
	id := "my-aaaa0000"
	f := start(t, options{setup: func(s *store) {
		s.packs = []pluginkit.Package{phraseTable(id, "签名短语")}
		s.authored[pluginkit.KindPhraseTable+"/"+id] = plugins.AuthoredPack{Kind: pluginkit.KindPhraseTable, ID: str(id), Name: "签名短语", Version: "1.0.0",
			License: "CC0-1.0", Phrases: []pluginkit.Phrase{{Key: "qm", Text: "张三"}}}
	}})
	f.app.Press("pack-phrase_table-" + id)
	f.app.Press("edit-button")
	f.app.WaitFor("phrase-key-1", wait)
	f.app.Find("text:编辑「签名短语」")
	if f.app.Enabled("save-button") {
		t.Error("an unchanged pack can be saved")
	}
	f.app.Type("phrase-key-1", "X")
	f.app.WaitFor("text:第 1 条短语的编码只能是 1 到 32 个小写字母。", wait)
	f.app.Press("plugin-back")
	f.app.WaitFor("confirm", wait)
	f.app.Press("confirm-cancel")
	f.app.Clear("phrase-key-1")
	f.app.Type("phrase-key-1", "zs")
	f.app.Press("save-button")
	f.app.WaitFor("pack-detail", wait)
	a := f.store.last(t, "authoring_save")
	if a["replace"] != true || a["pack"].(map[string]any)["id"] != id {
		t.Errorf("edit saved %v", a)
	}
}

func TestATouchPageWithoutTriggersMakesNoTables(t *testing.T) {
	f := start(t, options{platform: "android", host: map[string]any{"touch_plugin_packs": true, "symbol_set_packs": true}})
	f.app.Press("create-button")
	f.app.WaitFor("create-symbol_set-button", wait)
	if len(f.app.Query("create-phrase_table")) != 0 || len(f.app.Query("create-command_table")) != 0 {
		t.Error("tables are offered where the keyboard cannot use them")
	}
}
