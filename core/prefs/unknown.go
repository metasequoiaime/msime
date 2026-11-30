package prefs

import (
	"errors"
	"reflect"
	"slices"
	"strings"

	jsonv2 "github.com/go-json-experiment/json"

	"msime/core/base/serde"
	"msime/core/base/sjson"
)

// Members a document holds that this version does not know, carried from the read to the next save so an older build neither rejects nor erases what a newer one wrote: UnknownPreferenceField, deserialize_keeping_unknown, object_key_path, NEWER_VALUE_LISTS, newer_list_values and restore_unknown_fields (crates/client-core/src/preferences.rs:5192-5355).
//
// Rust learns the unknown keys from serde_ignored while serde deserializes the document. Go reads the document with sjson and then walks the same tree against the Go types (unknownCollect), reporting what serde_ignored reports: a member of a struct the struct does not declare, by its path of object keys from the root. Map keys are data, never unknown, but the values under them are walked; arrays are not walked (object_key_path returns None below a sequence element), and neither are the values serde reads through serde_json::Value or an untagged enum (unknownOpaqueMembers, unknownReadForms), because serde_ignored sees nothing ignored inside those.

// preferencesUnknownField is UnknownPreferenceField (preferences.rs:5245-5253): the path of object keys from the preferences object and the member's value as sjson reads any. With elements set, value is the []any of elements of the array at path that this version dropped when reading (unknownNewerListValues), to be appended to the array this version writes; otherwise it is the member's own value.
type preferencesUnknownField struct {
	path     []string
	value    any
	elements bool
}

// unknownNewerValueList is one entry of NEWER_VALUE_LISTS (preferences.rs:5192-5201): a list whose names a newer version may extend, as a path from the preferences object, and the test that one element is such a newer name.
type unknownNewerValueList struct {
	path    []string
	isNewer func(any) bool
}

// unknownNewerValueLists is NEWER_VALUE_LISTS: only lists every document writes, so the list is there to append to on the next save. A list that only orders its elements (the text edit panel) is not here; a newer version adds what it misses itself.
var unknownNewerValueLists = [...]unknownNewerValueList{
	{path: []string{"touch_keyboard_schemes", "enabled"}, isNewer: IsNewerStoredTouchKeyboardScheme},
	{path: []string{"fuzzy_pinyin", "rules"}, isNewer: unknownIsNewerFuzzyPinyinRule},
}

// unknownIsNewerFuzzyPinyinRule is is_newer_fuzzy_pinyin_rule (preferences.rs:5203-5205): a string that is not a rule name this version knows.
func unknownIsNewerFuzzyPinyinRule(value any) bool {
	name, ok := value.(string)
	if !ok {
		return false
	}
	_, known := ParseFuzzyPinyinRule(name)
	return !known
}

// unknownNewerListValues is newer_list_values (preferences.rs:5207-5243): in preferences (the preferences object of a document, as sjson reads any) the values a newer version wrote that this version drops when reading, to be put back on the next save: the unknown elements of each unknownNewerValueLists list, and the selected touch scheme when it is a scheme this version does not know.
func unknownNewerListValues(preferences any) []preferencesUnknownField {
	var newer []preferencesUnknownField
	for _, list := range unknownNewerValueLists {
		node, ok := unknownLookup(preferences, list.path...)
		if !ok {
			continue
		}
		elements, ok := node.([]any)
		if !ok {
			continue
		}
		var values []any
		for _, value := range elements {
			if list.isNewer(value) {
				values = append(values, value)
			}
		}
		if len(values) > 0 {
			newer = append(newer, preferencesUnknownField{path: slices.Clone(list.path), value: values, elements: true})
		}
	}
	if selected, ok := unknownLookup(preferences, "touch_keyboard_schemes", "selected"); ok && IsNewerStoredTouchKeyboardScheme(selected) {
		newer = append(newer, preferencesUnknownField{path: []string{"touch_keyboard_schemes", "selected"}, value: selected})
	}
	return newer
}

// unknownLookup follows keys through nested objects of a tree as sjson reads any, as serde_json::Value::get (or pointer with key tokens) does; ok is false when a key is missing or a node on the way is not an object.
func unknownLookup(node any, keys ...string) (any, bool) {
	for _, key := range keys {
		object, ok := node.(map[string]any)
		if !ok {
			return nil, false
		}
		node, ok = object[key]
		if !ok {
			return nil, false
		}
	}
	return node, true
}

// unknownDeserializeKeeping is deserialize_keeping_unknown (preferences.rs:5255-5288): document (a tree as sjson reads any) read as T, and the members below prefix (object keys from the root) that T does not declare, with their paths relative to prefix and their values from document. The paths are in the order serde visits them, which for a serde_json::Value is the keys' sorted order at each level, depth first.
//
// The tree is written back with sjson and read as T from those bytes, which is what serde_json::from_value does except that a float is read again from its shortest text; for every float serde_json itself wrote that gives the same float.
func unknownDeserializeKeeping[T any](document any, prefix []string) (T, []preferencesUnknownField, error) {
	var value T
	encoded, err := sjson.Marshal(document)
	if err != nil {
		return value, nil, err
	}
	if err := sjson.Unmarshal(encoded, &value); err != nil {
		// from_value 的语义错误没有文本位置；移除 Go 的自定义解码包装，保留具体拒绝原因。
		for {
			var semantic *jsonv2.SemanticError
			if !errors.As(err, &semantic) || semantic.Err == nil {
				break
			}
			err = semantic.Err
		}
		var position *serde.SerdeError
		if errors.As(err, &position) {
			err = &serde.SerdeError{Msg: position.Msg}
		}
		return value, nil, err
	}
	var all []preferencesUnknownField
	unknownCollect(reflect.TypeFor[T](), document, nil, &all)
	var unknown []preferencesUnknownField
	for _, field := range all {
		if len(field.path) < len(prefix) || !slices.Equal(field.path[:len(prefix)], prefix) {
			continue
		}
		unknown = append(unknown, preferencesUnknownField{path: field.path[len(prefix):], value: field.value})
	}
	return value, unknown, nil
}

// unknownReadForms maps a Go type to the type whose members serde actually reads it through, where the two differ: TouchKeyboardSchemePreferences is #[serde(from = "StoredTouchKeyboardSchemePreferences")] (engine-runtime prefs/types.rs:1350-1351), whose members are enabled and selected, both read as untagged values; NavigationPreferences also takes arrows under its #[serde(alias = "candidate_arrow_navigation")] (types.rs:997), which is a known member, not an ignored one.
var unknownReadForms = map[reflect.Type]reflect.Type{
	reflect.TypeFor[TouchKeyboardSchemePreferences](): reflect.TypeFor[enumsStoredTouchSchemes](),
	reflect.TypeFor[NavigationPreferences]():          reflect.TypeFor[sectionsInputNavigationIn](),
}

// unknownOpaqueMembers are the known members whose value serde reads through serde_json::Value, so serde_ignored reports nothing below them: usage_reporting_consent (deserialize_with = "reporting_consent::deserialize", preferences.rs:1709-1712, reporting_consent.rs:37-49).
var unknownOpaqueMembers = map[reflect.Type][]string{
	reflect.TypeFor[Preferences](): {"usage_reporting_consent"},
}

// unknownCollect walks value (a tree as sjson reads any) as the Go type t and appends to out every object member a struct does not declare, at path plus its key. Pointers are followed; a struct is walked through its read form (unknownReadForms) when the value is an object; a map's values are walked under their keys; anything else, an array included, ends the walk. A struct without any JSON member (a Rust enum or scalar newtype with a Go struct representation) is a leaf.
func unknownCollect(t reflect.Type, value any, path []string, out *[]preferencesUnknownField) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	object, ok := value.(map[string]any)
	if !ok {
		return
	}
	switch t.Kind() {
	case reflect.Map:
		for _, key := range unknownSortedKeys(object) {
			unknownCollect(t.Elem(), object[key], unknownChildPath(path, key), out)
		}
	case reflect.Struct:
		opaque := unknownOpaqueMembers[t]
		if form, ok := unknownReadForms[t]; ok {
			t = form
		}
		members := unknownStructMembers(t)
		if len(members) == 0 {
			return
		}
		for _, key := range unknownSortedKeys(object) {
			member, known := members[key]
			switch {
			case !known:
				*out = append(*out, preferencesUnknownField{path: unknownChildPath(path, key), value: object[key]})
			case slices.Contains(opaque, key):
			default:
				unknownCollect(member, object[key], unknownChildPath(path, key), out)
			}
		}
	}
}

// unknownStructMembers is the JSON member names of a struct type and their Go types, as github.com/go-json-experiment/json names them: the name of the json tag, else the Go field name; unexported and "-" fields left out; an embedded struct without a tag name inlined.
func unknownStructMembers(t reflect.Type) map[string]reflect.Type {
	members := map[string]reflect.Type{}
	for i := range t.NumField() {
		field := t.Field(i)
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name == "-" {
			continue
		}
		if field.Anonymous && name == "" {
			embedded := field.Type
			for embedded.Kind() == reflect.Pointer {
				embedded = embedded.Elem()
			}
			if embedded.Kind() == reflect.Struct {
				for inner, innerType := range unknownStructMembers(embedded) {
					if _, taken := members[inner]; !taken {
						members[inner] = innerType
					}
				}
				continue
			}
		}
		if !field.IsExported() {
			continue
		}
		if name == "" {
			name = field.Name
		}
		members[name] = field.Type
	}
	return members
}

func unknownSortedKeys(object map[string]any) []string {
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	// serde_json::Map without preserve_order is a BTreeMap<String, Value>: keys in the order of their UTF-8 bytes, which is Go's string order.
	slices.Sort(keys)
	return keys
}

func unknownChildPath(path []string, key string) []string {
	child := make([]string, len(path)+1)
	copy(child, path)
	child[len(path)] = key
	return child
}

// unknownRestore is restore_unknown_fields (preferences.rs:5325-5354): put the unknown members recorded at read time back into the preferences object this version wrote (a tree as DocumentForDisk builds it). A member whose parent object was not written this time (left out at its default) is not put back, since rebuilding half a known object from one unknown key would leave the reader without the other members; a key this version wrote wins. Unknown elements go to the end of the same array this version wrote, unless the array already holds an equal value.
func unknownRestore(preferences any, unknown []preferencesUnknownField) {
	for _, field := range unknown {
		if len(field.path) == 0 {
			continue
		}
		key := field.path[len(field.path)-1]
		node, ok := unknownLookup(preferences, field.path[:len(field.path)-1]...)
		if !ok {
			continue
		}
		parent, ok := node.(map[string]any)
		if !ok {
			continue
		}
		if field.elements {
			list, listOK := parent[key].([]any)
			values, valuesOK := field.value.([]any)
			if !listOK || !valuesOK {
				continue
			}
			for _, value := range values {
				if !slices.ContainsFunc(list, func(element any) bool { return unknownValuesEqual(element, value) }) {
					list = append(list, value)
				}
			}
			parent[key] = list
			continue
		}
		if _, written := parent[key]; !written {
			parent[key] = field.value
		}
	}
}

// unknownValuesEqual is PartialEq of serde_json::Value on trees as sjson reads any: numbers are equal only with the same representation (uint64, int64 or float64) and value, as serde_json::Number compares its PosInt, NegInt and Float; an empty array equals another whether nil or not.
func unknownValuesEqual(a, b any) bool {
	switch a := a.(type) {
	case []any:
		b, ok := b.([]any)
		return ok && slices.EqualFunc(a, b, unknownValuesEqual)
	case map[string]any:
		b, ok := b.(map[string]any)
		if !ok || len(a) != len(b) {
			return false
		}
		for key, value := range a {
			other, ok := b[key]
			if !ok || !unknownValuesEqual(value, other) {
				return false
			}
		}
		return true
	case nil:
		return b == nil
	case bool, string, uint64, int64, float64:
		return a == b
	}
	return reflect.DeepEqual(a, b)
}
