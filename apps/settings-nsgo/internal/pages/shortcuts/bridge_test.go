//go:build bridge

package shortcuts_test

// The shortcuts page against the real Rust core through crates/host-bridge: the toggle hotkeys decode, check and save with client-core's own syntax and conflict table.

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
	"msime/settings-nsgo/internal/pages/shortcuts"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
)

type bridged struct {
	app   *nsgotest.App
	tr    rust.Transport
	dir   string
	store *prefs.Store
}

func startBridge(t *testing.T) *bridged {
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
	b := &bridged{tr: tr, dir: t.TempDir()}
	platformName := runtime.GOOS
	if platformName == "darwin" {
		platformName = hostenv.PlatformMacOS
	}
	host := map[string]json.RawMessage{"toggle_hotkey_chords": json.RawMessage("true"), "mode_switch_shortcuts": json.RawMessage("true")}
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
			Caps: caps.Caps{Platform: platformName, Host: host, Shell: noShell{}},
		})
		return core.View{Style: core.Style{Padding: core.All(16), Gap: 12}, Children: []core.Node{prefs.StatusBanner(cx, b.store), shortcuts.New(cx)}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomDesktop}), nsgotest.Size(900, 2000))
	b.app.WaitUntil(10*time.Second, func() bool { return b.store.State() == prefs.Ready })
	return b
}

func (b *bridged) keybinding(t *testing.T, key string) any {
	t.Helper()
	params, _ := json.Marshal(b.dir)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	reply, err := b.tr.Call(ctx, "load_preferences", params)
	if err != nil {
		t.Fatal(err)
	}
	var env struct {
		Value struct {
			Preferences struct {
				Keybindings map[string]any `json:"keybindings"`
			} `json:"preferences"`
		} `json:"value"`
	}
	if err := json.Unmarshal(reply, &env); err != nil {
		t.Fatal(err)
	}
	return env.Value.Preferences.Keybindings[key]
}

func TestBridgeRecordingYieldsTheCanonicalChordAndConflictsNameTheirOwner(t *testing.T) {
	b := startBridge(t)
	text := func(id string) string {
		if !b.app.Exists(id) {
			return ""
		}
		return b.app.Find(id).Text
	}
	b.app.WaitUntil(10*time.Second, func() bool { return strings.Contains(text("hotkey-full-width-status"), "Ctrl+Shift+Space") })
	f := &fixture{t: t, app: b.app}
	f.chooseKey("hotkey-full-width", "J")
	b.app.WaitUntil(10*time.Second, func() bool { return b.keybinding(t, "toggle_full_width") == "Ctrl+Shift+KeyJ" })
	b.app.WaitUntil(5*time.Second, func() bool { return strings.Contains(text("hotkey-full-width-status"), "Ctrl+Shift+J") })

	// Ctrl+Shift+E is the English candidates hotkey: the punctuation hotkey cannot take it.
	b.app.Press("hotkey-punctuation-shift")
	b.app.WaitUntil(10*time.Second, func() bool { return b.keybinding(t, "toggle_punctuation") == "Ctrl+Shift+Period" })
	f.chooseKey("hotkey-punctuation", "E")
	b.app.WaitUntil(10*time.Second, func() bool {
		return strings.Contains(text("hotkey-punctuation-problem"), "与「中英切换（英文候选模式）」相同")
	})
	if got := b.keybinding(t, "toggle_punctuation"); got != "Ctrl+Shift+Period" {
		t.Errorf("a conflicting chord reached the file: %v", got)
	}
	if b.store.SaveErr() != "" {
		t.Errorf("the core refused a save: %s", b.store.SaveErr())
	}
}

func TestBridgeTheLanguageSwitchIsAccepted(t *testing.T) {
	b := startBridge(t)
	b.app.Press("language-switch-select")
	b.app.Press(`role:option "不使用"`)
	b.app.WaitUntil(10*time.Second, func() bool {
		return b.keybinding(t, "switch_language_shift") == false && b.keybinding(t, "switch_language_ctrl_alt_space") == false
	})
	if b.store.SaveErr() != "" {
		t.Errorf("the core refused a save: %s", b.store.SaveErr())
	}
}

func TestBridgeMethodsMatchTheirDescription(t *testing.T) {
	b := startBridge(t)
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
	if err := rust.CheckMethods(env.Value,
		rust.Spec{Name: shortcuts.MethodToggleHotkeyChords, Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Job: rust.JobNever},
		rust.Spec{Name: shortcuts.MethodCheckToggleHotkey, Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Job: rust.JobNever},
	); err != nil {
		t.Fatal(err)
	}
}
