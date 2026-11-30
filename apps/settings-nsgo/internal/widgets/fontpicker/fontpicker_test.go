package fontpicker_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/widgets/fontpicker"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func TestValidFamily(t *testing.T) {
	for _, ok := range []string{"Noto Sans SC", "霞鹜文楷", strings.Repeat("a", 128)} {
		if !fontpicker.ValidFamily(ok) {
			t.Errorf("%q refused", ok)
		}
	}
	for _, bad := range []string{"", strings.Repeat("a", 129), "a\tb", "a\u0085b", string([]byte{0xff})} {
		if fontpicker.ValidFamily(bad) {
			t.Errorf("%q accepted", bad)
		}
	}
}

type fixture struct {
	app   *nsgotest.App
	core  *rusttest.Core
	mu    sync.Mutex
	saved []string
}

// start shows one font row over a core whose list_font_families answers answer.
func start(t *testing.T, answer func() (any, error), withMethod bool) *fixture {
	t.Helper()
	f := &fixture{core: rusttest.New(rusttest.Options{})}
	if withMethod {
		f.core.Handle(rust.Method{Name: fontpicker.Method, Shape: "void", Ret: "envelope"}, func(json.RawMessage) (any, error) { return answer() })
	}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), f.core, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		value := core.NewSignal(cx, "Noto Sans SC")
		return fontpicker.Row{Title: "主字体", Catalog: fontpicker.NewCatalog(cx, client), ShowStatus: true, TestID: "font",
			Value: value.Get,
			OnCommit: func(s string) {
				f.mu.Lock()
				f.saved = append(f.saved, s)
				f.mu.Unlock()
				value.Set(s)
			}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans"}), nsgotest.Size(600, 800))
	return f
}

func (f *fixture) commits() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.saved...)
}

func (f *fixture) status() string {
	if !f.app.Exists("font-status") {
		return ""
	}
	return f.app.Find("font-status").Text
}

func TestTheListIsReadWhenTheFieldIsFirstUsed(t *testing.T) {
	f := start(t, func() (any, error) { return []string{"Sarasa UI SC", "LXGW WenKai", "LXGW WenKai"}, nil }, true)
	if len(f.core.CallsTo(fontpicker.Method)) != 0 {
		t.Fatal("the font list was read before the field was used")
	}
	f.app.Focus("font-input")
	f.app.WaitFor("font-menu", 5*time.Second)
	f.app.Find("font-font-LXGW WenKai")
	if got := len(f.app.Query("role:option LXGW WenKai")); got != 1 {
		t.Errorf("a repeated family is listed %d times", got)
	}
	f.app.Press("font-font-Sarasa UI SC")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.commits()) == 1 })
	if f.commits()[0] != "Sarasa UI SC" || f.app.Exists("font-menu") {
		t.Errorf("chose %v", f.commits())
	}
}

func TestAHostWithoutAFontListSaysSo(t *testing.T) {
	f := start(t, nil, false)
	if f.status() != "当前宿主未接入系统字体列表，请输入完整字体名。" {
		t.Errorf("status %q", f.status())
	}
	if f.app.Enabled("font-browse") || f.app.Enabled("font-refresh") {
		t.Error("the list can be opened where there is none")
	}
}

func TestAFailedReadCanBeRetried(t *testing.T) {
	var mu sync.Mutex
	fail := true
	f := start(t, func() (any, error) {
		mu.Lock()
		defer mu.Unlock()
		if fail {
			return nil, rusttest.Failf("font_catalog", nil)
		}
		return []string{}, nil
	}, true)
	f.app.Press("font-browse")
	f.app.WaitUntil(5*time.Second, func() bool { return f.status() == "读取字体列表失败，可重试或手动输入。" })
	mu.Lock()
	fail = false
	mu.Unlock()
	f.app.Press("font-refresh")
	f.app.WaitUntil(5*time.Second, func() bool { return f.status() == "系统字体列表为空，可手动输入。" })
}

func TestAnInvalidFamilyIsNotCommitted(t *testing.T) {
	f := start(t, func() (any, error) { return []string{}, nil }, true)
	f.app.Clear("font-input")
	f.app.Submit("font-input")
	f.app.WaitFor("font-problem", 5*time.Second)
	if len(f.commits()) != 0 {
		t.Errorf("committed %v", f.commits())
	}
	f.app.Type("font-input", "Inter")
	f.app.Submit("font-input")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.commits()) == 1 && f.commits()[0] == "Inter" })
	f.app.WaitForGone("font-problem", 5*time.Second)
}
