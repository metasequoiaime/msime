//go:build bridge

package habits_test

// The habit tabs against the real Rust core through crates/host-bridge (see internal/rust/bridge_test.go for how to build it): the preferences the tabs write must pass client-core's validation, and macOS's application lookup must answer from the real bundle.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/input/habits"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
)

type bridged struct {
	t     *testing.T
	app   *nsgotest.App
	tr    rust.Transport
	dir   string
	store *prefs.Store
}

func startBridge(t *testing.T, host map[string]any, view func(cx *core.Scope) core.Node) *bridged {
	t.Helper()
	p := os.Getenv(hostenv.EnvBridge)
	if p == "" || !filepath.IsAbs(p) {
		t.Fatalf("%s must be the absolute path of msime-host-bridge", hostenv.EnvBridge)
	}
	// The first TempDir of a test registers the removal of all of them. Made before the bridge, that removal runs after the bridge is closed, which keeps writing into them until it exits.
	t.TempDir()
	tr, err := rust.OpenBridge(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tr.Close() })
	b := &bridged{t: t, tr: tr, dir: t.TempDir()}
	raw := map[string]json.RawMessage{}
	for k, v := range host {
		j, _ := json.Marshal(v)
		raw[k] = j
	}
	platformName := runtime.GOOS
	if platformName == "darwin" {
		platformName = hostenv.PlatformMacOS
	}
	b.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), tr, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		b.store = prefs.Open(cx, client, b.dir)
		shell.Provide(cx, shell.Deps{
			Env: hostenv.Env{Platform: platformName}, Paths: hostenv.Paths{PreferencesDirectory: b.dir},
			Client: client, Prefs: b.store, Shell: noShell{},
			Caps: caps.Caps{Platform: platformName, Host: raw, Shell: noShell{}},
		})
		return core.View{Style: core.Style{Padding: core.All(16), Gap: 12}, Children: []core.Node{prefs.StatusBanner(cx, b.store), view(cx)}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomDesktop}), nsgotest.Size(900, 2400))
	b.app.WaitUntil(10*time.Second, func() bool { return b.store.State() == prefs.Ready })
	return b
}

// file reads the member at path of the preferences the core has on disk, as JSON.
func (b *bridged) file(path string) string {
	b.t.Helper()
	params, _ := json.Marshal(b.dir)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	reply, err := b.tr.Call(ctx, "load_preferences", params)
	if err != nil {
		b.t.Fatal(err)
	}
	var env struct {
		Value struct {
			Preferences map[string]json.RawMessage `json:"preferences"`
		} `json:"value"`
	}
	if err := json.Unmarshal(reply, &env); err != nil {
		b.t.Fatal(err)
	}
	keys := strings.Split(path, ".")
	cur := env.Value.Preferences[keys[0]]
	for _, k := range keys[1:] {
		var m map[string]json.RawMessage
		if json.Unmarshal(cur, &m) != nil {
			return ""
		}
		cur = m[k]
	}
	return string(cur)
}

// until settles the app until cond holds, failing after timeout. It polls every 50 ms rather than nsgotest's every millisecond: cond reads the file through the bridge, and reading it back to back keeps the bridge from serving the app's own calls.
func (b *bridged) until(timeout time.Duration, cond func() bool) {
	b.t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		b.app.Settle()
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			b.t.Fatalf("the condition did not hold after %v\n%s", timeout, strings.Join(b.app.Texts(), " | "))
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// waitFile waits until the file's member at path is want, compared as compact JSON.
func (b *bridged) waitFile(path string, want any) {
	b.t.Helper()
	w, _ := json.Marshal(want)
	b.until(10*time.Second, func() bool {
		var v any
		if json.Unmarshal([]byte(b.file(path)), &v) != nil {
			return false
		}
		g, _ := json.Marshal(v)
		return string(g) == string(w)
	})
}

func TestBridgeFuzzyPinyinTogglesAreAcceptedAndWritten(t *testing.T) {
	b := startBridge(t, map[string]any{"fuzzy_pinyin": true}, habits.Advanced)
	b.app.Press("fuzzy-switch")
	all := []string{"z-zh", "c-ch", "s-sh", "n-l", "f-h", "r-l", "an-ang", "en-eng", "in-ing", "ian-iang", "uan-uang"}
	b.until(10*time.Second, func() bool {
		return b.file("fuzzy_pinyin.enabled") == "true" && b.file("fuzzy_pinyin.seeded") == "true"
	})
	var rules []string
	if err := json.Unmarshal([]byte(b.file("fuzzy_pinyin.rules")), &rules); err != nil || len(rules) != len(all) {
		t.Fatalf("rules on disk %s", b.file("fuzzy_pinyin.rules"))
	}
	b.app.WaitFor("fuzzy-n-l", 5*time.Second)
	b.app.Press("fuzzy-n-l")
	b.until(10*time.Second, func() bool { return !strings.Contains(b.file("fuzzy_pinyin.rules"), `"n-l"`) })
	b.app.Press("fuzzy-switch")
	b.waitFile("fuzzy_pinyin.enabled", false)
	if b.store.SaveErr() != "" {
		t.Errorf("the core refused a save: %s", b.store.SaveErr())
	}
}

func TestBridgePagingAndWordToCharacterSaveTogether(t *testing.T) {
	b := startBridge(t, nil, habits.Selection)
	b.app.Press("paging-brackets")
	b.waitFile("navigation.brackets", true)
	b.waitFile("word_character.enabled", false)
	if b.store.SaveErr() != "" {
		t.Errorf("the core refused a save: %s", b.store.SaveErr())
	}
}

func TestBridgeAMacAppExceptionStoresTheBundleID(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macos.application_info is macOS's")
	}
	b := startBridge(t, map[string]any{"app_input_mode_rules": true}, habits.Mode)
	b.app.PickFiles = func(core.FilesRequest) []core.File { return []core.File{{Path: "/System/Applications/Calculator.app"}} }
	b.app.Press("app-rules-pick")
	b.waitFile("app_input_mode_rules", map[string]string{"com.apple.calculator": "chinese"})
	b.app.WaitFor("app-rules-app-com.apple.calculator", 5*time.Second)
	if !b.app.Exists("app-rules-app-com.apple.calculator-status") {
		t.Error("the application's name does not replace its bundle id")
	}
	b.app.Press("app-rules-remove-com.apple.calculator")
	// client-core leaves an empty table out of the document.
	b.until(10*time.Second, func() bool { return b.file("app_input_mode_rules") == "" })

	b.app.PickFiles = func(core.FilesRequest) []core.File { return []core.File{{Path: "/System"}} }
	b.app.Press("app-rules-pick")
	b.app.WaitUntil(5*time.Second, func() bool {
		return b.app.Exists("app-rules-add-problem") && strings.Contains(b.app.Find("app-rules-add-problem").Text, "不是应用程序")
	})
}

func TestBridgeMethodsMatchTheirDescription(t *testing.T) {
	b := startBridge(t, nil, habits.Mode)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	reply, err := b.tr.Call(ctx, "dispatch.describe", nil)
	if err != nil {
		t.Fatal(err)
	}
	var env struct {
		Value rust.Describe `json:"value"`
	}
	if err := json.Unmarshal(reply, &env); err != nil {
		t.Fatal(err)
	}
	specs := []rust.Spec{
		{Name: "load_preferences", Args: []rust.Arg{{Name: "directory", Enc: rust.EncText}}},
		{Name: "settings.save_preferences"},
		{Name: habits.MethodResourcePacks, Args: []rust.Arg{{Name: "state_root", Enc: rust.EncText}, {Name: "edition", Enc: rust.EncOptText}, {Name: "host_options_path", Enc: rust.EncOptText}}, Job: rust.JobNever},
		{Name: habits.MethodResourcePackInstall, Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Job: rust.JobRequired},
		{Name: habits.MethodResourcePackRemove, Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Job: rust.JobNever},
		{Name: habits.MethodGrammarUpdates, Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Job: rust.JobAllowed},
	}
	if runtime.GOOS == "darwin" {
		specs = append(specs,
			rust.Spec{Name: habits.MethodApplicationInfo, Args: []rust.Arg{{Name: "path", Enc: rust.EncText}}, Job: rust.JobNever},
			rust.Spec{Name: habits.MethodApplicationNames, Args: []rust.Arg{{Name: "bundle_identifiers", Enc: rust.EncJSON}}, Job: rust.JobNever})
	}
	if err := rust.CheckMethods(env.Value, specs...); err != nil {
		t.Fatal(err)
	}
}
