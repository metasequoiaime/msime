package account

import (
	"math"

	"msime/core/base/sjson"
	"msime/core/ioskeyboard"
	"msime/core/prefs"
	"msime/core/theme"
)

// 计划只保存文档明确提出的改动；App Group 的设备能力和未同步字段由宿主保留。
type IOSPreferencePlan struct {
	inputScheme              *string
	hasKeyboardLayout        bool
	wubiProfile              *prefs.WubiProfile
	traditionalChineseOutput *bool
	soundEnabled             *bool
	hapticsEnabled           *bool
	hapticStrength           *string
	dictionaryLearning       *bool
	frequencyMode            *prefs.FrequencyMode
	frequencyTriggerCount    *uint8
	frequencyLinearStep      *uint8
	globalTheme              *string
	customThemeBase          *theme.GlobalTheme
	customKeyboardSkin       *prefs.TouchKeyboardSkinDesign
}

type iosSettingsReader struct {
	values map[string]prefs.AccountPreferenceValue
	err    error
}

func (r *iosSettingsReader) string(key string) *string {
	if value, present := r.values[key]; present {
		text, ok := value.Text()
		if !ok {
			r.err = Invalid
			return nil
		}
		return &text
	}
	return nil
}

func (r *iosSettingsReader) boolean(key string) *bool {
	if value, present := r.values[key]; present {
		flag, ok := value.Bool()
		if !ok {
			r.err = Invalid
			return nil
		}
		return &flag
	}
	return nil
}

func (r *iosSettingsReader) byte(key string) *uint8 {
	value, present := r.values[key]
	if !present {
		return nil
	}
	integer, ok := value.Integer()
	if !ok {
		number, ok := value.Number()
		if !ok || math.IsNaN(number) || math.IsInf(number, 0) || math.Trunc(number) != number || number < 0 || number > 255 {
			r.err = Invalid
			return nil
		}
		integer = int64(number)
	}
	if integer < 0 || integer > 255 {
		r.err = Invalid
		return nil
	}
	converted := uint8(integer)
	return &converted
}

func IOSPreferencePlanFromCloud(cloud Preferences) (IOSPreferencePlan, error) {
	if err := ValidatePreferences(cloud); err != nil {
		return IOSPreferencePlan{}, err
	}
	r := iosSettingsReader{values: cloud.Settings}
	plan := IOSPreferencePlan{}
	layout := r.string("platform.ios.keyboard_layout")
	if layout != nil {
		switch *layout {
		case "twenty_six_key", "nine_key", "fourteen_key", "handwriting", "nine_key_shuangpin", "eighteen_key":
		default:
			layout = nil
		}
	}
	nineKeySetting := r.boolean("platform.ios.nine_key")
	nineKey := nineKeySetting != nil && *nineKeySetting
	if layout != nil {
		nineKey = *layout == "nine_key"
	}
	plan.hasKeyboardLayout = layout != nil
	if value := r.string("input.wubi_schema"); value != nil {
		if profile, ok := prefs.ParseWubiProfile(*value); ok {
			plan.wubiProfile = &profile
		}
	}
	if scheme := r.string("input.schema"); scheme != nil {
		native := ""
		switch *scheme {
		case "quanpin":
			native = "quanpin"
			if layout != nil {
				switch *layout {
				case "fourteen_key":
					native = "fourteenKey"
				case "eighteen_key":
					native = "eighteenKey"
				case "nine_key_shuangpin":
					native = "nineKeyShuangpin"
				case "handwriting":
					native = "handwriting"
				}
			}
			if native == "quanpin" && nineKey {
				native = "nineKey"
			}
		case "shuangpin":
			profile := "xiaohe"
			if value := r.string("input.shuangpin_schema"); value != nil {
				profile = *value
			}
			switch profile {
			case "xiaohe":
				native = "shuangpin"
			case "ziranma", "microsoft", "shoudao":
				native = profile
			default:
				return IOSPreferencePlan{}, Invalid
			}
		case "wubi":
			native = "wubi"
		case "japanese":
			if value := r.string("input.japanese_schema"); value != nil && *value != "romaji" {
				return IOSPreferencePlan{}, Invalid
			}
			native = "japanese"
			if nineKey {
				native = "japaneseNineKey"
			}
		case "korean":
			native = "korean"
		}
		if native != "" {
			plan.inputScheme = &native
		}
	}
	if value := r.string("input.character_set"); value != nil {
		switch *value {
		case "simplified":
			flag := false
			plan.traditionalChineseOutput = &flag
		case "traditional":
			flag := true
			plan.traditionalChineseOutput = &flag
		default:
			return IOSPreferencePlan{}, Invalid
		}
	}
	plan.hapticStrength = r.string("platform.ios.haptic_strength")
	if plan.hapticStrength != nil {
		switch *plan.hapticStrength {
		case "light", "medium", "strong", "system":
		default:
			return IOSPreferencePlan{}, Invalid
		}
	}
	plan.globalTheme = r.string("platform.ios.global_theme")
	if plan.globalTheme != nil {
		if _, ok := theme.FromID(*plan.globalTheme); !ok {
			return IOSPreferencePlan{}, Invalid
		}
	}
	if value := r.string("platform.ios.custom_theme_base"); value != nil {
		base, ok := theme.FromID(*value)
		if !ok || !base.IsBase() {
			return IOSPreferencePlan{}, Invalid
		}
		plan.customThemeBase = &base
	}
	if value := r.string("platform.ios.custom_keyboard_skin"); value != nil {
		design, err := prefs.DeserializeTouchKeyboardSkinDesign([]byte(*value))
		if err != nil {
			return IOSPreferencePlan{}, Invalid
		}
		design = design.Normalized()
		plan.customKeyboardSkin = &design
	}
	if value := r.string("input.frequency_mode"); value != nil {
		mode, ok := prefs.ParseFrequencyMode(*value)
		if !ok {
			return IOSPreferencePlan{}, Invalid
		}
		plan.frequencyMode = &mode
	}
	plan.frequencyTriggerCount = r.byte("input.frequency_trigger_count")
	plan.frequencyLinearStep = r.byte("input.frequency_linear_step")
	plan.soundEnabled = r.boolean("platform.ios.sound_enabled")
	plan.hapticsEnabled = r.boolean("platform.ios.haptics_enabled")
	plan.dictionaryLearning = r.boolean("platform.ios.dictionary_learning")
	if r.err != nil {
		return IOSPreferencePlan{}, r.err
	}
	return plan, nil
}

func (p IOSPreferencePlan) RequestedNative(current ioskeyboard.Preferences) (ioskeyboard.Preferences, error) {
	if !current.IsValid() {
		return ioskeyboard.Preferences{}, Storage
	}
	requested := current.Clone()
	keepsLayout := !p.hasKeyboardLayout && p.inputScheme != nil && *p.inputScheme == "quanpin" && (current.InputScheme == "fourteenKey" || current.InputScheme == "eighteenKey")
	if p.inputScheme != nil && !keepsLayout && !iosUnsyncedScheme(current.InputScheme) {
		requested.InputScheme = *p.inputScheme
	}
	if p.traditionalChineseOutput != nil {
		requested.TraditionalChineseOutput = *p.traditionalChineseOutput
	}
	if p.soundEnabled != nil {
		requested.SoundEnabled = *p.soundEnabled
	}
	if p.hapticsEnabled != nil {
		requested.HapticsEnabled = *p.hapticsEnabled
	}
	if p.hapticStrength != nil {
		requested.HapticStrength = *p.hapticStrength
	}
	if p.dictionaryLearning != nil {
		requested.DictionaryLearning = *p.dictionaryLearning
	}
	if p.globalTheme != nil {
		requested.GlobalTheme = *p.globalTheme
	}
	if p.customKeyboardSkin != nil {
		data, err := sjson.Marshal(p.customKeyboardSkin)
		if err != nil {
			return ioskeyboard.Preferences{}, Invalid
		}
		value := string(data)
		requested.CustomKeyboardSkin = &value
	}
	if !requested.IsValid() {
		return ioskeyboard.Preferences{}, Invalid
	}
	return requested, nil
}

// native 是宿主实际保存的结果。沿用原契约：失败前可能已改写共享偏好，由调用方负责两阶段回滚。
func (p IOSPreferencePlan) ApplyShared(native ioskeyboard.Preferences, shared *prefs.Preferences) error {
	if !native.IsValid() {
		return Storage
	}
	if p.inputScheme != nil {
		if !selectIOSTouchScheme(shared, native.InputScheme) {
			return Invalid
		}
	}
	if p.wubiProfile != nil {
		if _, ok := AccountWubiSchema(shared.WubiProfile); ok {
			shared.WubiProfile = *p.wubiProfile
		}
	}
	if p.traditionalChineseOutput != nil {
		shared.TraditionalChineseOutput = native.TraditionalChineseOutput
	}
	if p.dictionaryLearning != nil {
		shared.Learning = native.DictionaryLearning
	}
	if p.globalTheme != nil {
		global, ok := theme.FromID(native.GlobalTheme)
		if !ok {
			return Invalid
		}
		shared.GlobalTheme = global
	}
	if p.customThemeBase != nil {
		shared.CustomTheme.Base = *p.customThemeBase
	}
	if p.customKeyboardSkin != nil {
		design := p.customKeyboardSkin.Clone()
		shared.CustomTheme.Keyboard = &design
	}
	if p.frequencyMode != nil {
		shared.Frequency.Mode = *p.frequencyMode
	}
	if p.frequencyTriggerCount != nil {
		shared.Frequency.TriggerCount = *p.frequencyTriggerCount
	}
	if p.frequencyLinearStep != nil {
		shared.Frequency.LinearStep = *p.frequencyLinearStep
	}
	if shared.Validate() != nil {
		return Invalid
	}
	return nil
}
