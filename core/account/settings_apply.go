package account

import (
	"math"
	"slices"
	"strings"

	"msime/core/base/serde"
	"msime/core/base/text"
	"msime/core/prefs"
)

type DesktopSettingsApplied struct {
	Preferences prefs.Preferences
	Skipped     []string
}

// 逐键先验证整个候选偏好，再接受该键；不改调用方的偏好、云端文档或字段表。
type settingsApplier struct {
	values      map[string]prefs.AccountPreferenceValue
	schema      PreferenceSchema
	preferences prefs.Preferences
	skipped     []string
	err         error
}

func validateCloudSettings(cloud Preferences, schema PreferenceSchema) error {
	if err := ValidatePreferences(cloud); err != nil {
		return err
	}
	for key, value := range cloud.Settings {
		if field, ok := schema.Fields[key]; ok && field.ValueType != value.Kind().String() && !(field.ValueType == "number" && value.Kind() == prefs.AccountPreferenceInteger) {
			return Invalid
		}
	}
	return nil
}

func (a *settingsApplier) supports(key, expected string) bool {
	if a.err != nil {
		return false
	}
	field, ok := a.schema.Fields[key]
	if !ok {
		return false
	}
	if field.ValueType == expected || (expected == "integer" || expected == "number") && (field.ValueType == "integer" || field.ValueType == "number") {
		return true
	}
	a.err = Invalid
	return false
}

func (a *settingsApplier) set(key string, change func(*prefs.Preferences) bool) {
	next := a.preferences
	if change(&next) && next.Validate() == nil {
		a.preferences = next
	} else {
		a.skipped = append(a.skipped, key)
	}
}

func (a *settingsApplier) string(key string, change func(*prefs.Preferences, string) bool) {
	if value, ok := a.values[key].Text(); ok && a.supports(key, "string") {
		a.set(key, func(p *prefs.Preferences) bool { return change(p, value) })
	}
}

func (a *settingsApplier) boolean(key string, change func(*prefs.Preferences, bool)) {
	if value, ok := a.values[key]; ok {
		if boolean, ok := value.Bool(); ok && a.supports(key, "boolean") {
			a.set(key, func(p *prefs.Preferences) bool { change(p, boolean); return true })
		}
	}
}

func (a *settingsApplier) integer(key string, change func(*prefs.Preferences, int64) bool) {
	value, present := a.values[key]
	if !present {
		return
	}
	integer, isInteger := value.Integer()
	if !isInteger {
		number, ok := value.Number()
		if !ok || math.IsNaN(number) || math.IsInf(number, 0) {
			return
		}
		if !a.supports(key, "integer") {
			return
		}
		if math.Trunc(number) != number {
			a.skipped = append(a.skipped, key)
			return
		}
		// Rust 的浮点到整数转换在边界饱和，不能依赖 Go 越界转换的目标架构行为。
		switch {
		case number >= float64(math.MaxInt64):
			integer = math.MaxInt64
		case number <= float64(math.MinInt64):
			integer = math.MinInt64
		default:
			integer = int64(number)
		}
	} else if !a.supports(key, "integer") {
		return
	}
	a.set(key, func(p *prefs.Preferences) bool { return change(p, integer) })
}

func ApplyDesktopSettings(local prefs.Preferences, cloud Preferences, schema PreferenceSchema) (DesktopSettingsApplied, error) {
	return ApplyDesktopSettingsFor(CurrentDesktopHost(), local, cloud, schema)
}

func ApplyDesktopSettingsFor(host DesktopHost, local prefs.Preferences, cloud Preferences, schema PreferenceSchema) (DesktopSettingsApplied, error) {
	if err := validateCloudSettings(cloud, schema); err != nil {
		return DesktopSettingsApplied{}, err
	}
	a := settingsApplier{values: cloud.Settings, schema: schema, preferences: local, skipped: []string{}}
	applyInputSettings(&a)
	a.string("plugins.plugin_order", func(p *prefs.Preferences, value string) bool {
		var order []string
		if serde.Parse([]byte(value), &order) != nil || len(order) > 256 {
			return false
		}
		for index, key := range order {
			kind, id, ok := strings.Cut(key, "/")
			if !ok || !text.SafeID(kind) || !text.SafeID(id) || slices.Contains(order[:index], key) {
				return false
			}
		}
		p.Plugins.PluginOrder = order
		return true
	})
	a.string("sentence_association.grammar_model", func(p *prefs.Preferences, value string) bool {
		model, ok := prefs.ParseGrammarModel(value)
		if ok {
			p.SentenceAssociation.GrammarModel = model
		}
		return ok
	})
	if host == DesktopLinux || host == DesktopMacOS {
		a.boolean("mixed_input.quick_phrase", func(p *prefs.Preferences, value bool) { p.MixedInput.QuickPhrase = value })
		a.boolean("mixed_input.quick_phrase_frequency", func(p *prefs.Preferences, value bool) { p.MixedInput.QuickPhraseFrequency = value })
		a.boolean("local_modes.symbol", func(p *prefs.Preferences, value bool) { p.LocalModes.Symbol = value })
		a.boolean("local_modes.date_time_menu", func(p *prefs.Preferences, value bool) { p.LocalModes.DateTimeMenu = value })
		a.boolean("second_third_candidate.enabled", func(p *prefs.Preferences, value bool) { p.SecondThirdCandidate.Enabled = value })
		a.string("second_third_candidate.keys", func(p *prefs.Preferences, value string) bool {
			if value != "semicolon_quote" {
				return false
			}
			p.SecondThirdCandidate.Keys = prefs.SecondThirdSemicolonQuote
			return true
		})
		a.boolean("translation.ai", func(p *prefs.Preferences, value bool) { p.TranslationAI = value })
	}
	if host == DesktopMacOS {
		applyMacOSCandidateSettings(&a)
	}
	if a.err != nil {
		return DesktopSettingsApplied{}, a.err
	}
	if a.preferences.Validate() != nil {
		return DesktopSettingsApplied{}, Invalid
	}
	slices.Sort(a.skipped)
	return DesktopSettingsApplied{Preferences: a.preferences, Skipped: a.skipped}, nil
}

func applyInputSettings(a *settingsApplier) {
	a.string("input.schema", func(p *prefs.Preferences, value string) bool {
		if _, supported := AccountInputSchema(p.Scheme); !supported {
			return true
		}
		scheme, ok := prefs.ParseInputScheme(value)
		if !ok {
			return false
		}
		if _, ok := AccountInputSchema(scheme); !ok {
			return false
		}
		p.Scheme = scheme
		return true
	})
	a.string("input.character_set", func(p *prefs.Preferences, value string) bool {
		if value != "traditional" && value != "simplified" {
			return false
		}
		p.TraditionalChineseOutput = value == "traditional"
		return true
	})
	a.string("input.traditional_variant", func(p *prefs.Preferences, value string) bool {
		variant, ok := prefs.ParseTraditionalVariant(value)
		if ok {
			p.TraditionalChineseVariant = variant
		}
		return ok
	})
	a.string("input.shuangpin_schema", func(p *prefs.Preferences, value string) bool {
		if _, supported := accountShuangpinSchema(p.ShuangpinProfile); !supported {
			return true
		}
		profile, ok := prefs.ParseShuangpinProfile(value)
		if !ok {
			return false
		}
		if _, ok := accountShuangpinSchema(profile); !ok {
			return false
		}
		p.ShuangpinProfile = profile
		return true
	})
	a.string("input.wubi_schema", func(p *prefs.Preferences, value string) bool {
		if _, supported := AccountWubiSchema(p.WubiProfile); !supported {
			return true
		}
		profile, ok := prefs.ParseWubiProfile(value)
		if ok {
			p.WubiProfile = profile
		}
		return ok
	})
	a.boolean("input.learning", func(p *prefs.Preferences, value bool) { p.Learning = value })
	a.string("input.frequency_mode", func(p *prefs.Preferences, value string) bool {
		mode, ok := prefs.ParseFrequencyMode(value)
		if ok {
			p.Frequency.Mode = mode
		}
		return ok
	})
	a.integer("input.frequency_trigger_count", func(p *prefs.Preferences, value int64) bool {
		if value < 0 || value > 255 {
			return false
		}
		p.Frequency.TriggerCount = uint8(value)
		return true
	})
	a.integer("input.frequency_linear_step", func(p *prefs.Preferences, value int64) bool {
		if value < 0 || value > 255 {
			return false
		}
		p.Frequency.LinearStep = uint8(value)
		return true
	})
	a.boolean("input.chinese_punctuation", func(p *prefs.Preferences, value bool) { p.ChinesePunctuation = value })
	a.boolean("input.smart_punctuation", func(p *prefs.Preferences, value bool) {
		if p.SmartPunctuation != value {
			p.SmartPunctuationDirectDigit = value
			p.SmartPunctuationDirectLetter = value
		}
		p.SmartPunctuation = value
	})
	a.boolean("input.paired_punctuation", func(p *prefs.Preferences, value bool) { p.PairedPunctuation = value })
	a.string("input.quote_style", func(p *prefs.Preferences, value string) bool {
		style, ok := prefs.ParseQuoteStyle(value)
		if ok {
			p.QuoteStyle = style
		}
		return ok
	})
	a.string("input.bracket_style", func(p *prefs.Preferences, value string) bool {
		style, ok := prefs.ParseBracketStyle(value)
		if ok {
			p.BracketStyle = style
		}
		return ok
	})
	a.boolean("input.enumeration_comma_backslash", func(p *prefs.Preferences, value bool) { p.EnumerationCommaBackslash = value })
	a.boolean("input.enumeration_comma_slash", func(p *prefs.Preferences, value bool) { p.EnumerationCommaSlash = value })
	a.boolean("input.wubi_code_hint", func(p *prefs.Preferences, value bool) { p.WubiCodeHint = value })
	a.boolean("input.wubi_auto_commit_unique", func(p *prefs.Preferences, value bool) { p.WubiAutoCommitUnique = value })
	a.boolean("input.wubi_fifth_code_top_commit", func(p *prefs.Preferences, value bool) { p.WubiFifthCodeTopCommit = value })
}
