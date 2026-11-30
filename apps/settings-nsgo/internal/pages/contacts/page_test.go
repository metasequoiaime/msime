package contacts_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/contacts"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/shell"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

const dir = "/data/prefs"

// hostShell is the phone shell as the app has it: native calls go to the embedding host over NSGo's host channel, here an nsgotest.Host.
type hostShell struct{ root *core.Scope }

func (s *hostShell) Can(c platform.Capability) bool {
	return c == platform.CanCallNative || c == platform.CanOpenLegacy
}
func (s *hostShell) OpenPanel(context.Context, string) error     { return platform.ErrUnavailable }
func (s *hostShell) OpenLegacy(context.Context, string) error    { return nil }
func (s *hostShell) OpenURL(context.Context, string) error       { return platform.ErrUnavailable }
func (s *hostShell) OpenDirectory(context.Context, string) error { return platform.ErrUnavailable }
func (s *hostShell) CallNative(ctx context.Context, name string, data any) (any, error) {
	type reply struct {
		v   any
		err error
	}
	ch := make(chan reply, 1)
	s.root.Post(func() {
		s.root.CallHostTimeout(name, data, 10*time.Second, func(v any, err error) { ch <- reply{v, err} })
	})
	select {
	case r := <-ch:
		return r.v, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// mentions is the plugins store's mention list.
type mentions struct {
	mu       sync.Mutex
	entries  []contacts.Entry
	failLoad bool
	failSave bool
	saves    int
}

func (s *mentions) handle(params json.RawMessage) (any, error) {
	var req struct {
		StateRoot  string          `json:"state_root"`
		SoundPacks json.RawMessage `json:"sound_packs"`
		Action     struct {
			Operation string           `json:"operation"`
			Entries   []contacts.Entry `json:"entries"`
		} `json:"action"`
	}
	if err := json.Unmarshal(params, &req); err != nil || req.StateRoot != dir || string(req.SoundPacks) != "null" {
		return nil, rusttest.Failf("plugins_invalid", nil)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch req.Action.Operation {
	case "load_mentions":
		if s.failLoad {
			return nil, rusttest.Failf("mention_storage", nil)
		}
		if s.entries == nil {
			return []contacts.Entry{}, nil
		}
		return s.entries, nil
	case "save_mentions":
		if s.failSave {
			return nil, rusttest.Failf("mention_invalid: 「x」为空或太长", nil)
		}
		s.saves++
		s.entries = req.Action.Entries
		return nil, nil
	}
	return nil, rusttest.Failf("plugins_invalid", nil)
}

func (s *mentions) saved() ([]contacts.Entry, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.entries), s.saves
}

type fixture struct {
	app   *nsgotest.App
	list  *mentions
	picks *int
}

// start runs the page with the host answering native.pick_contacts with pick.
func start(t *testing.T, list *mentions, pick func(call *core.HostCall)) *fixture {
	t.Helper()
	c := rusttest.New(rusttest.Options{Platform: hostenv.PlatformAndroid})
	c.Handle(rust.Method{Name: contacts.Method}, list.handle)
	picks := 0
	h := core.NewHost()
	h.Handle(platform.NativePickContacts, func(call *core.HostCall) {
		picks++
		pick(call)
	})
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), c, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		sh := &hostShell{root: cx}
		shell.Provide(cx, shell.Deps{Env: hostenv.Env{Platform: hostenv.PlatformAndroid, Mobile: true}, Paths: hostenv.Paths{PreferencesDirectory: dir},
			Client: client, Shell: sh, Caps: caps.Caps{Platform: hostenv.PlatformAndroid, Mobile: true, Shell: sh}})
		return ui.ScrollView{Style: ui.FillRest, ContentStyle: core.Style{Padding: core.All(16)}, Children: []core.Node{contacts.New(cx)}}
	}, nsgotest.Host(h), nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomPhone}), nsgotest.Size(420, 900))
	return &fixture{app: app, list: list, picks: &picks}
}

func (f *fixture) waitText(id, want string) {
	f.app.WaitUntil(5*time.Second, func() bool { return f.app.Exists(id) && strings.Contains(f.app.Find(id).Text, want) })
}

func answer(rows ...map[string]any) func(*core.HostCall) {
	list := []any{}
	for _, r := range rows {
		list = append(list, r)
	}
	return func(call *core.HostCall) { call.Resolve(map[string]any{"granted": true, "contacts": list}) }
}

func TestImportingReplacesTheListWithTheTrimmedFirstNumbers(t *testing.T) {
	list := &mentions{entries: []contacts.Entry{{Text: "旧名字"}}}
	f := start(t, list, answer(map[string]any{"name": " 张三 ", "phone": " 138 0000 0000 "}, map[string]any{"name": "张三", "phone": "139"},
		map[string]any{"name": "  ", "phone": "1"}, map[string]any{"name": "Li Si", "phone": ""}))
	f.waitText("contacts-group-note", "已保存 1 个联系人")
	f.app.Press("import-button")
	f.waitText("contacts-notice", "已导入 2 个联系人")
	got, _ := list.saved()
	want := []contacts.Entry{{Text: "张三", Phone: "138 0000 0000"}, {Text: "Li Si"}}
	if !slices.Equal(got, want) {
		t.Fatalf("saved %+v", got)
	}
	f.waitText("contacts-group-note", "已保存 2 个联系人")
	if *f.picks != 1 {
		t.Errorf("%d picks", *f.picks)
	}
	f.app.Press("refresh-button")
	f.app.WaitUntil(5*time.Second, func() bool { _, n := list.saved(); return n == 2 })
}

func TestARefusedPermissionImportsNothing(t *testing.T) {
	list := &mentions{}
	f := start(t, list, func(call *core.HostCall) { call.Resolve(map[string]any{"granted": false}) })
	f.waitText("contacts-group-note", "已保存 0 个联系人")
	f.app.Press("import-button")
	f.waitText("contacts-problem", "没有联系人权限，未导入电话本")
	if _, n := list.saved(); n != 0 {
		t.Error("a refused permission saved")
	}
	if !f.app.Enabled("import-button") {
		t.Error("the page stays busy")
	}
}

func TestAFailedReadOrSaveSaysWhich(t *testing.T) {
	list := &mentions{}
	f := start(t, list, func(call *core.HostCall) { call.Reject(errors.New("query failed")) })
	f.waitText("contacts-group-note", "已保存 0 个联系人")
	f.app.Press("import-button")
	f.waitText("contacts-problem", "读取联系人失败，请稍后重试")

	list2 := &mentions{failSave: true}
	g := start(t, list2, answer(map[string]any{"name": "王五", "phone": "1"}))
	g.waitText("contacts-group-note", "已保存 0 个联系人")
	g.app.Press("import-button")
	g.waitText("contacts-problem", "联系人名单保存失败，请稍后重试")
	g.app.Press("clear-button")
	g.waitText("contacts-problem", "联系人名单清空失败，请稍后重试")
}

func TestClearingEmptiesTheList(t *testing.T) {
	list := &mentions{entries: []contacts.Entry{{Text: "甲", Phone: "1"}, {Text: "乙"}}}
	f := start(t, list, answer())
	f.waitText("contacts-group-note", "已保存 2 个联系人")
	f.app.Press("clear-button")
	f.waitText("contacts-notice", "已清空联系人")
	if got, n := list.saved(); n != 1 || len(got) != 0 {
		t.Fatalf("saved %v after %d saves", got, n)
	}
	f.waitText("contacts-group-note", "已保存 0 个联系人")
}

func TestAnUnreadableListSaysSo(t *testing.T) {
	f := start(t, &mentions{failLoad: true}, answer())
	f.waitText("contacts-group-note", "联系人名单读取失败，请稍后重试。")
}

func TestAnImportKeepsAtMostAThousandNames(t *testing.T) {
	var rows []contacts.Contact
	for i := range contacts.MaxContacts + 5 {
		rows = append(rows, contacts.Contact{Name: fmt.Sprintf("人%d", i)})
	}
	if got := contacts.Entries(rows); len(got) != contacts.MaxContacts || got[0].Text != "人0" {
		t.Errorf("%d entries", len(got))
	}
	if got := contacts.Entries(nil); got == nil || len(got) != 0 {
		t.Error("no rows is not an empty list")
	}
}
