package sjson_test

import (
	"bytes"
	stdjson "encoding/json"
	"errors"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/go-json-experiment/json/jsontext"

	"msime/core/base/sjson"
)

// The fuzz tests check sjson's output against the rules the vectors pin down, re-derived here independently of the encoder: serde_json's escaping, key order, float layout and pretty layout, and that the output reads back, with a correctly rounded parser, as exactly the value written.

// FuzzRoundTrip decodes arbitrary input the way serde_json::Value is decoded and checks what sjson writes for it.
func FuzzRoundTrip(f *testing.F) {
	m := loadManifest(f)
	for _, c := range m.Decode {
		f.Add(c.bytes(f))
	}
	for _, c := range m.Encode {
		if data := readVector(f, c.Compact); len(data) <= 16<<10 {
			f.Add(data)
		}
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		var value any
		if sjson.Unmarshal(data, &value) != nil {
			return
		}
		compact, err := sjson.Marshal(value)
		if err != nil {
			t.Fatalf("%q decoded but does not encode: %v", data, err)
		}
		checkCompact(t, compact)
		pretty, err := sjson.MarshalPretty(value)
		if err != nil {
			t.Fatal(err)
		}
		if want := referencePretty(compact); !bytes.Equal(pretty, want) {
			t.Fatalf("pretty output %q, serde_json's layout gives %q", pretty, want)
		}
		decoder := stdjson.NewDecoder(bytes.NewReader(compact))
		decoder.UseNumber()
		var back any
		if err := decoder.Decode(&back); err != nil {
			t.Fatalf("%q does not read back: %v", compact, err)
		}
		sameValue(t, value, back)
	})
}

// FuzzFloat64 and FuzzFloat32 check every bit pattern's text against zmij's rules.
func FuzzFloat64(f *testing.F) {
	for _, c := range loadManifest(f).Encode {
		if strings.HasPrefix(c.Name, "f64-") {
			var input struct {
				Bits []string `json:"f64_bits"`
			}
			decodeInput(f, c, &input)
			for _, text := range input.Bits {
				f.Add(parseBits(f, text, 64))
			}
		}
	}
	f.Fuzz(func(t *testing.T, bits uint64) {
		value := math.Float64frombits(bits)
		text, err := sjson.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		checkFloatText(t, string(text), value, 64)
	})
}

func FuzzFloat32(f *testing.F) {
	for _, c := range loadManifest(f).Encode {
		if strings.HasPrefix(c.Name, "f32-") {
			var input struct {
				Bits []string `json:"f32_bits"`
			}
			decodeInput(f, c, &input)
			for _, text := range input.Bits {
				f.Add(uint32(parseBits(f, text, 32)))
			}
		}
	}
	f.Fuzz(func(t *testing.T, bits uint32) {
		value := math.Float32frombits(bits)
		text, err := sjson.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		checkFloatText(t, string(text), float64(value), 32)
	})
}

var (
	fixedFloat    = regexp.MustCompile(`^-?(0|[1-9][0-9]*)\.[0-9]+$`)
	exponentFloat = regexp.MustCompile(`^-?[1-9](\.[0-9]*[1-9])?e[+-][1-9][0-9]*$`)
)

// checkFloatText: null for what is not finite; otherwise the shortest digits that read back as value, in fixed notation with a fraction while the decimal exponent is within -5..=15 (64-bit) or -6..=12 (32-bit), else as d[.ddd]e±x.
func checkFloatText(t *testing.T, text string, value float64, bitSize int) {
	t.Helper()
	if math.IsNaN(value) || math.IsInf(value, 0) {
		if text != "null" {
			t.Fatalf("%v written as %s, want null", value, text)
		}
		return
	}
	if strings.HasPrefix(text, "-") != math.Signbit(value) {
		t.Fatalf("%v written as %s: sign", value, text)
	}
	if value == 0 {
		if strings.TrimPrefix(text, "-") != "0.0" {
			t.Fatalf("zero written as %s", text)
		}
		return
	}
	back, err := strconv.ParseFloat(text, bitSize)
	if err != nil || back != value {
		t.Fatalf("%v written as %s, which reads back as %v (%v)", value, text, back, err)
	}
	reference := strconv.FormatFloat(value, 'e', -1, bitSize)
	mark := strings.IndexByte(reference, 'e')
	exponent, _ := strconv.Atoi(reference[mark+1:])
	shortest := strings.TrimLeft(strings.ReplaceAll(reference[:mark], ".", ""), "-")
	digits := text
	if e := strings.IndexByte(digits, 'e'); e >= 0 {
		digits = digits[:e]
	}
	digits = strings.Trim(strings.ReplaceAll(strings.TrimPrefix(digits, "-"), ".", ""), "0")
	if digits != shortest {
		t.Fatalf("%v written as %s; the shortest digits are %s", value, text, shortest)
	}
	low, high := -5, 15
	if bitSize == 32 {
		low, high = -6, 12
	}
	fixed := exponent >= low && exponent <= high
	if fixed && !fixedFloat.MatchString(text) || !fixed && !exponentFloat.MatchString(text) {
		t.Fatalf("%v (decimal exponent %d) written as %s", value, exponent, text)
	}
}

// checkCompact checks escaping, whitespace and key order of compact output.
func checkCompact(t *testing.T, data []byte) {
	t.Helper()
	if !utf8.Valid(data) {
		t.Fatalf("%q is not UTF-8", data)
	}
	if !bytes.Equal(stripWhitespace(data), data) {
		t.Fatalf("%q has whitespace outside strings", data)
	}
	type frame struct {
		object     bool
		expectName bool
		last       string
		hasLast    bool
	}
	decoder := jsontext.NewDecoder(bytes.NewReader(data))
	stack := []*frame{}
	valueDone := func() {
		if len(stack) > 0 && stack[len(stack)-1].object {
			stack[len(stack)-1].expectName = true
		}
	}
	for {
		kind := decoder.PeekKind()
		if kind == 0 {
			_, err := decoder.ReadToken()
			if !errors.Is(err, io.EOF) {
				t.Fatalf("%q: %v", data, err)
			}
			return
		}
		switch kind {
		case '{', '[':
			if _, err := decoder.ReadToken(); err != nil {
				t.Fatal(err)
			}
			valueDone()
			stack = append(stack, &frame{object: kind == '{', expectName: kind == '{'})
		case '}', ']':
			if _, err := decoder.ReadToken(); err != nil {
				t.Fatal(err)
			}
			stack = stack[:len(stack)-1]
		case '"':
			raw, err := decoder.ReadValue()
			if err != nil {
				t.Fatal(err)
			}
			checkEscapes(t, raw)
			if top := len(stack) - 1; top >= 0 && stack[top].object && stack[top].expectName {
				var name string
				if err := stdjson.Unmarshal(raw, &name); err != nil {
					t.Fatal(err)
				}
				if stack[top].hasLast && name <= stack[top].last {
					t.Fatalf("%q: key %q follows %q", data, name, stack[top].last)
				}
				stack[top].last, stack[top].hasLast, stack[top].expectName = name, true, false
				continue
			}
			valueDone()
		default:
			raw, err := decoder.ReadValue()
			if err != nil {
				t.Fatal(err)
			}
			if kind == '0' && bytes.ContainsAny(raw, ".e") {
				value, err := strconv.ParseFloat(string(raw), 64)
				if err != nil {
					t.Fatal(err)
				}
				checkFloatText(t, string(raw), value, 64)
			}
			valueDone()
		}
	}
}

// checkEscapes: serde_json escapes only ", \ and the control characters, the latter as \b \t \n \f \r or \u00xx with lowercase hex.
func checkEscapes(t *testing.T, raw []byte) {
	t.Helper()
	body := raw[1 : len(raw)-1]
	for i := 0; i < len(body); i++ {
		c := body[i]
		if c < 0x20 {
			t.Fatalf("%q: raw control character", raw)
		}
		if c != '\\' {
			continue
		}
		i++
		switch body[i] {
		case '"', '\\', 'b', 't', 'n', 'f', 'r':
		case 'u':
			hex := string(body[i+1 : i+5])
			code, err := strconv.ParseUint(hex, 16, 16)
			if err != nil || code >= 0x20 || hex != strings.ToLower(hex) || strings.ContainsRune("\b\t\n\f\r", rune(code)) {
				t.Fatalf("%q: escape \\u%s", raw, hex)
			}
			i += 4
		default:
			t.Fatalf("%q: escape \\%c", raw, body[i])
		}
	}
}

func stripWhitespace(data []byte) []byte {
	out := make([]byte, 0, len(data))
	inString := false
	for i := 0; i < len(data); i++ {
		c := data[i]
		if inString {
			out = append(out, c)
			switch c {
			case '\\':
				i++
				out = append(out, data[i])
			case '"':
				inString = false
			}
			continue
		}
		switch c {
		case ' ', '\t', '\n', '\r':
			continue
		case '"':
			inString = true
		}
		out = append(out, c)
	}
	return out
}

// referencePretty lays out compact JSON as serde_json's PrettyFormatter does (serde_json/src/ser.rs): two spaces per level, ": " after a key, a newline after each element, and "{}" or "[]" for an empty container.
func referencePretty(compact []byte) []byte {
	var out []byte
	depth := 0
	newline := func() {
		out = append(out, '\n')
		out = append(out, bytes.Repeat([]byte("  "), depth)...)
	}
	inString := false
	for i := 0; i < len(compact); i++ {
		c := compact[i]
		if inString {
			out = append(out, c)
			switch c {
			case '\\':
				i++
				out = append(out, compact[i])
			case '"':
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
			out = append(out, c)
		case '{', '[':
			if i+1 < len(compact) && (compact[i+1] == '}' || compact[i+1] == ']') {
				out = append(out, c, compact[i+1])
				i++
				continue
			}
			out = append(out, c)
			depth++
			newline()
		case '}', ']':
			depth--
			newline()
			out = append(out, c)
		case ',':
			out = append(out, c)
			newline()
		case ':':
			out = append(out, ':', ' ')
		default:
			out = append(out, c)
		}
	}
	return out
}

// sameValue compares what sjson decoded with what a correctly rounded parser reads from sjson's output.
func sameValue(t *testing.T, value, back any) {
	t.Helper()
	switch v := value.(type) {
	case nil, bool, string:
		if back != value {
			t.Fatalf("%#v read back as %#v", value, back)
		}
	case uint64:
		if n, ok := back.(stdjson.Number); !ok || string(n) != strconv.FormatUint(v, 10) {
			t.Fatalf("%d read back as %#v", v, back)
		}
	case int64:
		if n, ok := back.(stdjson.Number); !ok || string(n) != strconv.FormatInt(v, 10) {
			t.Fatalf("%d read back as %#v", v, back)
		}
	case float64:
		n, ok := back.(stdjson.Number)
		if !ok {
			t.Fatalf("%v read back as %#v", v, back)
		}
		parsed, err := strconv.ParseFloat(string(n), 64)
		if err != nil || math.Float64bits(parsed) != math.Float64bits(v) {
			t.Fatalf("%v written as %s", v, n)
		}
	case []any:
		list, ok := back.([]any)
		if !ok || len(list) != len(v) {
			t.Fatalf("%#v read back as %#v", value, back)
		}
		for i := range v {
			sameValue(t, v[i], list[i])
		}
	case map[string]any:
		object, ok := back.(map[string]any)
		if !ok || len(object) != len(v) {
			t.Fatalf("%#v read back as %#v", value, back)
		}
		for key, item := range v {
			sameValue(t, item, object[key])
		}
	default:
		t.Fatalf("decoded %T, which serde_json::Value has no counterpart for", value)
	}
}
