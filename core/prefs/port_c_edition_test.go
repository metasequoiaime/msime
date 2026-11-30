package prefs

import (
	"os"
	"path/filepath"
	"testing"

	"msime/core/edition"
)

func TestPortCFullEditionDefaults(t *testing.T) {
	// rust: preferences/tests.rs::full_edition_defaults_are_the_defaults
	full := edition.Full()
	portExpectEqual(t, PreferencesForEdition(full), DefaultPreferences(), "完整版默认偏好")
	portExpectEqual(t, PreferencesSnapshotForEdition(full), DefaultPreferencesSnapshot(), "完整版默认快照")
	portExpectEqual(t, TouchKeyboardSchemePreferencesForEdition(preferencesEditionOffers{full}), DefaultTouchKeyboardSchemePreferences(), "完整版触屏方案")
	directory := t.TempDir()
	store := NewPreferencesStoreForEdition(directory, full)
	if !store.Edition().IsFull() {
		t.Error("指定完整版未生效")
	}
	portExpectEqual(t, portLoad(t, store), DefaultPreferencesSnapshot(), "首读完整版")
	if !NewPreferencesStore(directory).Edition().IsFull() {
		t.Error("无记录应为完整版")
	}
}

func TestPortCWubiEditionFirstRun(t *testing.T) {
	// rust: preferences/tests.rs::wubi_edition_first_run_defaults_to_wubi_with_mixed_pinyin_on
	wubi := edition.ByID("wubi")
	defaults := PreferencesForEdition(wubi)
	portExpectEqual(t, defaults.Scheme, InputSchemeWubi, "五笔版方案")
	portExpectEqual(t, defaults.LastChineseScheme, portPointer(ChineseSchemeWubi), "五笔版中文方案")
	if !defaults.WubiMixedPinyin {
		t.Error("五笔版混拼默认应开启")
	}
	portExpectEqual(t, defaults.TouchKeyboardSchemes.Enabled, NewTouchKeyboardSchemeSet(TouchSchemeWubi, TouchSchemeHandwriting), "五笔版触屏方案")
	portExpectEqual(t, defaults.TouchKeyboardSchemes.FirstEnabled(), TouchSchemeWubi, "五笔版首个方案")
	if err := defaults.Validate(); err != nil {
		t.Error(err)
	}
	rest := defaults
	rest.Scheme = InputSchemeQuanpin
	rest.LastChineseScheme = nil
	rest.WubiMixedPinyin = false
	rest.TouchKeyboardSchemes = DefaultTouchKeyboardSchemePreferences()
	portExpectEqual(t, rest, DefaultPreferences(), "其余设置应等于完整版")
	directory := t.TempDir()
	store := NewPreferencesStoreForEdition(directory, wubi)
	portExpectEqual(t, store.Edition().ID, "wubi", "指定五笔版")
	first := portLoad(t, store)
	portExpectEqual(t, first.Revision, uint64(0), "首读修订号")
	portExpectEqual(t, first.Preferences, defaults, "首读偏好")
	tried, ok, err := store.TryLoad()
	if err != nil || !ok {
		t.Fatalf("try load: %v %v", ok, err)
	}
	if !tried.Preferences.WubiMixedPinyin {
		t.Error("try load 混拼默认应开启")
	}
	saved := portSave(t, store, 0, first.Preferences)
	portExpectEqual(t, saved.Revision, uint64(1), "首存修订号")
	portExpectEqual(t, portLoad(t, NewPreferencesStore(directory)), saved, "重新构造后的保存结果")
	off := saved.Preferences
	off.WubiMixedPinyin = false
	portSave(t, store, saved.Revision, off)
	if portLoad(t, store).Preferences.WubiMixedPinyin {
		t.Error("显式关闭混拼未保存")
	}
}

func TestPortCEditionRecord(t *testing.T) {
	// rust: preferences/tests.rs::a_store_built_from_a_directory_follows_the_recorded_edition
	wubi := edition.ByID("wubi")
	directory := t.TempDir()
	store := NewPreferencesStore(directory)
	if !store.Edition().IsFull() {
		t.Error("无记录应为完整版")
	}
	portExpectEqual(t, portLoad(t, store), DefaultPreferencesSnapshot(), "无记录首读")
	if err := wubi.RecordIn(directory); err != nil {
		t.Fatal(err)
	}
	portExpectEqual(t, string(portRead(t, filepath.Join(directory, edition.StateRecordFile))), "wubi\n", "版本记录")
	portExpectEqual(t, store.Edition().ID, "wubi", "已有 store 跟随记录")
	portExpectEqual(t, portLoad(t, store), PreferencesSnapshotForEdition(wubi), "记录的首读偏好")
	portWrite(t, filepath.Join(directory, "preferences.json"), []byte(`{"format_version":1,"revision":4,"preferences":{"scheme":`))
	outcome, err := store.Recover()
	if err != nil {
		t.Fatal(err)
	}
	if !outcome.Recovered {
		t.Fatal("应修复损坏文档")
	}
	portExpectEqual(t, outcome.Snapshot.Preferences, PreferencesForEdition(wubi), "按记录版本修复")
	if !NewPreferencesStoreForEdition(directory, edition.Full()).Edition().IsFull() {
		t.Error("指定版本应优先于记录")
	}
	if err := edition.Full().RecordIn(directory); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(directory, edition.StateRecordFile)); !os.IsNotExist(err) {
		t.Errorf("完整版应删除记录: %v", err)
	}
	if !store.Edition().IsFull() {
		t.Error("删除记录后应为完整版")
	}
	if err := edition.Full().RecordIn(directory); err != nil {
		t.Fatal(err)
	}
	portWrite(t, filepath.Join(directory, edition.StateRecordFile), []byte("future\n"))
	if !store.Edition().IsFull() {
		t.Error("未知记录应按完整版处理")
	}
}

func TestPortCLanguageEditionFirstRun(t *testing.T) {
	// rust: preferences/tests.rs::language_editions_first_run_defaults_to_their_own_scheme
	for _, row := range []struct {
		id     string
		scheme InputScheme
		touch  []TouchKeyboardScheme
	}{{"japanese", InputSchemeJapanese, []TouchKeyboardScheme{TouchSchemeJapaneseNineKey, TouchSchemeJapanese}}, {"vietnamese", InputSchemeVietnamese, []TouchKeyboardScheme{TouchSchemeVietnamese}}, {"tibetan", InputSchemeTibetan, []TouchKeyboardScheme{TouchSchemeTibetan}}} {
		e := edition.ByID(row.id)
		defaults := PreferencesForEdition(e)
		portExpectEqual(t, defaults.Scheme, row.scheme, row.id+" 默认方案")
		if defaults.LastChineseScheme != nil || defaults.WubiMixedPinyin {
			t.Errorf("%s 不应有中文回退或混拼", row.id)
		}
		portExpectEqual(t, defaults.TouchKeyboardSchemes.Enabled, NewTouchKeyboardSchemeSet(row.touch...), row.id+" 触屏方案")
		if defaults.TouchKeyboardSchemes.Selected != nil {
			t.Error("默认选中应为空")
		}
		if err := defaults.Validate(); err != nil {
			t.Error(err)
		}
		rest := defaults
		rest.Scheme = InputSchemeQuanpin
		rest.TouchKeyboardSchemes = DefaultTouchKeyboardSchemePreferences()
		portExpectEqual(t, rest, DefaultPreferences(), row.id+" 其余默认值")
		store := NewPreferencesStoreForEdition(t.TempDir(), e)
		portExpectEqual(t, store.Edition().ID, row.id, "指定语言版本")
		first := portLoad(t, store)
		portExpectEqual(t, first.Revision, uint64(0), "首读修订号")
		portExpectEqual(t, first.Preferences, defaults, "首读偏好")
		saved := portSave(t, store, 0, defaults)
		portExpectEqual(t, saved.Preferences, defaults, "保存语言默认值")
		portExpectEqual(t, portLoad(t, store).Preferences, defaults, "重载语言默认值")
	}
}

func TestPortCPortraitSplitLegacyAndTypes(t *testing.T) {
	// rust: preferences/tests.rs::android_portrait_split_defaults_and_validates_without_changing_legacy_documents
	document := portObject(t, DefaultPreferences())
	delete(document, "touch_keyboard_split_portrait")
	loaded := portMust[Preferences](t, document)
	portExpectEqual(t, portAt(portObject(t, loaded), "touch_keyboard_split_portrait"), false, "旧文档竖屏分离")
	for _, enabled := range []bool{false, true} {
		document["touch_keyboard_split_portrait"] = enabled
		portExpectEqual(t, portAt(portObject(t, portMust[Preferences](t, document)), "touch_keyboard_split_portrait"), enabled, "竖屏分离往返")
	}
	for _, invalid := range []any{"true", 1, nil} {
		document["touch_keyboard_split_portrait"] = invalid
		if _, err := portFrom[Preferences](document); err == nil {
			t.Errorf("竖屏分离接受无效类型 %v", invalid)
		}
	}
}

func TestPortCHarmonySplitDefaultAndStore(t *testing.T) {
	// rust: preferences/tests.rs::harmony_split_keyboard_defaults_off_and_is_not_written
	defaults := DefaultPreferences()
	if defaults.TouchKeyboardSplit {
		t.Error("横屏分离默认应关闭")
	}
	portExpectEqual(t, defaults.TouchKeyboardSplitThreshold, uint16(600), "默认阈值")
	portExpectEqual(t, defaults.TouchKeyboardSplitGap, uint8(25), "默认空隙")
	written := portObject(t, defaults)
	keys := []string{"touch_keyboard_split", "touch_keyboard_split_threshold", "touch_keyboard_split_gap"}
	for _, key := range keys {
		if portHas(written, key) {
			t.Errorf("默认 %s 应省略", key)
		}
	}
	store := portStore(t)
	legacy := portMarshal(t, DefaultPreferencesSnapshot())
	portWrite(t, store.Path(), legacy)
	portExpectEqual(t, portLoad(t, store).Preferences, DefaultPreferences(), "旧文档默认分离")
	portExpectEqual(t, portRead(t, store.Path()), legacy, "读取不改文件")
	revision := portLoad(t, store).Revision
	configured := DefaultPreferences()
	configured.TouchKeyboardSplit = true
	configured.TouchKeyboardSplitThreshold = 720
	configured.TouchKeyboardSplitGap = 35
	revision = portSave(t, store, revision, configured).Revision
	loaded := portLoad(t, store).Preferences
	portExpectEqual(t, loaded, configured, "保存分离设置")
	written = portObject(t, loaded)
	for key, want := range map[string]any{"touch_keyboard_split": true, "touch_keyboard_split_threshold": 720, "touch_keyboard_split_gap": 35} {
		if !portSameJSON(t, written[key], want) {
			t.Errorf("%s 编码不符", key)
		}
	}
	portSave(t, store, revision, DefaultPreferences())
	written = portObject(t, portLoad(t, store).Preferences)
	for _, key := range keys {
		if portHas(written, key) {
			t.Errorf("恢复默认后 %s 应省略", key)
		}
	}
	wrong := portObject(t, DefaultPreferences())
	wrong["touch_keyboard_split"] = "true"
	if _, err := portFrom[Preferences](wrong); err == nil {
		t.Error("字符串横屏分离应拒绝")
	}
}
