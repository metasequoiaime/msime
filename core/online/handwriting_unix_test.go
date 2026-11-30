//go:build unix

package online

import "testing"

func TestHandwritingQueryRejectsInvalidStrokes(t *testing.T) {
	if got := ValidateHandwritingQuery([]byte(`{"language":"zh-CN","strokes":[]}`)); got != "invalid handwriting query document" {
		t.Fatalf("validation = %q", got)
	}
	if got := ValidateHandwritingQuery([]byte(`{"language":"zh-CN","strokes":[[{"x":1,"y":1e999}]]}`)); got != "invalid handwriting query document" {
		t.Fatalf("validation = %q", got)
	}
}

func TestParseHandwritingResponseOrdersCJKAndDeduplicates(t *testing.T) {
	data := []byte(`{"candidates":["a","中","中","b"]}`)
	candidates, ok := parseHandwritingResponse(data)
	if !ok || len(candidates) != 3 || candidates[0] != "中" || candidates[1] != "a" || candidates[2] != "b" {
		t.Fatalf("candidates=%v ok=%v", candidates, ok)
	}
}
