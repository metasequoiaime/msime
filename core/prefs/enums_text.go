package prefs

import (
	"math"

	"msime/core/base/sjson"
)

// ---- PunctuationLock ----

// PunctuationLock is whether punctuation follows the input mode or is locked to Chinese or English (types.rs:319-326).
type PunctuationLock uint8

const (
	PunctuationLockFollow PunctuationLock = iota
	PunctuationLockChinese
	PunctuationLockEnglish
)

var enumsPunctuationLockCodec = enumsCodec{rust: "PunctuationLock", names: []string{"follow", "chinese", "english"}}

func (l PunctuationLock) String() string { return enumsPunctuationLockCodec.name(uint8(l)) }

func ParsePunctuationLock(s string) (PunctuationLock, bool) {
	v, ok := enumsPunctuationLockCodec.parse(s)
	return PunctuationLock(v), ok
}

func (l PunctuationLock) MarshalText() ([]byte, error) {
	return enumsPunctuationLockCodec.marshalText(uint8(l))
}

func (l *PunctuationLock) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsPunctuationLockCodec, data, l)
}

// ---- QuoteStyle ----

// QuoteStyle is which quotes the ' and " keys give under Chinese punctuation (types.rs:328-343). Corner gives 「」 and 『』; CornerWhenTraditional is Corner while traditional output is on and Curly otherwise. The zero value is the default, so omitzero is its is_default.
type QuoteStyle uint8

const (
	QuoteStyleCurly QuoteStyle = iota
	QuoteStyleCorner
	QuoteStyleCornerWhenTraditional
)

var enumsQuoteStyleCodec = enumsCodec{rust: "QuoteStyle", names: []string{"curly", "corner", "corner_when_traditional"}}

func (s QuoteStyle) String() string { return enumsQuoteStyleCodec.name(uint8(s)) }

func ParseQuoteStyle(s string) (QuoteStyle, bool) {
	v, ok := enumsQuoteStyleCodec.parse(s)
	return QuoteStyle(v), ok
}

func (s QuoteStyle) MarshalText() ([]byte, error) { return enumsQuoteStyleCodec.marshalText(uint8(s)) }

func (s *QuoteStyle) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsQuoteStyleCodec, data, s)
}

// ---- BracketStyle ----

// BracketStyle is whether the [ ] keys give solid 【】 or hollow 〖〗 under Chinese punctuation (types.rs:345-359). The zero value is the default.
type BracketStyle uint8

const (
	BracketStyleSolid BracketStyle = iota
	BracketStyleHollow
)

var enumsBracketStyleCodec = enumsCodec{rust: "BracketStyle", names: []string{"solid", "hollow"}}

func (s BracketStyle) String() string { return enumsBracketStyleCodec.name(uint8(s)) }

func ParseBracketStyle(s string) (BracketStyle, bool) {
	v, ok := enumsBracketStyleCodec.parse(s)
	return BracketStyle(v), ok
}

func (s BracketStyle) MarshalText() ([]byte, error) {
	return enumsBracketStyleCodec.marshalText(uint8(s))
}

func (s *BracketStyle) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsBracketStyleCodec, data, s)
}

// ---- TranslationTargetLanguage ----

// TranslationTargetLanguage is the language candidate translation translates into (types.rs:361-371).
type TranslationTargetLanguage uint8

const (
	TranslationTargetEn TranslationTargetLanguage = iota
	TranslationTargetFr
	TranslationTargetJa
	TranslationTargetEs
	TranslationTargetRu
	TranslationTargetDe
	TranslationTargetKo
)

var enumsTranslationTargetLanguageCodec = enumsCodec{rust: "TranslationTargetLanguage", names: []string{"en", "fr", "ja", "es", "ru", "de", "ko"}}

func (l TranslationTargetLanguage) String() string {
	return enumsTranslationTargetLanguageCodec.name(uint8(l))
}

func ParseTranslationTargetLanguage(s string) (TranslationTargetLanguage, bool) {
	v, ok := enumsTranslationTargetLanguageCodec.parse(s)
	return TranslationTargetLanguage(v), ok
}

func (l TranslationTargetLanguage) MarshalText() ([]byte, error) {
	return enumsTranslationTargetLanguageCodec.marshalText(uint8(l))
}

func (l *TranslationTargetLanguage) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsTranslationTargetLanguageCodec, data, l)
}

// ---- GrammarModel ----

// GrammarModel is the octagram .gram grammar model (types.rs:373-391): None uses no model; each other value names an on-demand resource pack grammar-model-<variant>.
type GrammarModel uint8

const (
	GrammarModelNone GrammarModel = iota
	// GrammarModelWanxiang is 万象 LTS (CC-BY-4.0), wanxiang-lts-zh-hans.gram.
	GrammarModelWanxiang
	// GrammarModelBaguwenWord is 八股文 word level (LGPL-3.0), zh-hans-t-essay-bgw.gram.
	GrammarModelBaguwenWord
	// GrammarModelBaguwenCompact is 八股文 word level compact (LGPL-3.0), zh-hans-t-essay-bgw-compact.gram.
	GrammarModelBaguwenCompact
	// GrammarModelBaishuang is 白霜/墨奇 (experimental), zh-moqi.gram.
	GrammarModelBaishuang
)

var enumsGrammarModelCodec = enumsCodec{rust: "GrammarModel", names: []string{"none", "wanxiang", "baguwen_word", "baguwen_compact", "baishuang"}}

func (m GrammarModel) String() string { return enumsGrammarModelCodec.name(uint8(m)) }

func ParseGrammarModel(s string) (GrammarModel, bool) {
	v, ok := enumsGrammarModelCodec.parse(s)
	return GrammarModel(v), ok
}

func (m GrammarModel) MarshalText() ([]byte, error) {
	return enumsGrammarModelCodec.marshalText(uint8(m))
}

func (m *GrammarModel) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsGrammarModelCodec, data, m)
}

// ---- SentenceAssociationPreferences ----

// The factory values of the octagram collocation coefficients (types.rs:479-494), the same as the Windows [association] keys and the engine's GramConfig::default().
const (
	SentenceCollocationWeightDefault      float64 = 1.0
	SentenceCollocationMaxLengthDefault   int32   = 6
	SentenceCollocationMinLengthDefault   int32   = 2
	SentenceCollocationPenaltyDefault     float64 = -14.0
	SentenceCollocationNonPenaltyDefault  float64 = -6.0
	SentenceCollocationWeakPenaltyDefault float64 = -100.0
	SentenceCollocationRearPenaltyDefault float64 = -18.0
)

// SentenceAssociationPreferences is the sentence_association section (types.rs:393-594), #[serde(default)]: the word lattice, the rerankers, the grammar model and the collocation coefficients. A coefficient equal to its factory value is not written; one that is missing, of the wrong type (null included), out of the i32 range or not finite reads as its factory value, so a single hand edit never makes the document unreadable.
type SentenceAssociationPreferences struct {
	WordLattice bool `json:"word_lattice"`
	// NeuralDesktop runs the desktop sentence model as the settled reranker once typing pauses.
	NeuralDesktop bool `json:"neural_desktop"`
	// NeuralKeyboard attaches the keystroke reranker (整句联想「增强」); on by default.
	NeuralKeyboard         bool         `json:"neural_keyboard"`
	ShowNextOnDuplicate    bool         `json:"show_next_on_duplicate"`
	GrammarModel           GrammarModel `json:"grammar_model"`
	CollocationWeight      float64      `json:"sentence_collocation_weight"`
	CollocationMaxLength   int32        `json:"sentence_collocation_max_length"`
	CollocationMinLength   int32        `json:"sentence_collocation_min_length"`
	CollocationPenalty     float64      `json:"sentence_collocation_penalty"`
	CollocationNonPenalty  float64      `json:"sentence_collocation_non_penalty"`
	CollocationWeakPenalty float64      `json:"sentence_collocation_weak_penalty"`
	CollocationRearPenalty float64      `json:"sentence_collocation_rear_penalty"`
}

// DefaultSentenceAssociationPreferences is SentenceAssociationPreferences::default.
func DefaultSentenceAssociationPreferences() SentenceAssociationPreferences {
	return SentenceAssociationPreferences{
		WordLattice:            true,
		NeuralKeyboard:         true,
		CollocationWeight:      SentenceCollocationWeightDefault,
		CollocationMaxLength:   SentenceCollocationMaxLengthDefault,
		CollocationMinLength:   SentenceCollocationMinLengthDefault,
		CollocationPenalty:     SentenceCollocationPenaltyDefault,
		CollocationNonPenalty:  SentenceCollocationNonPenaltyDefault,
		CollocationWeakPenalty: SentenceCollocationWeakPenaltyDefault,
		CollocationRearPenalty: SentenceCollocationRearPenaltyDefault,
	}
}

// enumsSentenceAssociationOut is the written form: a coefficient equal to its factory value is nil and omitted, as the is_default_sentence_collocation_* predicates skip it.
type enumsSentenceAssociationOut struct {
	WordLattice            bool         `json:"word_lattice"`
	NeuralDesktop          bool         `json:"neural_desktop"`
	NeuralKeyboard         bool         `json:"neural_keyboard"`
	ShowNextOnDuplicate    bool         `json:"show_next_on_duplicate"`
	GrammarModel           GrammarModel `json:"grammar_model"`
	CollocationWeight      *float64     `json:"sentence_collocation_weight,omitzero"`
	CollocationMaxLength   *int32       `json:"sentence_collocation_max_length,omitzero"`
	CollocationMinLength   *int32       `json:"sentence_collocation_min_length,omitzero"`
	CollocationPenalty     *float64     `json:"sentence_collocation_penalty,omitzero"`
	CollocationNonPenalty  *float64     `json:"sentence_collocation_non_penalty,omitzero"`
	CollocationWeakPenalty *float64     `json:"sentence_collocation_weak_penalty,omitzero"`
	CollocationRearPenalty *float64     `json:"sentence_collocation_rear_penalty,omitzero"`
}

// enumsSentenceAssociationIn is the read form: the coefficients as serde_json::Value, the flags and the model strictly.
type enumsSentenceAssociationIn struct {
	WordLattice            bool         `json:"word_lattice"`
	NeuralDesktop          bool         `json:"neural_desktop"`
	NeuralKeyboard         bool         `json:"neural_keyboard"`
	ShowNextOnDuplicate    bool         `json:"show_next_on_duplicate"`
	GrammarModel           GrammarModel `json:"grammar_model"`
	CollocationWeight      *any         `json:"sentence_collocation_weight"`
	CollocationMaxLength   *any         `json:"sentence_collocation_max_length"`
	CollocationMinLength   *any         `json:"sentence_collocation_min_length"`
	CollocationPenalty     *any         `json:"sentence_collocation_penalty"`
	CollocationNonPenalty  *any         `json:"sentence_collocation_non_penalty"`
	CollocationWeakPenalty *any         `json:"sentence_collocation_weak_penalty"`
	CollocationRearPenalty *any         `json:"sentence_collocation_rear_penalty"`
}

// MarshalJSON writes the fields in declaration order and leaves out each coefficient equal to its factory value (compared with ==, so NaN is written, as null).
func (p SentenceAssociationPreferences) MarshalJSON() ([]byte, error) {
	out := enumsSentenceAssociationOut{
		WordLattice:            p.WordLattice,
		NeuralDesktop:          p.NeuralDesktop,
		NeuralKeyboard:         p.NeuralKeyboard,
		ShowNextOnDuplicate:    p.ShowNextOnDuplicate,
		GrammarModel:           p.GrammarModel,
		CollocationWeight:      enumsUnlessF64(p.CollocationWeight, SentenceCollocationWeightDefault),
		CollocationMaxLength:   enumsUnlessI32(p.CollocationMaxLength, SentenceCollocationMaxLengthDefault),
		CollocationMinLength:   enumsUnlessI32(p.CollocationMinLength, SentenceCollocationMinLengthDefault),
		CollocationPenalty:     enumsUnlessF64(p.CollocationPenalty, SentenceCollocationPenaltyDefault),
		CollocationNonPenalty:  enumsUnlessF64(p.CollocationNonPenalty, SentenceCollocationNonPenaltyDefault),
		CollocationWeakPenalty: enumsUnlessF64(p.CollocationWeakPenalty, SentenceCollocationWeakPenaltyDefault),
		CollocationRearPenalty: enumsUnlessF64(p.CollocationRearPenalty, SentenceCollocationRearPenaltyDefault),
	}
	return sjson.Marshal(out)
}

// UnmarshalJSON starts from the default and reads each coefficient leniently, as tuned_collocation_f64 and tuned_collocation_i32 do.
func (p *SentenceAssociationPreferences) UnmarshalJSON(data []byte) error {
	defaults := DefaultSentenceAssociationPreferences()
	in := enumsSentenceAssociationIn{
		WordLattice:         defaults.WordLattice,
		NeuralDesktop:       defaults.NeuralDesktop,
		NeuralKeyboard:      defaults.NeuralKeyboard,
		ShowNextOnDuplicate: defaults.ShowNextOnDuplicate,
		GrammarModel:        defaults.GrammarModel,
	}
	if err := sjson.Unmarshal(data, &in); err != nil {
		return err
	}
	*p = SentenceAssociationPreferences{
		WordLattice:            in.WordLattice,
		NeuralDesktop:          in.NeuralDesktop,
		NeuralKeyboard:         in.NeuralKeyboard,
		ShowNextOnDuplicate:    in.ShowNextOnDuplicate,
		GrammarModel:           in.GrammarModel,
		CollocationWeight:      enumsTunedF64(in.CollocationWeight, SentenceCollocationWeightDefault),
		CollocationMaxLength:   enumsTunedI32(in.CollocationMaxLength, SentenceCollocationMaxLengthDefault),
		CollocationMinLength:   enumsTunedI32(in.CollocationMinLength, SentenceCollocationMinLengthDefault),
		CollocationPenalty:     enumsTunedF64(in.CollocationPenalty, SentenceCollocationPenaltyDefault),
		CollocationNonPenalty:  enumsTunedF64(in.CollocationNonPenalty, SentenceCollocationNonPenaltyDefault),
		CollocationWeakPenalty: enumsTunedF64(in.CollocationWeakPenalty, SentenceCollocationWeakPenaltyDefault),
		CollocationRearPenalty: enumsTunedF64(in.CollocationRearPenalty, SentenceCollocationRearPenaltyDefault),
	}
	return nil
}

func enumsUnlessF64(value, factory float64) *float64 {
	if value == factory {
		return nil
	}
	return &value
}

func enumsUnlessI32(value, factory int32) *int32 {
	if value == factory {
		return nil
	}
	return &value
}

// enumsTunedF64 is tuned_collocation_f64: Value::as_f64 (any JSON number), kept only when finite, else the factory value.
func enumsTunedF64(value *any, factory float64) float64 {
	if value == nil {
		return factory
	}
	var f float64
	switch v := (*value).(type) {
	case uint64:
		f = float64(v)
	case int64:
		f = float64(v)
	case float64:
		f = v
	default:
		return factory
	}
	if math.IsInf(f, 0) || math.IsNaN(f) {
		return factory
	}
	return f
}

// enumsTunedI32 is tuned_collocation_i32: Value::as_i64 (an integer number, not a float such as 6.0) that fits i32, else the factory value.
func enumsTunedI32(value *any, factory int32) int32 {
	if value == nil {
		return factory
	}
	var i int64
	switch v := (*value).(type) {
	case uint64:
		if v > math.MaxInt32 {
			return factory
		}
		i = int64(v)
	case int64:
		i = v
	default:
		return factory
	}
	if i < math.MinInt32 || i > math.MaxInt32 {
		return factory
	}
	return int32(i)
}
