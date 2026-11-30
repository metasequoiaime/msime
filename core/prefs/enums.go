package prefs

import (
	"fmt"
	"strings"

	"msime/core/base/sjson"
)

// enumsCodec holds the serde names of a unit enum, indexed by the Go value (the Rust #[default] variant at index 0).
type enumsCodec struct {
	rust  string
	names []string
	// declared is the Rust declaration order when it differs from names (the default moved to index 0); serde's unknown variant error lists the variants in that order.
	declared []string
}

func (c *enumsCodec) name(v uint8) string {
	if int(v) < len(c.names) {
		return c.names[v]
	}
	return ""
}

func (c *enumsCodec) parse(name string) (uint8, bool) {
	for i, candidate := range c.names {
		if candidate == name {
			return uint8(i), true
		}
	}
	return 0, false
}

func (c *enumsCodec) marshalText(v uint8) ([]byte, error) {
	name := c.name(v)
	if name == "" {
		return nil, fmt.Errorf("prefs: invalid %s %d", c.rust, v)
	}
	return []byte(name), nil
}

// fromValue reads a decoded JSON value as serde's derived Deserialize of a unit enum does.
func (c *enumsCodec) fromValue(value any) (uint8, error) {
	name, err := enumsVariantName(value, c.rust)
	if err != nil {
		return 0, err
	}
	v, ok := c.parse(name)
	if !ok {
		declared := c.declared
		if declared == nil {
			declared = c.names
		}
		return 0, enumsUnknownVariant(name, declared)
	}
	return v, nil
}

// enumsDecodeStrict is UnmarshalJSON for an enum with a derived Deserialize: a known name or serde_json's {"name": null} form, an error otherwise.
func enumsDecodeStrict[T ~uint8](c *enumsCodec, data []byte, dst *T) error {
	var value any
	if err := sjson.Unmarshal(data, &value); err != nil {
		return err
	}
	v, err := c.fromValue(value)
	if err != nil {
		return err
	}
	*dst = T(v)
	return nil
}

// enumsDecodeLenient is UnmarshalJSON for an enum whose Deserialize reads String::deserialize and then parse(..).unwrap_or_default(): an unknown string is the default (the zero value), anything that is not a string is an error.
func enumsDecodeLenient[T ~uint8](c *enumsCodec, data []byte, dst *T) error {
	var name string
	if err := sjson.Unmarshal(data, &name); err != nil {
		return err
	}
	v, _ := c.parse(name)
	*dst = T(v)
	return nil
}

// enumsVariantName returns the variant name serde_json's enum deserializer takes from a value: a string, or the key of an object whose only member is null (the externally tagged form of a unit variant).
func enumsVariantName(value any, rust string) (string, error) {
	switch v := value.(type) {
	case string:
		return v, nil
	case map[string]any:
		if len(v) != 1 {
			return "", fmt.Errorf("invalid value: map with %d members, expected map with a single key", len(v))
		}
		for name, inner := range v {
			if inner != nil {
				return "", fmt.Errorf("invalid type: %s, expected unit", enumsDescribe(inner))
			}
			return name, nil
		}
	}
	return "", fmt.Errorf("invalid type: %s, expected value of enum %s", enumsDescribe(value), rust)
}

// enumsDescribe names a decoded JSON value the way serde's Unexpected does in an invalid type error.
func enumsDescribe(value any) string {
	switch v := value.(type) {
	case nil:
		return "null"
	case bool:
		return fmt.Sprintf("boolean `%t`", v)
	case string:
		return fmt.Sprintf("string %q", v)
	case uint64:
		return fmt.Sprintf("integer `%d`", v)
	case int64:
		return fmt.Sprintf("integer `%d`", v)
	case float64:
		return fmt.Sprintf("floating point `%v`", v)
	case []any:
		return "sequence"
	case map[string]any:
		return "map"
	}
	return fmt.Sprintf("%T", value)
}

// enumsUnknownVariant is serde's error for a unit enum read from a string it does not name.
func enumsUnknownVariant(value string, names []string) error {
	quoted := make([]string, len(names))
	for i, name := range names {
		quoted[i] = "`" + name + "`"
	}
	return fmt.Errorf("unknown variant `%s`, expected one of %s", value, strings.Join(quoted, ", "))
}

// ---- AccountPreferenceValue ----

// AccountPreferenceKind is the variant of an AccountPreferenceValue.
type AccountPreferenceKind uint8

const (
	AccountPreferenceBoolean AccountPreferenceKind = iota
	AccountPreferenceInteger
	AccountPreferenceNumber
	AccountPreferenceString
)

// String is AccountPreferenceValue::kind for this variant.
func (k AccountPreferenceKind) String() string {
	switch k {
	case AccountPreferenceBoolean:
		return "boolean"
	case AccountPreferenceInteger:
		return "integer"
	case AccountPreferenceNumber:
		return "number"
	case AccountPreferenceString:
		return "string"
	}
	return ""
}

// AccountPreferenceValue is a value the account preferences interface accepts, AccountPreferenceValue (preferences.rs:56-64), #[serde(untagged)] over Boolean(bool), Integer(i64), Number(f64) and String(String). Only these scalars on purpose: credentials, arbitrary JSON objects and typed content never pass this boundary. The zero value is Boolean(false).
type AccountPreferenceValue struct {
	kind    AccountPreferenceKind
	boolean bool
	integer int64
	number  float64
	text    string
}

// AccountBoolean is AccountPreferenceValue::Boolean.
func AccountBoolean(v bool) AccountPreferenceValue {
	return AccountPreferenceValue{kind: AccountPreferenceBoolean, boolean: v}
}

// AccountInteger is AccountPreferenceValue::Integer.
func AccountInteger(v int64) AccountPreferenceValue {
	return AccountPreferenceValue{kind: AccountPreferenceInteger, integer: v}
}

// AccountNumber is AccountPreferenceValue::Number.
func AccountNumber(v float64) AccountPreferenceValue {
	return AccountPreferenceValue{kind: AccountPreferenceNumber, number: v}
}

// AccountString is AccountPreferenceValue::String.
func AccountString(v string) AccountPreferenceValue {
	return AccountPreferenceValue{kind: AccountPreferenceString, text: v}
}

// Kind is the variant; Kind().String() is AccountPreferenceValue::kind.
func (v AccountPreferenceValue) Kind() AccountPreferenceKind { return v.kind }

// Bool returns the Boolean payload; ok is false for another variant.
func (v AccountPreferenceValue) Bool() (value, ok bool) {
	return v.boolean, v.kind == AccountPreferenceBoolean
}

// Integer returns the Integer payload; ok is false for another variant.
func (v AccountPreferenceValue) Integer() (int64, bool) {
	return v.integer, v.kind == AccountPreferenceInteger
}

// Number returns the Number payload; ok is false for another variant.
func (v AccountPreferenceValue) Number() (float64, bool) {
	return v.number, v.kind == AccountPreferenceNumber
}

// Text returns the String payload; ok is false for another variant.
func (v AccountPreferenceValue) Text() (string, bool) {
	return v.text, v.kind == AccountPreferenceString
}

// MarshalJSON writes the payload as serde writes an untagged variant: a bool, an integer, a float in serde_json's form (1.0) or a string.
func (v AccountPreferenceValue) MarshalJSON() ([]byte, error) {
	switch v.kind {
	case AccountPreferenceBoolean:
		return sjson.Marshal(v.boolean)
	case AccountPreferenceInteger:
		return sjson.Marshal(v.integer)
	case AccountPreferenceNumber:
		return sjson.Marshal(v.number)
	case AccountPreferenceString:
		return sjson.Marshal(v.text)
	}
	return nil, fmt.Errorf("prefs: invalid AccountPreferenceValue kind %d", v.kind)
}

// UnmarshalJSON tries the variants in declaration order as serde's untagged enum does: a bool, an integer that fits i64, any other number as f64 (a u64 above i64::MAX too), a string. null, arrays and objects match no variant.
func (v *AccountPreferenceValue) UnmarshalJSON(data []byte) error {
	var value any
	if err := sjson.Unmarshal(data, &value); err != nil {
		return err
	}
	switch value := value.(type) {
	case bool:
		*v = AccountBoolean(value)
	case int64:
		*v = AccountInteger(value)
	case uint64:
		if value <= 1<<63-1 {
			*v = AccountInteger(int64(value))
		} else {
			*v = AccountNumber(float64(value))
		}
	case float64:
		*v = AccountNumber(value)
	case string:
		*v = AccountString(value)
	default:
		return fmt.Errorf("data did not match any variant of untagged enum AccountPreferenceValue")
	}
	return nil
}

// ---- UpdateChannel ----

// UpdateChannel is the release channel desktop apps follow when they check for updates (preferences.rs:79-125). An unknown string reads as Stable; the default is not written.
type UpdateChannel uint8

const (
	UpdateChannelStable UpdateChannel = iota
	UpdateChannelBeta
	UpdateChannelNightly
)

var enumsUpdateChannelCodec = enumsCodec{rust: "UpdateChannel", names: []string{"stable", "beta", "nightly"}}

// String is UpdateChannel::as_str.
func (c UpdateChannel) String() string { return enumsUpdateChannelCodec.name(uint8(c)) }

// ParseUpdateChannel is UpdateChannel::parse: exactly stable, beta or nightly.
func ParseUpdateChannel(s string) (UpdateChannel, bool) {
	v, ok := enumsUpdateChannelCodec.parse(s)
	return UpdateChannel(v), ok
}

func (c UpdateChannel) MarshalText() ([]byte, error) {
	return enumsUpdateChannelCodec.marshalText(uint8(c))
}

// UnmarshalJSON reads an unknown string as Stable and fails on anything that is not a string.
func (c *UpdateChannel) UnmarshalJSON(data []byte) error {
	return enumsDecodeLenient(&enumsUpdateChannelCodec, data, c)
}

// ---- CandidateTranslationScope ----

// CandidateTranslationScope is which candidates get a translation line (engine-runtime prefs/types.rs:33-70). An unknown string reads as Highlighted.
type CandidateTranslationScope uint8

const (
	CandidateTranslationHighlighted CandidateTranslationScope = iota
	CandidateTranslationAll
)

var enumsCandidateTranslationScopeCodec = enumsCodec{rust: "CandidateTranslationScope", names: []string{"highlighted", "all"}}

// String is CandidateTranslationScope::as_str.
func (s CandidateTranslationScope) String() string {
	return enumsCandidateTranslationScopeCodec.name(uint8(s))
}

// ParseCandidateTranslationScope is CandidateTranslationScope::parse.
func ParseCandidateTranslationScope(s string) (CandidateTranslationScope, bool) {
	v, ok := enumsCandidateTranslationScopeCodec.parse(s)
	return CandidateTranslationScope(v), ok
}

func (s CandidateTranslationScope) MarshalText() ([]byte, error) {
	return enumsCandidateTranslationScopeCodec.marshalText(uint8(s))
}

// UnmarshalJSON reads an unknown string as Highlighted and fails on anything that is not a string.
func (s *CandidateTranslationScope) UnmarshalJSON(data []byte) error {
	return enumsDecodeLenient(&enumsCandidateTranslationScopeCodec, data, s)
}

// ---- TraditionalVariant ----

// TraditionalVariant is the OpenCC configuration traditional output uses (engine-runtime chinese_conversion.rs:37-63), stored by its configuration name.
type TraditionalVariant uint8

const (
	// TraditionalStandard is s2t.json, standard OpenCC traditional.
	TraditionalStandard TraditionalVariant = iota
	// TraditionalTaiwan is s2tw.json, Taiwan glyphs.
	TraditionalTaiwan
	// TraditionalTaiwanPhrases is s2twp.json, Taiwan glyphs and Taiwan idioms.
	TraditionalTaiwanPhrases
)

var enumsTraditionalVariantCodec = enumsCodec{rust: "TraditionalVariant", names: []string{"s2t", "s2tw", "s2twp"}}

func (v TraditionalVariant) String() string { return enumsTraditionalVariantCodec.name(uint8(v)) }

// ParseTraditionalVariant reads a configuration name.
func ParseTraditionalVariant(s string) (TraditionalVariant, bool) {
	v, ok := enumsTraditionalVariantCodec.parse(s)
	return TraditionalVariant(v), ok
}

// TraditionalVariantFromCode is TraditionalVariant::from_code, the C interface number: 0 s2t, 1 s2tw, 2 s2twp.
func TraditionalVariantFromCode(code uint32) (TraditionalVariant, bool) {
	if code > 2 {
		return 0, false
	}
	return TraditionalVariant(code), true
}

func (v TraditionalVariant) MarshalText() ([]byte, error) {
	return enumsTraditionalVariantCodec.marshalText(uint8(v))
}

func (v *TraditionalVariant) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&enumsTraditionalVariantCodec, data, v)
}
