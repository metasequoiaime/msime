package reorder_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/widgets/reorder"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func TestTarget(t *testing.T) {
	for _, tc := range []struct {
		from, n int
		dy      core.Points
		want    int
	}{
		{0, 4, 0, 0}, {0, 4, 19, 0}, {0, 4, 21, 1}, {0, 4, 85, 2}, {3, 4, -61, 1}, {1, 4, -400, 0}, {1, 4, 400, 3},
	} {
		if got := reorder.Target(tc.from, tc.n, tc.dy); got != tc.want {
			t.Errorf("Target(%d, %d, %v) = %d, want %d", tc.from, tc.n, tc.dy, got, tc.want)
		}
	}
}

func TestButtonsMoveOnePlace(t *testing.T) {
	var items *core.Signal[[]string]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		items = core.NewSignalFunc(cx, []string{"拼音", "五笔", "双拼"}, nil)
		return reorder.List{TestID: "schemes",
			Items: func() []reorder.Item {
				var out []reorder.Item
				for _, s := range items.Get() {
					out = append(out, reorder.Item{Key: s, Label: s})
				}
				return out
			},
			OnMove: func(from, to int) {
				s := append([]string(nil), items.GetUntracked()...)
				it := s[from]
				s = append(s[:from], s[from+1:]...)
				s = append(s[:to], append([]string{it}, s[to:]...)...)
				items.Set(s)
			}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomDesktop}), nsgotest.Size(400, 300))
	if app.Enabled("schemes-up-拼音") || app.Enabled("schemes-down-双拼") {
		t.Fatal("the ends can move past the list")
	}
	app.Find("label:上移五笔")
	app.Press("schemes-down-拼音")
	if got := items.Get(); got[0] != "五笔" || got[1] != "拼音" {
		t.Fatalf("after down: %v", got)
	}
	app.Press("schemes-up-双拼")
	if got := items.Get(); got[1] != "双拼" || got[2] != "拼音" {
		t.Fatalf("after up: %v", got)
	}
}
