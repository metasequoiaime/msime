package phrases

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"msime/settings-nsgo/internal/pages/phrases/locales"
)

func TestTheDocumentReadsTheStoresOmittedMembers(t *testing.T) {
	var d Document
	raw := `{"phrases":[{"id":"a","text":"好","pack":null},{"id":"b","text":"包","pack":"k","note":"n","category":"c"}],"packs":[{"id":"k","name":"包","revision":2}],"categories":[{"id":"c","name":"工作"}]}`
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		t.Fatal(err)
	}
	if d.ExpandedCategory != ExpandAll || len(d.Phrases) != 2 || !d.Phrases[0].Own() || d.Phrases[1].Own() {
		t.Fatalf("decoded %+v", d)
	}
	if p := d.Phrases[1]; p.Note != "n" || p.Category != "c" || p.Pack != "k" {
		t.Errorf("phrase %+v", p)
	}
	if d.OwnCount() != 1 {
		t.Errorf("own count %d", d.OwnCount())
	}
	m := locales.In("zh-Hans")
	if d.CategoryName(m, "c") != "工作" || d.CategoryName(m, "gone") != "未分类" || d.CategoryName(m, ExpandAll) != "全部" {
		t.Error("category names")
	}
	var none Document
	if err := json.Unmarshal([]byte(`{"phrases":[],"packs":[],"expanded_category":""}`), &none); err != nil || none.ExpandedName(m) != "不展开" {
		t.Errorf("an empty expanded_category reads %q, %v", none.ExpandedName(m), err)
	}
}

func TestTextAndNoteFollowTheStoresRules(t *testing.T) {
	for _, c := range []struct {
		text string
		ok   bool
	}{
		{"好的", true},
		{"第一行\n第二行", true},
		{"   \n ", false},
		{"", false},
		{"tab\there", false},
		{"del\u007f", false},
		{strings.Repeat("a", MaxPhraseUTF16), true},
		{strings.Repeat("a", MaxPhraseUTF16+1), false},
		// An emoji outside the BMP is two UTF-16 units, as the store counts it.
		{strings.Repeat("😀", MaxPhraseUTF16/2), true},
		{strings.Repeat("😀", MaxPhraseUTF16/2) + "a", false},
	} {
		if ValidText(c.text) != c.ok {
			t.Errorf("ValidText(%q) = %v", c.text, !c.ok)
		}
	}
	if !ValidNote("") || !ValidNote("两\n行") || ValidNote("\x00") || ValidNote(strings.Repeat("注", MaxPhraseUTF16+1)) {
		t.Error("ValidNote")
	}
}

func TestEveryStoreCodeHasItsSentence(t *testing.T) {
	m := locales.In("zh-Hans")
	generic := Failure(m, "")
	for _, code := range []string{"common_phrases_category_invalid", "common_phrases_category_duplicate", "common_phrases_category_limit",
		"common_phrases_note_invalid", "common_phrases_invalid", "common_phrases_duplicate", "common_phrases_limit",
		"common_phrases_too_large", "common_phrases_not_found", "common_phrases_corrupt", CodeUnavailable} {
		if Failure(m, code) == generic {
			t.Errorf("%s reads as the generic failure", code)
		}
	}
	if Failure(m, "common_phrases_io") != generic {
		t.Error("an unknown code is not the generic failure")
	}
}

type recorder struct{ params any }

func (r *recorder) Call(_ context.Context, _ string, params, out any) error {
	r.params = params
	return json.Unmarshal([]byte(`{"phrases":[],"packs":[]}`), out)
}

func TestTheStoreNeedsAnAbsoluteDirectory(t *testing.T) {
	r := &recorder{}
	if _, err := (Store{Client: r, Directory: ""}).Do(context.Background(), Load()); Code(err) != CodeUnavailable || r.params != nil {
		t.Errorf("no directory: %v, sent %v", err, r.params)
	}
	if _, err := (Store{Client: r, Directory: "/p"}).Do(context.Background(), Categorize("a", "")); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(r.params)
	if string(b) != `{"action":{"category":null,"id":"a","operation":"categorize"},"directory":"/p"}` {
		t.Errorf("sent %s", b)
	}
}
