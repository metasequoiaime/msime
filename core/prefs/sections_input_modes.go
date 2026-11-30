package prefs

import (
	"fmt"
	"runtime"

	"msime/core/base/sjson"
)

// ---- LocalModePreferences ----

// LocalModePreferences is local_modes, the quick modes entered on an empty composition (engine-runtime prefs/types.rs:681-746). It has no #[serde(default)]: unicode, date_time, quick_phrase, emoji, kaomoji, super_jianpin, temporary_english and temporary_japanese are required, the later members have field defaults. DateTimeInline, DateTimeMenu, SuperJianpinSlash and Symbol are written only when off, Chaizi only when set.
type LocalModePreferences struct {
	Unicode bool `json:"unicode"`
	// DateTime is the Shift+T date and time mode (Windows utility.date_time_mode, on from the factory).
	DateTime bool `json:"date_time"`
	// DateTimeInline mixes date and time into the ordinary candidates (Windows utility.date_time_candidates): riqi, sj, xq and nongli in quanpin. A document without the key reads it as on.
	DateTimeInline bool `json:"date_time_inline"`
	// DateTimeMenu puts a date entry third among those inline candidates that opens every format (Windows utility.date_time_menu).
	DateTimeMenu bool `json:"date_time_menu"`
	QuickPhrase  bool `json:"quick_phrase"`
	Emoji        bool `json:"emoji"`
	Kaomoji      bool `json:"kaomoji"`
	SuperJianpin bool `json:"super_jianpin"`
	// SuperJianpinSlash turns a shuangpin composition into super jianpin with a trailing / (#10860); it yields where / is taken, see SuperJianpinSlashConflict.
	SuperJianpinSlash bool `json:"super_jianpin_slash"`
	TemporaryEnglish  bool `json:"temporary_english"`
	TemporaryJapanese bool `json:"temporary_japanese"`
	// Expression is V on an empty composition: calculator, Chinese numerals and dates. Off by default.
	Expression bool `json:"expression"`
	// Command is / on an empty composition: built-in and installed commands. Off by default.
	Command bool `json:"command"`
	// Mention is @ on an empty composition: the local mention list. Off by default.
	Mention bool `json:"mention"`
	// MentionPlaces adds China's provinces, cities and counties to the @ mode. Off by default.
	MentionPlaces bool `json:"mention_places"`
	// Chaizi is the C character decomposition lookup; nil means the user never touched it and the host form decides (on for touch hosts, off for desktops).
	Chaizi *bool `json:"chaizi,omitzero"`
	// Symbol is the S symbol mode; on by default as in the Windows release.
	Symbol bool `json:"symbol"`
	// ShiftLetterEntry is the master switch for entering the quick modes with Shift and a letter; on by default.
	ShiftLetterEntry bool `json:"shift_letter_entry"`
}

// DefaultLocalModePreferences is LocalModePreferences::default.
func DefaultLocalModePreferences() LocalModePreferences {
	return LocalModePreferences{
		Unicode:           true,
		DateTime:          true,
		DateTimeInline:    true,
		DateTimeMenu:      true,
		QuickPhrase:       true,
		Emoji:             true,
		Kaomoji:           true,
		SuperJianpin:      true,
		SuperJianpinSlash: true,
		TemporaryEnglish:  true,
		TemporaryJapanese: true,
		Symbol:            true,
		ShiftLetterEntry:  true,
	}
}

// Equal is the derived PartialEq.
func (p LocalModePreferences) Equal(other LocalModePreferences) bool {
	a, b := p, other
	a.Chaizi, b.Chaizi = nil, nil
	if a != b || (p.Chaizi == nil) != (other.Chaizi == nil) {
		return false
	}
	return p.Chaizi == nil || *p.Chaizi == *other.Chaizi
}

type sectionsInputLocalModesOut struct {
	Unicode           bool  `json:"unicode"`
	DateTime          bool  `json:"date_time"`
	DateTimeInline    *bool `json:"date_time_inline,omitzero"`
	DateTimeMenu      *bool `json:"date_time_menu,omitzero"`
	QuickPhrase       bool  `json:"quick_phrase"`
	Emoji             bool  `json:"emoji"`
	Kaomoji           bool  `json:"kaomoji"`
	SuperJianpin      bool  `json:"super_jianpin"`
	SuperJianpinSlash *bool `json:"super_jianpin_slash,omitzero"`
	TemporaryEnglish  bool  `json:"temporary_english"`
	TemporaryJapanese bool  `json:"temporary_japanese"`
	Expression        bool  `json:"expression"`
	Command           bool  `json:"command"`
	Mention           bool  `json:"mention"`
	MentionPlaces     bool  `json:"mention_places"`
	Chaizi            *bool `json:"chaizi,omitzero"`
	Symbol            *bool `json:"symbol,omitzero"`
	ShiftLetterEntry  bool  `json:"shift_letter_entry"`
}

// MarshalJSON leaves out the members behind skip_serializing_if = "is_true" while they are on, and chaizi while it is unset.
func (p LocalModePreferences) MarshalJSON() ([]byte, error) {
	return sjson.Marshal(sectionsInputLocalModesOut{
		Unicode:           p.Unicode,
		DateTime:          p.DateTime,
		DateTimeInline:    sectionsInputUnlessTrue(p.DateTimeInline),
		DateTimeMenu:      sectionsInputUnlessTrue(p.DateTimeMenu),
		QuickPhrase:       p.QuickPhrase,
		Emoji:             p.Emoji,
		Kaomoji:           p.Kaomoji,
		SuperJianpin:      p.SuperJianpin,
		SuperJianpinSlash: sectionsInputUnlessTrue(p.SuperJianpinSlash),
		TemporaryEnglish:  p.TemporaryEnglish,
		TemporaryJapanese: p.TemporaryJapanese,
		Expression:        p.Expression,
		Command:           p.Command,
		Mention:           p.Mention,
		MentionPlaces:     p.MentionPlaces,
		Chaizi:            p.Chaizi,
		Symbol:            sectionsInputUnlessTrue(p.Symbol),
		ShiftLetterEntry:  p.ShiftLetterEntry,
	})
}

// UnmarshalJSON starts from the field defaults (which are the struct default) and fails on a missing required member.
func (p *LocalModePreferences) UnmarshalJSON(data []byte) error {
	type plain LocalModePreferences
	v := plain(DefaultLocalModePreferences())
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	if err := sectionsInputRequire(data, "unicode", "date_time", "quick_phrase", "emoji", "kaomoji", "super_jianpin", "temporary_english", "temporary_japanese"); err != nil {
		return err
	}
	*p = LocalModePreferences(v)
	return nil
}

// ---- MultilingualInputPreferences ----

// MultilingualLanguage is a language of continuous multilingual decoding (types.rs:752-760).
type MultilingualLanguage uint8

const (
	MultilingualChinese MultilingualLanguage = iota
	MultilingualEnglish
	MultilingualJapanese
)

var sectionsInputMultilingualLanguageCodec = enumsCodec{rust: "MultilingualLanguage", names: []string{"chinese", "english", "japanese"}}

func (l MultilingualLanguage) String() string {
	return sectionsInputMultilingualLanguageCodec.name(uint8(l))
}

func ParseMultilingualLanguage(s string) (MultilingualLanguage, bool) {
	v, ok := sectionsInputMultilingualLanguageCodec.parse(s)
	return MultilingualLanguage(v), ok
}

func (l MultilingualLanguage) MarshalText() ([]byte, error) {
	return sectionsInputMultilingualLanguageCodec.marshalText(uint8(l))
}

func (l *MultilingualLanguage) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&sectionsInputMultilingualLanguageCodec, data, l)
}

// MultilingualInputPreferences is multilingual_input (types.rs:762-805), #[serde(default)]; off by default so hosts that are not wired yet keep their behaviour. Left out of the document while it equals the default (IsZero).
type MultilingualInputPreferences struct {
	Enabled   bool                   `json:"enabled"`
	Languages []MultilingualLanguage `json:"languages"`
}

// DefaultMultilingualInputPreferences is MultilingualInputPreferences::default: off, Chinese, English and Japanese.
func DefaultMultilingualInputPreferences() MultilingualInputPreferences {
	return MultilingualInputPreferences{Languages: []MultilingualLanguage{MultilingualChinese, MultilingualEnglish, MultilingualJapanese}}
}

// Equal is the derived PartialEq.
func (p MultilingualInputPreferences) Equal(other MultilingualInputPreferences) bool {
	if p.Enabled != other.Enabled || len(p.Languages) != len(other.Languages) {
		return false
	}
	for i := range p.Languages {
		if p.Languages[i] != other.Languages[i] {
			return false
		}
	}
	return true
}

// IsZero is MultilingualInputPreferences::is_default.
func (p MultilingualInputPreferences) IsZero() bool {
	return p.Equal(DefaultMultilingualInputPreferences())
}

// ActiveLanguages is MultilingualInputPreferences::active_languages: the configured languages without repeats, in order, when the section is on and names at least two different languages; nil otherwise.
func (p MultilingualInputPreferences) ActiveLanguages() []MultilingualLanguage {
	if !p.Enabled {
		return nil
	}
	active := make([]MultilingualLanguage, 0, 3)
	for _, language := range p.Languages {
		seen := false
		for _, kept := range active {
			if kept == language {
				seen = true
				break
			}
		}
		if !seen {
			active = append(active, language)
		}
	}
	if len(active) >= 2 {
		return active
	}
	return nil
}

// UnmarshalJSON starts from the default, as #[serde(default)] does.
func (p *MultilingualInputPreferences) UnmarshalJSON(data []byte) error {
	type plain MultilingualInputPreferences
	v := plain(DefaultMultilingualInputPreferences())
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = MultilingualInputPreferences(v)
	return nil
}

// ---- MixedInputPreferences ----

const (
	// DefaultMixedInputMinimumPrefix is DEFAULT_MIXED_INPUT_MINIMUM_PREFIX (types.rs:748-750), the completion and English-first threshold of mixed input; hosts that do not read the preference use it.
	DefaultMixedInputMinimumPrefix uint8 = 5
	// DefaultMixedInputFirstPageCount is DEFAULT_MIXED_INPUT_FIRST_PAGE_COUNT (types.rs:853-854), how many English candidates the first page shows in Chinese mode (Windows cn_en_mixed_input_first_page_count).
	DefaultMixedInputFirstPageCount uint8 = 1
)

// MixedInputPreferences is mixed_input, what mixes into the ordinary candidates (types.rs:807-862). It has no #[serde(default)]: english, minimum_prefix, emoji and kaomoji are required. The later members have field defaults and are written only when they differ from them: enabled, symbols, quick_phrase and quick_phrase_frequency read as on when missing, first_page_count as 1, japanese as off. quick_phrase is off in the struct default (a new profile, as the Windows factory) but on for a document without the key (macOS and Linux mixed quick phrases in unconditionally before the switch existed).
type MixedInputPreferences struct {
	// Enabled is the master switch (Windows utility.mixed_candidates); off, nothing mixes in and the switches below keep their values.
	Enabled       bool  `json:"enabled"`
	English       bool  `json:"english"`
	MinimumPrefix uint8 `json:"minimum_prefix"`
	// FirstPageCount is 1-3 English candidates on the first page.
	FirstPageCount uint8 `json:"first_page_count"`
	Emoji          bool  `json:"emoji"`
	Kaomoji        bool  `json:"kaomoji"`
	// Japanese adds a Japanese conversion of the whole romaji (ohayou to おはよう) in quanpin and shuangpin; experimental and off by default.
	Japanese bool `json:"japanese"`
	// Symbols offers the symbol after its typed pinyin name (zhengfu ±); on by default.
	Symbols bool `json:"symbols"`
	// QuickPhrase mixes a quick phrase into the ordinary candidates when the code equals its code (Windows utility.quick_phrase_candidates), on hosts declaring HostCapabilities::quick_phrase_candidates.
	QuickPhrase bool `json:"quick_phrase"`
	// QuickPhraseFrequency lets the mixed quick phrases learn their position (Windows utility.quick_phrase_frequency).
	QuickPhraseFrequency bool `json:"quick_phrase_frequency"`
}

// sectionsInputSourceMixedEmojiDefault is source_mixed_emoji_default (types.rs:1039-1042): the source's config.default.toml ships emoji_mixed_input = true, which Windows and macOS follow; the other hosts keep false.
func sectionsInputSourceMixedEmojiDefault() bool {
	return runtime.GOOS == "windows" || runtime.GOOS == "darwin"
}

// DefaultMixedInputPreferences is MixedInputPreferences::default. Emoji depends on the platform (on for Windows and macOS).
func DefaultMixedInputPreferences() MixedInputPreferences {
	return MixedInputPreferences{
		Enabled:              true,
		English:              true,
		MinimumPrefix:        DefaultMixedInputMinimumPrefix,
		FirstPageCount:       DefaultMixedInputFirstPageCount,
		Emoji:                sectionsInputSourceMixedEmojiDefault(),
		Symbols:              true,
		QuickPhraseFrequency: true,
	}
}

type sectionsInputMixedInputOut struct {
	Enabled              *bool  `json:"enabled,omitzero"`
	English              bool   `json:"english"`
	MinimumPrefix        uint8  `json:"minimum_prefix"`
	FirstPageCount       *uint8 `json:"first_page_count,omitzero"`
	Emoji                bool   `json:"emoji"`
	Kaomoji              bool   `json:"kaomoji"`
	Japanese             bool   `json:"japanese,omitzero"`
	Symbols              *bool  `json:"symbols,omitzero"`
	QuickPhrase          *bool  `json:"quick_phrase,omitzero"`
	QuickPhraseFrequency *bool  `json:"quick_phrase_frequency,omitzero"`
}

// MarshalJSON leaves out each member equal to its field default.
func (p MixedInputPreferences) MarshalJSON() ([]byte, error) {
	out := sectionsInputMixedInputOut{
		Enabled:              sectionsInputUnlessTrue(p.Enabled),
		English:              p.English,
		MinimumPrefix:        p.MinimumPrefix,
		Emoji:                p.Emoji,
		Kaomoji:              p.Kaomoji,
		Japanese:             p.Japanese,
		Symbols:              sectionsInputUnlessTrue(p.Symbols),
		QuickPhrase:          sectionsInputUnlessTrue(p.QuickPhrase),
		QuickPhraseFrequency: sectionsInputUnlessTrue(p.QuickPhraseFrequency),
	}
	if p.FirstPageCount != DefaultMixedInputFirstPageCount {
		count := p.FirstPageCount
		out.FirstPageCount = &count
	}
	return sjson.Marshal(out)
}

// UnmarshalJSON starts from the field defaults, not the struct default (quick_phrase reads as on), and fails on a missing required member.
func (p *MixedInputPreferences) UnmarshalJSON(data []byte) error {
	type plain MixedInputPreferences
	v := plain{
		Enabled:              true,
		FirstPageCount:       DefaultMixedInputFirstPageCount,
		Symbols:              true,
		QuickPhrase:          true,
		QuickPhraseFrequency: true,
	}
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	if err := sectionsInputRequire(data, "english", "minimum_prefix", "emoji", "kaomoji"); err != nil {
		return err
	}
	*p = MixedInputPreferences(v)
	return nil
}

// ---- FrequencyPreferences ----

// FrequencyMode is how selections reorder candidates (types.rs:864-885).
type FrequencyMode uint8

const (
	FrequencyPromote FrequencyMode = iota
	FrequencyDisabled
	FrequencyPin
	FrequencyHalve
	FrequencyLinear
)

var sectionsInputFrequencyModeCodec = enumsCodec{rust: "FrequencyMode", names: []string{"promote", "disabled", "pin", "halve", "linear"}, declared: []string{"disabled", "pin", "halve", "linear", "promote"}}

// String is FrequencyMode::as_str.
func (m FrequencyMode) String() string { return sectionsInputFrequencyModeCodec.name(uint8(m)) }

func ParseFrequencyMode(s string) (FrequencyMode, bool) {
	v, ok := sectionsInputFrequencyModeCodec.parse(s)
	return FrequencyMode(v), ok
}

func (m FrequencyMode) MarshalText() ([]byte, error) {
	return sectionsInputFrequencyModeCodec.marshalText(uint8(m))
}

func (m *FrequencyMode) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&sectionsInputFrequencyModeCodec, data, m)
}

// FrequencyPreferences is frequency (types.rs:887-904). Every member is required.
type FrequencyPreferences struct {
	Mode         FrequencyMode `json:"mode"`
	TriggerCount uint8         `json:"trigger_count"`
	LinearStep   uint8         `json:"linear_step"`
}

// DefaultFrequencyPreferences is FrequencyPreferences::default: promote after one selection, step 1.
func DefaultFrequencyPreferences() FrequencyPreferences {
	return FrequencyPreferences{Mode: FrequencyPromote, TriggerCount: 1, LinearStep: 1}
}

// UnmarshalJSON fails on a missing member, as the derived Deserialize does.
func (p *FrequencyPreferences) UnmarshalJSON(data []byte) error {
	type plain FrequencyPreferences
	var v plain
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	if err := sectionsInputRequire(data, "mode", "trigger_count", "linear_step"); err != nil {
		return err
	}
	*p = FrequencyPreferences(v)
	return nil
}

// ---- SecondThirdCandidatePreferences ----

// SecondThirdCandidateKeys is the pair of keys that selects the second and third candidates (types.rs:906-913). Only semicolon and quote today; an enum so that further pairs do not change the document format.
type SecondThirdCandidateKeys uint8

const (
	// SecondThirdSemicolonQuote is ; for the second candidate and ' for the third.
	SecondThirdSemicolonQuote SecondThirdCandidateKeys = iota
)

var sectionsInputSecondThirdKeysCodec = enumsCodec{rust: "SecondThirdCandidateKeys", names: []string{"semicolon_quote"}}

func (k SecondThirdCandidateKeys) String() string {
	return sectionsInputSecondThirdKeysCodec.name(uint8(k))
}

func ParseSecondThirdCandidateKeys(s string) (SecondThirdCandidateKeys, bool) {
	v, ok := sectionsInputSecondThirdKeysCodec.parse(s)
	return SecondThirdCandidateKeys(v), ok
}

func (k SecondThirdCandidateKeys) MarshalText() ([]byte, error) {
	return sectionsInputSecondThirdKeysCodec.marshalText(uint8(k))
}

func (k *SecondThirdCandidateKeys) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&sectionsInputSecondThirdKeysCodec, data, k)
}

// SecondThirdCandidatePreferences is second_third_candidate (types.rs:915-943), #[serde(default)], so a settings page that writes only enabled is read. The zero value is the default, and the document leaves it out (omitzero).
type SecondThirdCandidatePreferences struct {
	Enabled bool                     `json:"enabled"`
	Keys    SecondThirdCandidateKeys `json:"keys"`
}

// Slot is SecondThirdCandidatePreferences::slot: the zero-based candidate of the current page the key value selects, ok false when off or not a key of the pair (the table of Windows second_third_candidate_slot).
func (p SecondThirdCandidatePreferences) Slot(value byte) (int, bool) {
	if !p.Enabled {
		return 0, false
	}
	switch p.Keys {
	case SecondThirdSemicolonQuote:
		switch value {
		case ';':
			return 1, true
		case '\'':
			return 2, true
		}
	}
	return 0, false
}

// UnmarshalJSON starts from the default, as #[serde(default)] does.
func (p *SecondThirdCandidatePreferences) UnmarshalJSON(data []byte) error {
	type plain SecondThirdCandidatePreferences
	var v plain
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = SecondThirdCandidatePreferences(v)
	return nil
}

// ---- WubiCandidateSelectionPreferences ----

// WubiCandidateSelectionPreferences is wubi_candidate_selection (types.rs:945-986), #[serde(default)]: wubi's second and third candidates on two different ASCII punctuation keys, leaving letter codes and digit selection alone. Left out of the document while it equals the default (IsZero).
type WubiCandidateSelectionPreferences struct {
	Enabled   bool   `json:"enabled"`
	SecondKey string `json:"second_key"`
	ThirdKey  string `json:"third_key"`
}

// DefaultWubiCandidateSelectionPreferences is WubiCandidateSelectionPreferences::default: off, ; and '.
func DefaultWubiCandidateSelectionPreferences() WubiCandidateSelectionPreferences {
	return WubiCandidateSelectionPreferences{SecondKey: ";", ThirdKey: "'"}
}

// IsZero is WubiCandidateSelectionPreferences::is_default.
func (p WubiCandidateSelectionPreferences) IsZero() bool {
	return p == DefaultWubiCandidateSelectionPreferences()
}

// sectionsInputASCIIPunctuation is u8::is_ascii_punctuation.
func sectionsInputASCIIPunctuation(b byte) bool {
	return (b >= '!' && b <= '/') || (b >= ':' && b <= '@') || (b >= '[' && b <= '`') || (b >= '{' && b <= '~')
}

// Validate is WubiCandidateSelectionPreferences::validate: each key one ASCII punctuation byte, and the two keys different.
func (p WubiCandidateSelectionPreferences) Validate() bool {
	valid := func(key string) bool { return len(key) == 1 && sectionsInputASCIIPunctuation(key[0]) }
	return valid(p.SecondKey) && valid(p.ThirdKey) && p.SecondKey != p.ThirdKey
}

// Slot is WubiCandidateSelectionPreferences::slot: the zero-based position on the current page; an invalid section takes no key.
func (p WubiCandidateSelectionPreferences) Slot(value byte) (int, bool) {
	if !p.Enabled || !p.Validate() {
		return 0, false
	}
	if p.SecondKey == string([]byte{value}) {
		return 1, true
	}
	if p.ThirdKey == string([]byte{value}) {
		return 2, true
	}
	return 0, false
}

// UnmarshalJSON starts from the default, as #[serde(default)] does.
func (p *WubiCandidateSelectionPreferences) UnmarshalJSON(data []byte) error {
	type plain WubiCandidateSelectionPreferences
	v := plain(DefaultWubiCandidateSelectionPreferences())
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = WubiCandidateSelectionPreferences(v)
	return nil
}

// ---- NavigationPreferences ----

// NavigationPreferences is navigation, the paging and highlight keys (types.rs:988-1019). It has no #[serde(default)]: minus_equal, comma_period, brackets, tab, page_up_down and arrows are required; mouse_wheel reads as off and is written only when on, left_right reads as on. arrows is also read under its Windows name candidate_arrow_navigation (#[serde(alias)]).
type NavigationPreferences struct {
	MinusEqual  bool `json:"minus_equal"`
	CommaPeriod bool `json:"comma_period"`
	Brackets    bool `json:"brackets"`
	Tab         bool `json:"tab"`
	PageUpDown  bool `json:"page_up_down"`
	MouseWheel  bool `json:"mouse_wheel,omitzero"`
	Arrows      bool `json:"arrows"`
	// LeftRight moves the highlight with unmodified left and right arrows in a horizontal candidate window; the end-of-input rules live in input-runtime. On by default (Windows candidate_horizontal_arrow_navigation ships off; the difference is recorded).
	LeftRight bool `json:"left_right"`
}

// DefaultNavigationPreferences is NavigationPreferences::default.
func DefaultNavigationPreferences() NavigationPreferences {
	return NavigationPreferences{MinusEqual: true, CommaPeriod: true, Tab: true, PageUpDown: true, Arrows: true, LeftRight: true}
}

// sectionsInputNavigationIn is the read form, with the alias as a member of its own.
type sectionsInputNavigationIn struct {
	MinusEqual  bool `json:"minus_equal"`
	CommaPeriod bool `json:"comma_period"`
	Brackets    bool `json:"brackets"`
	Tab         bool `json:"tab"`
	PageUpDown  bool `json:"page_up_down"`
	MouseWheel  bool `json:"mouse_wheel"`
	Arrows      bool `json:"arrows"`
	ArrowsAlias bool `json:"candidate_arrow_navigation"`
	LeftRight   bool `json:"left_right"`
}

// UnmarshalJSON reads arrows under either name; both present is serde's duplicate field error, neither is a missing field.
func (p *NavigationPreferences) UnmarshalJSON(data []byte) error {
	v := sectionsInputNavigationIn{LeftRight: true}
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	var members map[string]any
	if err := sjson.Unmarshal(data, &members); err != nil {
		return err
	}
	_, arrows := members["arrows"]
	_, alias := members["candidate_arrow_navigation"]
	if arrows && alias {
		return fmt.Errorf("duplicate field `arrows`")
	}
	for _, name := range []string{"minus_equal", "comma_period", "brackets", "tab", "page_up_down"} {
		if _, ok := members[name]; !ok {
			return fmt.Errorf("missing field `%s`", name)
		}
	}
	if !arrows && !alias {
		return fmt.Errorf("missing field `arrows`")
	}
	if alias {
		v.Arrows = v.ArrowsAlias
	}
	*p = NavigationPreferences{
		MinusEqual:  v.MinusEqual,
		CommaPeriod: v.CommaPeriod,
		Brackets:    v.Brackets,
		Tab:         v.Tab,
		PageUpDown:  v.PageUpDown,
		MouseWheel:  v.MouseWheel,
		Arrows:      v.Arrows,
		LeftRight:   v.LeftRight,
	}
	return nil
}

// ---- WordCharacterPreferences ----

// WordCharacterKeys is the key pair that picks the first or last character of a word (preferences.rs:2501-2507).
type WordCharacterKeys uint8

const (
	WordCharacterBrackets WordCharacterKeys = iota
	WordCharacterMinusEqual
)

var sectionsInputWordCharacterKeysCodec = enumsCodec{rust: "WordCharacterKeys", names: []string{"brackets", "minus_equal"}}

func (k WordCharacterKeys) String() string { return sectionsInputWordCharacterKeysCodec.name(uint8(k)) }

func ParseWordCharacterKeys(s string) (WordCharacterKeys, bool) {
	v, ok := sectionsInputWordCharacterKeysCodec.parse(s)
	return WordCharacterKeys(v), ok
}

func (k WordCharacterKeys) MarshalText() ([]byte, error) {
	return sectionsInputWordCharacterKeysCodec.marshalText(uint8(k))
}

func (k *WordCharacterKeys) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&sectionsInputWordCharacterKeysCodec, data, k)
}

// WordCharacterPreferences is word_character (preferences.rs:2508-2522). Both members are required.
type WordCharacterPreferences struct {
	Enabled bool              `json:"enabled"`
	Keys    WordCharacterKeys `json:"keys"`
}

// DefaultWordCharacterPreferences is WordCharacterPreferences::default: on, with the brackets.
func DefaultWordCharacterPreferences() WordCharacterPreferences {
	return WordCharacterPreferences{Enabled: true, Keys: WordCharacterBrackets}
}

// UnmarshalJSON fails on a missing member, as the derived Deserialize does.
func (p *WordCharacterPreferences) UnmarshalJSON(data []byte) error {
	type plain WordCharacterPreferences
	var v plain
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	if err := sectionsInputRequire(data, "enabled", "keys"); err != nil {
		return err
	}
	*p = WordCharacterPreferences(v)
	return nil
}
