//go:build darwin

package svc

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"msime/core/base/hostplatform"
	"msime/core/base/sjson"
	"msime/core/edition"
	"msime/core/platform/macos"
	"msime/core/wire"
)

// These are the tests of crates/settings-host's macos_shell.rs (open_directory, open_input_source_settings and the params checks, :489-597), macos_input.rs (edition and params, :406-446, :555-578), macos_apps.rs (:112-237) and macos_translation.rs (:135-154) that answer envelopes or go through the dispatcher, with every runner and lookup injected.

// macosSettingsTestRunner records every child the area runs and answers with answer.
type macosSettingsTestRunner struct {
	mu     sync.Mutex
	argv   [][]string
	answer func(macos.Command) ([]byte, macos.RunResult)
}

func (r *macosSettingsTestRunner) run(c macos.Command) ([]byte, macos.RunResult) {
	r.mu.Lock()
	r.argv = append(r.argv, append([]string{c.Path}, c.Args...))
	answer := r.answer
	r.mu.Unlock()
	if answer == nil {
		return nil, macos.RunOK
	}
	return answer(c)
}

func (r *macosSettingsTestRunner) calls() [][]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.argv)
}

// macosSettingsTestHost is an area host that runs nothing real: runner answers the children, the lookups find nothing, and init named macOS with params.
func macosSettingsTestHost(t *testing.T, runner *macosSettingsTestRunner, params HostParams) *macosSettingsHost {
	t.Helper()
	none := func(string) (string, bool) { return "", false }
	return &macosSettingsHost{
		run:                runner.run,
		getenv:             func(string) string { return "" },
		params:             func() (HostParams, bool) { return params, true },
		inputMethods:       filepath.Join(t.TempDir(), "Input Methods"),
		bundleIdentifierAt: none,
		displayNameAt:      none,
		applicationName:    none,
	}
}

// macosSettingsTestEnvelope reads an envelope as JSON for the checks.
func macosSettingsTestEnvelope(t *testing.T, envelope []byte) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal(envelope, &v); err != nil {
		t.Fatalf("%s: %v", envelope, err)
	}
	return v
}

// macosSettingsTestCore is a wire core serving h's methods; call answers one call.
func macosSettingsTestCore(t *testing.T, h *macosSettingsHost) (*wire.Core, func(method, params string) map[string]any) {
	t.Helper()
	c := wire.New(wire.Options{})
	h.handle(c)
	return c, func(method, params string) map[string]any {
		t.Helper()
		env, err := c.Call(context.Background(), method, []byte(params))
		if err != nil {
			t.Fatal(err)
		}
		return macosSettingsTestEnvelope(t, env)
	}
}

// macosSettingsTestRaw answers one call on c and returns the envelope as it is.
func macosSettingsTestRaw(t *testing.T, c *wire.Core, method, params string) string {
	t.Helper()
	env, err := c.Call(context.Background(), method, []byte(params))
	if err != nil {
		t.Fatal(err)
	}
	return string(env)
}

var macosSettingsTestMacos = HostParams{Platform: hostplatform.MacOS}

func TestMacosSettingsOpenDirectoryCreatesTheDirectoryBeforeTheFinderOpensIt(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "synthetic state & spaces/skins")
	runner := &macosSettingsTestRunner{answer: func(c macos.Command) ([]byte, macos.RunResult) {
		if info, err := os.Stat(c.Args[0]); err != nil || !info.IsDir() {
			t.Errorf("opened before it exists: %v", err)
		}
		return nil, macos.RunOK
	}}
	h := macosSettingsTestHost(t, runner, macosSettingsTestMacos)
	if got := string(h.openDirectoryAt(directory)); got != `{"ok":true,"value":null}` {
		t.Errorf("open: %s", got)
	}
	if got := runner.calls(); len(got) != 1 || !slices.Equal(got[0], []string{"/usr/bin/open", directory}) {
		t.Errorf("argv %v", got)
	}
	if err := os.WriteFile(filepath.Join(directory, "kept"), []byte("kept"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := string(h.openDirectoryAt(directory)); got != `{"ok":true,"value":null}` {
		t.Errorf("open again: %s", got)
	}
	if data, err := os.ReadFile(filepath.Join(directory, "kept")); err != nil || string(data) != "kept" {
		t.Errorf("the directory's contents: %q %v", data, err)
	}
	for _, failure := range []macos.RunResult{macos.RunFailed, macos.RunNotStarted} {
		runner.answer = func(macos.Command) ([]byte, macos.RunResult) { return nil, failure }
		if got := string(h.openDirectoryAt(directory)); got != `{"error":"storage","ok":false}` {
			t.Errorf("%v: %s", failure, got)
		}
	}
}

func TestMacosSettingsOpenDirectoryRefusesRedirectedAndFilePaths(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	linked := filepath.Join(root, "redirect")
	if err := os.Symlink(outside, linked); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	runner := &macosSettingsTestRunner{}
	h := macosSettingsTestHost(t, runner, macosSettingsTestMacos)
	for _, path := range []string{filepath.Join(linked, "skins"), linked, filepath.Join(file, "child"), file} {
		if got := string(h.openDirectoryAt(path)); got != `{"error":"storage","ok":false}` {
			t.Errorf("%s: %s", path, got)
		}
	}
	if got := runner.calls(); len(got) != 0 {
		t.Errorf("opened %v for a refused path", got)
	}
	if _, err := os.Lstat(filepath.Join(outside, "skins")); !os.IsNotExist(err) {
		t.Errorf("created through the link: %v", err)
	}
}

func TestMacosSettingsOpenInputSourceSettingsOpensTheKeyboardPane(t *testing.T) {
	runner := &macosSettingsTestRunner{}
	h := macosSettingsTestHost(t, runner, macosSettingsTestMacos)
	_, call := macosSettingsTestCore(t, h)
	if got := call("macos.open_input_source_settings", "null"); got["ok"] != true {
		t.Errorf("open: %v", got)
	}
	want := []string{"/usr/bin/open", "x-apple.systempreferences:com.apple.Keyboard-Settings.extension"}
	if got := runner.calls(); len(got) != 1 || !slices.Equal(got[0], want) {
		t.Errorf("argv %v", got)
	}
	runner.answer = func(macos.Command) ([]byte, macos.RunResult) { return nil, macos.RunFailed }
	if got := call("macos.open_input_source_settings", "{}"); got["error"] != "unavailable" {
		t.Errorf("System Settings does not open: %v", got)
	}
}

// macosSettingsTestDescribed is the dispatch.describe entries of c by name.
func macosSettingsTestDescribed(c *wire.Core) map[string]wire.Method {
	out := map[string]wire.Method{}
	for _, m := range c.Describe().Methods {
		out[m.Name] = m
	}
	return out
}

func TestMacosSettingsTheShellMethodsCheckTheirParamsBeforeOpeningAnything(t *testing.T) {
	runner := &macosSettingsTestRunner{}
	h := macosSettingsTestHost(t, runner, macosSettingsTestMacos)
	c, call := macosSettingsTestCore(t, h)
	for _, params := range []string{`{"path":"relative/skins"}`, `{"path":""}`, `{"path":"/x","extra":1}`, `{}`, `null`} {
		if got := call("macos.open_directory", params); got["error"] != "dispatch_invalid_params" {
			t.Errorf("%s: %v", params, got)
		}
	}
	if got := call("macos.open_input_source_settings", `{"x":1}`); got["error"] != "dispatch_invalid_params" || got["detail"] != "open_input_source_settings takes no params" {
		t.Errorf("open_input_source_settings with params: %v", got)
	}
	if got := runner.calls(); len(got) != 0 {
		t.Errorf("opened %v", got)
	}
	described := macosSettingsTestDescribed(c)
	open := described["macos.open_directory"]
	if open.Shape != wire.ShapeMulti || !slices.Equal(open.Args, []wire.Arg{{Name: "path", Enc: wire.EncText}}) {
		t.Errorf("macos.open_directory described %+v", open)
	}
	if m := described["macos.open_input_source_settings"]; m.Shape != wire.ShapeVoid {
		t.Errorf("macos.open_input_source_settings described %+v", m)
	}
}

func TestMacosSettingsEachEditionIsTakenFromInitThenFromHostOptions(t *testing.T) {
	var editions []*edition.Edition
	for _, ed := range edition.All() {
		if ed.Macos() != nil {
			editions = append(editions, ed)
		}
	}
	if len(editions) <= 1 {
		t.Fatal("the edition table has several macOS editions")
	}
	h := macosSettingsTestHost(t, &macosSettingsTestRunner{}, macosSettingsTestMacos)
	with := func(ok bool, p HostParams) *edition.Edition {
		h.params = func() (HostParams, bool) { return p, ok }
		return h.edition()
	}
	if !with(false, HostParams{}).IsFull() || !with(true, macosSettingsTestMacos).IsFull() {
		t.Error("without init or an edition it is not full")
	}
	root := t.TempDir()
	if !with(true, HostParams{Platform: hostplatform.MacOS, HostOptionsPath: filepath.Join(root, "missing.json")}).IsFull() {
		t.Error("an unreadable document is not full")
	}
	for _, ed := range editions {
		options := filepath.Join(root, ed.ID+".json")
		document := map[string]any{}
		if !ed.IsFull() {
			document[edition.HostOptionsKey] = ed.ID
		}
		data, err := sjson.Marshal(document)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(options, data, 0o600); err != nil {
			t.Fatal(err)
		}
		if got := with(true, HostParams{Platform: hostplatform.MacOS, Edition: ed}); got.Macos() != ed.Macos() {
			t.Errorf("%s from init: %s", ed.ID, got.ID)
		}
		if got := with(true, HostParams{Platform: hostplatform.MacOS, HostOptionsPath: options}); got.Macos() != ed.Macos() {
			t.Errorf("%s from the document: %s", ed.ID, got.ID)
		}
		// init names the edition the app was packaged for, which wins over whatever the HostOptions document says.
		for _, other := range editions {
			if got := with(true, HostParams{Platform: hostplatform.MacOS, Edition: other, HostOptionsPath: options}); got.ID != other.ID {
				t.Errorf("init %s, document %s: %s", other.ID, ed.ID, got.ID)
			}
		}
	}
}

func TestMacosSettingsTheInputMethodsTakeNoParams(t *testing.T) {
	runner := &macosSettingsTestRunner{}
	_, call := macosSettingsTestCore(t, macosSettingsTestHost(t, runner, macosSettingsTestMacos))
	if got := call("macos.shuangpin_keymap_legacy", `{"x":1}`); got["error"] != "dispatch_invalid_params" || got["detail"] != "takes no params" {
		t.Errorf("shuangpin_keymap_legacy: %v", got)
	}
	if got := call("macos.enabled_input_modes", `[1]`); got["error"] != "dispatch_invalid_params" || got["detail"] != "takes no params" {
		t.Errorf("enabled_input_modes: %v", got)
	}
	if got := runner.calls(); len(got) != 0 {
		t.Errorf("ran %v", got)
	}
}

// TestMacosSettingsTheInputMethodsAnswerWhatTheChildrenSay shows the envelopes of macos.enabled_input_modes and macos.shuangpin_keymap_legacy over injected children: the lists' modes sorted, null when nothing can be read, and the legacy switch or unavailable.
func TestMacosSettingsTheInputMethodsAnswerWhatTheChildrenSay(t *testing.T) {
	id := edition.Full().Macos().InputMethodBundleID
	list, err := sjson.Marshal([]map[string]any{{"Bundle ID": id, "Input Mode": id + ".Hant"}, {"Bundle ID": id, "Input Mode": id + ".Hans"}})
	if err != nil {
		t.Fatal(err)
	}
	runner := &macosSettingsTestRunner{answer: func(c macos.Command) ([]byte, macos.RunResult) {
		switch c.Path {
		case macos.PlutilTool:
			return list, macos.RunOK
		case macos.DefaultsTool:
			if c.Args[0] == "read" {
				return []byte("YES\n"), macos.RunOK
			}
			return []byte("plist"), macos.RunOK
		}
		t.Errorf("ran %s", c.Path)
		return nil, macos.RunNotStarted
	}}
	c, call := macosSettingsTestCore(t, macosSettingsTestHost(t, runner, macosSettingsTestMacos))
	if got := macosSettingsTestRaw(t, c, "macos.enabled_input_modes", "null"); got != `{"ok":true,"value":["`+id+`.Hans","`+id+`.Hant"]}` {
		t.Errorf("modes %s", got)
	}
	if got := call("macos.shuangpin_keymap_legacy", "{}"); got["value"] != true {
		t.Errorf("legacy %v", got)
	}
	runner.answer = func(macos.Command) ([]byte, macos.RunResult) { return nil, macos.RunNotStarted }
	if got := call("macos.enabled_input_modes", "null"); got["ok"] != true || got["value"] != nil {
		t.Errorf("nothing readable %v", got)
	}
	if got := call("macos.shuangpin_keymap_legacy", "null"); got["error"] != "unavailable" {
		t.Errorf("defaults does not start %v", got)
	}
}

func TestMacosSettingsInfoNamesTheApplicationAndFallsBackToItsIdentifier(t *testing.T) {
	h := macosSettingsTestHost(t, &macosSettingsTestRunner{}, macosSettingsTestMacos)
	h.bundleIdentifierAt = func(string) (string, bool) { return "com.apple.Terminal", true }
	h.displayNameAt = func(string) (string, bool) { return "终端", true }
	if got := string(h.infoAt("/Applications/Terminal.app")); got != `{"ok":true,"value":{"bundle_identifier":"com.apple.Terminal","display_name":"终端"}}` {
		t.Errorf("named: %s", got)
	}
	h.displayNameAt = func(string) (string, bool) { return "  ", true }
	if got := macosSettingsTestEnvelope(t, h.infoAt("/Applications/Terminal.app")); got["value"].(map[string]any)["display_name"] != "com.apple.Terminal" {
		t.Errorf("unnamed: %v", got)
	}
}

func TestMacosSettingsInfoRefusesWhatIsNoApplication(t *testing.T) {
	h := macosSettingsTestHost(t, &macosSettingsTestRunner{}, macosSettingsTestMacos)
	for _, identifier := range []*string{nil, new(string), func() *string { s := " "; return &s }()} {
		h.bundleIdentifierAt = func(string) (string, bool) {
			if identifier == nil {
				return "", false
			}
			return *identifier, true
		}
		if got := string(h.infoAt("/tmp/x")); got != `{"error":"not_application","ok":false}` {
			t.Errorf("%v: %s", identifier, got)
		}
	}
}

func TestMacosSettingsNamesSkipUnknownDuplicateAndOversizedIdentifiers(t *testing.T) {
	h := macosSettingsTestHost(t, &macosSettingsTestRunner{}, macosSettingsTestMacos)
	var looked []string
	h.applicationName = func(id string) (string, bool) {
		looked = append(looked, id)
		return "终端", id == "com.apple.Terminal"
	}
	ids := []string{"com.apple.Terminal", "com.example.gone", "com.apple.Terminal", "", strings.Repeat("x", macosSettingsMaxIdentifierBytes+1)}
	if got := string(h.namesOf(ids)); got != `{"ok":true,"value":{"names":{"com.apple.Terminal":"终端"}}}` {
		t.Errorf("names: %s", got)
	}
	if !slices.Equal(looked, []string{"com.apple.Terminal", "com.example.gone"}) {
		t.Errorf("looked up %v", looked)
	}
}

func TestMacosSettingsNamesLookUpAtMostTheBound(t *testing.T) {
	h := macosSettingsTestHost(t, &macosSettingsTestRunner{}, macosSettingsTestMacos)
	h.applicationName = func(id string) (string, bool) { return id, true }
	var ids []string
	for i := 0; i < macosSettingsMaxNames+10; i++ {
		ids = append(ids, "app."+strings.Repeat("i", i+1))
	}
	got := macosSettingsTestEnvelope(t, h.namesOf(ids))
	if names := got["value"].(map[string]any)["names"].(map[string]any); len(names) != macosSettingsMaxNames {
		t.Errorf("%d names", len(names))
	}
}

// TestMacosSettingsTheAppMethodsAnswerThroughTheDispatcher is macos_apps.rs's the_methods_answer_through_the_dispatcher with the real lookups over purego: Calculator, a folder, a relative path, and an installed and a missing identifier.
func TestMacosSettingsTheAppMethodsAnswerThroughTheDispatcher(t *testing.T) {
	h := macosSettingsTestHost(t, &macosSettingsTestRunner{}, macosSettingsTestMacos)
	h.bundleIdentifierAt, h.displayNameAt, h.applicationName = macos.BundleIdentifierAt, macos.DisplayNameAt, macos.ApplicationName
	_, call := macosSettingsTestCore(t, h)
	answer := call("macos.application_info", `{"path":"/System/Applications/Calculator.app"}`)
	value, _ := answer["value"].(map[string]any)
	if answer["ok"] != true || value["bundle_identifier"] != "com.apple.calculator" || value["display_name"] == "" || value["display_name"] == nil {
		t.Errorf("Calculator: %v", answer)
	}
	if got := call("macos.application_info", `{"path":"/System"}`); got["error"] != "not_application" {
		t.Errorf("a folder: %v", got)
	}
	if got := call("macos.application_info", `{"path":"Calculator.app"}`); got["error"] != "dispatch_invalid_params" {
		t.Errorf("a relative path: %v", got)
	}
	names := call("macos.application_names", `{"bundle_identifiers":["com.apple.calculator","com.example.not-installed-here"]}`)
	found, _ := names["value"].(map[string]any)["names"].(map[string]any)
	if _, ok := found["com.apple.calculator"].(string); names["ok"] != true || !ok {
		t.Errorf("names: %v", names)
	}
	if _, ok := found["com.example.not-installed-here"]; ok {
		t.Errorf("a missing application named: %v", names)
	}
}

func TestMacosSettingsTheAppMethodsAreDescribedWithTheirArguments(t *testing.T) {
	c, _ := macosSettingsTestCore(t, macosSettingsTestHost(t, &macosSettingsTestRunner{}, macosSettingsTestMacos))
	described := macosSettingsTestDescribed(c)
	if m := described["macos.application_info"]; !slices.Equal(m.Args, []wire.Arg{{Name: "path", Enc: wire.EncText}}) {
		t.Errorf("macos.application_info described %+v", m)
	}
	if m := described["macos.application_names"]; !slices.Equal(m.Args, []wire.Arg{{Name: "bundle_identifiers", Enc: wire.EncJSON}}) {
		t.Errorf("macos.application_names described %+v", m)
	}
}

func TestMacosSettingsTheTranslationMethodsAreDescribedWithoutParams(t *testing.T) {
	c, _ := macosSettingsTestCore(t, macosSettingsTestHost(t, &macosSettingsTestRunner{}, macosSettingsTestMacos))
	described := macosSettingsTestDescribed(c)
	for _, name := range []string{"macos.on_device_translation_languages", "macos.open_translation_language_settings"} {
		m, ok := described[name]
		if !ok || m.Shape != wire.ShapeVoid || m.Job != wire.JobNever {
			t.Errorf("%s described %+v", name, m)
		}
	}
}

// TestMacosSettingsTheTranslationMethodsRunDefaultsAndOpenOnPath shows the translation methods' argv and envelopes; neither reads its params, as the Rust handlers do not.
func TestMacosSettingsTheTranslationMethodsRunDefaultsAndOpenOnPath(t *testing.T) {
	id := edition.Full().Macos().InputMethodBundleID
	runner := &macosSettingsTestRunner{answer: func(c macos.Command) ([]byte, macos.RunResult) {
		return []byte("ja,zh,ja\n"), macos.RunOK
	}}
	c, call := macosSettingsTestCore(t, macosSettingsTestHost(t, runner, macosSettingsTestMacos))
	if got := macosSettingsTestRaw(t, c, "macos.on_device_translation_languages", `{"ignored":1}`); got != `{"ok":true,"value":["ja"]}` {
		t.Errorf("languages %s", got)
	}
	if got := call("macos.open_translation_language_settings", `[1]`); got["ok"] != true {
		t.Errorf("open %v", got)
	}
	want := [][]string{
		{"defaults", "read", id, "MSIMEOnDeviceTranslationDownloadableLanguages"},
		{"open", "x-apple.systempreferences:com.apple.Localization-Settings.extension"},
	}
	if got := runner.calls(); !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("argv %v", got)
	}
	runner.answer = func(macos.Command) ([]byte, macos.RunResult) { return nil, macos.RunNotStarted }
	if got := call("macos.on_device_translation_languages", "null"); got["error"] != "unavailable" {
		t.Errorf("defaults does not start %v", got)
	}
	if got := call("macos.open_translation_language_settings", "null"); got["error"] != "unavailable" {
		t.Errorf("System Settings does not open %v", got)
	}
}

// TestMacosSettingsRegistrationInstallsTheResolverAndTheProbe shows the area's registration installs the macOS settings.host_paths resolver and system input probe, as macos_shell::register and macos_input::register do; the first installation wins, so another platform's never replaces them.
func TestMacosSettingsRegistrationInstallsTheResolverAndTheProbe(t *testing.T) {
	probeMu.Lock()
	savedProbe, savedResolver := probe, resolver
	probe, resolver = nil, nil
	probeMu.Unlock()
	t.Cleanup(func() {
		probeMu.Lock()
		probe, resolver = savedProbe, savedResolver
		probeMu.Unlock()
	})
	home := t.TempDir()
	d := &Deps{Getenv: func(key string) string {
		if key == "HOME" {
			return home
		}
		return ""
	}, HostParams: func() (HostParams, bool) { return macosSettingsTestMacos, true }}
	d.fill()
	macosSettingsRegister(wire.New(wire.Options{}), d)
	r, ok := InstalledHostPathsResolver()
	if !ok {
		t.Fatal("no resolver installed")
	}
	if _, err := r(macosSettingsTestMacos); err == nil || !strings.Contains(err.Error(), "no HostOptions document") {
		t.Errorf("the macOS resolver over an empty HOME: %v", err)
	}
	probeMu.Lock()
	installed := probe != nil
	probeMu.Unlock()
	if !installed {
		t.Error("no system input probe installed")
	}
}
