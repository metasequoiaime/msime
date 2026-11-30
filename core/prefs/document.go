package prefs

import (
	"bytes"
	"errors"
	"slices"
	"strconv"

	"github.com/go-json-experiment/json/jsontext"

	"msime/core/base/sjson"
)

// The document written to preferences.json (document_for_disk, preferences.rs:5306-5323) and the acceptance test of a salvaged or patched preferences object (acceptable_preferences, :5356-5360).
//
// Rust builds the disk document as a serde_json::Value, a key-sorted tree, so preferences.json holds every object with its keys sorted, not in field order. The Go tree is map[string]any with the number types sjson uses for any (uint64, int64, float64), which sjson writes back as serde_json writes a Value.

// DocumentForDisk is document_for_disk without the unknown members the store carries back (restore_unknown_fields, which the store applies to the "preferences" object of the result): the snapshot {"format_version", "preferences", "revision"} as a tree, with touch_text_edit_button_order left out of the preferences while it equals DefaultTextEditButtonOrder. Released Android 0.6.0, HarmonyOS 0.3.0-beta, macOS 0.55.0 and Linux 0.14.0 know only seven actions and cannot read an order with select_line, while they read a missing order as their own default; the order is left out only on disk, the encoded Preferences keeps it.
func DocumentForDisk(formatVersion uint32, revision uint64, preferences Preferences) (map[string]any, error) {
	encoded, err := sjson.Marshal(preferences)
	if err != nil {
		return nil, &PreferencesError{Kind: PreferencesJSON, Err: err}
	}
	tree, err := preferencesExactTree(encoded)
	if err != nil {
		return nil, &PreferencesError{Kind: PreferencesJSON, Err: err}
	}
	object := tree.(map[string]any)
	if slices.Equal(preferences.TouchTextEditButtonOrder, DefaultTextEditButtonOrder()) {
		delete(object, "touch_text_edit_button_order")
	}
	return map[string]any{
		"format_version": uint64(formatVersion),
		"revision":       revision,
		"preferences":    object,
	}, nil
}

// AcceptablePreferences is acceptable_preferences (preferences.rs:5356-5360): whether candidate, a preferences object, reads as Preferences and passes Validate, i.e. whether load would accept it.
func AcceptablePreferences(candidate map[string]any) bool {
	encoded, err := sjson.Marshal(candidate)
	if err != nil {
		return false
	}
	var preferences Preferences
	if sjson.Unmarshal(encoded, &preferences) != nil {
		return false
	}
	return preferences.Validate() == nil
}

// preferencesExactTree reads JSON that sjson wrote into the tree serde_json::to_value would have built from the same value: objects as map[string]any, arrays as []any, numbers typed as sjson's any (uint64 for a non-negative integer, int64 for a negative one, float64 otherwise). Unlike sjson.Unmarshal into any, which reproduces serde_json's parser, a float is read correctly rounded: the text is the shortest form of a float64 that serde_json::to_value would have kept exactly, and the correctly rounded reading gives that float64 back, so writing the tree again reproduces the text.
func preferencesExactTree(data []byte) (any, error) {
	dec := jsontext.NewDecoder(bytes.NewReader(data))
	value, err := preferencesReadExact(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.ReadToken(); err == nil {
		return nil, errors.New("prefs: trailing data after the encoded preferences")
	}
	return value, nil
}

func preferencesReadExact(dec *jsontext.Decoder) (any, error) {
	token, err := dec.ReadToken()
	if err != nil {
		return nil, err
	}
	switch token.Kind() {
	case 'n':
		return nil, nil
	case 't', 'f':
		return token.Bool(), nil
	case '"':
		return token.String(), nil
	case '0':
		return preferencesExactNumber(token.String())
	case '[':
		list := []any{}
		for dec.PeekKind() != ']' {
			element, err := preferencesReadExact(dec)
			if err != nil {
				return nil, err
			}
			list = append(list, element)
		}
		if _, err := dec.ReadToken(); err != nil {
			return nil, err
		}
		return list, nil
	case '{':
		object := map[string]any{}
		for dec.PeekKind() != '}' {
			token, err := dec.ReadToken()
			if err != nil {
				return nil, err
			}
			// A token is valid only until the next read.
			name := token.String()
			member, err := preferencesReadExact(dec)
			if err != nil {
				return nil, err
			}
			object[name] = member
		}
		if _, err := dec.ReadToken(); err != nil {
			return nil, err
		}
		return object, nil
	}
	return nil, errors.New("prefs: unexpected JSON token")
}

// preferencesExactNumber types a number as sjson's any does, reading a float correctly rounded.
func preferencesExactNumber(text string) (any, error) {
	if u, err := strconv.ParseUint(text, 10, 64); err == nil {
		return u, nil
	}
	if i, err := strconv.ParseInt(text, 10, 64); err == nil {
		return i, nil
	}
	return strconv.ParseFloat(text, 64)
}
