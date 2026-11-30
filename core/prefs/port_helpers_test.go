package prefs

import (
	"os"
	"reflect"
	"testing"

	"msime/core/base/sjson"
)

// Helpers shared by the ports of crates/client-core/src/preferences/tests.rs (port_a*_test.go, port_b*_test.go, port_c*_test.go). Each stands for one serde_json or tempfile idiom of the Rust tests, so a port reads like the test it ports.

// portTree is serde_json::to_value: v encoded through sjson and read back as a tree (objects map[string]any, arrays []any, numbers uint64, int64 or float64). A struct becomes a map[string]any.
func portTree(t *testing.T, v any) any {
	t.Helper()
	encoded, err := sjson.Marshal(v)
	if err != nil {
		t.Fatalf("encode %T: %v", v, err)
	}
	tree, err := preferencesExactTree(encoded)
	if err != nil {
		t.Fatalf("read back %T: %v", v, err)
	}
	return tree
}

// portObject is portTree of a value that encodes as a JSON object.
func portObject(t *testing.T, v any) map[string]any {
	t.Helper()
	object, ok := portTree(t, v).(map[string]any)
	if !ok {
		t.Fatalf("%T does not encode as an object", v)
	}
	return object
}

// portFrom is serde_json::from_value::<T>: the tree encoded through sjson and decoded as T.
func portFrom[T any](tree any) (T, error) {
	var value T
	encoded, err := sjson.Marshal(tree)
	if err != nil {
		return value, err
	}
	err = sjson.Unmarshal(encoded, &value)
	return value, err
}

// portMust is portFrom that fails the test on an error.
func portMust[T any](t *testing.T, tree any) T {
	t.Helper()
	value, err := portFrom[T](tree)
	if err != nil {
		t.Fatalf("decode %T: %v", value, err)
	}
	return value
}

// portRoundTrip is serde_json::from_str(&serde_json::to_string(v)): v encoded and decoded as its own type.
func portRoundTrip[T any](t *testing.T, v T) T {
	t.Helper()
	encoded, err := sjson.Marshal(v)
	if err != nil {
		t.Fatalf("encode %T: %v", v, err)
	}
	var back T
	if err := sjson.Unmarshal(encoded, &back); err != nil {
		t.Fatalf("decode %T: %v", v, err)
	}
	return back
}

// portClone is Value::clone of a tree.
func portClone(tree any) any {
	switch value := tree.(type) {
	case map[string]any:
		object := make(map[string]any, len(value))
		for key, member := range value {
			object[key] = portClone(member)
		}
		return object
	case []any:
		list := make([]any, len(value))
		for i, element := range value {
			list[i] = portClone(element)
		}
		return list
	}
	return tree
}

// portCloneObject is portClone of an object.
func portCloneObject(object map[string]any) map[string]any {
	return portClone(object).(map[string]any)
}

// portAt is value[key][key]... of serde_json: the member at the path, or nil (Value::Null) where a step is missing or not an object.
func portAt(tree any, keys ...string) any {
	for _, key := range keys {
		object, ok := tree.(map[string]any)
		if !ok {
			return nil
		}
		tree = object[key]
	}
	return tree
}

// portHas is value.get(key).is_some() at the end of a path.
func portHas(tree any, keys ...string) bool {
	if len(keys) == 0 {
		return true
	}
	object, ok := portAt(tree, keys[:len(keys)-1]...).(map[string]any)
	if !ok {
		return false
	}
	_, ok = object[keys[len(keys)-1]]
	return ok
}

// portSection is value[key].as_object_mut().unwrap(): the object at the path, failing the test when it is not one.
func portSection(t *testing.T, tree any, keys ...string) map[string]any {
	t.Helper()
	object, ok := portAt(tree, keys...).(map[string]any)
	if !ok {
		t.Fatalf("%v is not an object", keys)
	}
	return object
}

// portSameJSON is assert_eq! of two serde_json Values: a and b, which may be trees or any encodable values (a Go int and a tree's uint64 compare as the same number), encode to the same tree.
func portSameJSON(t *testing.T, a, b any) bool {
	t.Helper()
	return reflect.DeepEqual(portTree(t, a), portTree(t, b))
}

// portEqual is the derived PartialEq of the Rust preference types: field by field, with a nil and an empty slice or map equal (Vec::new() and HashMap::new() hold nothing either way), pointers compared by what they point at (Option).
func portEqual(a, b any) bool {
	return portEqualValues(reflect.ValueOf(a), reflect.ValueOf(b))
}

func portEqualValues(a, b reflect.Value) bool {
	if !a.IsValid() || !b.IsValid() {
		return a.IsValid() == b.IsValid()
	}
	if a.Type() != b.Type() {
		return false
	}
	switch a.Kind() {
	case reflect.Struct:
		for i := range a.NumField() {
			if !portEqualValues(a.Field(i), b.Field(i)) {
				return false
			}
		}
		return true
	case reflect.Slice, reflect.Array:
		if a.Len() != b.Len() {
			return false
		}
		for i := range a.Len() {
			if !portEqualValues(a.Index(i), b.Index(i)) {
				return false
			}
		}
		return true
	case reflect.Map:
		if a.Len() != b.Len() {
			return false
		}
		iterator := a.MapRange()
		for iterator.Next() {
			other := b.MapIndex(iterator.Key())
			if !other.IsValid() || !portEqualValues(iterator.Value(), other) {
				return false
			}
		}
		return true
	case reflect.Pointer, reflect.Interface:
		if a.IsNil() || b.IsNil() {
			return a.IsNil() == b.IsNil()
		}
		return portEqualValues(a.Elem(), b.Elem())
	case reflect.Bool:
		return a.Bool() == b.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return a.Int() == b.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return a.Uint() == b.Uint()
	case reflect.Float32, reflect.Float64:
		return a.Float() == b.Float()
	case reflect.String:
		return a.String() == b.String()
	case reflect.Func:
		return a.IsNil() && b.IsNil()
	}
	return a.Equal(b)
}

// portExpectEqual fails the test unless got and want are equal by portEqual, showing both encoded.
func portExpectEqual(t *testing.T, got, want any, context string) {
	t.Helper()
	if !portEqual(got, want) {
		gotText, _ := sjson.Marshal(got)
		wantText, _ := sjson.Marshal(want)
		t.Errorf("%s: got\n%s\nwant\n%s", context, gotText, wantText)
	}
}

// portKind fails unless err is a PreferencesError of kind want (0 for no error).
func portKind(t *testing.T, err error, want PreferencesErrorKind, context string) {
	t.Helper()
	if got := PreferencesErrorKindOf(err); got != want || (want == 0) != (err == nil) {
		t.Errorf("%s: got %v (%v), want %v", context, got, err, want)
	}
}

// portStore is PreferencesStore::new(tempfile::tempdir()): a store of a fresh directory the test removes.
func portStore(t *testing.T) *PreferencesStore {
	t.Helper()
	return NewPreferencesStore(t.TempDir())
}

// portLoad is store.load().unwrap().
func portLoad(t *testing.T, s *PreferencesStore) PreferencesSnapshot {
	t.Helper()
	snapshot, err := s.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	return snapshot
}

// portSave is store.save(revision, preferences).unwrap().
func portSave(t *testing.T, s *PreferencesStore, revision uint64, preferences Preferences) PreferencesSnapshot {
	t.Helper()
	snapshot, err := s.Save(revision, preferences)
	if err != nil {
		t.Fatalf("save at revision %d: %v", revision, err)
	}
	return snapshot
}

// portMarshal is serde_json::to_vec.
func portMarshal(t *testing.T, v any) []byte {
	t.Helper()
	encoded, err := sjson.Marshal(v)
	if err != nil {
		t.Fatalf("encode %T: %v", v, err)
	}
	return encoded
}

// portWrite is fs::write(path, contents).unwrap().
func portWrite(t *testing.T, path string, contents []byte) {
	t.Helper()
	if err := os.WriteFile(path, contents, 0o600); err != nil {
		t.Fatal(err)
	}
}

// portRead is fs::read(path).unwrap().
func portRead(t *testing.T, path string) []byte {
	t.Helper()
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return contents
}

// portDisk is serde_json::from_slice::<Value>(&fs::read(store.path())): the document on disk as a tree.
func portDisk(t *testing.T, s *PreferencesStore) map[string]any {
	t.Helper()
	tree, err := preferencesExactTree(portRead(t, s.Path()))
	if err != nil {
		t.Fatalf("read %s: %v", s.Path(), err)
	}
	object, ok := tree.(map[string]any)
	if !ok {
		t.Fatalf("%s is not an object", s.Path())
	}
	return object
}

// portWriteLegacy is fs::write(store.path(), serde_json::to_vec(&PreferencesSnapshot::default())), the document an older version wrote before the members under test existed; it returns the bytes written.
func portWriteLegacy(t *testing.T, s *PreferencesStore) []byte {
	t.Helper()
	legacy := portMarshal(t, DefaultPreferencesSnapshot())
	portWrite(t, s.Path(), legacy)
	return legacy
}

// portStrings is the strings helper of the Rust tests: a fresh []string.
func portStrings(symbols ...string) []string {
	return append([]string{}, symbols...)
}

// portPointer is Some(v).
func portPointer[T any](v T) *T { return &v }

// portUnknownPaths is the unknown_paths helper of the Rust tests: the paths of the members of a preferences tree that Preferences does not declare, as deserialize_keeping_unknown::<Preferences>(value, &[]) finds them.
func portUnknownPaths(t *testing.T, tree any) [][]string {
	t.Helper()
	_, unknown, err := unknownDeserializeKeeping[Preferences](tree, nil)
	if err != nil {
		t.Fatalf("read keeping unknown members: %v", err)
	}
	paths := [][]string{}
	for _, field := range unknown {
		paths = append(paths, field.path)
	}
	return paths
}
