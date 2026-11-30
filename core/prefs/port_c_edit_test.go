package prefs

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"msime/core/base/sjson"
	"msime/core/theme"
)

func TestPortCTextEditStrictSaveTolerantRead(t *testing.T) {
	// rust: preferences/tests.rs::text_edit_button_order_is_strict_on_save_and_tolerant_on_read
	store := portStore(t)
	for _, order := range []TextEditButtonOrder{{}, {TextEditCopy, TextEditCopy, TextEditCopy, TextEditCopy, TextEditCopy, TextEditCopy, TextEditCopy, TextEditCopy}, DefaultTextEditButtonOrder()[:6]} {
		p := DefaultPreferences()
		p.TouchTextEditButtonOrder = order
		_, err := store.Save(0, p)
		portKind(t, err, PreferencesInvalidTextEditButtonOrder, "无效排列不保存")
		portExpectEqual(t, portLoad(t, store).Revision, uint64(0), "无效排列不改修订号")
	}
	unknown := portObject(t, DefaultPreferences())
	unknown["touch_text_edit_button_order"].([]any)[7] = "return"
	read := portMust[Preferences](t, unknown)
	portExpectEqual(t, read.TouchTextEditButtonOrder, DefaultTextEditButtonOrder(), "未知动作读取时补默认")
	if err := read.Validate(); err != nil {
		t.Error(err)
	}
	_, err := PreferencesFromSubmission(unknown)
	portKind(t, err, PreferencesJSON, "提交未知动作应拒绝")
	for _, order := range [][]string{{"copy", "copy", "paste", "select_all", "cut", "space", "number_pad", "delete"}, {"copy", "paste", "select_all", "cut", "space", "number_pad", "delete"}, {}} {
		submitted := portObject(t, DefaultPreferences())
		submitted["touch_text_edit_button_order"] = portTree(t, order)
		_, err := PreferencesFromSubmission(submitted)
		portKind(t, err, PreferencesInvalidTextEditButtonOrder, "提交重复或缺失动作应拒绝")
	}
}

func TestPortCTextEditDefaultDiskOmission(t *testing.T) {
	// rust: preferences/tests.rs::a_default_text_edit_order_is_left_out_of_the_file
	store := portStore(t)
	saved := portSave(t, store, 0, DefaultPreferences())
	if portHas(portDisk(t, store), "preferences", "touch_text_edit_button_order") {
		t.Error("默认排列在文件中应省略")
	}
	portExpectEqual(t, portLoad(t, store), saved, "默认排列重载")
	if !portSameJSON(t, portAt(portObject(t, saved), "preferences", "touch_text_edit_button_order"), DefaultTextEditButtonOrder()) {
		t.Error("宿主快照仍须含完整排列")
	}
	customized := saved.Preferences
	customized.TouchTextEditButtonOrder = slices.Clone(customized.TouchTextEditButtonOrder)
	slices.Reverse(customized.TouchTextEditButtonOrder)
	saved = portSave(t, store, saved.Revision, customized)
	if !portSameJSON(t, portAt(portDisk(t, store), "preferences", "touch_text_edit_button_order"), customized.TouchTextEditButtonOrder) {
		t.Error("自定义排列应写入文件")
	}
	portExpectEqual(t, portLoad(t, store), saved, "自定义排列重载")
	for _, release := range []string{"android-v0.6.0", "harmony-v0.3.0-beta", "ios-v0.52.0", "linux-v0.14.0", "macos-v0.55.0", "windows7-v0.3.0"} {
		bytes := portRead(t, filepath.Join("../../crates/client-core/tests/fixtures/released-preferences", release+".json"))
		portWrite(t, store.Path(), bytes)
		loaded := portLoad(t, store)
		changed := loaded.Preferences
		changed.CandidatePageSize = 7
		portSave(t, store, loaded.Revision, changed)
		if portHas(portDisk(t, store), "preferences", "touch_text_edit_button_order") {
			t.Errorf("%s 默认排列应从文件省略", release)
		}
	}
}

func TestPortCAndroidSkinSlots(t *testing.T) {
	// rust: preferences/tests.rs::android_keyboard_skin_slots_round_trip_without_changing_legacy_theme
	p := DefaultPreferences()
	p.GlobalTheme = theme.Night
	p.AndroidKeyboardSkinLight = portPointer("theme:paper")
	p.AndroidKeyboardSkinDark = portPointer("design:synthetic-night")
	if err := p.Validate(); err != nil {
		t.Error(err)
	}
	decoded := portRoundTrip(t, p)
	portExpectEqual(t, decoded.AndroidKeyboardSkinLight, portPointer("theme:paper"), "浅色皮肤")
	portExpectEqual(t, decoded.AndroidKeyboardSkinDark, portPointer("design:synthetic-night"), "深色皮肤")
	portExpectEqual(t, decoded.GlobalTheme, theme.Night, "原主题不变")
	legacy := portObject(t, p)
	delete(legacy, "android_keyboard_skin_light")
	delete(legacy, "android_keyboard_skin_dark")
	decoded = portMust[Preferences](t, legacy)
	if decoded.AndroidKeyboardSkinLight != nil || decoded.AndroidKeyboardSkinDark != nil {
		t.Error("旧文档皮肤槽应为空")
	}
	for _, invalid := range []string{"design:invalid\nvalue", "theme:native", "design:" + strings.Repeat("x", 129)} {
		p.AndroidKeyboardSkinDark = &invalid
		if p.Validate() == nil {
			t.Error("无效皮肤槽应拒绝")
		}
	}
}

func TestPortCTextEditBeforeSelectLine(t *testing.T) {
	// rust: preferences/tests.rs::text_edit_button_order_saved_before_select_line_still_loads
	store := portStore(t)
	document := map[string]any{"format_version": 1, "revision": 3, "preferences": portObject(t, DefaultPreferences())}
	portSection(t, document, "preferences")["touch_text_edit_button_order"] = []string{"delete", "copy", "paste", "select_all", "cut", "space", "number_pad"}
	portWrite(t, store.Path(), portMarshal(t, document))
	snapshot := portLoad(t, store)
	portExpectEqual(t, snapshot.Revision, uint64(3), "旧文档修订号")
	portExpectEqual(t, snapshot.Preferences.TouchTextEditButtonOrder, TextEditButtonOrder{TextEditDelete, TextEditCopy, TextEditPaste, TextEditSelectAll, TextEditCut, TextEditSpace, TextEditNumberPad, TextEditSelectLine}, "追加选择行")
	portSection(t, document, "preferences")["touch_text_edit_button_order"] = []string{"copy", "copy", "paste", "select_all", "cut", "space", "number_pad", "delete"}
	portWrite(t, store.Path(), portMarshal(t, document))
	portExpectEqual(t, portLoad(t, store).Preferences.TouchTextEditButtonOrder, DefaultTextEditButtonOrder(), "重复动作只留首次")
}

func TestPortCTextEditAnyList(t *testing.T) {
	// rust: preferences/tests.rs::text_edit_button_order_reads_any_list_it_is_given
	store := portStore(t)
	for _, row := range []struct {
		stored   any
		expected TextEditButtonOrder
	}{
		{[]string{"delete", "copy", "paste", "select_all", "cut", "space", "number_pad"}, TextEditButtonOrder{TextEditDelete, TextEditCopy, TextEditPaste, TextEditSelectAll, TextEditCut, TextEditSpace, TextEditNumberPad, TextEditSelectLine}},
		{[]string{"select_line", "delete", "copy", "paste", "select_all", "cut", "space", "number_pad"}, TextEditButtonOrder{TextEditSelectLine, TextEditDelete, TextEditCopy, TextEditPaste, TextEditSelectAll, TextEditCut, TextEditSpace, TextEditNumberPad}},
		{[]string{"paste", "select_word", "copy", "select_all", "cut", "space", "number_pad", "delete", "select_line"}, TextEditButtonOrder{TextEditPaste, TextEditCopy, TextEditSelectAll, TextEditCut, TextEditSpace, TextEditNumberPad, TextEditDelete, TextEditSelectLine}},
		{[]string{"cut", "copy", "cut", "cut"}, TextEditButtonOrder{TextEditCut, TextEditCopy, TextEditPaste, TextEditSelectAll, TextEditSpace, TextEditNumberPad, TextEditDelete, TextEditSelectLine}},
		{[]string{}, DefaultTextEditButtonOrder()},
		{[]any{7, nil, map[string]any{"copy": true}, "delete"}, TextEditButtonOrder{TextEditDelete, TextEditCopy, TextEditPaste, TextEditSelectAll, TextEditCut, TextEditSpace, TextEditNumberPad, TextEditSelectLine}},
	} {
		p := portObject(t, DefaultPreferences())
		p["touch_text_edit_button_order"] = row.stored
		bytes := portCWriteDocument(t, store, p)
		loaded := portLoad(t, store)
		portExpectEqual(t, loaded.Preferences.TouchTextEditButtonOrder, row.expected, "列表兼容读取")
		if err := loaded.Preferences.Validate(); err != nil {
			t.Error(err)
		}
		portExpectEqual(t, portRead(t, store.Path()), bytes, "读取不改文件")
	}
	p := portObject(t, DefaultPreferences())
	p["touch_text_edit_button_order"] = "copy"
	portCWriteDocument(t, store, p)
	_, err := store.Load()
	portKind(t, err, PreferencesJSON, "非数组读取应失败")
	run, err := store.LoadForRuntime()
	if err != nil {
		t.Fatal(err)
	}
	if run.LoadError == nil {
		t.Error("运行时须报告读取错误")
	}
	portExpectEqual(t, run.Snapshot.Preferences.TouchTextEditButtonOrder, DefaultTextEditButtonOrder(), "运行时回退默认排列")
}

func portCWriteDocument(t *testing.T, store *PreferencesStore, preferences any) []byte {
	t.Helper()
	bytes, err := sjson.MarshalPretty(map[string]any{"format_version": 1, "revision": 5, "preferences": preferences})
	if err != nil {
		t.Fatal(err)
	}
	portWrite(t, store.Path(), bytes)
	return bytes
}
