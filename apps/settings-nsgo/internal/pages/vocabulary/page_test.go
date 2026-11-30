package vocabulary_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/vocabulary"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/shell"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

const (
	prefsDir    = "/prefs"
	hostOptions = "/opt/msime/runtime-options.json"
)

type recorder struct {
	can    map[platform.Capability]bool
	mu     sync.Mutex
	opened []string
}

func (r *recorder) Can(c platform.Capability) bool { return r.can[c] }
func (r *recorder) OpenPanel(_ context.Context, s string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.opened = append(r.opened, s)
	return nil
}
func (r *recorder) OpenLegacy(context.Context, string) error    { return platform.ErrUnavailable }
func (r *recorder) OpenURL(context.Context, string) error       { return platform.ErrUnavailable }
func (r *recorder) OpenDirectory(context.Context, string) error { return platform.ErrUnavailable }
func (r *recorder) CallNative(context.Context, string, any) (any, error) {
	return nil, platform.ErrUnavailable
}

// fakeReview is vocabulary.review over an in-memory library.
type fakeReview struct {
	mu      sync.Mutex
	status  vocabulary.Status
	calls   []map[string]any
	fail    bool
	exports *string
}

func (r *fakeReview) actions(operation string) []map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []map[string]any
	for _, c := range r.calls {
		if a, _ := c["action"].(map[string]any); a["operation"] == operation {
			out = append(out, c)
		}
	}
	return out
}

func (r *fakeReview) handle(params json.RawMessage) (any, error) {
	var req map[string]any
	if err := json.Unmarshal(params, &req); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, req)
	if r.fail {
		return nil, rusttest.Failf("storage", nil)
	}
	a, _ := req["action"].(map[string]any)
	switch a["operation"] {
	case "set_settings":
		r.status.Settings.Wordbook, _ = a["wordbook"].(string)
		f, _ := a["new_per_day"].(float64)
		r.status.Settings.NewPerDay = int(f)
	case "answer":
		if len(r.status.Queue) > 0 {
			r.status.Queue = r.status.Queue[1:]
		}
		r.status.AnsweredToday++
	case "import":
		name, _ := a["name"].(string)
		text, _ := a["text"].(string)
		book := vocabulary.Wordbook{ID: "import-1", Name: name, Total: strings.Count(text, "\n")}
		r.status.Wordbooks = append(r.status.Wordbooks, book)
		r.status.Settings.Wordbook = book.ID
	case "remove":
		id, _ := a["wordbook"].(string)
		var kept []vocabulary.Wordbook
		for _, b := range r.status.Wordbooks {
			if b.ID != id {
				kept = append(kept, b)
			}
		}
		r.status.Wordbooks = kept
		r.status.Settings.Wordbook = ""
	case "remove_personal_word":
		r.status.Queue = nil
	case "reset":
		r.status.AnsweredToday = 0
	}
	return r.status, nil
}

type fixture struct {
	t      *testing.T
	app    *nsgotest.App
	core   *rusttest.Core
	review *fakeReview
	shell  *recorder
}

type setup struct {
	platform   string
	can        []platform.Capability
	host       map[string]any
	readAloud  bool
	exportable bool
	noOptions  bool
	status     vocabulary.Status
	fail       bool
}

func start(t *testing.T, s setup) *fixture {
	t.Helper()
	if s.platform == "" {
		s.platform = hostenv.PlatformLinux
	}
	f := &fixture{t: t, core: rusttest.New(rusttest.Options{Platform: s.platform}), review: &fakeReview{status: s.status, fail: s.fail},
		shell: &recorder{can: map[platform.Capability]bool{}}}
	for _, c := range s.can {
		f.shell.can[c] = true
	}
	f.core.Handle(rust.Method{Name: "vocabulary.review", Shape: "multi", Args: []rust.Arg{{Name: "host_options", Enc: rust.EncText},
		{Name: "directory", Enc: rust.EncText}, {Name: "day", Enc: rust.EncText}, {Name: "action", Enc: rust.EncJSON}}}, f.review.handle)
	if s.readAloud {
		f.core.Handle(rust.Method{Name: "linux.read_aloud", Shape: "multi", Args: []rust.Arg{{Name: "text", Enc: rust.EncText}}},
			func(json.RawMessage) (any, error) { return nil, nil })
	}
	if s.exportable {
		f.core.Handle(rust.Method{Name: "settings.export_personal_vocabulary", Shape: "multi", Args: []rust.Arg{{Name: "directory", Enc: rust.EncText}}},
			func(json.RawMessage) (any, error) {
				f.review.mu.Lock()
				defer f.review.mu.Unlock()
				return f.review.exports, nil
			})
	}
	host := map[string]json.RawMessage{}
	for k, v := range s.host {
		raw, _ := json.Marshal(v)
		host[k] = raw
	}
	options := hostOptions
	if s.noOptions {
		options = ""
	}
	mobile := hostenv.IsMobile(s.platform)
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), f.core, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		shell.Provide(cx, shell.Deps{Env: hostenv.Env{Platform: s.platform, Mobile: mobile, HostOptions: options},
			Paths: hostenv.Paths{PreferencesDirectory: prefsDir}, Client: client, Shell: f.shell,
			Caps: caps.Caps{Platform: s.platform, Mobile: mobile, Host: host, Shell: f.shell}})
		return core.View{Style: core.Style{Padding: core.All(16)}, Children: []core.Node{vocabulary.New(cx)}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomDesktop}), nsgotest.Size(900, 2400))
	return f
}

func (f *fixture) waitText(id, want string) {
	f.t.Helper()
	f.app.WaitUntil(5*time.Second, func() bool { return f.app.Exists(id) && strings.Contains(f.app.Find(id).Text, want) })
}

func (f *fixture) waitActions(operation string, n int) []map[string]any {
	f.t.Helper()
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.review.actions(operation)) >= n })
	return f.review.actions(operation)
}

func action(call map[string]any) map[string]any {
	a, _ := call["action"].(map[string]any)
	return a
}

var books = vocabulary.Status{
	Wordbooks: []vocabulary.Wordbook{{ID: "cet4", Name: "四级", Total: 3, Builtin: true}, {ID: "mine", Name: "我的词表", Total: 2},
		{ID: "personal", Name: "生词本", Total: 1, Personal: true}},
	Settings: vocabulary.Settings{Wordbook: "cet4", NewPerDay: 20, SessionLimit: 50},
	Due:      2, AnsweredToday: 1, Remaining: 7,
	Queue: []vocabulary.Card{{Word: "abandon", Phonetic: "/əˈbændən/", Meaning: "放弃"}, {Word: "ability", Meaning: "能力"}},
}

func TestTheStatusLoadsForTodayWithTheHostOptions(t *testing.T) {
	f := start(t, setup{status: books})
	loads := f.waitActions("load", 1)
	day := time.Now().Format("2006-01-02")
	if loads[0]["day"] != day || loads[0]["host_options"] != hostOptions || loads[0]["directory"] != prefsDir {
		t.Errorf("load = %v", loads[0])
	}
	f.waitText("metric-due", "2")
	f.waitText("metric-answered", "1")
	f.waitText("metric-remaining", "7")
}

func TestWhereThePanelOpensTheCardsAreDealtThere(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformMacOS, can: []platform.Capability{platform.CanOpenPanel}, status: books})
	f.app.WaitFor("start-review-button", 5*time.Second)
	if f.app.Exists("card") {
		t.Error("the settings deal cards although the panel opens")
	}
	f.app.Press("start-review-button")
	f.app.WaitUntil(5*time.Second, func() bool {
		f.shell.mu.Lock()
		defer f.shell.mu.Unlock()
		return len(f.shell.opened) == 1 && f.shell.opened[0] == "vocabulary"
	})
}

func TestWithoutThePanelTheCardIsReviewedHere(t *testing.T) {
	f := start(t, setup{status: books})
	f.waitText("card-word", "abandon")
	f.app.Find("card-hint")
	f.app.Press("card")
	f.waitText("card-meaning", "放弃")
	f.app.Press("answer-known")
	answers := f.waitActions("answer", 1)
	if a := action(answers[0]); a["wordbook"] != "cet4" || a["word"] != "abandon" || a["known"] != true {
		t.Errorf("answer = %v", a)
	}
	f.waitText("card-word", "ability")
	f.app.Find("card-hint")
}

func TestTheSpeakerShowsOnlyWhereTheHostCanReadAloud(t *testing.T) {
	f := start(t, setup{status: books, host: map[string]any{"read_aloud": true}})
	f.waitText("card-word", "abandon")
	if f.app.Exists("card-speak") {
		t.Error("the speaker shows without a way to speak")
	}
	g := start(t, setup{status: books, readAloud: true, host: map[string]any{"read_aloud": false}})
	g.waitText("card-word", "abandon")
	if g.app.Exists("card-speak") {
		t.Error("the speaker shows where the host cannot read aloud")
	}
	h := start(t, setup{status: books, readAloud: true, host: map[string]any{"read_aloud": true}})
	h.waitText("card-word", "abandon")
	h.app.Press("card-speak")
	h.app.WaitUntil(5*time.Second, func() bool { return len(h.core.CallsTo("linux.read_aloud")) == 1 })
	if got := string(h.core.CallsTo("linux.read_aloud")[0].Params); got != `{"text":"abandon"}` {
		t.Errorf("read aloud params = %s", got)
	}
}

func TestChoosingABookAndTheNewWordsSaveTheSettings(t *testing.T) {
	f := start(t, setup{status: books})
	f.waitText("card-word", "abandon")
	f.app.Press("book-select")
	f.app.Press(`role:option "我的词表（2 词）"`)
	sets := f.waitActions("set_settings", 1)
	if a := action(sets[0]); a["wordbook"] != "mine" || a["new_per_day"] != float64(20) || a["session_limit"] != float64(50) {
		t.Errorf("set_settings = %v", a)
	}
}

func TestAnImportedListIsNamedAfterItsFile(t *testing.T) {
	f := start(t, setup{status: books})
	f.waitText("card-word", "abandon")
	path := filepath.Join(t.TempDir(), "考研核心词.csv")
	if err := os.WriteFile(path, []byte("\xef\xbb\xbfapple,苹果\nbanana,香蕉\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.app.PickFiles = func(core.FilesRequest) []core.File {
		return []core.File{{Name: "考研核心词.csv", Path: path, Size: 32}}
	}
	f.app.Press("import-book-button")
	imports := f.waitActions("import", 1)
	if a := action(imports[0]); a["name"] != "考研核心词" || a["text"] != "apple,苹果\nbanana,香蕉\n" {
		t.Errorf("import = %v", a)
	}
	f.waitText("vocabulary-manage-note", "已导入「考研核心词」。")
}

func TestAListIsRemovedAfterConfirmingAndABuiltInOneCannotBe(t *testing.T) {
	status := books
	status.Settings.Wordbook = "mine"
	f := start(t, setup{status: status})
	f.app.WaitFor("remove-book-button", 5*time.Second)
	f.app.Press("remove-book-button")
	f.app.Find("text:删除「我的词表」及其复习进度？此操作无法撤销。")
	f.app.Press("vocabulary-confirm-yes")
	removes := f.waitActions("remove", 1)
	if a := action(removes[0]); a["wordbook"] != "mine" {
		t.Errorf("remove = %v", a)
	}
	g := start(t, setup{status: books})
	g.waitText("card-word", "abandon")
	if g.app.Exists("remove-book-button") {
		t.Error("a bundled book offers deletion")
	}
}

func TestThePersonalBookExportsAndLetsWordsGo(t *testing.T) {
	status := books
	status.Settings.Wordbook = "personal"
	text := "word,meaning\nserendipity,机缘\n"
	f := start(t, setup{status: status, exportable: true})
	f.review.exports = &text
	f.waitText("personal-status", "生词本里有 1 个词。")
	dir := t.TempDir()
	f.app.SaveFile = func(r core.SaveRequest) string { return filepath.Join(dir, r.Name) }
	f.app.Press("export-personal")
	f.waitText("vocabulary-manage-note", "已导出到 ")
	saved, err := os.ReadFile(filepath.Join(dir, "生词本.csv"))
	if err != nil || string(saved) != text {
		t.Errorf("saved %q, %v", saved, err)
	}
	f.app.Find("text:清空生词本")
	f.app.Press("card-remove-personal")
	removed := f.waitActions("remove_personal_word", 1)
	if a := action(removed[0]); a["word"] != "abandon" {
		t.Errorf("remove_personal_word = %v", a)
	}
}

func TestClearingTheProgressAsksFirst(t *testing.T) {
	f := start(t, setup{status: books})
	f.waitText("card-word", "abandon")
	f.app.Press("reset-progress-button")
	f.app.Press("vocabulary-confirm-cancel")
	if len(f.review.actions("reset")) != 0 {
		t.Fatal("cancelling reset the progress")
	}
	f.app.Press("reset-progress-button")
	f.app.Press("vocabulary-confirm-yes")
	f.waitActions("reset", 1)
}

func TestAFailedLoadOffersARetry(t *testing.T) {
	f := start(t, setup{status: books, fail: true})
	f.waitText("vocabulary-failed", "无法读取或保存背单词进度")
	f.review.mu.Lock()
	f.review.fail = false
	f.review.mu.Unlock()
	f.app.Press("vocabulary-retry")
	f.waitText("card-word", "abandon")
}

func TestWithoutHostOptionsThePageStaysInTheLegacySettings(t *testing.T) {
	f := start(t, setup{noOptions: true})
	f.app.Find("legacy-vocabulary")
}
