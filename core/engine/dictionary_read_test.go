package engine

import (
	"errors"
	"testing"

	"msime/core/dictionary/query"
)

func TestDictionaryReadPageRejectsOldAndMalformedShapes(t *testing.T) {
	// 保留旧服务层的非法页输入；ABI 1.19 另要求 available 和 user_inserted。
	for _, raw := range []string{
		`{"entries":null,"has_more":false}`,
		`{"entries":[{"kind":"english","key":"x","value":"y"}],"has_more":false}`,
		`{"entries":[],"has_more":null}`,
		`{"entries":[],"has_more":false}`,
		`{"entries":[],"has_more":false,"available":null}`,
		`{"entries":[{"kind":"english","key":"x","value":"y","weight":1}],"has_more":false,"available":true}`,
		`{"entries":[],"has_more":false,"available":true,"extra":false}`,
	} {
		if _, err := decodeDictionaryReadPage([]byte(raw), 10, "personal"); !errors.Is(err, query.ErrRead) {
			t.Fatalf("page=%s err=%v", raw, err)
		}
	}
	raw := []byte(`{"entries":[{"kind":"english","key":"x","value":"y","weight":9223372036854775807,"user_inserted":true}],"has_more":false,"available":true}`)
	page, err := decodeDictionaryReadPage(raw, 1, "personal")
	if err != nil || len(page.Entries) != 1 || page.Entries[0].Weight != 9223372036854775807 || !page.Entries[0].UserInserted {
		t.Fatalf("page=%+v err=%v", page, err)
	}
	if _, err := decodeDictionaryReadPage(raw, 0, "personal"); !errors.Is(err, query.ErrRead) {
		t.Fatal("oversized page accepted")
	}
	withoutSource := []byte(`{"entries":[{"kind":"pinyin","key":"ni","value":"你","weight":1200}],"has_more":false,"available":true}`)
	if page, err := decodeDictionaryReadPage(withoutSource, 1, "export"); err != nil || len(page.Entries) != 1 {
		t.Fatalf("export without source: %+v %v", page, err)
	}
	if _, err := decodeDictionaryReadPage(withoutSource, 1, "personal"); !errors.Is(err, query.ErrRead) {
		t.Fatal("personal row accepted without a source flag")
	}
}
