package sjson_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	stdjson "encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"msime/core/base/sjson"
)

// The vectors are serde_json's own output, written by crates/client-core/tests/serde_bytes_vectors.rs. The manifest is read with encoding/json so that a fault in sjson cannot hide itself.
const (
	repoRoot   = "../../.."
	vectorsDir = repoRoot + "/shared/contracts/serde-bytes"
)

type manifest struct {
	Encode []encodeCase `json:"encode"`
	Decode []decodeCase `json:"decode"`
}

type encodeCase struct {
	Name          string             `json:"name"`
	Input         stdjson.RawMessage `json:"input"`
	Compact       string             `json:"compact"`
	Pretty        string             `json:"pretty"`
	CompactSHA256 string             `json:"compact_sha256"`
}

type decodeCase struct {
	Name        string  `json:"name"`
	Target      string  `json:"target"`
	Document    *string `json:"document"`
	DocumentHex string  `json:"document_hex"`
	OK          bool    `json:"ok"`
	Result      string  `json:"result"`
	Error       string  `json:"error"`
}

func (c decodeCase) bytes(t testing.TB) []byte {
	if c.Document != nil {
		return []byte(*c.Document)
	}
	document, err := hex.DecodeString(c.DocumentHex)
	if err != nil {
		t.Fatalf("%s: %v", c.Name, err)
	}
	return document
}

func loadManifest(t testing.TB) manifest {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(vectorsDir, "cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m manifest
	if err := stdjson.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if len(m.Encode) == 0 || len(m.Decode) == 0 {
		t.Fatal("empty manifest")
	}
	return m
}

func readVector(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(vectorsDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// ---- the Go mirrors of the Rust inputs ----

type integers struct {
	U64Max   uint64 `json:"u64_max"`
	Above253 uint64 `json:"above_2_53"`
	I64Min   int64  `json:"i64_min"`
	I64Max   int64  `json:"i64_max"`
	Negative int32  `json:"negative"`
	Byte     uint8  `json:"byte"`
	Short    int16  `json:"short"`
	Zero     uint16 `json:"zero"`
	Size     uint   `json:"size"`
}

type integerKeys struct {
	Unsigned map[uint32]bool  `json:"unsigned"`
	Signed   map[int64]string `json:"signed"`
	Wide     map[uint64]uint8 `json:"wide"`
}

type inner struct {
	B float64 `json:"b"`
	A []int32 `json:"a"`
}

type ordered struct {
	Zeta        uint32            `json:"zeta"`
	Alpha       string            `json:"alpha"`
	MixedCase   bool              `json:"Mixed-Case"`
	Nested      inner             `json:"nested"`
	Absent      *uint32           `json:"absent"`
	Present     *string           `json:"present"`
	Skipped     *uint32           `json:"skipped,omitzero"`
	Mode        string            `json:"mode"`
	Modes       []string          `json:"modes"`
	Bytes       []byte            `json:"bytes"`
	Fixed       [4]byte           `json:"fixed"`
	EmptyList   []uint32          `json:"empty_list"`
	EmptyMap    map[string]uint32 `json:"empty_map"`
	EmptyStruct struct{}          `json:"empty_struct"`
	Inners      []inner           `json:"inners"`
	One         float64           `json:"one"`
	Small       float32           `json:"small"`
	Values      []any             `json:"values"`
	Text        string            `json:"text"`
}

type artifact struct {
	_      sjson.DenyUnknownFields
	Name   string `json:"name"`
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Size   uint64 `json:"size"`
}

type resourceSet struct {
	_            sjson.DenyUnknownFields
	SourceCommit string     `json:"source_commit"`
	Artifacts    []artifact `json:"artifacts"`
}

type lenient struct {
	A uint32 `json:"a"`
}

type strict struct {
	_ sjson.DenyUnknownFields
	A uint32 `json:"a"`
}

var negativeZero = math.Copysign(0, -1)

func orderedValue() ordered {
	present := "\u2028"
	return ordered{
		Zeta:      26,
		Alpha:     "first <in> the alphabet & last",
		MixedCase: true,
		Nested:    inner{B: 1e21, A: []int32{3, -1, 2}},
		Present:   &present,
		Mode:      "dark_mode",
		Modes:     []string{"light", "dark_mode"},
		Bytes:     []byte{0, 1, 127, 128, 255},
		Fixed:     [4]byte{222, 173, 190, 239},
		Inners: []inner{
			{B: 0.1},
			{B: negativeZero, A: []int32{math.MinInt32, math.MaxInt32}},
		},
		One:    1.0,
		Small:  0.1,
		Values: []any{true, int64(-3), 1.0, "x"},
		Text:   "tab\there",
	}
}

func nestedValue() any {
	return map[string]any{
		"z": []any{1, -2, uint64(math.MaxUint64), int64(math.MinInt64), 0.5, 1.0, negativeZero, 1e300, 1e21, 1e-7, nil, true, false},
		"a": map[string]any{
			"y": map[string]any{},
			"x": []any{},
			"w": []any{map[string]any{}},
			"v": []any{[]any{}},
			"u": map[string]any{"t": map[string]any{"s": []any{1, []any{2, []any{3, map[string]any{}}}}}},
		},
		"m":    "multi\nline\t\"quoted\" <b>&</b> \u2028",
		"":     "empty key",
		"nums": map[string]any{"10": 10, "9": 9, "-1": -1},
	}
}

func fromCodePoints(points []rune) string { return string(points) }

func decodeInput(t testing.TB, c encodeCase, into any) {
	t.Helper()
	if err := stdjson.Unmarshal(c.Input, into); err != nil {
		t.Fatalf("%s: input: %v", c.Name, err)
	}
}

func parseBits(t testing.TB, text string, bitSize int) uint64 {
	t.Helper()
	bits, err := strconv.ParseUint(text, 16, bitSize)
	if err != nil {
		t.Fatal(err)
	}
	return bits
}

// valueFor builds the Go value that mirrors case c's Rust input.
func valueFor(t testing.TB, c encodeCase) any {
	t.Helper()
	switch {
	case c.Name == "strings":
		var input struct {
			CodePoints [][]rune `json:"code_points"`
		}
		decodeInput(t, c, &input)
		values := []string{}
		for _, points := range input.CodePoints {
			values = append(values, fromCodePoints(points))
		}
		return values
	case strings.HasPrefix(c.Name, "f64-"):
		var input struct {
			Bits []string `json:"f64_bits"`
		}
		decodeInput(t, c, &input)
		values := []float64{}
		for _, text := range input.Bits {
			values = append(values, math.Float64frombits(parseBits(t, text, 64)))
		}
		return values
	case strings.HasPrefix(c.Name, "f32-"):
		var input struct {
			Bits []string `json:"f32_bits"`
		}
		decodeInput(t, c, &input)
		values := []float32{}
		for _, text := range input.Bits {
			values = append(values, math.Float32frombits(uint32(parseBits(t, text, 32))))
		}
		return values
	case c.Name == "integers":
		return integers{
			U64Max:   math.MaxUint64,
			Above253: 1<<53 + 1,
			I64Min:   math.MinInt64,
			I64Max:   math.MaxInt64,
			Negative: -42,
			Byte:     255,
			Short:    -32768,
			Zero:     0,
			Size:     1 << 40,
		}
	case c.Name == "map-keys":
		var input struct {
			Keys [][]rune `json:"keys"`
		}
		decodeInput(t, c, &input)
		values := map[string]uint32{}
		for index, points := range input.Keys {
			values[fromCodePoints(points)] = uint32(index)
		}
		return values
	case c.Name == "map-integer-keys":
		return integerKeys{
			Unsigned: map[uint32]bool{1: true, 2: false, 9: true, 10: false, 100: true, 0: false, math.MaxUint32: true},
			Signed:   map[int64]string{-10: "minus ten", -2: "minus two", 3: "three", 0: "zero", math.MinInt64: "min", math.MaxInt64: "max"},
			Wide:     map[uint64]uint8{math.MaxUint64: 1, 7: 2},
		}
	case c.Name == "struct-order":
		return orderedValue()
	case c.Name == "nested-value":
		return nestedValue()
	case strings.HasPrefix(c.Name, "value-digest-"):
		var input struct {
			Boolean    *bool   `json:"boolean"`
			Integer    *string `json:"integer"`
			NumberBits *string `json:"number_bits"`
			CodePoints []rune  `json:"string_code_points"`
		}
		decodeInput(t, c, &input)
		switch {
		case input.Boolean != nil:
			return *input.Boolean
		case input.Integer != nil:
			value, err := strconv.ParseInt(*input.Integer, 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			return value
		case input.NumberBits != nil:
			return math.Float64frombits(parseBits(t, *input.NumberBits, 64))
		}
		return fromCodePoints(input.CodePoints)
	case strings.HasPrefix(c.Name, "resource-set-"):
		var input struct {
			Lock    string   `json:"lock"`
			Without []string `json:"without"`
		}
		decodeInput(t, c, &input)
		var set resourceSet
		if err := sjson.Unmarshal(readFile(t, filepath.Join(repoRoot, input.Lock)), &set); err != nil {
			t.Fatalf("%s: %v", c.Name, err)
		}
		set.Artifacts = slices.DeleteFunc(set.Artifacts, func(a artifact) bool { return slices.Contains(input.Without, a.Name) })
		return set
	case strings.HasPrefix(c.Name, "preferences-"):
		var input struct {
			Fixture  string `json:"fixture"`
			Document string `json:"document"`
		}
		decodeInput(t, c, &input)
		var document []byte
		if input.Fixture != "" {
			document = readFile(t, filepath.Join(repoRoot, input.Fixture))
		} else {
			document = readVector(t, input.Document)
		}
		var value any
		if err := sjson.Unmarshal(document, &value); err != nil {
			t.Fatalf("%s: %v", c.Name, err)
		}
		return value
	}
	t.Fatalf("no Go value for vector %q: add one when the Rust test gains a case", c.Name)
	return nil
}

func readFile(t testing.TB, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func firstDifference(a, b []byte) string {
	n := min(len(a), len(b))
	for i := range n {
		if a[i] != b[i] {
			from := max(0, i-40)
			return fmt.Sprintf("at byte %d: go %q, rust %q", i, a[from:min(len(a), i+40)], b[from:min(len(b), i+40)])
		}
	}
	return fmt.Sprintf("lengths differ: go %d, rust %d", len(a), len(b))
}

func TestEncodeVectors(t *testing.T) {
	m := loadManifest(t)
	for _, c := range m.Encode {
		t.Run(c.Name, func(t *testing.T) {
			value := valueFor(t, c)
			compact, err := sjson.Marshal(value)
			if err != nil {
				t.Fatal(err)
			}
			if want := readVector(t, c.Compact); !bytes.Equal(compact, want) {
				t.Errorf("compact differs from %s %s", c.Compact, firstDifference(compact, want))
			}
			if sum := sha256.Sum256(compact); hex.EncodeToString(sum[:]) != c.CompactSHA256 {
				t.Errorf("sha256 %x, want %s", sum, c.CompactSHA256)
			}
			pretty, err := sjson.MarshalPretty(value)
			if err != nil {
				t.Fatal(err)
			}
			if want := readVector(t, c.Pretty); !bytes.Equal(pretty, want) {
				t.Errorf("pretty differs from %s %s", c.Pretty, firstDifference(pretty, want))
			}
		})
	}
}

// The released preferences documents are the pretty form of themselves: decoding one and writing it pretty gives the fixture back unchanged.
func TestReleasedPreferencesRoundTrip(t *testing.T) {
	fixtures, err := filepath.Glob(filepath.Join(repoRoot, "crates/client-core/tests/fixtures/released-preferences/*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(fixtures) != 6 {
		t.Fatalf("%d released preferences documents, want 6", len(fixtures))
	}
	for _, path := range fixtures {
		document := readFile(t, path)
		var value any
		if err := sjson.Unmarshal(document, &value); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		pretty, err := sjson.MarshalPretty(value)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(pretty, document) {
			t.Errorf("%s: %s", filepath.Base(path), firstDifference(pretty, document))
		}
	}
}

// decodeDivergences are the documents serde_json reads and sjson refuses on purpose: design section 4.2 rejects every duplicate key, where serde_json keeps the last value of a map or a serde_json::Value and skips a repeated member a struct does not declare.
var decodeDivergences = map[[2]string]bool{
	{"value", `{"a":1,"a":2}`}:            true,
	{"value", `{"b":{"x":1,"x":1}}`}:      true,
	{"map", `{"a":1,"a":2}`}:              true,
	{"struct", `{"b":[1,2],"a":1,"b":3}`}: true,
}

func decodeTarget(t testing.TB, target string) any {
	t.Helper()
	switch target {
	case "value":
		return new(any)
	case "f64":
		return new(float64)
	case "f32":
		return new(float32)
	case "u64":
		return new(uint64)
	case "i64":
		return new(int64)
	case "u8":
		return new(uint8)
	case "string":
		return new(string)
	case "struct":
		return new(lenient)
	case "strict_struct":
		return new(strict)
	case "map":
		return new(map[string]uint32)
	}
	t.Fatalf("no Go target for %q", target)
	return nil
}

func TestDecodeVectors(t *testing.T) {
	m := loadManifest(t)
	for _, c := range m.Decode {
		t.Run(c.Name, func(t *testing.T) {
			document := c.bytes(t)
			target := decodeTarget(t, c.Target)
			err := sjson.Unmarshal(document, target)
			if c.OK && decodeDivergences[[2]string{c.Target, string(document)}] {
				if err == nil {
					t.Fatalf("%q read as %s; sjson rejects duplicate keys", document, c.Target)
				}
				return
			}
			if c.OK != (err == nil) {
				t.Fatalf("%q as %s: sjson error %v, serde_json ok=%v (%s)", document, c.Target, err, c.OK, c.Error)
			}
			if !c.OK {
				return
			}
			got, err := sjson.Marshal(target)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != c.Result {
				t.Errorf("%q as %s read back as %s, serde_json %s", document, c.Target, got, c.Result)
			}
		})
	}
}
