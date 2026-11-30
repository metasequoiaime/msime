package svc

import (
	"strings"
	"testing"

	"msime/core/base/sjson"
)

// The Go types standing for the Rust types of request_vectors_test.go, member for member.
type requestTestDir struct {
	_         Serde  `serde:"DirectoryParams,deny_unknown_fields"`
	Directory string `serde:"directory" json:"directory"`
}

type requestTestNums struct {
	_    Serde   `serde:"Nums,deny_unknown_fields"`
	U8f  uint8   `serde:"u8f,default" json:"u8f"`
	I32f int32   `serde:"i32f,default" json:"i32f"`
	U64f uint64  `serde:"u64f,default" json:"u64f"`
	U53f *U53    `serde:"u53f,default" json:"u53f"`
	F64f float64 `serde:"f64f,default" json:"f64f"`
	Usz  uint    `serde:"usz,default" json:"usz"`
	I8f  int8    `serde:"i8f,default" json:"i8f"`
	F32f float32 `serde:"f32f,default" json:"f32f"`
}

type requestTestProfile string

func (requestTestProfile) SerdeVariants() []string { return []string{"xiaohe", "ziranma", "smart_abc"} }

type requestTestEnum struct {
	_ Serde              `serde:"EnumHolder,deny_unknown_fields"`
	P requestTestProfile `serde:"p" json:"p"`
}

type requestTestColl struct {
	_ Serde           `serde:"Coll,deny_unknown_fields"`
	V []uint8         `serde:"v,default" json:"v"`
	M map[string]bool `serde:"m,default" json:"m"`
	O *[]string       `serde:"o,default" json:"o"`
	E any             `serde:"e,default" json:"e"`
}

type requestTestLenient struct {
	_ Serde  `serde:"Lenient"`
	X string `serde:"x" json:"x"`
}

type requestTestDef struct {
	_ Serde  `serde:"Def,deny_unknown_fields"`
	A string `serde:"a" json:"a"`
	B uint8  `serde:"b,default" json:"b"`
	C bool   `serde:"c" json:"c"`
}

type requestTestEmpty struct {
	_ Serde `serde:"Empty,deny_unknown_fields"`
}

type requestTestInner struct {
	_ Serde  `serde:"Inner"`
	N uint32 `serde:"n" json:"n"`
}

type requestTestTwo struct {
	_      Serde             `serde:"Two,deny_unknown_fields"`
	First  string            `serde:"first" json:"first"`
	Second *requestTestInner `serde:"second" json:"second"`
}

// requestTestTarget returns a fresh value of the Go type a vector's kind names, and how to read it back as serde_json::to_string writes the Rust one (Default for the members Go leaves nil: an empty Vec and map).
func requestTestTarget(t *testing.T, kind string) (any, func() ([]byte, error)) {
	t.Helper()
	marshal := func(v any) func() ([]byte, error) { return func() ([]byte, error) { return sjson.Marshal(v) } }
	switch kind {
	case "init":
		v := &initRequest{}
		return v, marshal(v)
	case "dir":
		v := &requestTestDir{}
		return v, marshal(v)
	case "nums":
		v := &requestTestNums{}
		return v, marshal(v)
	case "enum":
		v := &requestTestEnum{}
		return v, marshal(v)
	case "coll":
		v := &requestTestColl{}
		return v, func() ([]byte, error) {
			if v.V == nil {
				v.V = []uint8{}
			}
			if v.M == nil {
				v.M = map[string]bool{}
			}
			return sjson.Marshal(v)
		}
	case "lenient":
		v := &requestTestLenient{}
		return v, marshal(v)
	case "def":
		v := &requestTestDef{}
		return v, marshal(v)
	case "empty":
		// A struct without members, which sjson does not write; serde_json writes {}.
		return &requestTestEmpty{}, func() ([]byte, error) { return []byte("{}"), nil }
	case "two":
		v := &requestTestTwo{}
		return v, marshal(v)
	case "value":
		var v any
		return &v, func() ([]byte, error) { return sjson.Marshal(v) }
	case "u53":
		var v U53
		return &v, marshal(&v)
	case "string":
		var v string
		return &v, marshal(&v)
	}
	t.Fatalf("unknown kind %s", kind)
	return nil, nil
}

func TestRequestParseAnswersAsSerdeJSON(t *testing.T) {
	for _, c := range requestVectors {
		target, back := requestTestTarget(t, c.kind)
		err := Parse([]byte(c.input), target)
		switch {
		case !c.ok && err == nil:
			t.Errorf("%s %q: read, serde_json fails with %q", c.kind, c.input, c.out)
		case !c.ok && err.Error() != c.out:
			t.Errorf("%s %q: %q, serde_json %q", c.kind, c.input, err.Error(), c.out)
		case c.ok && err != nil:
			t.Errorf("%s %q: %v, serde_json reads %s", c.kind, c.input, err, c.out)
		case c.ok:
			got, err := back()
			if err != nil || string(got) != c.out {
				t.Errorf("%s %q: %s (%v), serde_json %s", c.kind, c.input, got, err, c.out)
			}
		}
	}
}

func TestRequestCanonicalJSONIsTheValueAsSerdeWritesIt(t *testing.T) {
	for _, c := range requestVectors {
		if c.kind != "value" {
			continue
		}
		got, err := CanonicalJSON([]byte(c.input))
		switch {
		case c.ok && (err != nil || string(got) != c.out):
			t.Errorf("%q: %s (%v), want %s", c.input, got, err, c.out)
		case !c.ok && (err == nil || err.Error() != c.out):
			t.Errorf("%q: %s (%v), want the error %q", c.input, got, err, c.out)
		}
	}
}

func TestRequestTakesNoParamsAcceptsNullAndAnEmptyObject(t *testing.T) {
	for params, want := range map[string]bool{"null": true, "{}": true, " { } ": true, `{"a":1}`: false, "[]": false, "0": false, "": false, "{": false, `""`: false} {
		if got := TakesNoParams([]byte(params)); got != want {
			t.Errorf("%q: %v, want %v", params, got, want)
		}
	}
}

func TestRequestParseIntoATypeOutsideTheVocabularyPanics(t *testing.T) {
	for name, v := range map[string]any{
		"untagged member": &struct {
			_ Serde `serde:"X"`
			A string
		}{},
		"no marker": &struct{}{},
		"bad marker": &struct {
			_ Serde `serde:"X,flatten"`
		}{},
		"int keyed map":  &map[int]string{},
		"not a pointer":  struct{}{},
		"a channel kind": new(chan int),
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: no panic", name)
				}
			}()
			_ = Parse([]byte("{}"), v)
		}()
	}
}

func TestRequestRustDebugEscapesAsRust(t *testing.T) {
	for in, want := range map[string]string{
		"x":                   `"x"`,
		"\"q\\\n\r\t":         `"\"q\\\n\r\t"`,
		"\x00\x07\x7f":        `"\0\u{7}\u{7f}"`,
		"é😀中'":                `"é😀中'"`,
		"\u200b\u00a0\u3000 ": `"\u{200b}\u{a0}\u{3000} "`,
		"a\u0301":             `"a\u{301}"`,
	} {
		if got := rustDebug(in); got != want {
			t.Errorf("%q: %s, want %s", in, got, want)
		}
	}
}

// The serde messages the recorded corpus carries for settings.restored_draft, whose params are DirectoryParams (crates/settings-host/src/settings.rs:425-429).
func TestRequestParseGivesTheRecordedDirectoryParamsDetails(t *testing.T) {
	for params, want := range map[string]string{
		`7`:       "invalid type: integer `7`, expected struct DirectoryParams at line 1 column 1",
		`true`:    "invalid type: boolean `true`, expected struct DirectoryParams at line 1 column 4",
		`[]`:      "invalid length 0, expected struct DirectoryParams with 1 element at line 1 column 2",
		`{"x":1}`: "unknown field `x`, expected `directory` at line 1 column 4",
	} {
		r := &Request{Method: "settings.restored_draft", Params: []byte(params)}
		env := r.Parse(&requestTestDir{})
		if !strings.Contains(string(env), `"detail":"`+want+`"`) || !strings.Contains(string(env), `"method":"settings.restored_draft"`) {
			t.Errorf("%s: %s, want the detail %q", params, env, want)
		}
	}
}
