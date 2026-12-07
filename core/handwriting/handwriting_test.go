package handwriting

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func syntheticModel(t *testing.T) string {
	t.Helper()
	body := make([]byte, 0, 128)
	put := func(v uint32) { var b [4]byte; binary.LittleEndian.PutUint32(b[:], v); body = append(body, b[:]...) }
	put(1)
	put(3)
	classes := []struct {
		label string
		bias  float32
	}{{"甲", 1}, {"x", 2}, {"乙", .5}}
	for _, class := range classes {
		label := make([]byte, 16)
		copy(label, class.label)
		body = append(body, label...)
		put(mathBits(class.bias))
		put(0)
		put(mathBits(0))
		put(^uint32(0))
		put(0)
	}
	size := uint32(len(body) + 4)
	data := make([]byte, 4, size)
	binary.LittleEndian.PutUint32(data, size^0x0EF71821)
	data = append(data, body...)
	path := filepath.Join(t.TempDir(), "handwriting.model")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func mathBits(value float32) uint32 { return math.Float32bits(value) }

func TestRecognizeParsesModelAndOrdersCJKCandidates(t *testing.T) {
	path := syntheticModel(t)
	strokes := [][]Point{{{35, 40}, {35, 105}}, {{35, 40}, {125, 40}, {125, 105}}, {{35, 105}, {125, 105}}, {{80, 15}, {80, 140}}}
	got, err := Recognize(path, strokes, 160, 155)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0] != "甲" || got[1] != "乙" || got[2] != "x" {
		t.Fatalf("candidates = %#v", got)
	}
}

func TestRecognizeValidatesCanvasAndStrokes(t *testing.T) {
	path := syntheticModel(t)
	if _, err := Recognize(path, [][]Point{{{0, 0}}}, 0, 155); err == nil || err.Error() != "Invalid handwriting canvas" {
		t.Fatalf("canvas error = %v", err)
	}
	if _, err := Recognize(path, [][]Point{{{-1, 0}}}, 160, 155); err == nil || err.Error() != "Invalid handwriting point" {
		t.Fatalf("point error = %v", err)
	}
}

func TestRecognizeCachesLoadedModel(t *testing.T) {
	path := syntheticModel(t)
	strokes := [][]Point{{{10, 10}, {10, 100}}}
	if _, err := Recognize(path, strokes, 160, 155); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := Recognize(path, strokes, 160, 155); err != nil {
		t.Fatalf("cached model was not reused: %v", err)
	}
}

func TestRecognizeCanShareCachedModelConcurrently(t *testing.T) {
	path := syntheticModel(t)
	strokes := [][]Point{{{10, 10}, {10, 100}}}
	var group sync.WaitGroup
	for i := 0; i < 16; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			if _, err := Recognize(path, strokes, 160, 155); err != nil {
				t.Errorf("concurrent recognition: %v", err)
			}
		}()
	}
	group.Wait()
}

func TestFeaturePairsKeepTheirZinniaIDs(t *testing.T) {
	features := extractFeatures([]inkStroke{{
		{100, 100}, {900, 100}, {900, 900},
	}, {
		{200, 800}, {800, 800},
	}})
	var got []int32
	for _, feature := range features {
		if feature.index%20 == 1 || feature.index > 1_999_999 {
			got = append(got, feature.index)
		}
	}
	want := []int32{1, 21, 41, 1001, 101001, 2_000_000, 2_000_002}
	if len(got) != len(want) {
		t.Fatalf("feature blocks = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("feature blocks = %v, want %v", got, want)
		}
	}
}

func TestRecognizeMatchesRustGoldenWhenModelIsAvailable(t *testing.T) {
	model := os.Getenv("MSIME_HANDWRITING_MODEL")
	if model == "" {
		t.Skip("set MSIME_HANDWRITING_MODEL to handwriting-zh_CN.model")
	}
	strokesData, err := os.ReadFile(filepath.Join("..", "..", "crates", "engine", "src", "handwriting", "testdata", "strokes.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	expectedData, err := os.ReadFile(filepath.Join("..", "..", "crates", "engine", "src", "handwriting", "testdata", "zinnia-12best.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	strokesLines := strings.Split(strings.TrimSpace(string(strokesData)), "\n")
	expectedLines := strings.Split(strings.TrimSpace(string(expectedData)), "\n")
	if len(strokesLines) != 22 || len(expectedLines) != len(strokesLines) {
		t.Fatalf("golden fixture size = %d/%d", len(strokesLines), len(expectedLines))
	}
	for i, line := range strokesLines {
		fields := strings.Split(line, "\t")
		if len(fields) != 4 {
			t.Fatalf("fixture %d has %d fields", i, len(fields))
		}
		width, err := strconv.ParseFloat(fields[1], 32)
		if err != nil {
			t.Fatal(err)
		}
		height, err := strconv.ParseFloat(fields[2], 32)
		if err != nil {
			t.Fatal(err)
		}
		strokes, err := parseGoldenStrokes(fields[3])
		if err != nil {
			t.Fatal(err)
		}
		got, err := Recognize(model, strokes, float32(width), float32(height))
		if err != nil {
			t.Fatalf("fixture %d: %v", i, err)
		}
		columns := strings.Fields(expectedLines[i])
		want := make([]string, 0, len(columns)/2)
		for column := 1; column < len(columns); column += 2 {
			want = append(want, columns[column])
		}
		if !equalStrings(got, orderCandidates(want)) {
			t.Fatalf("fixture %d candidates = %v, want %v", i, got, orderCandidates(want))
		}
	}
}

func parseGoldenStrokes(value string) ([][]Point, error) {
	var result [][]Point
	for _, stroke := range strings.Split(value, ";") {
		var points []Point
		for _, point := range strings.Fields(stroke) {
			coordinates := strings.Split(point, ",")
			if len(coordinates) != 2 {
				return nil, strconv.ErrSyntax
			}
			x, err := strconv.ParseFloat(coordinates[0], 32)
			if err != nil {
				return nil, err
			}
			y, err := strconv.ParseFloat(coordinates[1], 32)
			if err != nil {
				return nil, err
			}
			points = append(points, Point{X: float32(x), Y: float32(y)})
		}
		result = append(result, points)
	}
	return result, nil
}

func equalStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}
