package prefs

import (
	"bytes"
	"math"
	"testing"

	"msime/core/theme"
)

func TestPortDStoreSignedZeroNoOp(t *testing.T) {
	// Rust 的 save_locked 在 preferences.rs:5021 用 PartialEq 判断免写；合法的 f64 正负零相等，必须返回原快照并保留原文件。
	for _, field := range []struct {
		name string
		set  func(*TouchKeyboardSkinDesign, float64)
		get  func(TouchKeyboardSkinDesign) float64
	}{
		{"shadow", func(d *TouchKeyboardSkinDesign, v float64) { d.Shadow = v }, func(d TouchKeyboardSkinDesign) float64 { return d.Shadow }},
		{"pattern_opacity", func(d *TouchKeyboardSkinDesign, v float64) { d.PatternOpacity = &v }, func(d TouchKeyboardSkinDesign) float64 { return *d.PatternOpacity }},
	} {
		for _, negative := range []bool{false, true} {
			name := field.name + "/positive_to_negative"
			if negative {
				name = field.name + "/negative_to_positive"
			}
			t.Run(name, func(t *testing.T) {
				store := NewPreferencesStore(t.TempDir())
				p := DefaultPreferences()
				p.GlobalTheme = theme.Custom
				design := DefaultTouchKeyboardSkinDesign()
				initial := 0.0
				if negative {
					initial = math.Copysign(0, -1)
				}
				field.set(&design, initial)
				p.CustomTheme.Keyboard = &design
				if err := p.Validate(); err != nil {
					t.Fatalf("原始零值必须合法: %v", err)
				}
				first := storeTestSave(t, store, 0, p)
				before := storeTestRead(t, store.Path())
				requested := first.Preferences
				changed := *requested.CustomTheme.Keyboard
				opposite := math.Copysign(0, -1)
				if negative {
					opposite = 0
				}
				field.set(&changed, opposite)
				requested.CustomTheme.Keyboard = &changed
				if err := requested.Validate(); err != nil {
					t.Fatalf("相反符号的零值必须合法: %v", err)
				}
				if bytes.Equal(storeTestCompact(t, first.Preferences), storeTestCompact(t, requested)) {
					t.Fatal("测试必须形成不同编码的等值正负零")
				}
				again := storeTestSave(t, store, first.Revision, requested)
				if again.Revision != first.Revision {
					t.Errorf("等值零触发写入: revision %d -> %d", first.Revision, again.Revision)
				}
				if again.Preferences.CustomTheme.Keyboard == nil {
					t.Fatal("免写返回丢失键盘设计")
				}
				if math.Signbit(field.get(*again.Preferences.CustomTheme.Keyboard)) != negative {
					t.Error("免写应返回磁盘原快照的零符号")
				}
				if !bytes.Equal(storeTestRead(t, store.Path()), before) {
					t.Error("等值零改写了原文件")
				}
				_, err := store.Save(0, requested)
				storeTestKind(t, err, PreferencesConflict, "免写仍须检查过期修订号")
			})
		}
	}
}

func TestPortDStoreEqualityKeepsShapesAndIntegers(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(*Preferences, *Preferences)
		equal  bool
	}{
		{"nil_empty_list", func(a, b *Preferences) { a.VimModeApps = nil; b.VimModeApps = []string{} }, true},
		{"nil_empty_map", func(a, b *Preferences) {
			a.AppInputModeRules = nil
			b.AppInputModeRules = map[string]AppInputModeRule{}
		}, true},
		{"option_none_some_zero", func(a, b *Preferences) {
			zero := uint8(0)
			a.CandidateCornerRadius = nil
			b.CandidateCornerRadius = &zero
		}, false},
		{"option_none_some_false", func(a, b *Preferences) { off := false; a.LocalModes.Chaizi = nil; b.LocalModes.Chaizi = &off }, false},
		{"ordered_list", func(a, b *Preferences) {
			a.VimModeApps = []string{"code.exe", "term.exe"}
			b.VimModeApps = []string{"term.exe", "code.exe"}
		}, false},
		// 比较函数不负责校验取值范围；用超出 f64 连续整数区间的 u64 守住精确比较，不能为了比较而把所有数读成浮点数。
		{"exact_unsigned_integer", func(a, b *Preferences) {
			a.CloudCandidateProvider.TimeoutMS = 1 << 53
			b.CloudCandidateProvider.TimeoutMS = 1<<53 + 1
		}, false},
		{"maximum_unsigned_integer", func(a, b *Preferences) {
			a.CloudCandidateProvider.TimeoutMS = math.MaxUint64
			b.CloudCandidateProvider.TimeoutMS = math.MaxUint64 - 1
		}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			a, b := DefaultPreferences(), DefaultPreferences()
			c.change(&a, &b)
			got, err := storeSamePreferences(a, b)
			if err != nil {
				t.Fatal(err)
			}
			if got != c.equal {
				t.Errorf("等值判断=%v，期望%v", got, c.equal)
			}
		})
	}
}
