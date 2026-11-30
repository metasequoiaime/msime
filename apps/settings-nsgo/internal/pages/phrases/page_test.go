package phrases_test

import (
	"context"
	"encoding/json"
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
	"msime/settings-nsgo/internal/pages/phrases"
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

// phrase and doc are the store's document as client-services writes it.
type phrase struct {
	ID       string  `json:"id"`
	Text     string  `json:"text"`
	Note     string  `json:"note,omitempty"`
	Category *string `json:"category,omitempty"`
	Pack     *string `json:"pack"`
}

type category struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type doc struct {
	Phrases    []phrase   `json:"phrases"`
	Packs      []any      `json:"packs"`
	Categories []category `json:"categories,omitempty"`
	Expanded   *string    `json:"expanded_category,omitempty"`
}

// store is an in-memory common_phrases with the rules the page relies on.
type store struct {
	mu     sync.Mutex
	doc    doc
	n      int
	failOn map[string]string // operation -> error code of the next one
}

func (s *store) handle(params json.RawMessage) (any, error) {
	var req struct {
		Directory string         `json:"directory"`
		Action    map[string]any `json:"action"`
	}
	if err := json.Unmarshal(params, &req); err != nil || req.Directory != dir {
		return nil, rusttest.Failf("common_phrases_invalid", nil)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	a := req.Action
	op, _ := a["operation"].(string)
	if code := s.failOn[op]; code != "" {
		delete(s.failOn, op)
		return nil, rusttest.Failf(code, nil)
	}
	str := func(k string) string { v, _ := a[k].(string); return v }
	find := func(id string) int {
		return slices.IndexFunc(s.doc.Phrases, func(p phrase) bool { return p.ID == id })
	}
	switch op {
	case "load":
	case "add":
		for _, p := range s.doc.Phrases {
			if p.Text == str("text") && p.Pack == nil {
				return nil, rusttest.Failf("common_phrases_duplicate", nil)
			}
		}
		s.n++
		s.doc.Phrases = append(s.doc.Phrases, phrase{ID: fmt.Sprintf("p%d", s.n), Text: str("text"), Note: str("note")})
	case "remove":
		i := find(str("id"))
		if i < 0 {
			return nil, rusttest.Failf("common_phrases_not_found", nil)
		}
		s.doc.Phrases = slices.Delete(s.doc.Phrases, i, i+1)
	case "replace":
		i := find(str("id"))
		if i < 0 {
			return nil, rusttest.Failf("common_phrases_not_found", nil)
		}
		s.doc.Phrases[i].Text = str("text")
		if n, ok := a["note"].(string); ok {
			s.doc.Phrases[i].Note = n
		}
	case "add_category":
		name := strings.TrimSpace(str("name"))
		if name == "全部" || name == "" {
			return nil, rusttest.Failf("common_phrases_category_invalid", nil)
		}
		s.n++
		s.doc.Categories = append(s.doc.Categories, category{ID: fmt.Sprintf("c%d", s.n), Name: name})
	case "rename_category":
		for i := range s.doc.Categories {
			if s.doc.Categories[i].ID == str("id") {
				s.doc.Categories[i].Name = strings.TrimSpace(str("name"))
			}
		}
	case "remove_category":
		s.doc.Categories = slices.DeleteFunc(s.doc.Categories, func(c category) bool { return c.ID == str("id") })
		for i := range s.doc.Phrases {
			if c := s.doc.Phrases[i].Category; c != nil && *c == str("id") {
				s.doc.Phrases[i].Category = nil
			}
		}
	case "categorize":
		i := find(str("id"))
		if i < 0 {
			return nil, rusttest.Failf("common_phrases_not_found", nil)
		}
		if c, ok := a["category"].(string); ok {
			s.doc.Phrases[i].Category = &c
		} else {
			s.doc.Phrases[i].Category = nil
		}
	case "set_expanded_category":
		if c := str("category"); c == "all" {
			s.doc.Expanded = nil
		} else {
			s.doc.Expanded = &c
		}
	default:
		return nil, rusttest.Failf("common_phrases_invalid", nil)
	}
	out := s.doc
	if out.Phrases == nil {
		out.Phrases = []phrase{}
	}
	if out.Packs == nil {
		out.Packs = []any{}
	}
	return out, nil
}

// native records the host's native calls.
type native struct {
	mu    sync.Mutex
	calls []string
	data  []any
}

func (n *native) record(call *core.HostCall) {
	n.mu.Lock()
	n.calls = append(n.calls, call.Name)
	n.data = append(n.data, call.Data)
	n.mu.Unlock()
	call.Resolve(map[string]any{})
}

func (n *native) names() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return slices.Clone(n.calls)
}

// adopted is the adopt list of every native.common_phrases_changed so far.
func (n *native) adopted() [][]string {
	n.mu.Lock()
	defer n.mu.Unlock()
	var out [][]string
	for i, c := range n.calls {
		if c != platform.NativeCommonPhrasesChanged {
			continue
		}
		m, _ := n.data[i].(map[string]any)
		list, _ := m["adopt"].([]any)
		texts := []string{}
		for _, t := range list {
			texts = append(texts, t.(string))
		}
		out = append(out, texts)
	}
	return out
}

type fixture struct {
	app    *nsgotest.App
	core   *rusttest.Core
	store  *store
	native *native
}

func start(t *testing.T, platformName string, d doc, setup ...func(*store)) *fixture {
	t.Helper()
	f := &fixture{core: rusttest.New(rusttest.Options{Platform: platformName}), store: &store{doc: d, n: 100, failOn: map[string]string{}}, native: &native{}}
	for _, fn := range setup {
		fn(f.store)
	}
	f.core.Handle(rust.Method{Name: phrases.Method}, f.store.handle)
	h := core.NewHost()
	for _, name := range []string{platform.NativeCommonPhrasesSeed, platform.NativeCommonPhrasesChanged} {
		h.Handle(name, f.native.record)
	}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), f.core, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		sh := &hostShell{root: cx}
		shell.Provide(cx, shell.Deps{Env: hostenv.Env{Platform: platformName, Mobile: true}, Paths: hostenv.Paths{PreferencesDirectory: dir},
			Client: client, Shell: sh, Caps: caps.Caps{Platform: platformName, Mobile: true, Shell: sh}})
		return ui.ScrollView{Style: ui.FillRest, ContentStyle: core.Style{Padding: core.All(16)}, Children: []core.Node{phrases.New(cx)}}
	}, nsgotest.Host(h), nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomPhone}), nsgotest.Size(420, 2400))
	return f
}

// actions returns the actions the page sent, in order.
func (f *fixture) actions() []map[string]any {
	var out []map[string]any
	for _, c := range f.core.CallsTo(phrases.Method) {
		var req struct {
			Action map[string]any `json:"action"`
		}
		_ = json.Unmarshal(c.Params, &req)
		out = append(out, req.Action)
	}
	return out
}

func (f *fixture) last() map[string]any {
	a := f.actions()
	if len(a) == 0 {
		return nil
	}
	return a[len(a)-1]
}

func (f *fixture) waitText(id, want string) {
	f.app.WaitUntil(5*time.Second, func() bool { return f.app.Exists(id) && strings.Contains(f.app.Find(id).Text, want) })
}

// idle waits until the page holds a list and no write is in flight: a write stays busy until the host has heard of it, so the store having seen an action does not mean the rows take input again.
func (f *fixture) idle() {
	f.app.WaitUntil(5*time.Second, func() bool { return f.app.Exists("add-phrase-button") && f.app.Enabled("add-phrase-button") })
}

func own(id, text string) phrase { return phrase{ID: id, Text: text} }

func TestAndroidSeedsTheStartersBeforeItReadsTheList(t *testing.T) {
	f := start(t, hostenv.PlatformAndroid, doc{Phrases: []phrase{own("a", "好的，收到")}})
	f.app.WaitFor("phrase-0", 5*time.Second)
	if got := f.native.names(); len(got) == 0 || got[0] != platform.NativeCommonPhrasesSeed {
		t.Fatalf("native calls %v", got)
	}
	if got := f.actions(); len(got) != 1 || got[0]["operation"] != "load" {
		t.Fatalf("actions %v", got)
	}
	f.app.Find("text:好的，收到")
	f.app.Find("text:分类（0/6）")
}

func TestAddingAPhraseWithANoteSavesBothAndTellsTheHost(t *testing.T) {
	f := start(t, hostenv.PlatformAndroid, doc{})
	f.idle()
	f.app.Find("text:还没有常用语。添加以后，在键盘的「常用语」面板里点一下就能发送。")
	f.app.Press("add-phrase-button")
	f.app.WaitFor("phrase-text", 5*time.Second)
	if f.app.Enabled("phrase-editor-save") {
		t.Fatal("an empty phrase can be added")
	}
	f.app.Type("phrase-text", "马上到\n路上堵车")
	f.app.Type("phrase-note", "给同事")
	f.app.Press("phrase-editor-save")
	f.waitText("phrases-notice", "已添加")
	if a := f.last(); a["operation"] != "add" || a["text"] != "马上到\n路上堵车" || a["note"] != "给同事" {
		t.Fatalf("add %v", a)
	}
	f.app.WaitFor("text:备注：给同事", 5*time.Second)
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.native.adopted()) == 1 })
	if got := f.native.adopted()[0]; !slices.Equal(got, []string{"马上到\n路上堵车"}) {
		t.Errorf("adopted %v", got)
	}
}

func TestTheEditorRefusesTextTheStoreWouldRefuse(t *testing.T) {
	f := start(t, hostenv.PlatformAndroid, doc{})
	f.idle()
	f.app.Press("add-phrase-button")
	f.app.Type("phrase-text", strings.Repeat("长", 1003))
	f.waitText("phrase-text-row-problem", "最多 1000 字，已超出 3 字。")
	if f.app.Enabled("phrase-editor-save") {
		t.Fatal("an over-long phrase can be added")
	}
	f.app.Clear("phrase-text")
	f.app.Type("phrase-text", "制表\t符")
	f.waitText("phrase-text-row-problem", "不能为空，除换行外不能包含控制字符。")
	f.app.Clear("phrase-text")
	f.app.Type("phrase-text", "好")
	f.app.Type("phrase-note", strings.Repeat("注", 1001))
	f.waitText("phrase-note-row-problem", "备注最多 1000 字，已超出 1 字。")
	if f.app.Enabled("phrase-editor-save") {
		t.Fatal("an over-long note can be saved")
	}
	f.app.Press("phrase-editor-cancel")
	if len(f.actions()) != 1 {
		t.Errorf("the editor wrote: %v", f.actions())
	}
}

func TestEditingSendsReplaceOnlyWhenSomethingChanged(t *testing.T) {
	f := start(t, hostenv.PlatformAndroid, doc{Phrases: []phrase{{ID: "a", Text: "稍等", Note: "旧"}}})
	f.app.WaitFor("phrase-0-edit", 5*time.Second)
	f.app.Press("phrase-0-edit")
	f.app.Press("phrase-editor-save")
	f.app.WaitForGone("phrase-text", 5*time.Second)
	if n := len(f.actions()); n != 1 {
		t.Fatalf("an unchanged edit wrote: %v", f.actions())
	}
	f.app.Press("phrase-0-edit")
	f.app.Clear("phrase-note")
	f.app.Type("phrase-text", "一下")
	f.app.Press("phrase-editor-save")
	f.waitText("phrases-notice", "已修改")
	if a := f.last(); a["operation"] != "replace" || a["id"] != "a" || a["text"] != "稍等一下" || a["note"] != "" {
		t.Fatalf("replace %v", a)
	}
	f.app.WaitFor("text:稍等一下", 5*time.Second)
	if f.app.Exists("phrase-0-status") {
		t.Error("the cleared note still shows")
	}
}

func TestAndroidDeletesAtOnceAndAMissingPhraseReloads(t *testing.T) {
	f := start(t, hostenv.PlatformAndroid, doc{Phrases: []phrase{own("a", "一"), own("b", "二")}})
	f.app.WaitFor("phrase-1", 5*time.Second)
	f.app.Press("phrase-0-delete")
	f.waitText("phrases-notice", "已删除")
	if a := f.last(); a["operation"] != "remove" || a["id"] != "a" {
		t.Fatalf("remove %v", a)
	}
	f.app.WaitForGone("phrase-1", 5*time.Second)
	f.store.mu.Lock()
	f.store.failOn["remove"] = "common_phrases_not_found"
	f.store.mu.Unlock()
	f.app.Press("phrase-0-delete")
	f.waitText("phrases-problem", "这条常用语已经不在了，列表已刷新。")
	f.app.WaitUntil(5*time.Second, func() bool { return f.last()["operation"] == "load" })
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.native.adopted()) == 1 })
	if got := f.native.adopted()[0]; len(got) != 0 {
		t.Errorf("a delete adopted %v", got)
	}
}

func TestCategoriesAreLocalAndAPhraseMovesBetweenThem(t *testing.T) {
	f := start(t, hostenv.PlatformAndroid, doc{Phrases: []phrase{own("a", "辛苦了")}})
	f.idle()
	if f.app.Exists("phrase-0-category") {
		t.Error("a category picker shows without categories")
	}
	f.app.Press("add-category-button")
	f.app.Type("category-name", "  工作 ")
	f.app.Press("category-editor-save")
	f.app.WaitFor("category-0", 5*time.Second)
	if a := f.last(); a["operation"] != "add_category" || a["name"] != "  工作 " {
		t.Fatalf("add_category %v", a)
	}
	f.app.Find("text:分类（1/6）")
	f.app.Press("phrase-0-category")
	f.app.Press(`role:option "工作"`)
	f.app.WaitUntil(5*time.Second, func() bool { return f.last()["operation"] == "categorize" })
	f.idle()
	if a := f.last(); a["id"] != "a" || a["category"] != "c101" {
		t.Fatalf("categorize %v", a)
	}
	f.app.Press("expanded-select")
	f.app.Press(`role:option "不展开"`)
	f.app.WaitUntil(5*time.Second, func() bool { return f.last()["operation"] == "set_expanded_category" })
	f.idle()
	if a := f.last(); a["category"] != "" {
		t.Fatalf("set_expanded_category %v", a)
	}
	f.app.Press("category-0-rename")
	f.app.Clear("category-name")
	f.app.Type("category-name", "家人")
	f.app.Press("category-editor-save")
	f.app.WaitUntil(5*time.Second, func() bool { return f.last()["operation"] == "rename_category" })
	f.idle()
	if a := f.last(); a["id"] != "c101" || a["name"] != "家人" {
		t.Fatalf("rename_category %v", a)
	}
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.app.QueryMounted("text:家人")) == 2 })
	f.app.Press("category-0-delete")
	f.app.WaitForGone("category-0", 5*time.Second)
	if a := f.last(); a["operation"] != "remove_category" || a["id"] != "c101" {
		t.Fatalf("remove_category %v", a)
	}
	// Only the categorize changed what sync carries; it adopts the phrase the user owns.
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.native.adopted()) == 1 })
	if got := f.native.adopted(); !slices.Equal(got[0], []string{"辛苦了"}) {
		t.Errorf("adopted %v", got)
	}
}

func TestACategoryTheStoreRefusesSaysWhy(t *testing.T) {
	f := start(t, hostenv.PlatformAndroid, doc{})
	f.idle()
	f.app.Press("add-category-button")
	f.app.Type("category-name", "全部")
	f.app.Press("category-editor-save")
	f.waitText("phrases-problem", "分类名称须为 1–20 字，不能包含控制字符或使用全部、未分类、不展开。")
}

func TestAnAddPastTheOwnLimitIsRefusedBeforeTheDialog(t *testing.T) {
	var list []phrase
	for i := range phrases.MaxOwnPhrases {
		list = append(list, own(fmt.Sprintf("p%d", i), fmt.Sprintf("第%d条", i)))
	}
	f := start(t, hostenv.PlatformAndroid, doc{Phrases: list})
	f.app.WaitFor("phrase-199", 5*time.Second)
	f.app.Press("add-phrase-button")
	f.waitText("phrases-problem", "常用语已达上限（自己添加的最多 200 条），请先删掉一些。")
	if f.app.Exists("phrase-text") {
		t.Error("the dialog opened past the limit")
	}
}

func TestIOSHasNoCategoriesAndAsksBeforeDeleting(t *testing.T) {
	f := start(t, hostenv.PlatformIOS, doc{Phrases: []phrase{own("a", "我在开会，稍后回复你")}})
	f.app.WaitFor("phrase-0-delete", 5*time.Second)
	if f.app.Exists("categories-group") || f.app.Exists("phrase-0-edit") || f.app.Exists("browse-packs") {
		t.Error("iOS shows Android's categories, editing or packs")
	}
	if slices.Contains(f.native.names(), platform.NativeCommonPhrasesSeed) {
		t.Error("iOS seeded starters")
	}
	f.app.Press("phrase-0-delete")
	f.app.WaitFor("delete-confirm-ok", 5*time.Second)
	f.app.Find("text:删除这条常用语？")
	if len(f.actions()) != 1 {
		t.Fatal("deleted before the confirmation")
	}
	f.app.Press("delete-confirm-ok")
	f.waitText("phrases-notice", "已删除")
	f.app.Find("text:还没有常用语。")
	f.app.Press("add-phrase-button")
	if f.app.Exists("phrase-note") {
		t.Error("iOS edits a note")
	}
	f.app.Type("phrase-text", "方便的时候回个电话")
	f.app.Press("phrase-editor-save")
	f.waitText("phrases-notice", "已添加")
	if a := f.last(); a["operation"] != "add" || a["text"] != "方便的时候回个电话" {
		t.Fatalf("add %v", a)
	} else if _, has := a["note"]; has {
		t.Errorf("iOS sent a note: %v", a)
	}
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.native.adopted()) == 2 })
}

func TestAFailedFirstReadOffersARetry(t *testing.T) {
	f := start(t, hostenv.PlatformAndroid, doc{}, func(s *store) { s.failOn["load"] = "common_phrases_corrupt" })
	f.app.WaitFor("retry", 5*time.Second)
	f.app.Find("text:常用语读取失败，请稍后重试。")
	f.waitText("phrases-problem", "常用语文件已损坏，为避免丢失没有改动它。")
	f.app.Press("retry")
	f.idle()
	if f.app.Exists("retry") {
		t.Error("the retry stays after a good read")
	}
}
