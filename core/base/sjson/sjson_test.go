package sjson_test

import (
	"math"
	"strings"
	"testing"
	"time"

	"msime/core/base/sjson"
)

type strictOuter struct {
	_     sjson.DenyUnknownFields
	A     uint32       `json:"a"`
	Inner lenientInner `json:"inner"`
}

type lenientInner struct {
	X uint32 `json:"x"`
}

type lenientOuter struct {
	A     uint32      `json:"a"`
	Inner strictInner `json:"inner"`
}

type strictInner struct {
	_ sjson.DenyUnknownFields
	X uint32 `json:"x"`
}

func TestDuplicateKeysAreRejected(t *testing.T) {
	for _, tc := range []struct {
		name     string
		document string
		target   any
	}{
		{"struct field", `{"a":1,"a":2}`, new(lenient)},
		{"strict struct field", `{"a":1,"a":2}`, new(strict)},
		{"nested struct field", `{"a":1,"inner":{"x":1,"x":2}}`, new(strictOuter)},
		{"map key", `{"k":1,"k":2}`, new(map[string]uint32)},
		{"any object", `[{"k":1,"k":2}]`, new(any)},
		{"map inside struct", `{"a":1,"m":{"k":1,"k":1}}`, new(struct {
			A uint32            `json:"a"`
			M map[string]uint32 `json:"m"`
		})},
		{"escaped spelling of the same key", `{"k":1,"\u006b":2}`, new(map[string]uint32)},
		{"escaped spelling of a struct field", `{"a":1,"\u0061":2}`, new(lenient)},
	} {
		if err := sjson.Unmarshal([]byte(tc.document), tc.target); err == nil {
			t.Errorf("%s: %s read without an error", tc.name, tc.document)
		} else if !strings.Contains(err.Error(), "duplicate") {
			t.Errorf("%s: %v, want a duplicate key error", tc.name, err)
		}
	}
}

func TestUnknownFieldsAreRejectedOnlyWhereDenied(t *testing.T) {
	var outer strictOuter
	if err := sjson.Unmarshal([]byte(`{"a":1,"inner":{"x":2,"extra":true}}`), &outer); err != nil {
		t.Fatalf("an unknown member of a lenient struct inside a strict one: %v", err)
	}
	if outer.A != 1 || outer.Inner.X != 2 {
		t.Fatalf("read %+v", outer)
	}
	if err := sjson.Unmarshal([]byte(`{"a":1,"extra":true,"inner":{"x":2}}`), &outer); err == nil {
		t.Fatal("an unknown member of a strict struct was accepted")
	}
	var lenientValue lenientOuter
	if err := sjson.Unmarshal([]byte(`{"a":1,"extra":true,"inner":{"x":2}}`), &lenientValue); err != nil {
		t.Fatalf("an unknown member of a lenient struct: %v", err)
	}
	if err := sjson.Unmarshal([]byte(`{"a":1,"inner":{"x":2,"extra":true}}`), &lenientValue); err == nil {
		t.Fatal("an unknown member of a strict struct inside a lenient one was accepted")
	}
	// Strictness follows the type, also through slices and pointers.
	var list []*strictInner
	if err := sjson.Unmarshal([]byte(`[{"x":1},{"x":2,"y":3}]`), &list); err == nil {
		t.Fatal("an unknown member of a strict struct in a slice was accepted")
	}
}

func TestNullOnlyForPointersAndInterfaces(t *testing.T) {
	var pointer *uint32
	if err := sjson.Unmarshal([]byte(`null`), &pointer); err != nil || pointer != nil {
		t.Fatalf("null into a pointer: %v %v", pointer, err)
	}
	var value any = "previous"
	if err := sjson.Unmarshal([]byte(`null`), &value); err != nil || value != nil {
		t.Fatalf("null into any: %v %v", value, err)
	}
	for name, target := range map[string]any{
		"integer": new(int),
		"float":   new(float64),
		"string":  new(string),
		"bool":    new(bool),
		"slice":   new([]string),
		"bytes":   new([]byte),
		"map":     new(map[string]int),
		"struct":  new(lenient),
	} {
		if err := sjson.Unmarshal([]byte(`null`), target); err == nil {
			t.Errorf("null into %s was accepted; serde_json accepts null only for an Option", name)
		}
	}
	var field struct {
		N *float64 `json:"n"`
		S []string `json:"s"`
	}
	if err := sjson.Unmarshal([]byte(`{"n":null}`), &field); err != nil || field.N != nil {
		t.Fatalf("null for an optional field: %v", err)
	}
	if err := sjson.Unmarshal([]byte(`{"s":null}`), &field); err == nil {
		t.Fatal("null for a list field was accepted; it needs a pointer to be optional")
	}
}

func TestBytesAreNumberArrays(t *testing.T) {
	type holder struct {
		Bytes []byte  `json:"bytes"`
		Fixed [2]byte `json:"fixed"`
	}
	data, err := sjson.Marshal(holder{Bytes: []byte{1, 255}, Fixed: [2]byte{7, 8}})
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"bytes":[1,255],"fixed":[7,8]}` {
		t.Fatalf("wrote %s", data)
	}
	var back holder
	if err := sjson.Unmarshal(data, &back); err != nil || string(back.Bytes) != "\x01\xff" || back.Fixed != [2]byte{7, 8} {
		t.Fatalf("read %+v %v", back, err)
	}
	for _, document := range []string{`{"bytes":"AQI="}`, `{"bytes":[256]}`, `{"bytes":[-1]}`, `{"fixed":[1]}`, `{"fixed":[1,2,3]}`} {
		if err := sjson.Unmarshal([]byte(document), &back); err == nil {
			t.Errorf("%s was accepted", document)
		}
	}
}

// A type with its own JSON or text form keeps it: the rules here are for plain values.
type celsius float64

func (c celsius) MarshalText() ([]byte, error) { return []byte("warm"), nil }

func TestOwnMethodsWin(t *testing.T) {
	data, err := sjson.Marshal(map[string]any{"t": celsius(21), "when": time.Unix(0, 0).UTC()})
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"t":"warm","when":"1970-01-01T00:00:00Z"}` {
		t.Fatalf("wrote %s", data)
	}
}

func TestNamedFloatAndIntegerKeys(t *testing.T) {
	type ratio float32
	type slot uint8
	data, err := sjson.MarshalPretty(map[slot]ratio{10: 0.5, 9: 1, 100: ratio(math.Inf(1))})
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"9\": 1.0,\n  \"10\": 0.5,\n  \"100\": null\n}"
	if string(data) != want {
		t.Fatalf("wrote %s, want %s", data, want)
	}
	var back map[slot]ratio
	if err := sjson.Unmarshal([]byte(`{"9":1.0,"10":0.5}`), &back); err != nil || back[9] != 1 || back[10] != 0.5 {
		t.Fatalf("read %v %v", back, err)
	}
}

func TestDepthLimit(t *testing.T) {
	deep := func(depth int) []byte {
		return []byte(strings.Repeat("[", depth) + strings.Repeat("]", depth))
	}
	var value any
	if err := sjson.Unmarshal(deep(sjson.MaxDepth), &value); err != nil {
		t.Fatalf("%d levels: %v", sjson.MaxDepth, err)
	}
	if err := sjson.Unmarshal(deep(sjson.MaxDepth+1), &value); err == nil {
		t.Fatalf("%d levels were read", sjson.MaxDepth+1)
	}
	// Brackets inside strings, escaped quotes included, do not count.
	text := `["` + strings.Repeat(`[{\"`, 200) + `"]`
	if err := sjson.Unmarshal([]byte(text), &value); err != nil {
		t.Fatalf("brackets inside a string: %v", err)
	}
}

func TestAnyNumbersKeepSerdeTypes(t *testing.T) {
	var value any
	if err := sjson.Unmarshal([]byte(`[0,18446744073709551615,-1,-0,1.0,18446744073709551616]`), &value); err != nil {
		t.Fatal(err)
	}
	got := value.([]any)
	if got[0] != uint64(0) || got[1] != uint64(math.MaxUint64) || got[2] != int64(-1) {
		t.Fatalf("integers read as %#v", got[:3])
	}
	if f, ok := got[3].(float64); !ok || f != 0 || !math.Signbit(f) {
		t.Fatalf("-0 read as %#v, serde_json reads -0.0", got[3])
	}
	if got[4] != 1.0 || got[5] != 18446744073709551616.0 {
		t.Fatalf("floats read as %#v", got[4:])
	}
}
