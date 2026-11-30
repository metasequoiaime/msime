package query

import (
	"errors"
	"testing"
)

func TestCountFiltersAfterPagingAndHoldsOneLease(t *testing.T) {
	rows := make([]RawEntry, 2300)
	for i := range rows {
		rows[i].Kind = "pinyin"
	}
	rows[0].Kind = "future"
	rows[17].Kind, rows[2001].Kind = "english", "english"
	for _, tc := range []struct {
		kind string
		user bool
		want uint64
	}{
		{"", false, 2299}, {"", true, 2299}, {"pinyin", false, 2297},
		{"english", false, 2}, {"english", true, 2}, {"wubi", false, 0},
	} {
		f := &readFixture{rows: rows}
		got, err := Count(f, Paths{}, tc.kind, tc.user)
		if err != nil || !got.Complete || got.Count != tc.want || f.opens != 1 || f.closes != 1 || len(f.requests) != 3 {
			t.Fatalf("case=%+v got=%+v requests=%+v err=%v", tc, got, f.requests, err)
		}
		for i, request := range f.requests {
			operation := "export_all"
			if tc.user {
				operation = "personal"
			}
			if request.Kind != "" || request.Operation != operation || request.IncludeLearned != (!tc.user && (tc.kind == "" || tc.kind == "pinyin")) || request.Offset != uint64(i*1000) || request.Limit != 1000 {
				t.Fatal(request)
			}
		}
		var sum uint64
		for kind, count := range got.Kinds {
			if !PersonalKind(kind) {
				t.Fatal(kind)
			}
			sum += count
		}
		if sum != got.Count {
			t.Fatal(got)
		}
	}
}

func TestCountBudgetIsGlobalAndExactEndIsComplete(t *testing.T) {
	rows := make([]RawEntry, 1000)
	for i := range rows {
		rows[i].Kind = "pinyin"
	}
	last := append([]RawEntry(nil), rows...)
	last[999].Kind = "english"
	for _, more := range []bool{false, true} {
		f := &readFixture{read: func(r ReadRequest) (RawPage, error) {
			if r.Offset >= 1_000_000 {
				t.Fatal("scan passed its budget")
			}
			if r.Offset == 999_000 {
				return RawPage{Entries: last, HasMore: more}, nil
			}
			return RawPage{Entries: rows, HasMore: true}, nil
		}}
		got, err := Count(f, Paths{}, "english", false)
		if err != nil || got.Complete == more || got.Count != 1 || got.Kinds["english"] != 1 || len(f.requests) != 1000 || f.closes != 1 {
			t.Fatalf("more=%v got=%+v calls=%d err=%v", more, got, len(f.requests), err)
		}
	}
}

func TestCountEmptyPageAndErrors(t *testing.T) {
	f := &readFixture{read: func(ReadRequest) (RawPage, error) { return RawPage{HasMore: true}, nil }}
	got, err := Count(f, Paths{}, "", false)
	if err != nil || !got.Complete || got.Count != 0 || got.Kinds == nil || len(got.Kinds) != 0 || len(f.requests) != 1 || f.closes != 1 {
		t.Fatal(got, err)
	}
	f = &readFixture{openErr: ErrBusy}
	if _, err := Count(f, Paths{}, "", false); !errors.Is(err, ErrBusy) || f.closes != 0 {
		t.Fatal(err)
	}
	f = &readFixture{read: func(r ReadRequest) (RawPage, error) {
		if r.Offset == 0 {
			return RawPage{Entries: []RawEntry{{Kind: "english"}}, HasMore: true}, nil
		}
		return RawPage{}, ErrRead
	}}
	got, err = Count(f, Paths{}, "", true)
	if !errors.Is(err, ErrRead) || got.Count != 0 || f.closes != 1 {
		t.Fatal(got, err)
	}
}
