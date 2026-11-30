//go:build unix

package online

import "testing"

func TestEmojiQueryDefaultsLimitAndRejectsUnsafeText(t *testing.T) {
	query, err := decodeEmojiQuery([]byte(`{"search":"","category":""}`))
	if err != nil || query.Limit != 48 {
		t.Fatalf("query=%+v err=%v", query, err)
	}
	if got := ValidateEmojiQuery([]byte(`{"search":"bad\u0000"}`)); got != "invalid emoji query document" {
		t.Fatalf("validation = %q", got)
	}
}

func TestParseEmojiResponseValidatesItems(t *testing.T) {
	items, ok := parseEmojiResponse([]byte(`{"items":[{"text":"😀","annotation":"合成"}]}`))
	if !ok || len(items) != 1 || items[0].Text != "😀" {
		t.Fatalf("items=%+v ok=%v", items, ok)
	}
	if _, ok := parseEmojiResponse([]byte(`{"items":[{"text":"","annotation":"合成"}]}`)); ok {
		t.Fatal("accepted empty emoji text")
	}
}
