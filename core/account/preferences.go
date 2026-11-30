package account

import (
	"maps"
	"math"

	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/text"
	"msime/core/prefs"
)

const maxPreferenceFields = 512
const maxPreferenceKeyBytes = 128

// 标量逐项交给已有 AccountPreferenceValue 解码器；同名键先出现的非法值不能被后面的合法值覆盖。
type Preferences struct {
	_        serde.Serde                             `serde:"AccountPreferences"`
	Revision int64                                   `serde:"revision" json:"revision"`
	Settings map[string]prefs.AccountPreferenceValue `serde:"settings" json:"settings"`
}

type PreferenceField struct {
	_         serde.Serde `serde:"AccountPreferenceField"`
	ValueType string      `serde:"type" json:"type"`
}

type PreferenceSchema struct {
	_                serde.Serde                `serde:"AccountPreferenceSchema"`
	Fields           map[string]PreferenceField `serde:"fields" json:"fields"`
	MaximumBytes     uint                       `serde:"maximum_bytes,alias=maximumBytes" json:"maximum_bytes"`
	UpdateMode       string                     `serde:"update_mode,alias=updateMode" json:"update_mode"`
	RevisionRequired bool                       `serde:"revision_required,alias=revisionRequired" json:"revision_required"`
}

func validPreferenceKey(key string) bool {
	return key != "" && len(key) <= maxPreferenceKeyBytes && text.IsASCIIIdentifierWithDots(key)
}

func ValidatePreferences(value Preferences) error {
	if value.Revision < 0 || len(value.Settings) > maxPreferenceFields {
		return Unavailable
	}
	for key, scalar := range value.Settings {
		if !validPreferenceKey(key) {
			return Unavailable
		}
		if number, ok := scalar.Number(); ok && (math.IsNaN(number) || math.IsInf(number, 0)) {
			return Unavailable
		}
		if value, ok := scalar.Text(); ok && !text.IsBoundedText(value, maxJSONBytes) {
			return Unavailable
		}
	}
	return nil
}

func ValidatePreferenceSchema(schema PreferenceSchema) error {
	if len(schema.Fields) > maxPreferenceFields || schema.MaximumBytes < 1 || schema.MaximumBytes > maxJSONBytes || schema.UpdateMode != "replace" || !schema.RevisionRequired {
		return Unavailable
	}
	for key, field := range schema.Fields {
		if !validPreferenceKey(key) {
			return Unavailable
		}
		switch field.ValueType {
		case "boolean", "integer", "number", "string":
		default:
			return Unavailable
		}
	}
	return nil
}

func MergePreferences(base Preferences, replacing map[string]prefs.AccountPreferenceValue, schema PreferenceSchema) (Preferences, error) {
	if err := ValidatePreferences(base); err != nil {
		return Preferences{}, err
	}
	if err := ValidatePreferenceSchema(schema); err != nil {
		return Preferences{}, err
	}
	settings := maps.Clone(base.Settings)
	if settings == nil {
		settings = make(map[string]prefs.AccountPreferenceValue)
	}
	for key, value := range replacing {
		field, ok := schema.Fields[key]
		if !ok || field.ValueType != value.Kind().String() && !(field.ValueType == "number" && value.Kind() == prefs.AccountPreferenceInteger) {
			return Preferences{}, Invalid
		}
		settings[key] = value
	}
	merged := Preferences{Revision: base.Revision, Settings: settings}
	if err := ValidatePreferences(merged); err != nil {
		return Preferences{}, err
	}
	data, err := sjson.Marshal(merged)
	if err != nil || len(data) > int(min(schema.MaximumBytes, maxJSONBytes)) {
		return Preferences{}, Invalid
	}
	return merged, nil
}

type PagePreferenceSchema struct {
	Fields           map[string]PreferenceField `json:"fields"`
	MaximumBytes     uint                       `json:"maximumBytes"`
	UpdateMode       string                     `json:"updateMode"`
	RevisionRequired bool                       `json:"revisionRequired"`
}

func PreferenceSchemaForPage(schema PreferenceSchema) PagePreferenceSchema {
	return PagePreferenceSchema{Fields: maps.Clone(schema.Fields), MaximumBytes: schema.MaximumBytes, UpdateMode: schema.UpdateMode, RevisionRequired: schema.RevisionRequired}
}
