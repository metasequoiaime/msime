package svc

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"msime/core/wire"
)

// prefsTestCore is a Go core with only the prefs areas registered.
func prefsTestCore() *wire.Core {
	c := wire.New(wire.Options{})
	prefsRegister(c, &Deps{})
	prefsTestRegisterSettingsSave(c)
	return c
}

// prefsTestCall calls method with params (any JSON value) rewritten as serde_json writes them, and decodes the envelope.
func prefsTestCall(t *testing.T, c *wire.Core, method string, params any) prefsTestEnvelope {
	t.Helper()
	raw, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	env := pureTestCall(t, c, method, raw)
	var out prefsTestEnvelope
	if err := json.Unmarshal(env, &out); err != nil {
		t.Fatalf("%s: %s: %v", method, env, err)
	}
	out.raw = env
	return out
}

type prefsTestEnvelope struct {
	OK     bool            `json:"ok"`
	Error  string          `json:"error"`
	Detail string          `json:"detail"`
	Method string          `json:"method"`
	Value  json.RawMessage `json:"value"`
	raw    []byte
}

func (e prefsTestEnvelope) snapshot(t *testing.T) map[string]any {
	t.Helper()
	if !e.OK {
		t.Fatalf("not ok: %s", e.raw)
	}
	var v map[string]any
	d := json.NewDecoder(bytes.NewReader(e.Value))
	d.UseNumber()
	if err := d.Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func (e prefsTestEnvelope) revision(t *testing.T) uint64 {
	t.Helper()
	var v struct {
		Revision uint64 `json:"revision"`
	}
	if err := json.Unmarshal(e.Value, &v); err != nil {
		t.Fatalf("%s: %v", e.raw, err)
	}
	return v.Revision
}

// prefsTestSubmission is the snapshot save_preferences takes from what load_preferences answered.
func prefsTestSubmission(v map[string]any) map[string]any {
	return map[string]any{"format_version": v["format_version"], "revision": v["revision"], "preferences": v["preferences"]}
}

// 十三个通用方法按 Rust 录制的 describe 注册，其中五个带 writes_preferences；桌面设置保存另外验证。
func TestPrefsRowsDescribeAsTheRecordedRustDescribe(t *testing.T) {
	recorded := svcTestRecordedMethods(t)
	if len(prefsRows) != 13 {
		t.Fatalf("%d rows, the package has 13", len(prefsRows))
	}
	c := wire.New(wire.Options{})
	prefsRegister(c, &Deps{})
	writes := 0
	for _, row := range prefsRows {
		want, ok := recorded[row.spec.Name]
		if !ok {
			t.Errorf("%s: not in the recorded describe", row.spec.Name)
			continue
		}
		got, ok := c.Lookup(row.spec.Name)
		if !ok {
			t.Fatalf("%s is not registered", row.spec.Name)
		}
		if got.WritesPreferences {
			writes++
		}
		raw, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		if !svcTestSameJSON(t, raw, want) {
			t.Errorf("%s: %s, recorded %s", row.spec.Name, raw, want)
		}
	}
	if writes != 5 {
		t.Errorf("%d rows write preferences, table.rs has 5", writes)
	}
	prefsTestDescribeSettingsSave(t, recorded)
}

// prefsTestPureMethods are the rows that read no file: every recorded call of them, on every platform, answers as Rust did.
var prefsTestPureMethods = map[string]bool{"check_toggle_hotkey": true, "text_trackpad_options": true, "toggle_hotkey_chords": true, "touch_quick_symbols": true}

// Every recorded call of the rows that read no file answers what the Rust export answered, and default_preferences answers what this platform's recording answered, written as serde_json writes a Value.
func TestPrefsAnswersEveryRecordedPureCallAsRust(t *testing.T) {
	repo := svcTestRepoRoot(t)
	var files []string
	for _, pattern := range []string{"testdata/difftest/recorded/*.jsonl", "testdata/difftest/p2/*/*.jsonl"} {
		matches, err := filepath.Glob(filepath.Join(repo, pattern))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, matches...)
	}
	own := filepath.Join(repo, "testdata", "difftest", "p2", runtime.GOOS) + string(filepath.Separator)
	c := prefsTestCore()
	seen := map[string]int{}
	for _, file := range files {
		f, err := os.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1<<20), 64<<20)
		for sc.Scan() {
			line := sc.Bytes()
			if !bytes.Contains(line, []byte(`"step"`)) {
				continue
			}
			var step pureTestStep
			if err := json.Unmarshal(line, &step); err != nil || len(step.Envelope) == 0 || bytes.Contains(step.Params, []byte("{{")) {
				continue
			}
			if !prefsTestPureMethods[step.Method] && !(step.Method == "default_preferences" && strings.HasPrefix(file, own)) {
				continue
			}
			params := []byte(step.Params)
			if len(params) == 0 {
				params = []byte("null")
			}
			got := pureTestCall(t, c, step.Method, params)
			canonical, err := CanonicalJSON(got)
			if err != nil {
				t.Fatalf("%s: %s is not JSON", step.Method, got)
			}
			if !bytes.Equal(got, canonical) {
				t.Errorf("%s %s: %s is not written as serde_json writes it", step.Method, params, clipPureTest(got))
			}
			want, err := CanonicalJSON(step.Envelope)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("%s: %s %s: got %s, recorded %s", filepath.Base(file), step.Method, clipPureTest(params), clipPureTest(got), clipPureTest(want))
			}
			seen[step.Method]++
		}
		if err := sc.Err(); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	for m := range prefsTestPureMethods {
		if seen[m] == 0 {
			t.Errorf("no recorded call of %s", m)
		}
	}
	t.Logf("recorded calls compared: %v", seen)
}

// The bounds and early refusals of the exports, which come before any store access.
func TestPrefsBoundsAndRefusalsAreTheExports(t *testing.T) {
	c := prefsTestCore()
	long := "/" + strings.Repeat("a", prefsDirectoryLimit)
	for _, m := range []string{"load_preferences", "try_load_preferences", "recover_preferences", "repair_preferences", "export_settings"} {
		if e := prefsTestCall(t, c, m, long); e.Error != prefsDirectoryBuffer {
			t.Errorf("%s long: %s", m, e.raw)
		}
		for _, dir := range []string{"", "relative/state"} {
			if e := prefsTestCall(t, c, m, dir); e.Error != prefsDirectoryRelative {
				t.Errorf("%s %q: %s", m, dir, e.raw)
			}
		}
	}
	if e := prefsTestCall(t, c, "save_preferences", map[string]any{"directory": long, "expected_revision": 0, "snapshot": map[string]any{}}); e.Error != prefsSaveBuffer {
		t.Errorf("save long: %s", e.raw)
	}
	if e := prefsTestCall(t, c, "save_preferences", map[string]any{"directory": "rel", "expected_revision": 0, "snapshot": map[string]any{}}); e.Error != prefsDirectoryRelative {
		t.Errorf("save relative: %s", e.raw)
	}
	big := strings.Repeat(" ", 1<<20+1)
	if e := prefsTestCall(t, c, "import_settings", map[string]any{"directory": "rel", "expected_revision": 0, "document": big}); e.Error != "settings_document_invalid" {
		t.Errorf("import big: %s", e.raw)
	}
	if e := prefsTestCall(t, c, "import_settings", map[string]any{"directory": long, "expected_revision": 0, "document": big}); e.Error != prefsDirectoryBuffer {
		t.Errorf("import long: %s", e.raw)
	}
	if e := prefsTestCall(t, c, "restore_default_preferences", map[string]any{"directory": "rel", "expected_revision": 0}); e.Error != prefsDirectoryRelative {
		t.Errorf("restore relative: %s", e.raw)
	}
	if e := prefsTestCall(t, c, "save_preferences", map[string]any{"directory": "/x", "expected_revision": 0}); e.Error != wire.CodeInvalidParams || e.Detail != "missing key snapshot" {
		t.Errorf("save without snapshot: %s", e.raw)
	}
	if e := prefsTestCall(t, c, "default_preferences", map[string]any{"x": 1}); e.Error != wire.CodeInvalidParams || e.Detail != "this method takes no params" {
		t.Errorf("default with params: %s", e.raw)
	}
	symbols := []string{strings.Repeat("x", prefsRequestLimit)}
	if e := prefsTestCall(t, c, "touch_quick_symbols", map[string]any{"symbols": symbols}); e.Error != prefsTouchSymbols {
		t.Errorf("touch symbols too long: %s", e.raw)
	}
	if e := prefsTestCall(t, c, "toggle_hotkey_chords", map[string]any{"keybindings": map[string]any{"toggle_full_width": 5}}); e.Error != prefsKeybindings {
		t.Errorf("chords with bad keybindings: %s", e.raw)
	}
	if e := prefsTestCall(t, c, "toggle_hotkey_chords", map[string]any{"other": 1}); e.Error != prefsHotkeyRequest {
		t.Errorf("chords with unknown member: %s", e.raw)
	}
	if e := prefsTestCall(t, c, "check_toggle_hotkey", map[string]any{"field": "nope", "chord": "", "voice_ctrl_f9": false}); e.Error != prefsHotkeyRequest {
		t.Errorf("check with unknown field: %s", e.raw)
	}
}

// A whole round of the settings page over a fresh state directory: the defaults at revision 0, a first save, a stale save, export and import, restore and the two repairs of a healthy document.
func TestPrefsStoreRoundAsTheExports(t *testing.T) {
	c := prefsTestCore()
	dir := filepath.Join(t.TempDir(), "state")
	load := prefsTestCall(t, c, "load_preferences", dir)
	if load.revision(t) != 0 {
		t.Fatalf("load of a missing document: %s", load.raw)
	}
	if e := prefsTestCall(t, c, "try_load_preferences", dir); !e.OK || e.revision(t) != 0 {
		t.Fatalf("try_load: %s", e.raw)
	}
	snap := load.snapshot(t)
	saved := prefsTestCall(t, c, "save_preferences", map[string]any{"directory": dir, "expected_revision": 0, "snapshot": prefsTestSubmission(snap)})
	if saved.revision(t) != 1 {
		t.Fatalf("first save: %s", saved.raw)
	}
	if e := prefsTestCall(t, c, "save_preferences", map[string]any{"directory": dir, "expected_revision": 0, "snapshot": prefsTestSubmission(snap)}); e.Error != "preferences changed; reload before saving" {
		t.Errorf("stale save: %s", e.raw)
	}
	bad := prefsTestSubmission(snap)
	bad["extra"] = 1
	if e := prefsTestCall(t, c, "save_preferences", map[string]any{"directory": dir, "expected_revision": 1, "snapshot": bad}); e.Error != prefsSnapshotInvalid {
		t.Errorf("snapshot with an unknown member: %s", e.raw)
	}
	bad = prefsTestSubmission(snap)
	bad["format_version"] = 2
	if e := prefsTestCall(t, c, "save_preferences", map[string]any{"directory": dir, "expected_revision": 1, "snapshot": bad}); e.Error != prefsFormatUnsupported {
		t.Errorf("snapshot of format 2: %s", e.raw)
	}
	exported := prefsTestCall(t, c, "export_settings", dir)
	var document string
	if err := json.Unmarshal(exported.Value, &document); err != nil || !strings.Contains(document, `"format": "app.msime.client.preferences"`) {
		t.Fatalf("export: %s", exported.raw)
	}
	if e := prefsTestCall(t, c, "import_settings", map[string]any{"directory": dir, "expected_revision": 7, "document": document}); e.Error != prefsSettingsConflict {
		t.Errorf("stale import: %s", e.raw)
	}
	if e := prefsTestCall(t, c, "import_settings", map[string]any{"directory": dir, "expected_revision": 1, "document": "{}"}); e.Error != "settings_document_invalid" {
		t.Errorf("import of {}: %s", e.raw)
	}
	if e := prefsTestCall(t, c, "import_settings", map[string]any{"directory": dir, "expected_revision": 1, "document": document}); !e.OK || e.revision(t) != 1 {
		t.Errorf("import of the exported document: %s", e.raw)
	}
	restored := prefsTestCall(t, c, "restore_default_preferences", map[string]any{"directory": dir, "expected_revision": 1})
	if !restored.OK {
		t.Fatalf("restore: %s", restored.raw)
	}
	for _, m := range []string{"recover_preferences", "repair_preferences"} {
		e := prefsTestCall(t, c, m, dir)
		var v map[string]json.RawMessage
		if err := json.Unmarshal(e.Value, &v); err != nil || string(v["recovered"]) != "false" || len(v) != 2 {
			t.Errorf("%s of a healthy document: %s", m, e.raw)
		}
	}
	// Reading the same document again reuses the last read and answers the same.
	if a, b := prefsTestCall(t, c, "load_preferences", dir), prefsTestCall(t, c, "load_preferences", dir); !bytes.Equal(a.raw, b.raw) {
		t.Errorf("rereads differ: %s, %s", a.raw, b.raw)
	}
}

// A document that is not JSON: recover_preferences backs it up and answers {recovered, snapshot, backup_path, backup_name, salvaged}, the backup named preferences.json.corrupt-<stamp>.
func TestPrefsRecoverAnswersTheBackup(t *testing.T) {
	c := prefsTestCore()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "preferences.json"), []byte("not json\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if e := prefsTestCall(t, c, "load_preferences", dir); e.OK || !strings.HasPrefix(e.Error, "invalid preferences document: ") {
		t.Errorf("load of a damaged document: %s", e.raw)
	}
	e := prefsTestCall(t, c, "recover_preferences", dir)
	var v struct {
		Recovered  bool            `json:"recovered"`
		BackupPath string          `json:"backup_path"`
		BackupName string          `json:"backup_name"`
		Salvaged   bool            `json:"salvaged"`
		Snapshot   json.RawMessage `json:"snapshot"`
	}
	if err := json.Unmarshal(e.Value, &v); err != nil || !v.Recovered || v.Salvaged || filepath.Base(v.BackupPath) != v.BackupName || !strings.HasPrefix(v.BackupName, "preferences.json.corrupt-") || len(v.Snapshot) == 0 {
		t.Fatalf("recover: %s", e.raw)
	}
	if data, err := os.ReadFile(v.BackupPath); err != nil || string(data) != "not json\n" {
		t.Errorf("backup: %q, %v", data, err)
	}
}

// A save with the clipboard history off removes the default history file; one that keeps it on leaves the file.
func TestPrefsSaveClearsADisabledClipboardHistory(t *testing.T) {
	c := prefsTestCore()
	dir := t.TempDir()
	history := filepath.Join(dir, "clipboard_history.json")
	if err := os.WriteFile(history, []byte(`["first"]`), 0o600); err != nil {
		t.Fatal(err)
	}
	snap := prefsTestCall(t, c, "load_preferences", dir).snapshot(t)
	preferences := snap["preferences"].(map[string]any)
	preferences["clipboard_history"] = true
	saved := prefsTestCall(t, c, "save_preferences", map[string]any{"directory": dir, "expected_revision": 0, "snapshot": prefsTestSubmission(snap)})
	if !saved.OK {
		t.Fatalf("save with the history on: %s", saved.raw)
	}
	if _, err := os.Stat(history); err != nil {
		t.Fatalf("the history went with the history on: %v", err)
	}
	preferences["clipboard_history"] = false
	if e := prefsTestCall(t, c, "save_preferences", map[string]any{"directory": dir, "expected_revision": saved.revision(t), "snapshot": prefsTestSubmission(snap)}); !e.OK {
		t.Fatalf("save with the history off: %s", e.raw)
	}
	if _, err := os.Stat(history); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the history stayed with the history off: %v", err)
	}
}

// A storage failure is written as Rust writes PreferencesError::Io: the OS error as std::io::Error's Display, the custom ones by their message.
func TestPrefsStorageFailuresAreWrittenAsRust(t *testing.T) {
	wrapped := &fs.PathError{Op: "open", Path: "/x/preferences.lock", Err: syscall.ENOENT}
	text := prefsIoText(wrapped)
	if runtime.GOOS == "windows" {
		if !strings.HasSuffix(text, " (os error 2)") {
			t.Errorf("ENOENT: %q", text)
		}
	} else if text != "No such file or directory (os error 2)" {
		t.Errorf("ENOENT: %q", text)
	}
	custom := &fs.PathError{Op: "open", Path: "/x", Err: errors.New("preferences directory is not a real directory")}
	if text := prefsIoText(custom); text != "preferences directory is not a real directory" {
		t.Errorf("custom: %q", text)
	}
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		return
	}
	// A read-only state directory reads without a lock but cannot be saved to.
	c := prefsTestCore()
	dir := filepath.Join(t.TempDir(), "state")
	if err := os.Mkdir(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o700) })
	load := prefsTestCall(t, c, "load_preferences", dir)
	if !load.OK {
		t.Fatalf("load of a read-only directory: %s", load.raw)
	}
	e := prefsTestCall(t, c, "save_preferences", map[string]any{"directory": dir, "expected_revision": 0, "snapshot": prefsTestSubmission(load.snapshot(t))})
	if e.Error != "preferences storage failed: Permission denied (os error 13)" {
		t.Errorf("save to a read-only directory: %s", e.raw)
	}
}
