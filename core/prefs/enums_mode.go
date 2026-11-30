package prefs

import (
	"runtime"
	"strings"
	"unicode"

	"msime/core/base/sjson"
)

// ---- DefaultImeMode ----

// DefaultImeMode is the state a new focus session starts in (preferences.rs:1012-1033). Its default depends on the platform, so it is DefaultDefaultImeMode, not the zero value; the zero value is Chinese.
type DefaultImeMode uint8

const (
	DefaultImeModeChinese DefaultImeMode = iota
	DefaultImeModeEnglish
)

var enumsDefaultImeModeCodec = enumsCodec{rust: "DefaultImeMode", names: []string{"chinese", "english"}}

// DefaultDefaultImeMode is DefaultImeMode::default: English on Windows, as the source product's factory template starts, Chinese everywhere else. It answers only for a document without the key; a stored value is never changed.
func DefaultDefaultImeMode() DefaultImeMode {
	if runtime.GOOS == "windows" {
		return DefaultImeModeEnglish
	}
	return DefaultImeModeChinese
}

func (m DefaultImeMode) String() string { return enumsDefaultImeModeCodec.name(uint8(m)) }

func ParseDefaultImeMode(s string) (DefaultImeMode, bool) {
	v, ok := enumsDefaultImeModeCodec.parse(s)
	return DefaultImeMode(v), ok
}

func (m DefaultImeMode) MarshalText() ([]byte, error) {
	return enumsDefaultImeModeCodec.marshalText(uint8(m))
}

func (m *DefaultImeMode) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsDefaultImeModeCodec, data, m)
}

// ---- ImeModeScope ----

// ImeModeScope is whether the Chinese/English mode is kept per application or globally (preferences.rs:1035-1041).
type ImeModeScope uint8

const (
	ImeModeScopeApp ImeModeScope = iota
	ImeModeScopeGlobal
)

var enumsImeModeScopeCodec = enumsCodec{rust: "ImeModeScope", names: []string{"app", "global"}}

func (s ImeModeScope) String() string { return enumsImeModeScopeCodec.name(uint8(s)) }

func ParseImeModeScope(s string) (ImeModeScope, bool) {
	v, ok := enumsImeModeScopeCodec.parse(s)
	return ImeModeScope(v), ok
}

func (s ImeModeScope) MarshalText() ([]byte, error) {
	return enumsImeModeScopeCodec.marshalText(uint8(s))
}

func (s *ImeModeScope) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsImeModeScopeCodec, data, s)
}

// ---- AppInputModeRule ----

// AppInputModeRule is the starting mode an application exception fixes (preferences.rs:1043-1050). It has no Rust Default; the zero value is Chinese.
type AppInputModeRule uint8

const (
	AppInputModeChinese AppInputModeRule = iota
	AppInputModeEnglish
)

var enumsAppInputModeRuleCodec = enumsCodec{rust: "AppInputModeRule", names: []string{"chinese", "english"}}

func (r AppInputModeRule) String() string { return enumsAppInputModeRuleCodec.name(uint8(r)) }

func ParseAppInputModeRule(s string) (AppInputModeRule, bool) {
	v, ok := enumsAppInputModeRuleCodec.parse(s)
	return AppInputModeRule(v), ok
}

func (r AppInputModeRule) MarshalText() ([]byte, error) {
	return enumsAppInputModeRuleCodec.marshalText(uint8(r))
}

func (r *AppInputModeRule) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsAppInputModeRuleCodec, data, r)
}

// The bounds of the application exception table and of an application identifier (preferences.rs:1052-1054): 32 entries of at most 64 bytes stay within about 2.6 KB of the Windows Server snapshot and the iOS bridge document.
const (
	MaxAppInputModeRules        = 32
	MaxAppInputModeRuleIDBytes  = 64
	enumsAppIdentifierSeparator = "\\/"
)

// ValidAppListIdentifier is valid_app_list_identifier (preferences.rs:1056-1064): a macOS bundle id, a Windows executable base name or the program name a Linux input method framework reports; non-empty, at most MaxAppInputModeRuleIDBytes bytes, no surrounding white space, no control character and no path separator.
func ValidAppListIdentifier(id string) bool {
	return id != "" &&
		len(id) <= MaxAppInputModeRuleIDBytes &&
		strings.TrimFunc(id, unicode.IsSpace) == id &&
		!strings.ContainsFunc(id, unicode.IsControl) &&
		!strings.ContainsAny(id, enumsAppIdentifierSeparator)
}

// ValidAppInputModeRules is valid_app_input_mode_rules (preferences.rs:1066-1073): at most MaxAppInputModeRules entries, every key a valid identifier, and no two keys equal ignoring ASCII case, since Windows compares process names that way.
func ValidAppInputModeRules(rules map[string]AppInputModeRule) bool {
	if len(rules) > MaxAppInputModeRules {
		return false
	}
	seen := make(map[string]bool, len(rules))
	for id := range rules {
		lower := enumsASCIILower(id)
		if !ValidAppListIdentifier(id) || seen[lower] {
			return false
		}
		seen[lower] = true
	}
	return true
}

// ValidAppIdentifierList is valid_app_identifier_list (preferences.rs:1075-1082): the same rule for an application list.
func ValidAppIdentifierList(apps []string) bool {
	if len(apps) > MaxAppInputModeRules {
		return false
	}
	seen := make(map[string]bool, len(apps))
	for _, id := range apps {
		lower := enumsASCIILower(id)
		if !ValidAppListIdentifier(id) || seen[lower] {
			return false
		}
		seen[lower] = true
	}
	return true
}

// enumsASCIILower is str::to_ascii_lowercase.
func enumsASCIILower(value string) string {
	out := []byte(value)
	for i, b := range out {
		if b >= 'A' && b <= 'Z' {
			out[i] = b + ('a' - 'A')
		}
	}
	return string(out)
}

// enumsEqualIgnoreASCIICase is str::eq_ignore_ascii_case.
func enumsEqualIgnoreASCIICase(a, b string) bool {
	return len(a) == len(b) && enumsASCIILower(a) == enumsASCIILower(b)
}

// ---- CrossCommitSpacing ----

// CrossCommitSpacing adds a space only at the seam between new input and the text before it (preferences.rs:1084-1107), #[serde(default, deny_unknown_fields)]. Off by default; the excluded applications follow the shared identifier rule. The zero value is the default.
type CrossCommitSpacing struct {
	_            sjson.DenyUnknownFields
	Enabled      bool     `json:"enabled"`
	ExcludedApps []string `json:"excluded_apps"`
}

// Validate is CrossCommitSpacing::validate.
func (s CrossCommitSpacing) Validate() bool { return ValidAppIdentifierList(s.ExcludedApps) }

// EnabledForApplication is CrossCommitSpacing::enabled_for_application: on, application a valid identifier, and not excluded (ASCII case-insensitively).
func (s CrossCommitSpacing) EnabledForApplication(application string) bool {
	if !s.Enabled || !ValidAppListIdentifier(application) {
		return false
	}
	for _, entry := range s.ExcludedApps {
		if enumsEqualIgnoreASCIICase(entry, application) {
			return false
		}
	}
	return true
}

// UnmarshalJSON starts from the default and rejects unknown members, as #[serde(default, deny_unknown_fields)] does.
func (s *CrossCommitSpacing) UnmarshalJSON(data []byte) error {
	type plain CrossCommitSpacing
	var v plain
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*s = CrossCommitSpacing(v)
	return nil
}

// ---- CharacterWidthPreference ----

// CharacterWidthPreference is the width desktop hosts use for printable ASCII output (preferences.rs:1108-1115), separate from whether the floating toolbar shows the switch.
type CharacterWidthPreference uint8

const (
	CharacterWidthHalfwidth CharacterWidthPreference = iota
	CharacterWidthFullwidth
)

var enumsCharacterWidthPreferenceCodec = enumsCodec{rust: "CharacterWidthPreference", names: []string{"halfwidth", "fullwidth"}}

func (w CharacterWidthPreference) String() string {
	return enumsCharacterWidthPreferenceCodec.name(uint8(w))
}

func ParseCharacterWidthPreference(s string) (CharacterWidthPreference, bool) {
	v, ok := enumsCharacterWidthPreferenceCodec.parse(s)
	return CharacterWidthPreference(v), ok
}

func (w CharacterWidthPreference) MarshalText() ([]byte, error) {
	return enumsCharacterWidthPreferenceCodec.marshalText(uint8(w))
}

func (w *CharacterWidthPreference) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsCharacterWidthPreferenceCodec, data, w)
}
