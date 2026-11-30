//go:build darwin

package macos_test

import (
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"msime/core/base/sjson"
	"msime/core/edition"
	"msime/core/platform/macos"
	"msime/core/svc"
)

// These are macos_input.rs's tests (macos_input.rs:380-579) that do not go through the dispatcher, and the runner's argv for each child.

// macosInputEditions are the editions that ship on macOS, each with its identifiers (shared/contracts/editions.json).
func macosInputEditions(t *testing.T) []*edition.Edition {
	t.Helper()
	var out []*edition.Edition
	for _, ed := range edition.All() {
		if ed.Macos() != nil {
			out = append(out, ed)
		}
	}
	if len(out) <= 1 {
		t.Fatal("the edition table has several macOS editions")
	}
	return out
}

func macosInputSources(identity *edition.MacosIdentity) macos.InputSources {
	return macos.InputSources{Identity: identity, ParseJSON: svc.ParseValue}
}

func macosInputJSON(t *testing.T, value any) []byte {
	t.Helper()
	data, err := sjson.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestMacosInputTheProbeKeepsOnlyEachEditionsOwnModes(t *testing.T) {
	editions := macosInputEditions(t)
	output := "com.apple.keylayout.US\n"
	for _, ed := range editions {
		id := ed.Macos().InputMethodBundleID
		output += id + ".Cantonese\n  " + id + ".Hans  \n" + id + "Other\n"
	}
	for _, ed := range editions {
		id := ed.Macos().InputMethodBundleID
		modes, ok := macos.EnabledModesFromProbeOutput([]byte(output), id)
		if !ok || !slices.Equal(modes, []string{id + ".Cantonese", id + ".Hans"}) {
			t.Errorf("%s: %v %v", ed.ID, modes, ok)
		}
		if _, ok := macos.EnabledModesFromProbeOutput([]byte{0xff, 0xfe}, id); ok {
			t.Errorf("%s: output that is not UTF-8 read", ed.ID)
		}
	}
}

func TestMacosInputTheListsNameEachEditionsModesAndPresence(t *testing.T) {
	editions := macosInputEditions(t)
	entries := []map[string]any{{"Bundle ID": "com.other", "Input Mode": "com.other.Mode"}}
	for _, ed := range editions {
		id := ed.Macos().InputMethodBundleID
		entries = append(entries, map[string]any{"Bundle ID": id, "InputSourceKind": "Keyboard Input Method"}, map[string]any{"Bundle ID": id, "Input Mode": id + ".Zhuyin"})
	}
	list := macosInputJSON(t, entries)
	for _, ed := range editions {
		id := ed.Macos().InputMethodBundleID
		s := macosInputSources(ed.Macos())
		if modes, ok := s.EnabledModesInInputSourceList(list); !ok || !slices.Equal(modes, []string{id + ".Zhuyin"}) {
			t.Errorf("%s: modes %v %v", ed.ID, modes, ok)
		}
		if enabled, ok := s.EnabledInInputSourceList(list); !ok || !enabled {
			t.Errorf("%s: not enabled", ed.ID)
		}
		// Another edition installed beside this one does not make this one enabled.
		var others []map[string]any
		for _, entry := range entries {
			if entry["Bundle ID"] != id {
				others = append(others, entry)
			}
		}
		if len(others) != len(entries)-2 {
			t.Fatalf("%s shares a bundle id", ed.ID)
		}
		otherList := macosInputJSON(t, others)
		if enabled, ok := s.EnabledInInputSourceList(otherList); !ok || enabled {
			t.Errorf("%s: enabled by another edition", ed.ID)
		}
		if modes, ok := s.EnabledModesInInputSourceList(otherList); !ok || modes == nil || len(modes) != 0 {
			t.Errorf("%s: modes of another edition %v %v", ed.ID, modes, ok)
		}
		if enabled, ok := s.EnabledInInputSourceList([]byte("[]")); !ok || enabled {
			t.Errorf("%s: an empty list", ed.ID)
		}
		if _, ok := s.EnabledInInputSourceList([]byte("{}")); ok {
			t.Errorf("%s: an object read as a list", ed.ID)
		}
	}
	if got := macos.Normalized([]string{"b", "a", "b"}); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("normalized %v", got)
	}
}

func TestMacosInputAnyReadableListDecidesWhetherItIsEnabled(t *testing.T) {
	yes, no := true, false
	if got := macos.EnabledInAnyList([]*bool{nil, nil}); got != nil {
		t.Errorf("no list read: %v", *got)
	}
	if got := macos.EnabledInAnyList([]*bool{&no, nil}); got == nil || *got {
		t.Errorf("one list without it: %v", got)
	}
	if got := macos.EnabledInAnyList([]*bool{&no, &yes}); got == nil || !*got {
		t.Errorf("one list with it: %v", got)
	}
}

func TestMacosInputAnUnsetKeyReadsAsOff(t *testing.T) {
	for _, c := range []struct {
		output       string
		printed      bool
		value, valid bool
	}{
		{"", false, false, true},
		{"1\n", true, true, true},
		{"0\n", true, false, true},
		{"maybe", true, false, false},
	} {
		if value, ok := macos.DefaultsBoolean([]byte(c.output), c.printed); value != c.value || ok != c.valid {
			t.Errorf("%q printed %v: %v %v", c.output, c.printed, value, ok)
		}
	}
}

func TestMacosInputABundleMustNameThisEditionsInputMethod(t *testing.T) {
	editions := macosInputEditions(t)
	for _, ed := range editions {
		identity := ed.Macos()
		bundle := filepath.Join(t.TempDir(), identity.InputMethodBundleName())
		executable := filepath.Join(bundle, "Contents/MacOS", identity.InputMethodName)
		if err := os.MkdirAll(filepath.Dir(executable), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(executable, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		info := filepath.Join(bundle, "Contents/Info.plist")
		if err := os.WriteFile(info, []byte("CFBundleIdentifier=other"), 0o600); err != nil {
			t.Fatal(err)
		}
		if got, ok := macos.BundleExecutable(bundle, identity); ok {
			t.Errorf("%s: a bundle of another id answered %s", ed.ID, got)
		}
		for _, other := range editions {
			if err := os.WriteFile(info, []byte("CFBundleIdentifier="+other.Macos().InputMethodBundleID), 0o600); err != nil {
				t.Fatal(err)
			}
			got, ok := macos.BundleExecutable(bundle, identity)
			if want := other.ID == ed.ID; ok != want || (ok && got != executable) {
				t.Errorf("%s bundle declaring %s: %q %v", ed.ID, other.ID, got, ok)
			}
		}
	}
}

// macosInputRunner records every Command and answers with answer.
type macosInputRunner struct {
	mu     sync.Mutex
	calls  []macos.Command
	answer func(macos.Command) ([]byte, macos.RunResult)
}

func (r *macosInputRunner) run(c macos.Command) ([]byte, macos.RunResult) {
	r.mu.Lock()
	r.calls = append(r.calls, c)
	r.mu.Unlock()
	return r.answer(c)
}

func (r *macosInputRunner) argv() [][]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out [][]string
	for _, c := range r.calls {
		out = append(out, append([]string{c.Path}, c.Args...))
	}
	return out
}

// TestMacosInputTheInstalledBundleIsAskedFirstThenTheLists shows which children EnabledInputModes runs, with which argv: the user's bundle before the system one, the probe with its bound and timeout, and the two preference lists through defaults export and plutil when the probe cannot answer.
func TestMacosInputTheInstalledBundleIsAskedFirstThenTheLists(t *testing.T) {
	identity := edition.Full().Macos()
	id := identity.InputMethodBundleID
	home := t.TempDir()
	system := t.TempDir()
	fabricate := func(root string) (string, string) {
		bundle := filepath.Join(root, identity.InputMethodBundleName())
		executable := filepath.Join(bundle, "Contents/MacOS", identity.InputMethodName)
		if err := os.MkdirAll(filepath.Dir(executable), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(executable, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(bundle, "Contents/Info.plist"), []byte(id), 0o600); err != nil {
			t.Fatal(err)
		}
		return bundle, executable
	}
	_, systemExecutable := fabricate(system)
	list := macosInputJSON(t, []map[string]any{{"Bundle ID": id, "Input Mode": id + ".B"}, {"Bundle ID": id, "Input Mode": id + ".A"}})
	probe := macos.RunOK
	r := &macosInputRunner{answer: func(c macos.Command) ([]byte, macos.RunResult) {
		switch c.Path {
		case macos.DefaultsTool:
			return []byte("plist"), macos.RunOK
		case macos.PlutilTool:
			if string(c.Stdin) != "plist" {
				t.Errorf("plutil read %q", c.Stdin)
			}
			return list, macos.RunOK
		}
		if c.Timeout != macos.ProbeTimeout || c.Max != 16*1024 || !c.Output {
			t.Errorf("the probe runs as %+v", c)
		}
		return []byte(id + ".Hans\n" + id + ".Cantonese\n" + id + ".Hans\n"), probe
	}}
	s := macos.InputSources{Identity: identity, Home: home, SystemInputMethods: system, Run: r.run, ParseJSON: svc.ParseValue}
	modes, ok := s.EnabledInputModes()
	if !ok || !slices.Equal(modes, []string{id + ".Cantonese", id + ".Hans"}) {
		t.Errorf("probed modes %v %v", modes, ok)
	}
	if got := r.argv(); len(got) != 1 || !slices.Equal(got[0], []string{systemExecutable, "--enabled-input-modes"}) {
		t.Errorf("the system bundle probed as %v", got)
	}
	_, userExecutable := fabricate(filepath.Join(home, "Library/Input Methods"))
	r.calls = nil
	s.EnabledInputModes()
	if got := r.argv(); len(got) != 1 || got[0][0] != userExecutable {
		t.Errorf("the user's bundle first: %v", got)
	}
	probe = macos.RunFailed
	r.calls = nil
	modes, ok = s.EnabledInputModes()
	if !ok || !slices.Equal(modes, []string{id + ".A", id + ".B"}) {
		t.Errorf("listed modes %v %v", modes, ok)
	}
	want := [][]string{
		{userExecutable, "--enabled-input-modes"},
		{"/usr/bin/defaults", "export", "com.apple.inputsources", "-"},
		{"/usr/bin/plutil", "-extract", "AppleEnabledThirdPartyInputSources", "json", "-o", "-", "-"},
		{"/usr/bin/defaults", "export", "com.apple.HIToolbox", "-"},
		{"/usr/bin/plutil", "-extract", "AppleEnabledInputSources", "json", "-o", "-", "-"},
	}
	if got := r.argv(); !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("argv %v", got)
	}
	if enabled := s.SystemInputEnabled(); enabled == nil || !*enabled {
		t.Errorf("enabled %v", enabled)
	}
	r.answer = func(macos.Command) ([]byte, macos.RunResult) { return nil, macos.RunNotStarted }
	if modes, ok := s.EnabledInputModes(); ok {
		t.Errorf("nothing readable answered %v", modes)
	}
	if enabled := s.SystemInputEnabled(); enabled != nil {
		t.Errorf("nothing readable is enabled %v", *enabled)
	}
}

// TestMacosInputTheLegacyKeymapIsReadWithDefaults shows shuangpin_keymap_legacy's argv and how each ending of defaults reads.
func TestMacosInputTheLegacyKeymapIsReadWithDefaults(t *testing.T) {
	identity := edition.Full().Macos()
	for _, c := range []struct {
		output       string
		result       macos.RunResult
		value, valid bool
	}{
		{"1\n", macos.RunOK, true, true},
		{"", macos.RunFailed, false, true},
		{"", macos.RunNotStarted, false, false},
		{"(\n)\n", macos.RunOK, false, false},
	} {
		r := &macosInputRunner{answer: func(macos.Command) ([]byte, macos.RunResult) { return []byte(c.output), c.result }}
		s := macos.InputSources{Identity: identity, Run: r.run, ParseJSON: svc.ParseValue}
		value, ok := s.ShuangpinKeymapLegacy()
		if value != c.value || ok != c.valid {
			t.Errorf("%q %v: %v %v", c.output, c.result, value, ok)
		}
		want := []string{"/usr/bin/defaults", "read", identity.InputMethodBundleID, "MSIMEClientShuangpinKeymap"}
		if got := r.argv(); len(got) != 1 || !slices.Equal(got[0], want) || r.calls[0].Max != 1024 {
			t.Errorf("argv %v", got)
		}
	}
}

// TestMacosInputRunBoundsTimesAndFeedsItsChildren runs /bin/sh children through the real Run: output, input, a failing exit, an output past the bound, a timeout and a program that does not exist.
func TestMacosInputRunBoundsTimesAndFeedsItsChildren(t *testing.T) {
	sh := func(script string) macos.Command {
		return macos.Command{Path: "/bin/sh", Args: []string{"-c", script}, Output: true}
	}
	if out, result := macos.Run(sh("printf hello")); result != macos.RunOK || string(out) != "hello" {
		t.Errorf("output %q %v", out, result)
	}
	fed := sh("cat")
	fed.Stdin = []byte("fed")
	if out, result := macos.Run(fed); result != macos.RunOK || string(out) != "fed" {
		t.Errorf("input %q %v", out, result)
	}
	if _, result := macos.Run(sh("exit 3")); result != macos.RunFailed {
		t.Errorf("a failing exit %v", result)
	}
	bounded := sh("printf 12345")
	bounded.Max = 4
	if _, result := macos.Run(bounded); result != macos.RunFailed {
		t.Errorf("past the bound %v", result)
	}
	bounded.Max = 5
	if out, result := macos.Run(bounded); result != macos.RunOK || string(out) != "12345" {
		t.Errorf("at the bound %q %v", out, result)
	}
	slow := sh("exec sleep 30")
	slow.Timeout = 100 * time.Millisecond
	start := time.Now()
	if _, result := macos.Run(slow); result != macos.RunFailed || time.Since(start) > 10*time.Second {
		t.Errorf("a timeout %v after %v", result, time.Since(start))
	}
	if _, result := macos.Run(macos.Command{Path: filepath.Join(t.TempDir(), "missing")}); result != macos.RunNotStarted {
		t.Errorf("a missing program %v", result)
	}
	if !macos.Open(macos.Run, "/usr/bin/true", "x") || macos.Open(macos.Run, "/usr/bin/false", "x") {
		t.Error("Open does not report the exit")
	}
}
