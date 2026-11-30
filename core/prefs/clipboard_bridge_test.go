//go:build bridge

package prefs_test

// Checks that capturing clipboard text through the preferences store, and clearing the history after a save that turns it off, leave the files Rust leaves, through crates/host-bridge; from the repository root:
//
//	rbuild --pull target/debug/msime-host-bridge -- env CARGO_PROFILE_DEV_STRIP=none cargo build -p msime-host-bridge --features dispatch-test
//	MSIME_HOST_BRIDGE=$PWD/target/debug/msime-host-bridge GOTOOLCHAIN=go1.27.4 CGO_ENABLED=0 go test -tags bridge -race -run '^TestPrefsClipboardMatchesRustCapture$' ./core/prefs/
//
// With the tag and without MSIME_HOST_BRIDGE the test fails rather than skips. The test is in prefs_test because core/internal/difftest imports core/svc, which imports core/prefs.
//
// A capture into a history whose entries are older than the wall clock stamps the new entry with the wall clock, which differs between the Rust call and the Go call that follows it. For those steps the Go file is compared after the new entry's Go timestamp is replaced by Rust's, and the Go timestamp must lie between Rust's and two minutes after it; every other byte, and every file of a history whose seeded entries are newer than any wall clock, is compared as it is.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"msime/core/base/sjson"
	"msime/core/clipboard/history"
	"msime/core/internal/difftest"
	"msime/core/prefs"
)

// prefsBridge is msime-host-bridge on stdio: one JSON line per call, {"id","method","params"}, and one per answer, {"id","envelope"}.
type prefsBridge struct {
	stdin  io.WriteCloser
	stdout *bufio.Scanner
	next   uint64
}

func prefsOpenBridge(t *testing.T) *prefsBridge {
	t.Helper()
	path := os.Getenv("MSIME_HOST_BRIDGE")
	if path == "" || !filepath.IsAbs(path) {
		t.Fatal("MSIME_HOST_BRIDGE must be the absolute path of a msime-host-bridge built with --features dispatch-test")
	}
	sandbox := t.TempDir()
	for _, name := range []string{"home", "tmp"} {
		if err := os.Mkdir(filepath.Join(sandbox, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(path)
	cmd.Env = difftest.IsolatedEnv(os.Environ(), "HOME="+filepath.Join(sandbox, "home"), "TMPDIR="+filepath.Join(sandbox, "tmp"))
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64<<10), 64<<20)
	t.Cleanup(func() {
		_ = stdin.Close()
		_ = cmd.Wait()
	})
	return &prefsBridge{stdin: stdin, stdout: scanner}
}

// call sends one call and returns its envelope's value and whether the envelope is ok.
func (b *prefsBridge) call(t *testing.T, method string, params any) (json.RawMessage, bool) {
	t.Helper()
	encoded, err := sjson.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	b.next++
	line := fmt.Appendf(nil, `{"id":%d,"method":%q,"params":%s}`+"\n", b.next, method, encoded)
	if _, err := b.stdin.Write(line); err != nil {
		t.Fatal(err)
	}
	for b.stdout.Scan() {
		// The bridge protocol is read with encoding/json as in core/clipboard/history's bridge test; nothing read here is written to disk or compared.
		var answer struct {
			ID       uint64 `json:"id"`
			Envelope *struct {
				OK    bool            `json:"ok"`
				Value json.RawMessage `json:"value"`
			} `json:"envelope"`
		}
		if json.Unmarshal(b.stdout.Bytes(), &answer) != nil || answer.ID != b.next || answer.Envelope == nil {
			continue
		}
		return answer.Envelope.Value, answer.Envelope.OK
	}
	t.Fatalf("the bridge exited before answering %s: %v", method, b.stdout.Err())
	return nil, false
}

// prefsBridgeSeed is a state directory both sides start from.
type prefsBridgeSeed struct {
	name    string
	enabled bool
	limit   uint64
	// history is the clipboard_history.json to start with; nil for none.
	history []byte
	// categories is the clipboard_history.json.categories.json to start with; nil for none.
	categories []byte
	texts      []string
}

const prefsBridgeCategoryID = "8c5c3b0e-6f1d-4f7a-9a51-3d2f1c0b9e7a"

func prefsBridgeMarshal(t *testing.T, v any) []byte {
	t.Helper()
	encoded, err := sjson.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func prefsBridgeSeeds(t *testing.T) []prefsBridgeSeed {
	future := uint64(4_000_000_000_000)
	categoryID := prefsBridgeCategoryID
	structured := []history.Entry{
		{Text: "synthetic pinned", TimestampMs: future + 1, Pinned: true},
		{Text: "synthetic filed", TimestampMs: future + 30, CategoryID: &categoryID},
		{Text: "synthetic escapes <&> \"quoted\" \\ \u0007\u007f", TimestampMs: future + 10},
	}
	var allPinned []history.Entry
	for index := range 100 {
		allPinned = append(allPinned, history.Entry{Text: fmt.Sprintf("synthetic pinned %03d", index), TimestampMs: future + uint64(index), Pinned: true})
	}
	var full []history.Entry
	for index := range 50 {
		full = append(full, history.Entry{Text: fmt.Sprintf("synthetic full %02d", index), TimestampMs: uint64(1_000 + index), Pinned: index%5 == 0})
	}
	return []prefsBridgeSeed{
		{name: "on, no history, limit 50", enabled: true, limit: 50, texts: []string{"synthetic one", "synthetic two", "synthetic one", "synthetic\nmulti-line\ttext", " \n\t", "synthetic\x00invalid"}},
		{name: "on, rust format, limit 200", enabled: true, limit: 200, history: prefsBridgeMarshal(t, structured), categories: []byte(`[{"id":"` + categoryID + `","name":"合成分类"}]`), texts: []string{"synthetic new", "synthetic filed", "synthetic pinned", "synthetic escapes <&> \"quoted\" \\ \u0007\u007f"}},
		{name: "on, c++ plain array, limit 100", enabled: true, limit: 100, history: []byte(`["synthetic c++ newest","synthetic c++ 家é\r\n","synthetic c++ newest","synthetic 😀 emoji"]`), texts: []string{"synthetic after c++", "synthetic 😀 emoji"}},
		{name: "on, rust format at the limit, limit 50", enabled: true, limit: 50, history: prefsBridgeMarshal(t, full), texts: []string{"synthetic evicts", "synthetic full 10"}},
		{name: "on, all pinned, limit 100", enabled: true, limit: 100, history: prefsBridgeMarshal(t, allPinned), texts: []string{"synthetic refused", "synthetic pinned 042"}},
		{name: "on, damaged history, limit 1000", enabled: true, limit: 1000, history: []byte("broken synthetic document"), texts: []string{"synthetic rejected"}},
		{name: "off, rust format, limit 500", enabled: false, limit: 500, history: prefsBridgeMarshal(t, structured), texts: []string{"synthetic ignored", "synthetic filed"}},
		{name: "off, c++ plain array, limit 50", enabled: false, limit: 50, history: []byte(`["synthetic c++ off"]`), texts: []string{"synthetic ignored"}},
		{name: "off, no history, limit 200", enabled: false, limit: 200, texts: []string{"synthetic ignored"}},
	}
}

func prefsBridgeRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func prefsBridgeWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// prefsBridgeSeedDirectory writes the released macOS preferences fixture (a complete document both stores accept) with the history switch and limit of seed, and the seed's history files.
func prefsBridgeSeedDirectory(t *testing.T, seed prefsBridgeSeed) string {
	t.Helper()
	root, err := difftest.RepoRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := sjson.Unmarshal(prefsBridgeRead(t, filepath.Join(root, "crates/client-core/tests/fixtures/released-preferences/macos-v0.55.0.json")), &document); err != nil {
		t.Fatal(err)
	}
	preferences, ok := document["preferences"].(map[string]any)
	if !ok {
		t.Fatal("the preferences fixture has no preferences object")
	}
	preferences["clipboard_history"] = seed.enabled
	preferences["clipboard_history_limit"] = seed.limit
	directory := filepath.Join(t.TempDir(), "state")
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	prefsBridgeWrite(t, filepath.Join(directory, "preferences.json"), prefsBridgeMarshal(t, document))
	if seed.history != nil {
		prefsBridgeWrite(t, filepath.Join(directory, "clipboard_history.json"), seed.history)
	}
	if seed.categories != nil {
		prefsBridgeWrite(t, filepath.Join(directory, "clipboard_history.json.categories.json"), seed.categories)
	}
	return directory
}

// prefsBridgeFile is what the comparison looks at for one entry of a state directory: its kind and permissions, and a regular file's bytes.
type prefsBridgeFile struct {
	mode fs.FileMode
	data []byte
}

func prefsBridgeTree(t *testing.T, directory string) map[string]prefsBridgeFile {
	t.Helper()
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	tree := map[string]prefsBridgeFile{}
	for _, entry := range entries {
		info, err := os.Lstat(filepath.Join(directory, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		file := prefsBridgeFile{mode: info.Mode()}
		if info.Mode().IsRegular() {
			file.data = prefsBridgeRead(t, filepath.Join(directory, entry.Name()))
		}
		tree[entry.Name()] = file
	}
	return tree
}

// prefsBridgeWallClock is one capture the wall clock stamped: the entry's timestamp in the Go file and in the Rust file.
type prefsBridgeWallClock struct{ goStamp, rustStamp uint64 }

// prefsBridgeCompare compares the two state directories entry by entry; in the Go history the timestamps the wall clock gave are first replaced by Rust's.
func prefsBridgeCompare(t *testing.T, step, rustDirectory, goDirectory string, stamps []prefsBridgeWallClock) {
	t.Helper()
	rust, goTree := prefsBridgeTree(t, rustDirectory), prefsBridgeTree(t, goDirectory)
	var rustNames, goNames []string
	for name := range rust {
		rustNames = append(rustNames, name)
	}
	for name := range goTree {
		goNames = append(goNames, name)
	}
	slices.Sort(rustNames)
	slices.Sort(goNames)
	if !slices.Equal(rustNames, goNames) {
		t.Errorf("%s: rust left %q, go %q", step, rustNames, goNames)
	}
	for _, name := range rustNames {
		r, g := rust[name], goTree[name]
		if name == "clipboard_history.json" {
			for _, stamp := range stamps {
				g.data = bytes.ReplaceAll(g.data, fmt.Appendf(nil, `"timestampMs":%d,`, stamp.goStamp), fmt.Appendf(nil, `"timestampMs":%d,`, stamp.rustStamp))
			}
		}
		if r.mode != g.mode || !bytes.Equal(r.data, g.data) {
			t.Errorf("%s: %s differs:\nrust mode=%v %.600q\ngo   mode=%v %.600q", step, name, r.mode, r.data, g.mode, g.data)
		}
	}
}

// prefsBridgeStamp is the timestamp of text's entry in the history at directory.
func prefsBridgeStamp(t *testing.T, directory, text string) uint64 {
	t.Helper()
	store := history.Open(filepath.Join(directory, "clipboard_history.json"))
	if err := store.Load(); err != nil {
		t.Fatal(err)
	}
	text = history.NormalizeText(text)
	for _, entry := range store.Entries() {
		if entry.Text == text {
			return entry.TimestampMs
		}
	}
	t.Fatalf("the history at %s lacks a text it reported captured: %.40q", directory, text)
	return 0
}

func TestPrefsClipboardMatchesRustCapture(t *testing.T) {
	bridge := prefsOpenBridge(t)
	outcomes := map[string]int{}
	for _, seed := range prefsBridgeSeeds(t) {
		t.Run(seed.name, func(t *testing.T) {
			rustDirectory := prefsBridgeSeedDirectory(t, seed)
			goDirectory := prefsBridgeSeedDirectory(t, seed)
			store := prefs.NewPreferencesStore(goDirectory)
			var stamps []prefsBridgeWallClock
			for index, text := range seed.texts {
				step := fmt.Sprintf("capture %d (%.30q)", index, text)
				value, ok := bridge.call(t, "capture_clipboard_history", map[string]string{"directory": rustDirectory, "text": text})
				captured, err := store.CaptureClipboardText(text)
				switch {
				case !ok:
					outcomes["error"]++
					if err == nil {
						t.Errorf("%s: Rust failed (%s), Go captured=%v", step, value, captured)
					}
				case err != nil:
					t.Errorf("%s: Rust answered %s, Go failed: %v", step, value, err)
				default:
					var answer struct {
						Captured *bool `json:"captured"`
					}
					if json.Unmarshal(value, &answer) != nil || answer.Captured == nil {
						t.Fatalf("%s: capture answered %s", step, value)
					}
					if captured != *answer.Captured {
						t.Errorf("%s: Rust captured=%v, Go captured=%v", step, *answer.Captured, captured)
					}
					outcomes[fmt.Sprint(*answer.Captured)]++
					if captured && *answer.Captured {
						rustStamp, goStamp := prefsBridgeStamp(t, rustDirectory, text), prefsBridgeStamp(t, goDirectory, text)
						if rustStamp != goStamp {
							// Only a wall clock stamp may differ, and only by the time between the two calls.
							if rustStamp < 1_600_000_000_000 || goStamp < rustStamp || goStamp-rustStamp > 120_000 {
								t.Errorf("%s: Rust stamped %d, Go %d", step, rustStamp, goStamp)
							}
							stamps = append(stamps, prefsBridgeWallClock{goStamp: goStamp, rustStamp: rustStamp})
						}
					}
				}
				prefsBridgeCompare(t, step, rustDirectory, goDirectory, stamps)
			}

			// A save that turns the history off, then the clear that follows it (msime_client_save_preferences, crates/host-api/src/ffi/host.rs:3195-3260).
			loaded, err := store.Load()
			if err != nil {
				t.Fatal(err)
			}
			off := loaded.Preferences
			off.ClipboardHistory = false
			submitted := prefs.PreferencesSnapshot{FormatVersion: loaded.FormatVersion, Revision: loaded.Revision, Preferences: off}
			value, ok := bridge.call(t, "save_preferences", map[string]any{"directory": rustDirectory, "expected_revision": loaded.Revision, "snapshot": submitted})
			if !ok {
				t.Fatalf("Rust save failed: %s", value)
			}
			saved, err := store.Save(loaded.Revision, off)
			if err != nil {
				t.Fatal(err)
			}
			if !saved.Preferences.ClipboardHistory {
				if err := store.ClearDisabledClipboardHistory(); err != nil {
					t.Fatal(err)
				}
			}
			prefsBridgeCompare(t, "save off and clear", rustDirectory, goDirectory, stamps)
		})
	}
	// The seeds are meant to reach every answer; a run that missed one compared too little.
	for _, outcome := range []string{"true", "false", "error"} {
		if outcomes[outcome] == 0 {
			t.Errorf("no capture answered %s: %v", outcome, outcomes)
		}
	}
	t.Logf("captures: %v", outcomes)
}
