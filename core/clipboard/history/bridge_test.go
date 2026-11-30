//go:build bridge

package history

// Checks that the Go store's capture leaves the bytes Rust's capture_clipboard_history leaves, through crates/host-bridge; from the repository root:
//
//	rbuild --pull target/debug/msime-host-bridge -- env CARGO_PROFILE_DEV_STRIP=none cargo build -p msime-host-bridge --features dispatch-test
//	MSIME_HOST_BRIDGE=$PWD/target/debug/msime-host-bridge GOTOOLCHAIN=go1.27.4 CGO_ENABLED=0 go test -tags bridge -race -run '^TestClipboardHistoryMatchesRustCapture$' ./core/clipboard/history/
//
// With the tag and without MSIME_HOST_BRIDGE the test fails rather than skips.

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
	"strings"
	"testing"

	"msime/core/base/sjson"
	"msime/core/internal/difftest"
)

// historyBridge is msime-host-bridge on stdio: one JSON line per call, {"id","method","params"}, and one per answer, {"id","envelope"}.
type historyBridge struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Scanner
	next   uint64
}

func historyOpenBridge(t *testing.T) *historyBridge {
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
	bridge := &historyBridge{cmd: cmd, stdin: stdin, stdout: scanner}
	t.Cleanup(func() {
		_ = stdin.Close()
		_ = cmd.Wait()
	})
	return bridge
}

// call sends one call and returns the value of its envelope, failing the test on an error envelope.
func (b *historyBridge) call(t *testing.T, method string, params []byte) []byte {
	t.Helper()
	b.next++
	line := fmt.Appendf(nil, `{"id":%d,"method":%q,"params":%s}`+"\n", b.next, method, params)
	if _, err := b.stdin.Write(line); err != nil {
		t.Fatal(err)
	}
	for b.stdout.Scan() {
		// The bridge protocol is read with encoding/json as in core/router's bridge tests; nothing read here is written to disk or compared.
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
		if !answer.Envelope.OK {
			t.Fatalf("%s answered %s", method, b.stdout.Bytes())
		}
		return answer.Envelope.Value
	}
	t.Fatalf("the bridge exited before answering %s: %v", method, b.stdout.Err())
	return nil
}

// historyBridgeSeed is a state directory both sides start from.
type historyBridgeSeed struct {
	name  string
	limit int
	// history is the clipboard_history.json to start with; nil for none.
	history []byte
	// categories is the clipboard_history.json.categories.json to start with; nil for none.
	categories []byte
	texts      []string
	// futureTimestamps: the seeded entries are newer than any wall clock, so every capture's timestamp is the newest one plus one and the Go side runs with a clock at zero, computing every timestamp itself. Otherwise the Go clock reads, for each capture, the timestamp Rust's wall clock gave it.
	futureTimestamps bool
}

const historyBridgeCategoryID = "8c5c3b0e-6f1d-4f7a-9a51-3d2f1c0b9e7a"

func historyBridgeSeeds(t *testing.T) []historyBridgeSeed {
	future := uint64(4_000_000_000_000)
	categoryID := historyBridgeCategoryID
	structured := []Entry{
		{Text: "synthetic pinned", TimestampMs: future + 1, Pinned: true},
		{Text: "synthetic filed", TimestampMs: future + 30, CategoryID: &categoryID},
		{Text: "synthetic stale category", TimestampMs: future + 20, CategoryID: new("00000000-0000-4000-8000-000000000000")},
		{Text: "synthetic <escapes> &   \"quoted\" \\ \u0007\u001f\u007f\u0085", TimestampMs: future + 10},
	}
	var full []Entry
	for index := range 50 {
		full = append(full, Entry{Text: fmt.Sprintf("synthetic full %02d", index), TimestampMs: future + uint64(index), Pinned: index%7 != 3})
	}
	var allPinned []Entry
	for index := range 100 {
		allPinned = append(allPinned, Entry{Text: fmt.Sprintf("synthetic pinned %03d", index), TimestampMs: future + uint64(index), Pinned: true})
	}
	var cxxDuplicates []string
	for index := range 120 {
		cxxDuplicates = append(cxxDuplicates, fmt.Sprintf("synthetic c++ %d", index%60))
	}
	return []historyBridgeSeed{
		{name: "empty", limit: 50, texts: []string{"synthetic one", "synthetic two", "synthetic one", "synthetic\nmulti-line\ttext", " \n\t"}},
		{name: "rust format", limit: 200, history: historyMarshal(t, structured), categories: []byte(`[{"id":"` + categoryID + `","name":"合成分类"}]`), texts: []string{"synthetic new", "synthetic filed", "synthetic pinned", "synthetic <escapes> &   \"quoted\" \\ \u0007\u001f\u007f\u0085"}, futureTimestamps: true},
		{name: "c++ plain array", limit: 100, history: []byte(`["synthetic c++ newest","synthetic c++ 家é\r\n","synthetic c++ newest","synthetic c++ \u0007bell","synthetic 😀 emoji"]`), texts: []string{"synthetic after c++", "synthetic c++ \u0007bell"}},
		{name: "c++ plain array over the limit", limit: 50, history: historyMarshal(t, cxxDuplicates), texts: []string{"synthetic c++ 59", "synthetic after many"}},
		{name: "entry limit with unpinned", limit: 50, history: historyMarshal(t, full), texts: []string{"synthetic evicts", "synthetic evicts again", "synthetic full 10"}, futureTimestamps: true},
		{name: "entry limit all pinned", limit: 100, history: historyMarshal(t, allPinned), texts: []string{"synthetic refused", "synthetic pinned 042"}, futureTimestamps: true},
		{name: "byte limits", limit: 500, texts: []string{
			strings.Repeat("家", MaxTextUTF16Units),
			strings.Repeat("a", MaxTextUTF16Units+1),
			strings.Repeat("😀", MaxTextBytes/4),
			"家" + strings.Repeat("😀", MaxTextUTF16Units/2),
			"synthetic trailing\r\x00\x00",
			"synthetic inner\x00nul",
			"\r\r",
		}},
	}
}

// historyBridgeEnable writes the released macOS preferences fixture (a complete document the Rust PreferencesStore accepts) with the history turned on at limit.
func historyBridgeEnable(t *testing.T, directory string, limit int) {
	t.Helper()
	root, err := difftest.RepoRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := sjson.Unmarshal(historyRead(t, filepath.Join(root, "crates/client-core/tests/fixtures/released-preferences/macos-v0.55.0.json")), &document); err != nil {
		t.Fatal(err)
	}
	preferences, ok := document["preferences"].(map[string]any)
	if !ok {
		t.Fatal("the preferences fixture has no preferences object")
	}
	preferences["clipboard_history"] = true
	preferences["clipboard_history_limit"] = uint64(limit)
	historyWrite(t, filepath.Join(directory, "preferences.json"), historyMarshal(t, document))
}

// historyBridgeLimit reads the limit back from the seeded preferences, as the Go capture's caller does.
func historyBridgeLimit(t *testing.T, directory string) int {
	t.Helper()
	var document struct {
		Preferences struct {
			ClipboardHistory      bool `json:"clipboard_history"`
			ClipboardHistoryLimit int  `json:"clipboard_history_limit"`
		} `json:"preferences"`
	}
	if err := sjson.Unmarshal(historyRead(t, filepath.Join(directory, "preferences.json")), &document); err != nil {
		t.Fatal(err)
	}
	if !document.Preferences.ClipboardHistory {
		t.Fatal("the seeded preferences turn the history off")
	}
	return document.Preferences.ClipboardHistoryLimit
}

func historyBridgeSeedDirectory(t *testing.T, seed historyBridgeSeed) string {
	t.Helper()
	directory := filepath.Join(t.TempDir(), "state")
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	historyBridgeEnable(t, directory, seed.limit)
	if seed.history != nil {
		historyWrite(t, filepath.Join(directory, "clipboard_history.json"), seed.history)
	}
	if seed.categories != nil {
		historyWrite(t, filepath.Join(directory, "clipboard_history.json.categories.json"), seed.categories)
	}
	return directory
}

// historyBridgeFile is what the comparison looks at for one file: whether it is there, its kind and permissions, and its bytes.
type historyBridgeFile struct {
	exists bool
	mode   fs.FileMode
	data   []byte
}

func historyBridgeStat(t *testing.T, path string) historyBridgeFile {
	t.Helper()
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return historyBridgeFile{}
	}
	if err != nil {
		t.Fatal(err)
	}
	return historyBridgeFile{exists: true, mode: info.Mode(), data: historyRead(t, path)}
}

// historyBridgeNames lists a state directory without the preferences lock, which only the Rust side's preferences read takes.
func historyBridgeNames(t *testing.T, directory string) []string {
	t.Helper()
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		if entry.Name() != "preferences.lock" {
			names = append(names, entry.Name())
		}
	}
	return names
}

func historyBridgeCompare(t *testing.T, step string, rustDirectory, goDirectory string) {
	t.Helper()
	for _, name := range []string{"clipboard_history.json", "clipboard_history.json.lock", "clipboard_history.json.categories.json", "preferences.json"} {
		rust := historyBridgeStat(t, filepath.Join(rustDirectory, name))
		goFile := historyBridgeStat(t, filepath.Join(goDirectory, name))
		if rust.exists != goFile.exists || rust.mode != goFile.mode || !bytes.Equal(rust.data, goFile.data) {
			t.Errorf("%s: %s differs:\nrust exists=%v mode=%v %.400q\ngo   exists=%v mode=%v %.400q", step, name, rust.exists, rust.mode, rust.data, goFile.exists, goFile.mode, goFile.data)
		}
	}
	if rust, goNames := historyBridgeNames(t, rustDirectory), historyBridgeNames(t, goDirectory); !slices.Equal(rust, goNames) {
		t.Errorf("%s: rust left %q, go %q", step, rust, goNames)
	}
}

// historyBridgeTimestamp is the timestamp Rust gave text's entry in the history it just wrote.
func historyBridgeTimestamp(t *testing.T, directory, text string) uint64 {
	t.Helper()
	entries, err := decodeHistory(historyRead(t, filepath.Join(directory, "clipboard_history.json")))
	if err != nil {
		t.Fatal(err)
	}
	text = NormalizeText(text)
	for _, entry := range entries {
		if entry.Text == text {
			return entry.TimestampMs
		}
	}
	t.Fatalf("the Rust history lacks the text it reported captured: %.40q", text)
	return 0
}

func TestClipboardHistoryMatchesRustCapture(t *testing.T) {
	bridge := historyOpenBridge(t)
	outcomes := map[bool]int{}
	for _, seed := range historyBridgeSeeds(t) {
		t.Run(seed.name, func(t *testing.T) {
			rustDirectory := historyBridgeSeedDirectory(t, seed)
			goDirectory := historyBridgeSeedDirectory(t, seed)
			store := OpenWithLimit(filepath.Join(goDirectory, "clipboard_history.json"), historyBridgeLimit(t, goDirectory))
			for index, text := range seed.texts {
				step := fmt.Sprintf("capture %d (%.30q)", index, text)
				request, err := sjson.Marshal(struct {
					Directory string `json:"directory"`
					Text      string `json:"text"`
				}{rustDirectory, text})
				if err != nil {
					t.Fatal(err)
				}
				var answer struct {
					Captured *bool `json:"captured"`
				}
				if err := sjson.Unmarshal(bridge.call(t, "capture_clipboard_history", request), &answer); err != nil || answer.Captured == nil {
					t.Fatalf("%s: capture answered no captured flag (%v)", step, err)
				}
				switch {
				case seed.futureTimestamps:
					store.now = func() uint64 { return 0 }
				case *answer.Captured:
					timestamp := historyBridgeTimestamp(t, rustDirectory, text)
					store.now = func() uint64 { return timestamp }
				default:
					store.now = func() uint64 { return 0 }
				}
				captured, err := store.Push(text)
				if err != nil {
					t.Fatalf("%s: Go capture failed: %v", step, err)
				}
				outcomes[*answer.Captured]++
				if captured != *answer.Captured {
					t.Errorf("%s: Rust captured=%v, Go captured=%v", step, *answer.Captured, captured)
				}
				historyBridgeCompare(t, step, rustDirectory, goDirectory)
			}
			// Both sides read back the same entries from either side's file.
			rustStore := OpenWithLimit(filepath.Join(rustDirectory, "clipboard_history.json"), seed.limit)
			if err := rustStore.Load(); err != nil {
				t.Fatal(err)
			}
			if !slices.EqualFunc(rustStore.Entries(), store.Entries(), historyEntriesEqual) {
				t.Errorf("Go reads %d entries from the Rust file, holds %d", len(rustStore.Entries()), len(store.Entries()))
			}
		})
	}
	// The seeds are meant to reach both answers; a run where Rust captured nothing or everything compared too little.
	if outcomes[true] == 0 || outcomes[false] == 0 {
		t.Errorf("Rust captured %d texts and refused %d; the seeds must reach both", outcomes[true], outcomes[false])
	}
	t.Logf("Rust captured %d texts and refused %d", outcomes[true], outcomes[false])
}

func historyEntriesEqual(left, right Entry) bool {
	if left.Text != right.Text || left.TimestampMs != right.TimestampMs || left.Pinned != right.Pinned || (left.CategoryID == nil) != (right.CategoryID == nil) {
		return false
	}
	return left.CategoryID == nil || *left.CategoryID == *right.CategoryID
}
