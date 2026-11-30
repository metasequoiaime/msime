// This Source Code Form is subject to the terms of the Mozilla Public License, v. 2.0. If a copy of the MPL was not distributed with this file, You can obtain one at https://mozilla.org/MPL/2.0/.

package msimeengine

import "encoding/json"

// The JSON shapes the README documents: session options (version 1, section 会话选项) and personal dictionary entries (section 个人词典). Optional keys are pointers or omitempty, so a zero value leaves the key out and the library applies its default (EnabledSchemes, whose empty list means something else, sends null for nil, which the library reads the same way); with Go 1.26, new(true) or new(uint32(3)) fills a pointer field. The library rejects unknown keys, so keys this binding does not know go through NewSessionJSON.

// Options are the session options of NewSession. Only Paths is required.
type Options struct {
	Paths Paths `json:"paths"`
	// Scheme is the starting scheme: quanpin, shuangpin, wubi, japanese, korean, cantonese, zhuyin, vietnamese, tibetan or stroke.
	Scheme string `json:"scheme,omitempty"`
	// EnabledSchemes are the schemes the session may switch to; all of them when nil. An empty list is sent as one, and the library refuses it.
	EnabledSchemes       []string              `json:"enabled_schemes"`
	Shuangpin            *ShuangpinOptions     `json:"shuangpin,omitempty"`
	Wubi                 *WubiOptions          `json:"wubi,omitempty"`
	Vietnamese           *VietnameseOptions    `json:"vietnamese,omitempty"`
	Korean               *KoreanOptions        `json:"korean,omitempty"`
	Helpcode             *HelpcodeOptions      `json:"helpcode,omitempty"`
	Punctuation          *PunctuationOptions   `json:"punctuation,omitempty"`
	Learning             *bool                 `json:"learning,omitempty"`
	PersonalContext      *bool                 `json:"personal_context,omitempty"`
	NextWordPrediction   *bool                 `json:"next_word_prediction,omitempty"`
	FuzzyPinyin          []string              `json:"fuzzy_pinyin,omitempty"`
	Autocorrect          []string              `json:"autocorrect,omitempty"`
	English              *EnglishOptions       `json:"english,omitempty"`
	FirstPageRows        *uint32               `json:"first_page_rows,omitempty"`
	LanguageDictionaries *LanguageDictionaries `json:"language_dictionaries,omitempty"`
	Frequency            *FrequencyOptions     `json:"frequency,omitempty"`
	Expressive           *ExpressiveOptions    `json:"expressive,omitempty"`
	LocalModes           *LocalModesOptions    `json:"local_modes,omitempty"`
}

// optionsV1 adds the version key, the only version this binding and ABI 1.1 know.
type optionsV1 struct {
	Version int `json:"version"`
	Options
}

type ShuangpinOptions struct {
	// Profile is xiaohe, ziranma, shoudao, microsoft, smart_abc or custom.
	Profile          string           `json:"profile,omitempty"`
	Custom           *ShuangpinCustom `json:"custom,omitempty"`
	PreeditShowsKeys *bool            `json:"preedit_shows_keys,omitempty"`
}

// ShuangpinCustom is the key table of the custom profile; keys are lowercase letters or ';', with ü written v.
type ShuangpinCustom struct {
	Initials     map[string]string `json:"initials"`
	Finals       map[string]string `json:"finals"`
	ZeroInitials map[string]string `json:"zero_initials"`
}

type WubiOptions struct {
	// Profile is wubi86, wubi98 or wubixsj.
	Profile     string `json:"profile,omitempty"`
	MixedPinyin *bool  `json:"mixed_pinyin,omitempty"`
	ZWildcard   *bool  `json:"z_wildcard,omitempty"`
}

type VietnameseOptions struct {
	// InputMethod is telex or vni.
	InputMethod string `json:"input_method,omitempty"`
	// ToneStyle is modern or classic.
	ToneStyle string `json:"tone_style,omitempty"`
}

type KoreanOptions struct {
	// Layout is dubeolsik or romaja.
	Layout string `json:"layout,omitempty"`
}

type HelpcodeOptions struct {
	Enabled *bool `json:"enabled,omitempty"`
	// Schema is a table name under resources/helpcodes/, such as wubi86.
	Schema string `json:"schema,omitempty"`
}

type PunctuationOptions struct {
	Chinese *bool `json:"chinese,omitempty"`
	Paired  *bool `json:"paired,omitempty"`
	// Lock is follow, chinese or ascii.
	Lock string `json:"lock,omitempty"`
}

type EnglishOptions struct {
	MixedCandidates *bool `json:"mixed_candidates,omitempty"`
	// MinimumPrefix is 1 to 8.
	MinimumPrefix *uint32 `json:"minimum_prefix,omitempty"`
	// FirstPageCount is 1 to 3.
	FirstPageCount             *uint32 `json:"first_page_count,omitempty"`
	LearnOnEnter               *bool   `json:"learn_on_enter,omitempty"`
	LearnTypedSpellingsOnEnter *bool   `json:"learn_typed_spellings_on_enter,omitempty"`
}

// LanguageDictionaries are the database paths of the schemes that read their own dictionary.
type LanguageDictionaries struct {
	Cantonese string `json:"cantonese,omitempty"`
	Zhuyin    string `json:"zhuyin,omitempty"`
	Stroke    string `json:"stroke,omitempty"`
	Japanese  string `json:"japanese,omitempty"`
}

type FrequencyOptions struct {
	// Mode is disabled, pin, halve, linear or promote.
	Mode string `json:"mode,omitempty"`
	// TriggerCount is 1 to 10.
	TriggerCount *uint32 `json:"trigger_count,omitempty"`
	// LinearStep is 1 to 10.
	LinearStep *uint32 `json:"linear_step,omitempty"`
}

type ExpressiveOptions struct {
	EmojiCandidates   *bool `json:"emoji_candidates,omitempty"`
	KaomojiCandidates *bool `json:"kaomoji_candidates,omitempty"`
	SymbolCandidates  *bool `json:"symbol_candidates,omitempty"`
}

type LocalModesOptions struct {
	Unicode           *bool `json:"unicode,omitempty"`
	DateTime          *bool `json:"date_time,omitempty"`
	DateTimeInline    *bool `json:"date_time_inline,omitempty"`
	DateTimeMenu      *bool `json:"date_time_menu,omitempty"`
	QuickPhrase       *bool `json:"quick_phrase,omitempty"`
	Emoji             *bool `json:"emoji,omitempty"`
	Kaomoji           *bool `json:"kaomoji,omitempty"`
	SuperJianpin      *bool `json:"super_jianpin,omitempty"`
	TemporaryEnglish  *bool `json:"temporary_english,omitempty"`
	TemporaryJapanese *bool `json:"temporary_japanese,omitempty"`
	Expression        *bool `json:"expression,omitempty"`
	Chaizi            *bool `json:"chaizi,omitempty"`
	Symbol            *bool `json:"symbol,omitempty"`
	ShiftLetterEntry  *bool `json:"shift_letter_entry,omitempty"`
}

// Entry is one personal dictionary entry.
type Entry struct {
	// Kind is pinyin, wubi, wubi98, wubixsj, quick_phrase or english.
	Kind  string `json:"kind"`
	Key   string `json:"key"`
	Value string `json:"value"`
	// Weight 0 leaves the key out of a new entry (UserDictValidate, UserDictEdit's Replacement) and the library applies its default weight, since a new entry may not weigh 0. UserDictEdit always sends Previous's weight, which may be 0 for a listed row.
	Weight int64 `json:"weight,omitempty"`
}

// listedEntry is Entry with its weight always written, for a row matched exactly against the list.
type listedEntry struct {
	Kind   string `json:"kind"`
	Key    string `json:"key"`
	Value  string `json:"value"`
	Weight int64  `json:"weight"`
}

// UserDictPage is the JSON of msime_engine_user_dict_list.
type UserDictPage struct {
	Entries []Entry `json:"entries"`
	HasMore bool    `json:"has_more"`
}

// UserDictEdit is the JSON of msime_engine_user_dict_edit: only Replacement adds, only Previous deletes (it must equal the listed entry), both replace. RequestID (1 to 128 of [A-Za-z0-9_-]) makes a retried edit apply once.
type UserDictEdit struct {
	Previous    *Entry
	Replacement *Entry
	RequestID   string
}

// MarshalJSON writes Previous with its weight even when it is 0: a listed row can weigh 0, and a default weight would no longer match it.
func (e UserDictEdit) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Previous    *listedEntry `json:"previous"`
		Replacement *Entry       `json:"replacement"`
		RequestID   string       `json:"request_id,omitempty"`
	}{(*listedEntry)(e.Previous), e.Replacement, e.RequestID})
}
