package query

import (
	"errors"
	"fmt"
	"testing"
)

type readFixture struct {
	rows          []RawEntry
	opens, closes int
	requests      []ReadRequest
	openErr       error
	read          func(ReadRequest) (RawPage, error)
}

func (f *readFixture) OpenDictionaryReader(Paths) (Reader, error) {
	f.opens++
	if f.openErr != nil {
		return nil, f.openErr
	}
	return f, nil
}
func (f *readFixture) Close() error { f.closes++; return nil }
func (f *readFixture) Read(r ReadRequest) (RawPage, error) {
	f.requests = append(f.requests, r)
	if f.read != nil {
		return f.read(r)
	}
	end := min(r.Offset+r.Limit, uint64(len(f.rows)))
	start := min(r.Offset, end)
	return RawPage{Entries: f.rows[start:end], HasMore: end < uint64(len(f.rows)), Available: true}, nil
}

func TestListFiltersBeforePagingAndHoldsOneLease(t *testing.T) {
	f := &readFixture{}
	for i := 0; i < 1200; i++ {
		f.rows = append(f.rows, RawEntry{Kind: "english", Key: fmt.Sprintf("x%d", i), Value: "合成未匹配", Weight: 1})
	}
	f.rows[499] = RawEntry{Kind: "pinyin", Key: "ni'hao", Value: "合成甲", Weight: 2}
	f.rows[510] = RawEntry{Kind: "pinyin", Key: "ni'hao'a", Value: "合成乙", Weight: 3}
	f.rows[1199] = RawEntry{Kind: "pinyin", Key: "ni'hao'ba", Value: "合成丙", Weight: 4}
	page, err := List(f, Paths{}, ListAction{Kind: "pinyin", Query: "NI H", UserOnly: true, Offset: 1, Limit: 1})
	if err != nil || len(page.Entries) != 1 || page.Entries[0].Value != "合成乙" || page.Entries[0].Source != "user" || !page.HasMore || f.opens != 1 || f.closes != 1 || len(f.requests) != 3 {
		t.Fatalf("page=%+v requests=%+v opens=%d closes=%d err=%v", page, f.requests, f.opens, f.closes, err)
	}
	for _, r := range f.requests {
		if r.Kind != "" || r.Query != "" || r.Limit != 500 {
			t.Fatal(r)
		}
	}
}

func TestListScanBudgetDoesNotClaimEndOfStore(t *testing.T) {
	f := &readFixture{read: func(r ReadRequest) (RawPage, error) {
		if r.Offset >= 20_000 {
			t.Fatal("scan passed its budget")
		}
		rows := make([]RawEntry, 500)
		for i := range rows {
			rows[i] = RawEntry{Kind: "english", Key: "synthetic", Value: "合成未匹配"}
		}
		return RawPage{Entries: rows, HasMore: true}, nil
	}}
	page, err := List(f, Paths{}, ListAction{Query: "找不到的合成词", Offset: 2_000_000, Limit: 10})
	if err != nil || len(page.Entries) != 0 || !page.HasMore || len(f.requests) != 40 || f.closes != 1 {
		t.Fatalf("page=%+v requests=%d err=%v", page, len(f.requests), err)
	}
}

func TestReadErrorOrderingMatchesHostAPI(t *testing.T) {
	for _, held := range []error{nil, ErrBusy, ErrAccess} {
		f := &readFixture{openErr: held}
		_, err := List(f, Paths{}, ListAction{Limit: 0})
		want := held
		if want == nil {
			want = ErrPage
		}
		if !errors.Is(err, want) || f.opens != 1 {
			t.Fatalf("list: %v opens=%d", err, f.opens)
		}
		f = &readFixture{openErr: held}
		if _, err := Browse(f, Paths{}, "pinyin", "", 0, 0); !errors.Is(err, ErrPage) || f.opens != 0 {
			t.Fatalf("browse: %v opens=%d", err, f.opens)
		}
		if _, err := Export(f, Paths{}, "pinyin", "future", 0, 10); !errors.Is(err, ErrExport) || f.opens != 0 {
			t.Fatalf("export: %v opens=%d", err, f.opens)
		}
	}
}

func TestListTableChoiceAndUnicodeMatching(t *testing.T) {
	for _, tc := range []struct {
		kind, prefix string
		user         bool
		operation    string
	}{
		{"pinyin", "ni", false, "table"}, {"pinyin", "' \t", false, "personal"}, {"pinyin", "\v", false, "table"},
		{"pinyin", "\u00a0", false, "table"}, {"quick_phrase", "", false, "table"}, {"quick_phrase", "", true, "personal"},
		{"cantonese", "nei", false, "personal"}, {"english", "  ", false, "personal"}, {"english", "合成", false, "table"},
	} {
		f := &readFixture{}
		if _, err := List(f, Paths{}, ListAction{Kind: tc.kind, Query: tc.prefix, UserOnly: tc.user, Limit: 10}); err != nil || len(f.requests) != 1 || f.requests[0].Operation != tc.operation {
			t.Fatalf("case=%+v requests=%+v err=%v", tc, f.requests, err)
		}
	}
	for _, tc := range []struct {
		entry        Entry
		kind, prefix string
		want         bool
	}{
		{Entry{Kind: "pinyin", Key: "ni'hao"}, "pinyin", "NI H", true},
		{Entry{Kind: "cantonese", Key: "nei hou"}, "cantonese", "NEI'H", true},
		{Entry{Kind: "english", Key: " synthetic "}, "english", "SYN", true},
		{Entry{Kind: "english", Key: "synthetic"}, "english", " SYN", false},
		{Entry{Kind: "pinyin", Key: "ni'hao"}, "pinyin", "\tni", false},
		{Entry{Kind: "pinyin", Value: "合成文本"}, "pinyin", "\u00a0文本\u3000", true},
		{Entry{Kind: "pinyin", Value: "合成文本"}, "pinyin", "\u00a0", false},
		{Entry{Kind: "pinyin", Value: "合成文本"}, "english", "文本", false},
	} {
		if got := matches(tc.entry, tc.kind, tc.prefix); got != tc.want {
			t.Fatalf("case=%+v got=%v", tc, got)
		}
	}
}

func TestBrowseSourcesAndExportText(t *testing.T) {
	rows := []RawEntry{{Kind: "pinyin", Key: "ni'hao", Value: "合成甲", Weight: 10}, {Kind: "pinyin", Key: "ni'hao", Value: "合成乙", Weight: 20, UserInserted: true}}
	f := &readFixture{rows: rows}
	page, err := Browse(f, Paths{}, "pinyin", "", 0, 10)
	if err != nil || !page.Available || len(page.Entries) != 2 || page.Entries[0].Source != "bundled" || page.Entries[1].Source != "user" {
		t.Fatalf("page=%+v err=%v", page, err)
	}
	for _, format := range []string{"standard", "windows"} {
		f = &readFixture{rows: rows}
		page, err := Export(f, Paths{}, "pinyin", format, 0, 10)
		want := "合成甲\tni'hao\t10\n合成乙\tni'hao\t20\n"
		if format == "windows" {
			want = "ni'hao\t合成甲\t10\nni'hao\t合成乙\t20\n"
		}
		if err != nil || page.Text != want || f.requests[0].Operation != "export" {
			t.Fatalf("format=%s page=%+v err=%v", format, page, err)
		}
	}
	f = &readFixture{}
	if page, err := Export(f, Paths{}, "english", "standard", 0, 10); err != nil || page.Text != "" {
		t.Fatalf("empty export=%+v err=%v", page, err)
	}
	f = &readFixture{rows: rows}
	if _, err := Browse(f, Paths{}, "cantonese", "", 0, 10); err != nil || f.requests[0].Operation != "resource" {
		t.Fatalf("cantonese resource=%+v err=%v", f.requests, err)
	}
}

func TestFilteredListStopsConversionAtNextMatch(t *testing.T) {
	f := &readFixture{rows: []RawEntry{{Kind: "english", Key: "synthetic", Value: "a"}, {Kind: "english", Key: "synthetic", Value: "b"}, {Kind: "future", Key: "synthetic", Value: "c"}}}
	page, err := List(f, Paths{}, ListAction{Query: "syn", Limit: 1})
	if err != nil || !page.HasMore || len(page.Entries) != 1 {
		t.Fatalf("page=%+v err=%v", page, err)
	}
	f = &readFixture{rows: []RawEntry{{Kind: "future"}}}
	if _, err := List(f, Paths{}, ListAction{Limit: 1}); !errors.Is(err, ErrKind) {
		t.Fatal(err)
	}
}
