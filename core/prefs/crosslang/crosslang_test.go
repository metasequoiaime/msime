//go:build bridge || hostlib

package crosslang_test

// The scenarios both builds run, over a crosslangRust that is msime-host-bridge (bridge_test.go) or libmsime_host_api in this process (hostlib_test.go).

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"msime/core/base/sjson"
	"msime/core/clipboard/history"
	"msime/core/prefs"
	"msime/core/prefs/internal/docfile"
)

const (
	// crosslangEnvSaves overrides how many successful saves the compare-and-swap scenario makes; the race detector makes 1000 slow on a loaded machine.
	crosslangEnvSaves     = "MSIME_PREFS_CROSSLANG_SAVES"
	crosslangDefaultSaves = 1000
	// 场景默认限制四分钟；慢机可通过环境变量调整，但最长仍为三十分钟。
	crosslangDeadline   = 4 * time.Minute
	crosslangEnvTimeout = "MSIME_PREFS_CROSSLANG_TIMEOUT"
	crosslangMaxTimeout = 30 * time.Minute
	// crosslangCallTimeout bounds one call into the bridge.
	crosslangCallTimeout = 2 * time.Minute
	// crosslangHold is how long the exclusion scenario holds the Go lock while a Rust save waits for it.
	crosslangHold = 750 * time.Millisecond
	// crosslangConflict is the Display of PreferencesError::Conflict (crates/client-core/src/preferences.rs:4322), the error a stale save_preferences answers.
	crosslangConflict = "preferences changed; reload before saving"
	// crosslangWritersPerSide is how many goroutines save, or capture, in each language at once.
	crosslangWritersPerSide = 2
)

// crosslangRust calls one export through the generic dispatcher (msime_client_call) and returns its envelope. Safe for concurrent use.
type crosslangRust interface {
	call(method string, params []byte) (crosslangEnvelope, error)
}

// crosslangEnvelope is a decoded envelope: {"ok":true,"value":...} or {"ok":false,"error":...}.
type crosslangEnvelope struct {
	OK    bool `json:"ok"`
	Value any  `json:"value"`
	Error any  `json:"error"`
}

// errorText is the envelope's error as text: the string an export reported, else the error member as JSON.
func (e crosslangEnvelope) errorText() string {
	if text, ok := e.Error.(string); ok {
		return text
	}
	encoded, _ := sjson.Marshal(e.Error)
	return string(encoded)
}

func crosslangDecodeEnvelope(data []byte) (crosslangEnvelope, error) {
	var envelope crosslangEnvelope
	if err := sjson.Unmarshal(data, &envelope); err != nil {
		return crosslangEnvelope{}, fmt.Errorf("envelope %.200q: %w", data, err)
	}
	return envelope, nil
}

// crosslangCall marshals params and calls method, failing on a transport error; the envelope may still be an error.
func crosslangCall(rust crosslangRust, method string, params any) (crosslangEnvelope, error) {
	encoded, err := sjson.Marshal(params)
	if err != nil {
		return crosslangEnvelope{}, err
	}
	envelope, err := rust.call(method, encoded)
	if err != nil {
		return crosslangEnvelope{}, fmt.Errorf("%s: %w", method, err)
	}
	return envelope, nil
}

// crosslangSaves is the number of successful saves the compare-and-swap scenario makes.
func crosslangSaves(t *testing.T) int {
	t.Helper()
	text := os.Getenv(crosslangEnvSaves)
	if text == "" {
		return crosslangDefaultSaves
	}
	saves, err := strconv.Atoi(text)
	if err != nil || saves < 10 {
		t.Fatalf("%s=%q: want a number of at least 10", crosslangEnvSaves, text)
	}
	return saves
}

// crosslangStateDirectory is a fresh private state directory without a preferences document.
func crosslangStateDirectory(t *testing.T) string {
	t.Helper()
	directory := filepath.Join(t.TempDir(), "state")
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	return directory
}

// 场景预算只影响死锁/饥饿的观察窗口，不改变成功保存次数、竞争条件或任何一致性断言。
func crosslangParseTimeout(text string) (time.Duration, error) {
	if text == "" {
		return crosslangDeadline, nil
	}
	duration, err := time.ParseDuration(text)
	if err != nil || duration <= 0 || duration > crosslangMaxTimeout {
		return 0, fmt.Errorf("%s=%q: want a positive duration no greater than %v", crosslangEnvTimeout, text, crosslangMaxTimeout)
	}
	return duration, nil
}

// 每个任务有独立 goroutine，首次失败取消其他任务；超出有界场景预算时打印所有栈，保留定位死锁与饥饿的证据。
func crosslangRunBounded(t *testing.T, what string, tasks ...func(ctx context.Context) error) {
	t.Helper()
	deadline, err := crosslangParseTimeout(os.Getenv(crosslangEnvTimeout))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	var wg sync.WaitGroup
	var failures sync.Map
	for index, task := range tasks {
		wg.Go(func() {
			if err := task(ctx); err != nil {
				failures.Store(index, err)
				cancel(err)
			}
		})
	}
	finished := make(chan struct{})
	go func() {
		wg.Wait()
		close(finished)
	}()
	select {
	case <-finished:
	case <-time.After(deadline):
		cancel(errors.New("deadline"))
		stacks := make([]byte, 1<<22)
		stacks = stacks[:runtime.Stack(stacks, true)]
		t.Fatalf("%s: not finished within %v, a deadlock or starvation; goroutines:\n%s", what, deadline, stacks)
	}
	for index := range tasks {
		if err, ok := failures.Load(index); ok {
			t.Errorf("%s: task %d: %v", what, index, err)
		}
	}
	if t.Failed() {
		t.FailNow()
	}
}

// ---- documents as each language reads them ----

// crosslangView is what the scenario looks at in a loaded document: its revision and the marker its last writer left in vim_mode_apps ("" for none).
type crosslangView struct {
	revision uint64
	marker   string
}

func crosslangMarker(apps []string) string {
	switch len(apps) {
	case 0:
		return ""
	case 1:
		return apps[0]
	}
	return fmt.Sprintf("<unexpected %q>", apps)
}

// crosslangGoLoad loads the document with core/prefs.
func crosslangGoLoad(store *prefs.PreferencesStore) (crosslangView, prefs.Preferences, error) {
	snapshot, err := store.Load()
	if err != nil {
		return crosslangView{}, prefs.Preferences{}, fmt.Errorf("go load: %w", err)
	}
	return crosslangView{revision: snapshot.Revision, marker: crosslangMarker(snapshot.Preferences.VimModeApps)}, snapshot.Preferences, nil
}

// crosslangRustLoad loads the document with Rust's load_preferences; the preferences come back as the serde_json::Value tree Rust answered, to be submitted again as they are.
func crosslangRustLoad(rust crosslangRust, directory string) (crosslangView, map[string]any, error) {
	envelope, err := crosslangCall(rust, "load_preferences", directory)
	if err != nil {
		return crosslangView{}, nil, err
	}
	if !envelope.OK {
		return crosslangView{}, nil, fmt.Errorf("rust load_preferences: %s", envelope.errorText())
	}
	snapshot, _ := envelope.Value.(map[string]any)
	revision, okRevision := snapshot["revision"].(uint64)
	preferences, okPreferences := snapshot["preferences"].(map[string]any)
	if !okRevision || !okPreferences {
		return crosslangView{}, nil, fmt.Errorf("rust load_preferences answered %v", envelope.Value)
	}
	var apps []string
	if listed, present := preferences["vim_mode_apps"]; present {
		items, ok := listed.([]any)
		if !ok {
			return crosslangView{}, nil, fmt.Errorf("rust load_preferences: vim_mode_apps is %v", listed)
		}
		for _, item := range items {
			text, ok := item.(string)
			if !ok {
				return crosslangView{}, nil, fmt.Errorf("rust load_preferences: vim_mode_apps holds %v", item)
			}
			apps = append(apps, text)
		}
	}
	return crosslangView{revision: revision, marker: crosslangMarker(apps)}, preferences, nil
}

// crosslangGoSave saves preferences with marker as the only vim mode app through core/prefs; conflict reports a stale expected revision.
func crosslangGoSave(store *prefs.PreferencesStore, expected uint64, preferences prefs.Preferences, marker string) (revision uint64, conflict bool, err error) {
	preferences.VimModeApps = []string{marker}
	saved, err := store.Save(expected, preferences)
	if prefs.PreferencesErrorKindOf(err) == prefs.PreferencesConflict {
		return 0, true, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("go save: %w", err)
	}
	return saved.Revision, false, nil
}

// crosslangRustSave is crosslangGoSave through Rust's save_preferences, submitting the tree crosslangRustLoad read.
func crosslangRustSave(rust crosslangRust, directory string, expected uint64, preferences map[string]any, marker string) (revision uint64, conflict bool, err error) {
	submitted := maps.Clone(preferences)
	submitted["vim_mode_apps"] = []any{marker}
	return crosslangRustSubmit(rust, directory, expected, submitted)
}

// crosslangRustSubmit calls save_preferences with submitted as the snapshot's preferences.
func crosslangRustSubmit(rust crosslangRust, directory string, expected uint64, submitted map[string]any) (revision uint64, conflict bool, err error) {
	envelope, err := crosslangCall(rust, "save_preferences", map[string]any{
		"directory":         directory,
		"expected_revision": expected,
		"snapshot":          map[string]any{"format_version": uint64(1), "revision": expected, "preferences": submitted},
	})
	if err != nil {
		return 0, false, err
	}
	if !envelope.OK {
		if envelope.errorText() == crosslangConflict {
			return 0, true, nil
		}
		return 0, false, fmt.Errorf("rust save_preferences: %s", envelope.errorText())
	}
	snapshot, _ := envelope.Value.(map[string]any)
	revision, ok := snapshot["revision"].(uint64)
	if !ok {
		return 0, false, fmt.Errorf("rust save_preferences answered %v", envelope.Value)
	}
	return revision, false, nil
}

// ---- interleaved compare-and-swap saves ----

// crosslangLedger is what the writers of the compare-and-swap scenario found out together.
type crosslangLedger struct {
	target    int64
	successes atomic.Int64

	mu sync.Mutex
	// saved is the marker each successful save wrote, by the revision the save answered.
	saved map[uint64]string
	// savedLang is the language of each successful save, by revision.
	savedLang map[uint64]string
	// loaded is the marker both languages read at a revision, for every revision both read alike.
	loaded map[uint64]string
	// counts are per language: "save", "conflict" and "split" (the two loads saw different revisions).
	counts  map[string]map[string]int
	changed chan struct{}
}

// waitForPeer 限制一方领先的成功次数，让调度速度不同的两种语言持续竞争，而不是由快的一方耗尽总次数。
func (l *crosslangLedger) waitForPeer(ctx context.Context, lang string) bool {
	other := "go"
	if lang == "go" {
		other = "rust"
	}
	for {
		l.mu.Lock()
		finished := l.successes.Load() >= l.target
		ready := l.counts[lang]["save"]-l.counts[other]["save"] < crosslangWritersPerSide
		changed := l.changed
		l.mu.Unlock()
		if finished {
			return false
		}
		if ready {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-changed:
		}
	}
}

func (l *crosslangLedger) count(lang, what string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.counts[lang][what]++
}

// observe records that both languages read view; a revision read with two different markers is a document that changed without a new revision.
func (l *crosslangLedger) observe(view crosslangView) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if marker, ok := l.loaded[view.revision]; ok && marker != view.marker {
		return fmt.Errorf("revision %d was read once with %q and once with %q", view.revision, marker, view.marker)
	}
	l.loaded[view.revision] = view.marker
	return nil
}

// record records a successful save; two saves answering the same revision mean one overwrote the other, a lost update.
func (l *crosslangLedger) record(lang string, revision uint64, marker string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if earlier, ok := l.saved[revision]; ok {
		return fmt.Errorf("lost update: revision %d was answered to %q (%s) and to %q (%s)", revision, earlier, l.savedLang[revision], marker, lang)
	}
	l.saved[revision] = marker
	l.savedLang[revision] = lang
	l.counts[lang]["save"]++
	l.successes.Add(1)
	close(l.changed)
	l.changed = make(chan struct{})
	return nil
}

// crosslangWriter is one goroutine hammering the document: load in both languages (in alternating order), then save in its own language at the revision both read, until the ledger has its saves. Each writer's loads never go back in revision and its saves answer strictly increasing revisions, each one above the revision it expected.
func crosslangWriter(ctx context.Context, rust crosslangRust, directory string, ledger *crosslangLedger, lang string, index int) error {
	store := prefs.NewPreferencesStore(directory)
	var lastLoaded, lastSaved uint64
	for iteration := 0; ledger.successes.Load() < ledger.target; iteration++ {
		if !ledger.waitForPeer(ctx, lang) {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return nil
		}
		var goView, rustView crosslangView
		var goPreferences prefs.Preferences
		var rustPreferences map[string]any
		var err error
		loadGo := func() error {
			goView, goPreferences, err = crosslangGoLoad(store)
			return err
		}
		loadRust := func() error {
			rustView, rustPreferences, err = crosslangRustLoad(rust, directory)
			return err
		}
		first, second := loadGo, loadRust
		if iteration%2 == 1 {
			first, second = loadRust, loadGo
		}
		if err := first(); err != nil {
			return err
		}
		if err := second(); err != nil {
			return err
		}
		for _, view := range []crosslangView{goView, rustView} {
			if view.revision < lastLoaded {
				return fmt.Errorf("%s%d read revision %d after %d", lang, index, view.revision, lastLoaded)
			}
		}
		lastLoaded = max(goView.revision, rustView.revision)
		if goView.revision != rustView.revision {
			ledger.count(lang, "split")
			continue
		}
		if goView.marker != rustView.marker {
			return fmt.Errorf("revision %d: go read %q, rust %q", goView.revision, goView.marker, rustView.marker)
		}
		if err := ledger.observe(goView); err != nil {
			return err
		}
		marker := fmt.Sprintf("crosslang.%s%d.%05d", lang, index, iteration)
		var revision uint64
		var conflict bool
		if lang == "go" {
			revision, conflict, err = crosslangGoSave(store, goView.revision, goPreferences, marker)
		} else {
			revision, conflict, err = crosslangRustSave(rust, directory, rustView.revision, rustPreferences, marker)
		}
		if err != nil {
			return err
		}
		if conflict {
			ledger.count(lang, "conflict")
			continue
		}
		if revision != goView.revision+1 || revision <= lastSaved {
			return fmt.Errorf("%s%d saved at revision %d, answered revision %d after its last save at %d", lang, index, goView.revision, revision, lastSaved)
		}
		lastSaved, lastLoaded = revision, revision
		if err := ledger.record(lang, revision, marker); err != nil {
			return err
		}
	}
	return nil
}

// crosslangCompareAndSwap runs crosslangWritersPerSide writers per language on one fresh directory until they made the saves together, then checks the ledger: the successful saves answered exactly the revisions 1 to the final one, one save each (no lost update); every document both languages read at a revision is the one the save of that revision wrote; every revision but the final one was read by both languages before the save that followed it, and the final one is read by both at the end, so every intermediate document loaded in both; and both languages saved, and lost compare-and-swaps, often enough to show they contended.
func crosslangCompareAndSwap(t *testing.T, rust crosslangRust) {
	saves := crosslangSaves(t)
	directory := crosslangStateDirectory(t)
	ledger := &crosslangLedger{
		target:    int64(saves),
		saved:     map[uint64]string{},
		savedLang: map[uint64]string{},
		loaded:    map[uint64]string{},
		counts:    map[string]map[string]int{"go": {}, "rust": {}},
		changed:   make(chan struct{}),
	}
	var tasks []func(context.Context) error
	for index := range crosslangWritersPerSide {
		for _, lang := range []string{"go", "rust"} {
			tasks = append(tasks, func(ctx context.Context) error {
				return crosslangWriter(ctx, rust, directory, ledger, lang, index)
			})
		}
	}
	started := time.Now()
	crosslangRunBounded(t, "compare-and-swap saves", tasks...)
	took := time.Since(started)

	goFinal, _, err := crosslangGoLoad(prefs.NewPreferencesStore(directory))
	if err != nil {
		t.Fatal(err)
	}
	rustFinal, _, err := crosslangRustLoad(rust, directory)
	if err != nil {
		t.Fatal(err)
	}
	if goFinal != rustFinal {
		t.Fatalf("at the end go reads %+v, rust %+v", goFinal, rustFinal)
	}
	if err := ledger.observe(goFinal); err != nil {
		t.Fatal(err)
	}
	final := goFinal.revision
	if final != uint64(len(ledger.saved)) || final < uint64(saves) {
		t.Errorf("final revision %d after %d successful saves (target %d)", final, len(ledger.saved), saves)
	}
	if ledger.loaded[0] != "" {
		t.Errorf("the missing document was read with marker %q", ledger.loaded[0])
	}
	for revision := uint64(1); revision <= final; revision++ {
		marker, ok := ledger.saved[revision]
		if !ok {
			t.Errorf("no successful save answered revision %d", revision)
			continue
		}
		if loaded, ok := ledger.loaded[revision]; !ok {
			t.Errorf("revision %d (written by %s) was never read by both languages", revision, ledger.savedLang[revision])
		} else if loaded != marker {
			t.Errorf("revision %d: %s saved %q, both languages read %q", revision, ledger.savedLang[revision], marker, loaded)
		}
	}
	if _, ok := ledger.loaded[0]; !ok {
		t.Error("the missing document (revision 0) was never read by both languages")
	}
	handovers := 0
	for revision := uint64(2); revision <= final; revision++ {
		if ledger.savedLang[revision] != ledger.savedLang[revision-1] {
			handovers++
		}
	}
	minimum := saves / 10
	for _, lang := range []string{"go", "rust"} {
		counts := ledger.counts[lang]
		if counts["save"] < minimum {
			t.Errorf("%s made %d of %d saves, want at least %d: the languages did not interleave", lang, counts["save"], final, minimum)
		}
		if counts["conflict"] == 0 {
			t.Errorf("%s never lost a compare-and-swap: no contention", lang)
		}
	}
	if handovers < minimum {
		t.Errorf("the writing language changed %d times in %d revisions, want at least %d", handovers, final, minimum)
	}
	t.Logf("%d saves in %v: go %v, rust %v, %d handovers between the languages", final, took.Round(time.Millisecond), ledger.counts["go"], ledger.counts["rust"], handovers)
}

// ---- mutual exclusion of the two locks ----

// crosslangExclusion holds the Go preferences lock (core/prefs/internal/docfile, the lock every Go read-modify-write takes) and checks that a Rust save started meanwhile neither returns nor touches the document until the lock is released, then saves at once.
func crosslangExclusion(t *testing.T, rust crosslangRust) {
	directory := crosslangStateDirectory(t)
	store := prefs.NewPreferencesStore(directory)
	if _, _, err := crosslangGoSave(store, 0, prefs.DefaultPreferences(), "crosslang.go.seed"); err != nil {
		t.Fatal(err)
	}
	view, preferences, err := crosslangRustLoad(rust, directory)
	if err != nil {
		t.Fatal(err)
	}
	if view.revision != 1 || view.marker != "crosslang.go.seed" {
		t.Fatalf("rust read %+v after the go seed", view)
	}
	document := docfile.New(directory)
	before, err := os.ReadFile(document.Path())
	if err != nil {
		t.Fatal(err)
	}

	guard, err := document.Lock()
	if err != nil {
		t.Fatal(err)
	}
	type outcome struct {
		revision uint64
		conflict bool
		err      error
	}
	done := make(chan outcome, 1)
	go func() {
		revision, conflict, err := crosslangRustSave(rust, directory, 1, preferences, "crosslang.rust.waited")
		done <- outcome{revision, conflict, err}
	}()
	select {
	case got := <-done:
		_ = guard.Release()
		t.Fatalf("rust saved while go held the preferences lock: %+v", got)
	case <-time.After(crosslangHold):
	}
	during, err := os.ReadFile(document.Path())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(before, during) {
		t.Error("the document changed while go held the preferences lock")
	}
	if err := guard.Release(); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-done:
		if got.err != nil || got.conflict || got.revision != 2 {
			t.Fatalf("rust save after the release: %+v", got)
		}
	case <-time.After(crosslangCallTimeout):
		t.Fatal("rust did not save after go released the preferences lock")
	}
	after, _, err := crosslangGoLoad(store)
	if err != nil {
		t.Fatal(err)
	}
	if after.revision != 2 || after.marker != "crosslang.rust.waited" {
		t.Errorf("go read %+v after the rust save", after)
	}
}

// ---- clipboard captures: the preferences lock, then the history's ----

// crosslangClipboardDirectory is a state directory whose preferences turn the history on at limit, saved by Go.
func crosslangClipboardDirectory(t *testing.T, limit uint) string {
	t.Helper()
	directory := crosslangStateDirectory(t)
	preferences := prefs.DefaultPreferences()
	preferences.ClipboardHistory = true
	preferences.ClipboardHistoryLimit = limit
	if _, err := prefs.NewPreferencesStore(directory).Save(0, preferences); err != nil {
		t.Fatal(err)
	}
	return directory
}

// crosslangCapture captures text in lang: Go's PreferencesStore.CaptureClipboardText or Rust's capture_clipboard_history.
func crosslangCapture(rust crosslangRust, directory, lang, text string) (bool, error) {
	if lang == "go" {
		captured, err := prefs.NewPreferencesStore(directory).CaptureClipboardText(text)
		if err != nil {
			return false, fmt.Errorf("go capture %q: %w", text, err)
		}
		return captured, nil
	}
	envelope, err := crosslangCall(rust, "capture_clipboard_history", map[string]string{"directory": directory, "text": text})
	if err != nil {
		return false, err
	}
	if !envelope.OK {
		return false, fmt.Errorf("rust capture %q: %s", text, envelope.errorText())
	}
	answer, _ := envelope.Value.(map[string]any)
	captured, ok := answer["captured"].(bool)
	if !ok {
		return false, fmt.Errorf("rust capture %q answered %v", text, envelope.Value)
	}
	return captured, nil
}

// crosslangHistoryTexts reads the history in both languages: Go's history.Store and Rust's load_clipboard_history must list the same texts.
func crosslangHistoryTexts(t *testing.T, rust crosslangRust, directory string) []string {
	t.Helper()
	snapshot, err := prefs.NewPreferencesStore(directory).Load()
	if err != nil {
		t.Fatalf("go reads the history preferences: %v", err)
	}
	store := history.OpenWithLimit(filepath.Join(directory, "clipboard_history.json"), int(snapshot.Preferences.ClipboardHistoryLimit))
	if err := store.Load(); err != nil {
		t.Fatalf("go reads the history: %v", err)
	}
	var goTexts []string
	for _, entry := range store.Entries() {
		goTexts = append(goTexts, entry.Text)
	}
	envelope, err := crosslangCall(rust, "load_clipboard_history", directory)
	if err != nil {
		t.Fatal(err)
	}
	if !envelope.OK {
		t.Fatalf("rust reads the history: %s", envelope.errorText())
	}
	answer, _ := envelope.Value.(map[string]any)
	entries, ok := answer["entries"].([]any)
	if !ok {
		t.Fatalf("rust load_clipboard_history answered %v", envelope.Value)
	}
	var rustTexts []string
	for _, entry := range entries {
		text, ok := entry.(string)
		if !ok {
			t.Fatalf("rust load_clipboard_history listed %v", entry)
		}
		rustTexts = append(rustTexts, text)
	}
	if !slices.Equal(goTexts, rustTexts) {
		t.Fatalf("go reads %d history entries, rust %d, and they differ", len(goTexts), len(rustTexts))
	}
	return goTexts
}

// 两种语言各由 crosslangWritersPerSide 条 goroutine 并发写入互不相同的合成文本，在配置的场景预算内完成；使用最大的历史容量，每次捕获都必须成功，最终两边读取的历史必须各含每条文本一次。
func crosslangClipboardCaptures(t *testing.T, rust crosslangRust) {
	const limit = 1000
	perWriter := min(crosslangSaves(t), limit) / (2 * crosslangWritersPerSide)
	directory := crosslangClipboardDirectory(t, limit)
	var tasks []func(context.Context) error
	var want []string
	for index := range crosslangWritersPerSide {
		for _, lang := range []string{"go", "rust"} {
			var texts []string
			for sequence := range perWriter {
				texts = append(texts, fmt.Sprintf("crosslang %s%d %04d", lang, index, sequence))
			}
			want = append(want, texts...)
			tasks = append(tasks, func(ctx context.Context) error {
				for _, text := range texts {
					if ctx.Err() != nil {
						return nil
					}
					captured, err := crosslangCapture(rust, directory, lang, text)
					if err != nil {
						return err
					}
					if !captured {
						return fmt.Errorf("%s did not record %q", lang, text)
					}
				}
				return nil
			})
		}
	}
	started := time.Now()
	crosslangRunBounded(t, "clipboard captures", tasks...)
	got := crosslangHistoryTexts(t, rust, directory)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		missing := 0
		for _, text := range want {
			if _, found := slices.BinarySearch(got, text); !found {
				missing++
			}
		}
		t.Errorf("the history holds %d entries, %d captured, %d of them missing", len(got), len(want), missing)
	}
	t.Logf("%d captures in %v", len(want), time.Since(started).Round(time.Millisecond))
}

// Go 与 Rust 各自捕获历史，同时第三条 goroutine 在两种语言之间交替执行 CAS 保存，反复关闭和开启历史；Rust 关闭时在两把锁内清理，Go 关闭后调用 ClearDisabledClipboardHistory。只有过时修订号的冲突允许失败，所有任务必须在配置的场景预算内完成，最终两边读取的历史必须相同。
func crosslangClipboardAgainstSaves(t *testing.T, rust crosslangRust) {
	// An even number of toggles ends with the history on, so the final read lists what both languages see.
	toggles := max(crosslangSaves(t)/10, 10)
	toggles += toggles % 2
	directory := crosslangClipboardDirectory(t, 50)
	var togglesDone atomic.Bool
	var captures [2]atomic.Int64
	capturer := func(slot int, lang string) func(context.Context) error {
		return func(ctx context.Context) error {
			for sequence := 0; !togglesDone.Load() && ctx.Err() == nil; sequence++ {
				if _, err := crosslangCapture(rust, directory, lang, fmt.Sprintf("crosslang %s %05d", lang, sequence)); err != nil {
					return err
				}
				captures[slot].Add(1)
			}
			return nil
		}
	}
	toggler := func(ctx context.Context) error {
		defer togglesDone.Store(true)
		store := prefs.NewPreferencesStore(directory)
		for toggle := 0; toggle < toggles && ctx.Err() == nil; {
			on := toggle%2 == 1
			if toggle%4 < 2 {
				snapshot, err := store.Load()
				if err != nil {
					return err
				}
				preferences := snapshot.Preferences
				preferences.ClipboardHistory = on
				saved, err := store.Save(snapshot.Revision, preferences)
				if prefs.PreferencesErrorKindOf(err) == prefs.PreferencesConflict {
					continue
				}
				if err != nil {
					return fmt.Errorf("go save: %w", err)
				}
				if !saved.Preferences.ClipboardHistory {
					if err := store.ClearDisabledClipboardHistory(); err != nil {
						return fmt.Errorf("go clear: %w", err)
					}
				}
			} else {
				view, preferences, err := crosslangRustLoad(rust, directory)
				if err != nil {
					return err
				}
				submitted := maps.Clone(preferences)
				submitted["clipboard_history"] = on
				if _, conflict, err := crosslangRustSubmit(rust, directory, view.revision, submitted); err != nil {
					return err
				} else if conflict {
					continue
				}
			}
			toggle++
		}
		return nil
	}
	started := time.Now()
	crosslangRunBounded(t, "clipboard captures against clearing saves", capturer(0, "go"), capturer(1, "rust"), toggler)
	crosslangHistoryTexts(t, rust, directory)
	t.Logf("%d toggles against %d go and %d rust captures in %v", toggles, captures[0].Load(), captures[1].Load(), time.Since(started).Round(time.Millisecond))
}
