package account

import (
	"math"
	"slices"

	"msime/core/base/serde"
	"msime/core/prefs"
)

const AndroidCustomKeyboardSkinsKey = "platform.android.custom_keyboard_skins"
const MaxCustomKeyboardSkinsBytes = 786_432

var AndroidFeedbackKeys = [3]string{"platform.android.sound_enabled", "platform.android.haptics_enabled", "platform.android.haptic_strength"}

type HostKeyboardFeedback struct {
	_              serde.Serde `serde:"HostKeyboardFeedback"`
	SoundEnabled   bool        `serde:"soundEnabled" json:"soundEnabled"`
	HapticsEnabled bool        `serde:"hapticsEnabled" json:"hapticsEnabled"`
	HapticStrength string      `serde:"hapticStrength" json:"hapticStrength"`
}

type androidLocalSetting struct {
	key                    string
	choices                []string
	minimum, maximum, step int64
}

var androidLocalSettings = [...]androidLocalSetting{
	{key: "general.app_theme", choices: []string{"siji", "chunya", "xiayin", "qiushan", "dongxue"}},
	{key: "platform.android.one_handed", choices: []string{"off", "left", "right"}},
	{key: "platform.android.split_keyboard"},
	{key: "platform.android.key_popup"},
	{key: "platform.android.swipe_down_symbols"},
	{key: "platform.android.swipe_symbols_direction", choices: []string{"down", "up"}},
	{key: "platform.android.letter_corner_hints"},
	{key: "platform.android.space_cursor"},
	{key: "platform.android.space_voice"},
	{key: "platform.android.key_animation", choices: []string{"none", "bounce", "ripple", "glow", "lift"}},
	{key: "platform.android.toolbar_phrase"},
	{key: "platform.android.toolbar_scheme"},
	{key: "platform.android.toolbar_hidden"},
	{key: "platform.android.handwriting_mode", choices: []string{"single", "overlap", "line"}},
	{key: "platform.android.handwriting_delay_ms", minimum: 200, maximum: 1500, step: 100},
	{key: "platform.android.handwriting_show_pinyin"},
	{key: "platform.android.handwriting_stroke_color", choices: []string{"follow_skin", "black", "white", "blue"}},
	{key: "platform.android.handwriting_stroke_width", minimum: 1, maximum: 8, step: 1},
	{key: "platform.android.voice_offline_fallback"},
}

func (s androidLocalSetting) schemaType() string {
	if s.choices != nil {
		return "string"
	}
	if s.step != 0 {
		return "integer"
	}
	return "boolean"
}

func (s androidLocalSetting) accept(value prefs.AccountPreferenceValue) (prefs.AccountPreferenceValue, bool) {
	if s.choices != nil {
		text, ok := value.Text()
		return value, ok && slices.Contains(s.choices, text)
	}
	if s.step == 0 {
		_, ok := value.Bool()
		return value, ok
	}
	integer, ok := value.Integer()
	if !ok {
		number, isNumber := value.Number()
		if !isNumber || math.IsNaN(number) || math.IsInf(number, 0) || math.Trunc(number) != number || number < float64(s.minimum) || number > float64(s.maximum) {
			return prefs.AccountPreferenceValue{}, false
		}
		integer = int64(number)
	}
	return prefs.AccountInteger(integer), integer >= s.minimum && integer <= s.maximum && (integer-s.minimum)%s.step == 0
}

// 仅导出白名单内且取值有效的宿主设置；隐私、凭据和开发选项不在白名单内。
func InsertAndroidLocalSettings(settings, local map[string]prefs.AccountPreferenceValue) []string {
	rejected := []string{}
	for key, value := range local {
		accepted := false
		for _, setting := range androidLocalSettings {
			if setting.key == key {
				if normalized, ok := setting.accept(value); ok {
					settings[key] = normalized
					accepted = true
				}
				break
			}
		}
		if !accepted {
			rejected = append(rejected, key)
		}
	}
	slices.Sort(rejected)
	return rejected
}

// skipped 沿用原函数的字段表顺序，宿主合并全部跳过键后再统一排序。
func AndroidLocalSettings(cloud Preferences, schema PreferenceSchema) (map[string]prefs.AccountPreferenceValue, []string, error) {
	accepted := make(map[string]prefs.AccountPreferenceValue)
	skipped := []string{}
	a := settingsApplier{schema: schema}
	for _, setting := range androidLocalSettings {
		value, present := cloud.Settings[setting.key]
		if !present {
			continue
		}
		if !a.supports(setting.key, setting.schemaType()) {
			if a.err != nil {
				return nil, nil, a.err
			}
			continue
		}
		if normalized, ok := setting.accept(value); ok {
			accepted[setting.key] = normalized
		} else {
			skipped = append(skipped, setting.key)
		}
	}
	return accepted, skipped, nil
}

func ValidCustomKeyboardSkins(value string) bool {
	if len(value) > MaxCustomKeyboardSkinsBytes {
		return false
	}
	document, err := serde.ParseValue([]byte(value))
	if err != nil {
		return false
	}
	_, array := document.([]any)
	return array
}

func InsertCustomKeyboardSkins(settings map[string]prefs.AccountPreferenceValue, library string) bool {
	if !ValidCustomKeyboardSkins(library) {
		return false
	}
	settings[AndroidCustomKeyboardSkinsKey] = prefs.AccountString(library)
	return true
}

// 返回值依次表示有效皮肤库、是否跳过该键、错误；缺字段时返回 nil、false、nil。
func CustomKeyboardSkins(cloud Preferences, schema PreferenceSchema) (*string, bool, error) {
	value, ok := cloud.Settings[AndroidCustomKeyboardSkinsKey].Text()
	if !ok {
		return nil, false, nil
	}
	a := settingsApplier{schema: schema}
	if !a.supports(AndroidCustomKeyboardSkinsKey, "string") {
		return nil, false, a.err
	}
	if !ValidCustomKeyboardSkins(value) {
		return nil, true, nil
	}
	return &value, false, nil
}

func NeedsHostFeedback(cloud Preferences, schema PreferenceSchema) bool {
	for _, key := range AndroidFeedbackKeys {
		_, inDocument := cloud.Settings[key]
		_, inSchema := schema.Fields[key]
		if inDocument && inSchema {
			return true
		}
	}
	return false
}
