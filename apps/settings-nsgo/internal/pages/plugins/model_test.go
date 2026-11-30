package plugins_test

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/pages/plugins"
	"msime/settings-nsgo/internal/pages/plugins/pluginkit"
)

func defaults() plugins.Prefs {
	return plugins.Prefs{KeySoundMode: "keys", KeySoundPack: plugins.DefaultSoundPack, MelodyPack: plugins.DefaultMelodyPack, EffectStyle: "off"}
}

func TestRemovingAPackResetsWhatNamedIt(t *testing.T) {
	p := defaults()
	p.KeySoundPack, p.MelodyPack = "clack", "clack"
	p.PluginOrder = []string{"sound/clack", "music/lofi"}
	p.MusicEnabled, p.MusicPack = true, "lofi"
	p.HelpcodeQuanpin = "zrm"
	got := plugins.WithoutRemovedPack(p, pluginkit.KindSound, "clack")
	if got.KeySoundPack != plugins.DefaultSoundPack || got.MelodyPack != plugins.DefaultMelodyPack || !slices.Equal(got.PluginOrder, []string{"music/lofi"}) {
		t.Errorf("after removing a sound pack: %+v", got)
	}
	got = plugins.WithoutRemovedPack(p, pluginkit.KindMusic, "lofi")
	if got.MusicEnabled || got.MusicPack != "" {
		t.Errorf("after removing the music pack: %+v", got)
	}
	got = plugins.WithoutRemovedPack(p, pluginkit.KindHelpcode, "zrm")
	if got.HelpcodeQuanpin != "" {
		t.Errorf("after removing the helpcode pack: %+v", got)
	}
}

func TestSelectingAPackTurnsOnWhatPlaysIt(t *testing.T) {
	got := plugins.WithPackSelected(defaults(), pluginkit.Package{Kind: pluginkit.KindSound, ID: "song", Mode: "sequence"})
	if !got.KeySoundEnabled || got.KeySoundMode != "melody" || got.MelodyPack != "song" {
		t.Errorf("a melody: %+v", got)
	}
	got = plugins.WithPackSelected(got, pluginkit.Package{Kind: pluginkit.KindCommandTable, ID: "t"})
	got = plugins.WithPackSelected(got, pluginkit.Package{Kind: pluginkit.KindCommandTable, ID: "t"})
	if !slices.Equal(got.CommandTables, []string{"t"}) {
		t.Errorf("tables %v", got.CommandTables)
	}
}

func TestReorderMovesWithinTheWholeOrder(t *testing.T) {
	packs := []pluginkit.Package{{Kind: "phrase_table", ID: "a"}, {Kind: "sound", ID: "x"}, {Kind: "phrase_table", ID: "b"}, {Kind: "phrase_table", ID: "c"}}
	p := defaults()
	p.PluginOrder = []string{"gone/z", "phrase_table/c", "phrase_table/c"}
	if got := plugins.OrderedKeys(packs, p.PluginOrder); !slices.Equal(got, []string{"phrase_table/c", "phrase_table/a", "sound/x", "phrase_table/b"}) {
		t.Errorf("ordered %v", got)
	}
	next, ok := plugins.Reorder(p, packs, "phrase_table/c", "phrase_table/b")
	if !ok || !slices.Equal(next.PluginOrder, []string{"phrase_table/a", "sound/x", "phrase_table/b", "phrase_table/c"}) {
		t.Errorf("reordered %v", next.PluginOrder)
	}
}

func TestMissingSelectionsTellAGonePackFromAWrongMode(t *testing.T) {
	packs := []pluginkit.Package{{Kind: pluginkit.KindSound, ID: "tune", Mode: "sequence"}}
	p := defaults()
	p.KeySoundPack = "tune"
	p.CommandTables = []string{"gone"}
	kinds := map[string]bool{pluginkit.KindSound: true, pluginkit.KindCommandTable: true}
	got := plugins.MissingSelections(p, packs, kinds, true)
	if len(got) != 3 {
		t.Fatalf("missing %+v", got)
	}
	if got[0].ID != "tune" || !got[0].Mismatched || got[1].ID != plugins.DefaultMelodyPack || got[2].ID != "gone" || got[2].Mismatched {
		t.Errorf("missing %+v", got)
	}
	if dropped := got[0].Dropped(p); dropped.KeySoundPack != plugins.DefaultSoundPack {
		t.Errorf("dropping the mismatched key pack: %+v", dropped)
	}
	// A touch keyboard never plays a melody.
	if got := plugins.MissingSelections(p, packs, kinds, false); len(got) != 2 {
		t.Errorf("touch missing %+v", got)
	}
}

// inScope runs fn with a zh-Hans scope, for the messages.
func inScope(t *testing.T, fn func(cx *core.Scope)) {
	t.Helper()
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		fn(cx)
		return core.View{}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans"}))
}

func TestDraftsAreCheckedAsTheHostChecksThem(t *testing.T) {
	inScope(t, func(cx *core.Scope) {
		d := plugins.EmptyDraft(pluginkit.KindCommandTable)
		if got := d.Issue(cx); got != "请给插件起个名字。" {
			t.Errorf("unnamed: %q", got)
		}
		d.Name = "日期"
		d.Commands = []pluginkit.Command{{Trigger: "rq", Title: "今天", Template: "{date:%Y年} {month}"}}
		if got := d.Issue(cx); got != "第 1 条指令的花括号里只能写 {date}、{time} 或 {weekday}。" {
			t.Errorf("bad placeholder: %q", got)
		}
		d.Commands[0].Template = "{date:%Y年} {weekday}"
		if got := d.Issue(cx); got != "" {
			t.Errorf("valid: %q", got)
		}
		d.License = "MIT License!"
		if got := d.Issue(cx); got != "许可证只能写 SPDX 许可证代码，例如 CC0-1.0、CC-BY-4.0。" {
			t.Errorf("license: %q", got)
		}
		w := plugins.EmptyDraft(pluginkit.KindWordbook)
		w.Name = "词书"
		w.Words = []plugins.DraftWord{{Word: "#tag", Gloss: "x"}}
		if got := w.Issue(cx); got != "第 1 个单词不能以 # 开头。" {
			t.Errorf("hash word: %q", got)
		}
		g := plugins.EmptyDraft(pluginkit.KindSymbolSet)
		g.Name = "箭头"
		g.Groups = []plugins.DraftGroup{{Tab: "symbols", Title: "箭头", Items: "→\n←\n→"}}
		if got := g.Issue(cx); got != "第 1 组里「→」重复了。" {
			t.Errorf("duplicate symbol: %q", got)
		}
		// Blank rows are no problem and are not saved.
		ph := plugins.EmptyDraft(pluginkit.KindPhraseTable)
		ph.Name = " 地址 "
		ph.Phrases = []pluginkit.Phrase{{Key: "dz", Text: " 北京 "}, {}}
		if got := ph.Issue(cx); got != "" {
			t.Errorf("blank row: %q", got)
		}
		pack := ph.Pack()
		if pack.Name != "地址" || len(pack.Phrases) != 1 || pack.Phrases[0].Text != "北京" || pack.Author != nil {
			t.Errorf("packed %+v", pack)
		}
		rows, issue := plugins.ParseWordLines(cx, "a\tb\tc\td")
		if issue == "" || len(rows) != 0 {
			t.Errorf("four columns: %v %q", rows, issue)
		}
		if got := plugins.MentionIssue(cx, []plugins.Mention{{Text: "王五", Key: "wang wu"}}); got != "第 1 行的拼音只能是小写字母，音节之间用 ' 分隔，例如 zhang'san。" {
			t.Errorf("mention key: %q", got)
		}
	})
}
