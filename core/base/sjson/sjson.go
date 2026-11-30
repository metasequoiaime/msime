// Package sjson writes JSON byte for byte as serde_json 1.0.154 does, and reads it as serde_json does, for the files and digests the Go core shares with Rust (design 2026-11-15-nsgo-go-core.md section 4.2): ResourceSet::generation, the cloud sync value_digest, the pretty preferences file. shared/contracts/serde-bytes holds the Rust output these rules are checked against.
//
// Writing follows serde_json without preserve_order: struct fields in declaration order, map keys sorted (strings by their UTF-8 bytes, integer keys by value), no escaping of <, > and & or of U+2028 and U+2029, control characters as \b \t \n \f \r or \u00xx, floats in the shortest form zmij writes (1.0, 1e+21, 1e-7; not finite is null), []byte and [N]byte as arrays of numbers like Vec<u8>, and in pretty mode two-space indentation with "{}" and "[]" for empty containers. Field names, omission and inlining come from json struct tags as github.com/go-json-experiment/json reads them; give every field an explicit name.
//
// Reading rejects what serde_json rejects that a Go decoder would let through: nesting 128 levels deep, a duplicate member of a struct, null for anything but a pointer or an interface, a number for an integer that is out of its range or not an integer, a number serde_json's parser overflows on. Numbers come out as the value serde_json's parser computes, which is not always the correctly rounded one. A struct with a DenyUnknownFields field rejects members it does not declare, like #[serde(deny_unknown_fields)]; other structs skip them. Two differences remain and are deliberate: every duplicate key is rejected, also in a map or an any value (serde_json keeps the last one) and among the members a struct does not declare (serde_json skips them), and a member missing from the input leaves the Go field as it was instead of failing (Rust fails unless the field has a default), so callers validate what they require.
//
// An any value decodes to nil, bool, string, []any, map[string]any or a number typed as serde_json types it: uint64 for a non-negative integer that fits, int64 for a negative one, float64 otherwise. Written back, it gives the bytes serde_json::Value gives.
package sjson

import (
	"encoding"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"sync"

	"github.com/go-json-experiment/json"
	"github.com/go-json-experiment/json/jsontext"
)

// DenyUnknownFields, as a blank field of a struct (`_ sjson.DenyUnknownFields`), makes Unmarshal reject members that struct does not declare, like #[serde(deny_unknown_fields)] on a Rust struct. Nested structs keep their own setting.
type DenyUnknownFields struct{}

// MaxDepth is how deep serde_json lets arrays and objects nest when reading (its recursion limit of 128 counts the outermost level too): 127 levels read, 128 do not.
const MaxDepth = 127

var (
	baseOptions = json.JoinOptions(
		json.DefaultOptionsV2(),
		jsontext.AllowDuplicateNames(false),
		jsontext.AllowInvalidUTF8(false),
	)
	compactOptions = json.JoinOptions(
		baseOptions,
		json.Deterministic(true),
		jsontext.EscapeForHTML(false),
		jsontext.EscapeForJS(false),
		json.WithMarshalers(json.MarshalToFunc(marshalHook)),
	)
	prettyOptions = json.JoinOptions(
		compactOptions,
		jsontext.Multiline(true),
		jsontext.WithIndent("  "),
		jsontext.SpaceAfterColon(true),
	)
	decodeOptions = json.JoinOptions(
		baseOptions,
		json.RejectUnknownMembers(false),
		json.MatchCaseInsensitiveNames(false),
		json.WithUnmarshalers(json.UnmarshalFromFunc(unmarshalHook)),
	)
)

// Marshal returns what serde_json::to_vec writes for the Rust value v mirrors.
func Marshal(v any) ([]byte, error) {
	return json.Marshal(v, compactOptions)
}

// MarshalPretty returns what serde_json::to_vec_pretty writes for the Rust value v mirrors.
func MarshalPretty(v any) ([]byte, error) {
	return json.Marshal(v, prettyOptions)
}

// Unmarshal reads data into v, which must be a non-nil pointer, as serde_json::from_slice reads it into the Rust type v mirrors; see the package comment for the rules.
func Unmarshal(data []byte, v any) error {
	if err := checkDepth(data); err != nil {
		return err
	}
	return json.Unmarshal(data, v, decodeOptions)
}

// checkDepth fails like serde_json's recursion limit does, before anything is decoded.
func checkDepth(data []byte) error {
	depth := 0
	inString := false
	for i := 0; i < len(data); i++ {
		c := data[i]
		if inString {
			switch c {
			case '\\':
				i++
			case '"':
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
		case '[', '{':
			depth++
			if depth > MaxDepth {
				return fmt.Errorf("sjson: recursion limit exceeded at byte offset %d", i)
			}
		case ']', '}':
			depth--
		}
	}
	return nil
}

var (
	denyUnknownType = reflect.TypeFor[DenyUnknownFields]()
	anyType         = reflect.TypeFor[any]()
	marshalerTypes  = []reflect.Type{
		reflect.TypeFor[json.Marshaler](),
		reflect.TypeFor[json.MarshalerTo](),
		reflect.TypeFor[encoding.TextMarshaler](),
		reflect.TypeFor[encoding.TextAppender](),
	}
	unmarshalerTypes = []reflect.Type{
		reflect.TypeFor[json.Unmarshaler](),
		reflect.TypeFor[json.UnmarshalerFrom](),
		reflect.TypeFor[encoding.TextUnmarshaler](),
	}
	denyUnknownCache sync.Map // reflect.Type -> bool
)

// hasMethods reports whether t brings its own JSON or text form, which then wins over every rule here.
func hasMethods(t reflect.Type, interfaces []reflect.Type) bool {
	pointer := reflect.PointerTo(t)
	for _, iface := range interfaces {
		if pointer.Implements(iface) {
			return true
		}
	}
	return false
}

func deniesUnknown(t reflect.Type) bool {
	if cached, ok := denyUnknownCache.Load(t); ok {
		return cached.(bool)
	}
	deny := false
	for i := range t.NumField() {
		if t.Field(i).Type == denyUnknownType {
			deny = true
			break
		}
	}
	denyUnknownCache.Store(t, deny)
	return deny
}

func isByte(t reflect.Type) bool {
	return t.Kind() == reflect.Uint8 && !hasMethods(t, marshalerTypes) && !hasMethods(t, unmarshalerTypes)
}

func isIntegerKind(k reflect.Kind) bool {
	switch k {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return true
	}
	return false
}

// marshalHook is called for every value written; it handles the kinds whose serde_json form differs from what the json package writes by default and passes the rest on to the json package by returning errors.ErrUnsupported. v is a pointer to the value.
func marshalHook(enc *jsontext.Encoder, v any) error {
	rv := reflect.ValueOf(v).Elem()
	t := rv.Type()
	if hasMethods(t, marshalerTypes) {
		return errors.ErrUnsupported
	}
	switch t.Kind() {
	case reflect.Float64:
		return enc.WriteValue(appendFloat(nil, rv.Float(), 64))
	case reflect.Float32:
		return enc.WriteValue(appendFloat(nil, rv.Float(), 32))
	case reflect.Slice, reflect.Array:
		if !isByte(t.Elem()) {
			return errors.ErrUnsupported
		}
		if err := enc.WriteToken(jsontext.BeginArray); err != nil {
			return err
		}
		for i := range rv.Len() {
			if err := enc.WriteToken(jsontext.Uint(rv.Index(i).Uint())); err != nil {
				return err
			}
		}
		return enc.WriteToken(jsontext.EndArray)
	case reflect.Map:
		if !isIntegerKind(t.Key().Kind()) || hasMethods(t.Key(), marshalerTypes) {
			return errors.ErrUnsupported
		}
		return marshalIntegerKeys(enc, rv)
	}
	return errors.ErrUnsupported
}

// marshalIntegerKeys writes a map with integer keys in the order of the keys' values, as a BTreeMap<u32, _> or BTreeMap<i64, _> is written; the json package would sort the decimal strings ("10" before "9").
func marshalIntegerKeys(enc *jsontext.Encoder, rv reflect.Value) error {
	if rv.IsNil() {
		return enc.WriteToken(jsontext.Null)
	}
	keys := rv.MapKeys()
	signed := !isUnsigned(rv.Type().Key().Kind())
	slices.SortFunc(keys, func(a, b reflect.Value) int {
		if signed {
			return compare(a.Int(), b.Int())
		}
		return compare(a.Uint(), b.Uint())
	})
	if err := enc.WriteToken(jsontext.BeginObject); err != nil {
		return err
	}
	for _, key := range keys {
		var name string
		if signed {
			name = strconv.FormatInt(key.Int(), 10)
		} else {
			name = strconv.FormatUint(key.Uint(), 10)
		}
		if err := enc.WriteToken(jsontext.String(name)); err != nil {
			return err
		}
		if err := json.MarshalEncode(enc, rv.MapIndex(key).Interface()); err != nil {
			return err
		}
	}
	return enc.WriteToken(jsontext.EndObject)
}

func isUnsigned(k reflect.Kind) bool {
	switch k {
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return true
	}
	return false
}

func compare[T int64 | uint64](a, b T) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// unmarshalHook is called for every value read; v is a pointer to the destination.
func unmarshalHook(dec *jsontext.Decoder, v any) error {
	rv := reflect.ValueOf(v).Elem()
	t := rv.Type()
	if hasMethods(t, unmarshalerTypes) {
		return errors.ErrUnsupported
	}
	kind := dec.PeekKind()
	if kind == 'n' {
		switch t.Kind() {
		case reflect.Pointer, reflect.Interface:
			return errors.ErrUnsupported
		}
		// serde_json accepts null only for an Option (or unit); everything else fails with "invalid type: null".
		if _, err := dec.ReadToken(); err != nil {
			return err
		}
		return fmt.Errorf("sjson: invalid type: null, expected %v", t)
	}
	switch t.Kind() {
	case reflect.Struct:
		want := deniesUnknown(t)
		have, _ := json.GetOption(dec.Options(), json.RejectUnknownMembers)
		if want == have {
			return errors.ErrUnsupported
		}
		// Only this struct's own members: the nested values it holds come back through this hook and set their own.
		return json.UnmarshalDecode(dec, v, json.RejectUnknownMembers(want))
	case reflect.Float64, reflect.Float32:
		if kind != '0' {
			return errors.ErrUnsupported
		}
		n, err := readNumber(dec)
		if err != nil {
			return err
		}
		if t.Kind() == reflect.Float32 {
			// serde's f32 visitor converts each kind with `as f32` directly.
			switch n.kind {
			case numberU64:
				rv.SetFloat(float64(float32(n.u64)))
			case numberI64:
				rv.SetFloat(float64(float32(n.i64)))
			default:
				rv.SetFloat(float64(float32(n.f64)))
			}
			return nil
		}
		switch n.kind {
		case numberU64:
			rv.SetFloat(float64(n.u64))
		case numberI64:
			rv.SetFloat(float64(n.i64))
		default:
			rv.SetFloat(n.f64)
		}
		return nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if kind != '0' {
			return errors.ErrUnsupported
		}
		n, err := readNumber(dec)
		if err != nil {
			return err
		}
		var value int64
		switch n.kind {
		case numberU64:
			if n.u64 > math.MaxInt64 {
				return fmt.Errorf("sjson: invalid value: integer %d, expected %v", n.u64, t)
			}
			value = int64(n.u64)
		case numberI64:
			value = n.i64
		default:
			return fmt.Errorf("sjson: invalid type: floating point %s, expected %v", appendFloat(nil, n.f64, 64), t)
		}
		if rv.OverflowInt(value) {
			return fmt.Errorf("sjson: invalid value: integer %d, expected %v", value, t)
		}
		rv.SetInt(value)
		return nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		if kind != '0' {
			return errors.ErrUnsupported
		}
		n, err := readNumber(dec)
		if err != nil {
			return err
		}
		switch n.kind {
		case numberU64:
			if rv.OverflowUint(n.u64) {
				return fmt.Errorf("sjson: invalid value: integer %d, expected %v", n.u64, t)
			}
			rv.SetUint(n.u64)
			return nil
		case numberI64:
			return fmt.Errorf("sjson: invalid value: integer %d, expected %v", n.i64, t)
		}
		return fmt.Errorf("sjson: invalid type: floating point %s, expected %v", appendFloat(nil, n.f64, 64), t)
	case reflect.Slice:
		if !isByte(t.Elem()) {
			return errors.ErrUnsupported
		}
		if kind != '[' {
			// The json package would take base64 here; serde_json wants a sequence.
			return fmt.Errorf("sjson: invalid type: %v, expected a sequence of bytes", kind)
		}
		// Like Vec<u8>: an array of numbers, not base64.
		if _, err := dec.ReadToken(); err != nil {
			return err
		}
		bytes := reflect.MakeSlice(t, 0, 0)
		for dec.PeekKind() != ']' {
			element := reflect.New(t.Elem())
			if err := json.UnmarshalDecode(dec, element.Interface()); err != nil {
				return err
			}
			bytes = reflect.Append(bytes, element.Elem())
		}
		if _, err := dec.ReadToken(); err != nil {
			return err
		}
		rv.Set(bytes)
		return nil
	case reflect.Array:
		if !isByte(t.Elem()) {
			return errors.ErrUnsupported
		}
		if kind != '[' {
			return fmt.Errorf("sjson: invalid type: %v, expected an array of %d bytes", kind, t.Len())
		}
		// Like [u8; N]: exactly N numbers.
		if _, err := dec.ReadToken(); err != nil {
			return err
		}
		count := 0
		for dec.PeekKind() != ']' {
			if count == t.Len() {
				return fmt.Errorf("sjson: invalid length, expected an array of %d bytes", t.Len())
			}
			if err := json.UnmarshalDecode(dec, rv.Index(count).Addr().Interface()); err != nil {
				return err
			}
			count++
		}
		if count != t.Len() {
			return fmt.Errorf("sjson: invalid length %d, expected an array of %d bytes", count, t.Len())
		}
		_, err := dec.ReadToken()
		return err
	case reflect.Interface:
		if t != anyType {
			return errors.ErrUnsupported
		}
		value, err := readAny(dec)
		if err != nil {
			return err
		}
		if value == nil {
			rv.SetZero()
		} else {
			rv.Set(reflect.ValueOf(value))
		}
		return nil
	}
	return errors.ErrUnsupported
}

func readNumber(dec *jsontext.Decoder) (number, error) {
	raw, err := dec.ReadValue()
	if err != nil {
		return number{}, err
	}
	n, err := parseNumber(raw)
	if err != nil {
		return number{}, fmt.Errorf("sjson: %w at byte offset %d", err, dec.InputOffset())
	}
	return n, nil
}

// readAny reads one value the way serde_json::Value does.
func readAny(dec *jsontext.Decoder) (any, error) {
	switch dec.PeekKind() {
	case '0':
		n, err := readNumber(dec)
		if err != nil {
			return nil, err
		}
		switch n.kind {
		case numberU64:
			return n.u64, nil
		case numberI64:
			return n.i64, nil
		}
		return n.f64, nil
	case '{':
		if _, err := dec.ReadToken(); err != nil {
			return nil, err
		}
		object := map[string]any{}
		for dec.PeekKind() != '}' {
			token, err := dec.ReadToken()
			if err != nil {
				return nil, err
			}
			// A token is only valid until the next call on the decoder.
			name := token.String()
			value, err := readAny(dec)
			if err != nil {
				return nil, err
			}
			object[name] = value
		}
		if _, err := dec.ReadToken(); err != nil {
			return nil, err
		}
		return object, nil
	case '[':
		if _, err := dec.ReadToken(); err != nil {
			return nil, err
		}
		array := []any{}
		for dec.PeekKind() != ']' {
			value, err := readAny(dec)
			if err != nil {
				return nil, err
			}
			array = append(array, value)
		}
		if _, err := dec.ReadToken(); err != nil {
			return nil, err
		}
		return array, nil
	}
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
	}
	return nil, errors.New("sjson: unexpected token " + token.String())
}
