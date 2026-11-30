package keylayoutstyles

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	kp "msime/settings-nsgo/internal/widgets/keyboardpreview"
)

func faces(row []kp.Key) []string {
	var out []string
	for _, k := range row {
		out = append(out, k.Face)
	}
	return out
}

func last(rows [][]kp.Key) []kp.Key { return rows[len(rows)-1] }

func TestTheTwentySixKeyBottomRowsFollowTheStyleTheSwapAndTheLanguageKey(t *testing.T) {
	for _, tc := range []struct {
		l    Layout
		want string
	}{
		{Layout{Style: Standard}, "123 符 。 空格 ， 中 ↵"},
		{Layout{Style: CommaPeriod}, "123 符 ， 空格 。 中 ↵"},
		{Layout{Style: LongSpace}, "123 ， 空格 中 ↵"},
		{Layout{Style: Emoji}, "123 😀 空格 ， 中 ↵"},
		{Layout{Style: Standard, SymbolFirst: true}, "符 123 。 空格 ， 中 ↵"},
		{Layout{Style: Standard, LanguageLeft: true}, "123 符 中 。 空格 ， ↵"},
		{Layout{Style: Emoji, LanguageLeft: true}, "123 😀 中 空格 ， ↵"},
		{Layout{Style: "later_style"}, "123 符 。 空格 ， 中 ↵"},
	} {
		if got := strings.Join(faces(last(Rows(tc.l))), " "); got != tc.want {
			t.Errorf("%+v: %s, want %s", tc.l, got, tc.want)
		}
	}
	rows := Rows(Layout{Style: LongSpace, NumberRow: true})
	if len(rows) != 5 || rows[0][0].ID != "Digit1" || rows[1][0].Face != "Q" || rows[3][0].Face != "⇧" {
		t.Errorf("26 keys with the number row: %v", rows)
	}
	if sp := last(rows)[2]; sp.ID != IDSpace || sp.Weight != 5.05 {
		t.Errorf("the long space is %+v", sp)
	}
}

func TestTheFourteenKeyLettersFollowTheWidthMode(t *testing.T) {
	equal := Rows(Layout{Kind: Fourteen})
	if got := faces(equal[0]); strings.Join(got, " ") != "QW ER TY UI OP" {
		t.Errorf("14-key first row %v", got)
	}
	varied := Rows(Layout{Kind: Fourteen, Varied: true})
	second := varied[1]
	if second[0].Rows != 0 || second[len(second)-1].Rows != 0 || second[5].Face != "L" {
		t.Errorf("varied second row is not padded: %+v", second)
	}
	for i, r := range varied[:3] {
		sum := 0.0
		for _, k := range r {
			sum += k.Weight
		}
		if math.Abs(sum-1) > 1e-9 {
			t.Errorf("row %d sums to %v", i, sum)
		}
	}
	// Varied: the first row's pairs and the second row's are as wide, the single L three quarters of them.
	if math.Abs(varied[0][0].Weight-second[1].Weight) > 1e-9 || math.Abs(second[5].Weight-0.75*second[1].Weight) > 1e-9 {
		t.Errorf("varied widths %v %v %v", varied[0][0].Weight, second[1].Weight, second[5].Weight)
	}
	third := varied[2]
	if third[0].Face != "符" || third[len(third)-1].Face != "⌫" {
		t.Errorf("third row ends %v", faces(third))
	}
	eighteen := Rows(Layout{Kind: Fourteen, Eighteen: true, NumberRow: true})
	if len(eighteen) != 5 || eighteen[1][1].Face != "WE" || eighteen[1][1].ID != "EighteenWE" {
		t.Errorf("18 keys %v", faces(eighteen[1]))
	}
	if got := strings.Join(faces(last(eighteen)), " "); got != "123 ， 空格 。 中 ↵" {
		t.Errorf("14/18 bottom %s", got)
	}
}

func TestTheNineKeyFrameAndItsTallReturn(t *testing.T) {
	std := Rows(Layout{Kind: Nine, NumberRow: true})
	if len(std) != 4 || std[0][0].Face != "，" || std[0][1].ID != "Nine1" || std[1][4].Face != "重输" || std[1][4].Tone != kp.ToneFunction {
		t.Errorf("standard nine keys %v", std)
	}
	if std[2][4].Face != "！" || std[2][4].Tone != kp.ToneFunction {
		t.Errorf("the right column's ！ is %+v", std[2][4])
	}
	tall := Rows(Layout{Kind: Nine, Style: TallReturn})
	side := tall[0][0]
	if side.ID != IDSidebar || side.Rows != 3 || !slices.Equal(side.Stack, TallReturnLetterSymbols) {
		t.Errorf("the tall return's sidebar is %+v", side)
	}
	if ret := tall[2][4]; ret.ID != IDReturn || ret.Rows != 2 || ret.Tone != kp.ToneReturn {
		t.Errorf("the tall return is %+v", ret)
	}
	bottom := last(tall)
	middle := 0.0
	for _, k := range bottom[1 : len(bottom)-1] {
		middle += k.Weight
	}
	if bottom[0].Face != "符" || bottom[len(bottom)-1].Rows != 0 || math.Abs(middle-wNineGrid) > 1e-9 {
		t.Errorf("the tall return's bottom row %v sums %v", faces(bottom), middle)
	}
	custom := Rows(Layout{Kind: Nine, Sidebar: []string{"a", "b", "c", "d", "e", "f"}})
	if got := custom[0][0].Stack; !slices.Equal(got, []string{"a", "b", "c", "d", "e"}) {
		t.Errorf("a custom sidebar draws %v", got)
	}
	if custom[1][0].Rows != 0 {
		t.Error("the rows under the sidebar draw their first cell")
	}
}

func TestHighlightsRingWhatChanged(t *testing.T) {
	got := Highlights(Layout{Style: CommaPeriod, SymbolFirst: true, LanguageLeft: true})
	for _, id := range []string{IDComma, IDPeriod, IDSymbol, IDLayer, IDLanguage} {
		if !got[id] {
			t.Errorf("%s is not ringed in %v", id, got)
		}
	}
	if got := Highlights(Layout{Style: LongSpace, SymbolFirst: true}); len(got) != 1 || !got[IDSpace] {
		t.Errorf("the long space has no 符 to swap, yet %v", got)
	}
	if got := Highlights(Layout{Kind: Fourteen, SymbolFirst: true}); len(got) != 0 {
		t.Errorf("14 keys ring %v", got)
	}
	if got := Highlights(Layout{Kind: Nine, Sidebar: []string{"，", "。", "？"}}); got[IDSidebar] {
		t.Error("the factory table rings the sidebar")
	}
	if got := Highlights(Layout{Kind: Nine, Sidebar: []string{"x"}}); !got[IDSidebar] {
		t.Error("a custom table does not ring the sidebar")
	}
}

func TestTheInitialKindIsTheKeyboardInUse(t *testing.T) {
	all := []Kind{TwentySix, Fourteen, Nine}
	for _, tc := range []struct {
		c    Current
		want Kind
	}{
		{Current{Scheme: "quanpin"}, TwentySix},
		{Current{Scheme: "xiaohe", ShuangpinLayout: "eighteen_key"}, Fourteen},
		{Current{Scheme: "wubi", WubiLayout: "fourteen_key"}, Fourteen},
		{Current{Scheme: "stroke"}, Nine},
		{Current{Scheme: "japanese"}, TwentySix},
	} {
		if got := InitialKind(all, tc.c); got != tc.want {
			t.Errorf("%+v starts on %d, want %d", tc.c, got, tc.want)
		}
	}
	if got := InitialKind([]Kind{Nine}, Current{Scheme: "quanpin"}); got != Nine {
		t.Errorf("an unoffered kind starts on %d", got)
	}
	if !Eighteen(Current{Scheme: "eighteen_key"}) || Eighteen(Current{Scheme: "wubi", WubiLayout: "eighteen_key"}) {
		t.Error("the 18-key picture rule")
	}
}

func TestGroupsFollowTheEdition(t *testing.T) {
	if g := GroupsOf([]string{"stroke"}); g.TwentySix || g.Fourteen || !g.Nine || g.NumberRow() {
		t.Errorf("stroke only: %+v", g)
	}
	if g := GroupsOf([]string{"japanese", "korean"}); g.Any() {
		t.Errorf("no Chinese keyboard: %+v", g)
	}
	if g := GroupsOf([]string{"cantonese"}); !g.TwentySix || g.Fourteen || g.Nine {
		t.Errorf("cantonese: %+v", g)
	}
}

func TestSidebarTablesAreCheckedAsTheKeyboardReadsThem(t *testing.T) {
	if Addable([]string{"，"}, "  ……  ") != "……" || Addable([]string{"，"}, "，") != "" || Addable(nil, "abcde") != "" || Addable(nil, "a b") != "" {
		t.Error("Addable")
	}
	full := make([]string, MaxSymbols)
	for i := range full {
		full[i] = strconv.Itoa(i)
	}
	if !Valid(full) || Valid(append(full, "x")) || Valid(nil) || Valid([]string{"a", "a"}) || Addable(full, "x") != "" {
		t.Error("Valid's limits")
	}
	long := []string{}
	for i := 0; i < 30; i++ {
		long = append(long, "ab"+strconv.Itoa(i%10)+"x")
	}
	if Valid(long) {
		t.Error("a table with repeats passes")
	}
	if got := ToPreference([]string{"，", "。", "？"}, DefaultLetterSymbols); len(got) != 0 {
		t.Errorf("the factory table is stored as %v", got)
	}
	if got := Summary([]string{"a", "b", "c", "d", "e"}, func(n int) string { return " 等 " + strconv.Itoa(n) + " 个" }); got != "a b c d 等 5 个" {
		t.Errorf("summary %q", got)
	}
	if got := AddableChoices([]string{"，", "。"}); got[0] != "？" || slices.Contains(got, "，") {
		t.Errorf("choices %v", got)
	}
	if Stored([]any{"a", 1, "b"}) == nil || len(Stored("x")) != 0 {
		t.Error("Stored")
	}
}
