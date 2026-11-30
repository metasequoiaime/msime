package translation

import "testing"

func TestParseTencentResponsePreservesSlotsAndFormatsGlosses(t *testing.T) {
	got, ok, err := ParseTencentResponse([]byte(`{"Response":{"TargetTextList":[" hello\nworld ",""]}}`), 2)
	if err != nil || !ok || len(got) != 2 || got[0] != "hello world" || got[1] != nil {
		t.Fatalf("got %#v, ok=%v, err=%v", got, ok, err)
	}
}

func TestParseTencentResponseRejectsMalformedShapesAsNull(t *testing.T) {
	for _, tc := range []struct {
		body     string
		expected uint64
		slots    int
	}{
		{`invalid`, 2, 0},
		{`{"Response":{"TargetTextList":["one"]}}`, 2, 0},
		{`{"Response":{"Error":{"Code":"synthetic"},"TargetTextList":["one","two"]}}`, 2, 0},
		{`{"Response":{"TargetTextList":["before\u0000after"]}}`, 1, 1},
	} {
		got, ok, err := ParseTencentResponse([]byte(tc.body), tc.expected)
		if err != nil || !ok || len(got) != tc.slots {
			t.Fatalf("body %q: got %#v, ok=%v, err=%v", tc.body, got, ok, err)
		}
	}
}

func TestParseTencentResponseRejectsInvalidBounds(t *testing.T) {
	for _, expected := range []uint64{0, TencentExpectedLimit + 1} {
		if _, ok, err := ParseTencentResponse([]byte(`x`), expected); err == nil || ok {
			t.Fatalf("expected=%d: ok=%v, err=%v", expected, ok, err)
		}
	}
	if _, ok, err := ParseTencentResponse(make([]byte, TencentResponseLimit+1), 1); err == nil || ok {
		t.Fatalf("oversized body: ok=%v, err=%v", ok, err)
	}
}

func TestFormatGlossCollapsesWhitespaceAndRejectsInvalidText(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  string
		ok    bool
	}{
		{"test\nfoo ", "test foo", true},
		{" \n\t", "", false},
		{"a\x07b", "", false},
	} {
		got, ok := FormatGloss(tc.input)
		if got != tc.want || ok != tc.ok {
			t.Fatalf("%q: got %q/%v, want %q/%v", tc.input, got, ok, tc.want, tc.ok)
		}
	}
}
