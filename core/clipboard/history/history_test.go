package history

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"

	"msime/core/base/sjson"
)

// Ports of the tests in crates/client-core/src/clipboard.rs (mod tests and mod export_tests); each names the Rust test it ports. The Unix-only ones are in history_unix_test.go.

func historyTexts(store *Store) []string {
	texts := make([]string, 0, len(store.Entries()))
	for _, entry := range store.Entries() {
		texts = append(texts, entry.Text)
	}
	return texts
}

func historyExpectTexts(t *testing.T, store *Store, want ...string) {
	t.Helper()
	if got := historyTexts(store); !slices.Equal(got, want) {
		t.Fatalf("texts = %q, want %q", got, want)
	}
}

func historyOK(t *testing.T) func(bool, error) bool {
	return func(value bool, err error) bool {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
}

func historyOutcome(t *testing.T) func(ReplaceOutcome, error) ReplaceOutcome {
	return func(value ReplaceOutcome, err error) ReplaceOutcome {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
}

func historyRemoved(t *testing.T) func([]Entry, error) []Entry {
	return func(value []Entry, err error) []Entry {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
}

func historyWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func historyRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func historyMarshal(t *testing.T, value any) []byte {
	t.Helper()
	data, err := sjson.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func historySaved(t *testing.T, path string) []Entry {
	t.Helper()
	entries, err := decodeHistory(historyRead(t, path))
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func historyExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// stale_writers_preserve_new_records_and_do_not_resurrect_cleared_history
func TestClipboardHistoryStaleWritersPreserveNewRecordsAndDoNotResurrectClearedHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	first := Open(path)
	stale := Open(path)
	historyOK(t)(first.Push("synthetic first"))
	historyOK(t)(stale.Push("synthetic second"))
	historyExpectTexts(t, stale, "synthetic second", "synthetic first")
	if err := stale.Clear(); err != nil {
		t.Fatal(err)
	}
	historyOK(t)(first.Push("synthetic after clear"))
	historyExpectTexts(t, first, "synthetic after clear")
}

// removal_uses_latest_history_and_preserves_corrupt_files
func TestClipboardHistoryRemovalUsesLatestHistoryAndPreservesCorruptFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	first := Open(path)
	stale := Open(path)
	historyOK(t)(first.Push("synthetic first"))
	if err := stale.Load(); err != nil {
		t.Fatal(err)
	}
	historyOK(t)(first.Push("synthetic second"))
	if !historyOK(t)(stale.Remove("synthetic first")) {
		t.Fatal("remove reported nothing removed")
	}
	historyExpectTexts(t, stale, "synthetic second")
	if historyOK(t)(first.Remove("synthetic absent")) {
		t.Fatal("removing an absent text reported a removal")
	}
	historyExpectTexts(t, first, "synthetic second")
	historyWrite(t, path, []byte("broken synthetic document"))
	if _, err := first.Remove("synthetic second"); err == nil {
		t.Fatal("remove over a corrupt document succeeded")
	}
	if _, err := first.Push("synthetic rejected"); err == nil {
		t.Fatal("push over a corrupt document succeeded")
	}
	historyExpectTexts(t, first, "synthetic second")
	if got := string(historyRead(t, path)); got != "broken synthetic document" {
		t.Fatalf("corrupt document became %q", got)
	}
}

// batch_remove_and_restore_preserve_entry_metadata
func TestClipboardHistoryBatchRemoveAndRestorePreserveEntryMetadata(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	store := Open(path)
	historyOK(t)(store.Push("synthetic first"))
	historyOK(t)(store.Push("synthetic second"))
	historyOK(t)(store.SetPinned("synthetic first", true))
	before := slices.Clone(store.Entries())
	removed := historyRemoved(t)(store.RemoveMany([]string{"synthetic first", "synthetic second"}))
	if !reflect.DeepEqual(removed, before) {
		t.Fatalf("removed %+v, want %+v", removed, before)
	}
	if len(store.Entries()) != 0 {
		t.Fatalf("entries left: %+v", store.Entries())
	}
	if err := store.RestoreMany(removed); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(store.Entries(), before) {
		t.Fatalf("restored %+v, want %+v", store.Entries(), before)
	}
}

const (
	historyProcessPathEnv = "MSIME_TEST_CLIPBOARD_TRANSACTION_PATH"
	historyProcessIDEnv   = "MSIME_TEST_CLIPBOARD_TRANSACTION_ID"
)

// process_writer: run by TestClipboardHistoryIndependentProcessesPreserveAllUpdates in separate processes; without its variables it does nothing, as in Rust.
func TestClipboardHistoryProcessWriter(t *testing.T) {
	path := os.Getenv(historyProcessPathEnv)
	if path == "" {
		return
	}
	id := os.Getenv(historyProcessIDEnv)
	store := Open(path)
	for index := range 8 {
		historyOK(t)(store.Push(fmt.Sprintf("synthetic-%s-%d", id, index)))
	}
}

// independent_processes_preserve_all_updates
func TestClipboardHistoryIndependentProcessesPreserveAllUpdates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var children []*exec.Cmd
	for id := range 4 {
		child := exec.Command(executable, "-test.run", "^TestClipboardHistoryProcessWriter$")
		child.Env = append(os.Environ(), historyProcessPathEnv+"="+path, historyProcessIDEnv+"="+strconv.Itoa(id))
		if err := child.Start(); err != nil {
			t.Fatal(err)
		}
		children = append(children, child)
	}
	for _, child := range children {
		if err := child.Wait(); err != nil {
			t.Fatal(err)
		}
	}
	store := Open(path)
	if err := store.Load(); err != nil {
		t.Fatal(err)
	}
	if len(store.Entries()) != 32 {
		t.Fatalf("%d entries, want 32", len(store.Entries()))
	}
	for id := range 4 {
		for index := range 8 {
			expected := fmt.Sprintf("synthetic-%d-%d", id, index)
			if !slices.Contains(historyTexts(store), expected) {
				t.Fatalf("%s is missing", expected)
			}
		}
	}
}

// persists_deduplicates_and_clears
func TestClipboardHistoryPersistsDeduplicatesAndClears(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clipboard_history.json")
	store := Open(path)
	for _, text := range []string{"second", "first", "second"} {
		if !historyOK(t)(store.Push(text)) {
			t.Fatalf("push %q was refused", text)
		}
	}
	loaded := Open(path)
	if err := loaded.Load(); err != nil {
		t.Fatal(err)
	}
	historyExpectTexts(t, loaded, "second", "first")
	if err := loaded.Clear(); err != nil {
		t.Fatal(err)
	}
	if historyExists(path) {
		t.Fatal("clear left the history file")
	}
}

// loading_empty_history_does_not_reserve_entries
func TestClipboardHistoryLoadingEmptyHistoryDoesNotReserveEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clipboard_history.json")
	historyWrite(t, path, []byte("[]"))
	store := Open(path)
	if err := store.Load(); err != nil {
		t.Fatal(err)
	}
	if len(store.entries) != 0 || cap(store.entries) != 0 {
		t.Fatalf("len %d cap %d, want 0 and 0", len(store.entries), cap(store.entries))
	}
}

// preserves_multiline_and_control_text_and_rejects_nul
func TestClipboardHistoryPreservesMultilineAndControlTextAndRejectsNul(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clipboard_history.json")
	store := Open(path)
	if !historyOK(t)(store.Push("line\nfeed\tvalue")) {
		t.Fatal("multi-line text was refused")
	}
	if historyOK(t)(store.Push("line\x00feed")) {
		t.Fatal("text with NUL was accepted")
	}
	if !historyOK(t)(store.Push("bell\u0007form\u000Cdelete\u007Fnext\u0085")) {
		t.Fatal("control text was refused")
	}
	expected := []string{"bell\u0007form\u000Cdelete\u007Fnext\u0085", "line\nfeed\tvalue"}
	historyExpectTexts(t, store, expected...)
	loaded := Open(path)
	if err := loaded.Load(); err != nil {
		t.Fatal(err)
	}
	historyExpectTexts(t, loaded, expected...)
}

// load_is_bounded_and_preserves_state_on_corrupt_documents
func TestClipboardHistoryLoadIsBoundedAndPreservesStateOnCorruptDocuments(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	store := Open(path)
	historyOK(t)(store.Push("synthetic-kept"))
	historyWrite(t, path, []byte("invalid synthetic document"))
	if err := store.Load(); !errors.Is(err, ErrInvalidData) {
		t.Fatalf("load of a corrupt document = %v, want ErrInvalidData", err)
	}
	historyExpectTexts(t, store, "synthetic-kept")
	if err := os.Truncate(path, int64(maxHistoryBytes+1)); err != nil {
		t.Fatal(err)
	}
	if err := store.Load(); !errors.Is(err, ErrInvalidData) {
		t.Fatalf("load of an oversized document = %v, want ErrInvalidData", err)
	}
	historyExpectTexts(t, store, "synthetic-kept")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := store.Load(); err != nil {
		t.Fatal(err)
	}
	if len(store.Entries()) != 0 {
		t.Fatalf("entries after the file went: %+v", store.Entries())
	}
}

// load_deduplicates_before_applying_entry_limit
func TestClipboardHistoryLoadDeduplicatesBeforeApplyingEntryLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	var values []string
	for range 205 {
		values = append(values, "synthetic-first")
	}
	for index := range 250 {
		values = append(values, fmt.Sprintf("synthetic-%d", index))
	}
	historyWrite(t, path, historyMarshal(t, values))
	store := OpenWithLimit(path, 200)
	if err := store.Load(); err != nil {
		t.Fatal(err)
	}
	if len(store.Entries()) != 200 || cap(store.entries) != 200 {
		t.Fatalf("len %d cap %d, want 200 and 200", len(store.Entries()), cap(store.entries))
	}
	if store.Entries()[0].Text != "synthetic-first" || store.Entries()[199].Text != "synthetic-198" {
		t.Fatalf("first %q last %q", store.Entries()[0].Text, store.Entries()[199].Text)
	}
}

// configurable_limit_keeps_pinned_entries_when_reducing_history
func TestClipboardHistoryConfigurableLimitKeepsPinnedEntriesWhenReducingHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	wide := OpenWithLimit(path, 100)
	for index := range 100 {
		historyOK(t)(wide.Push(fmt.Sprintf("synthetic-%d", index)))
	}
	historyOK(t)(wide.SetPinned("synthetic-0", true))
	narrow := OpenWithLimit(path, 50)
	if err := narrow.Load(); err != nil {
		t.Fatal(err)
	}
	if len(narrow.Entries()) != 50 {
		t.Fatalf("%d entries, want 50", len(narrow.Entries()))
	}
	if !slices.Contains(historyTexts(narrow), "synthetic-0") {
		t.Fatal("the pinned entry was dropped")
	}
	if narrow.Limit() != 50 {
		t.Fatalf("limit %d", narrow.Limit())
	}
	if limit := OpenWithLimit(path, 75).Limit(); limit != 50 {
		t.Fatalf("limit 75 became %d, want 50", limit)
	}
}

// load_rejects_an_unbounded_number_of_entries
func TestClipboardHistoryLoadRejectsAnUnboundedNumberOfEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	values := make([]string, 0, maxInputEntries+1)
	for index := 0; index <= maxInputEntries; index++ {
		values = append(values, fmt.Sprintf("synthetic-%d", index))
	}
	historyWrite(t, path, historyMarshal(t, values))
	store := Open(path)
	if err := store.Load(); !errors.Is(err, ErrInvalidData) {
		t.Fatalf("load = %v, want ErrInvalidData", err)
	}
}

// desktop_whitespace_only_text_survives_reload
func TestClipboardHistoryDesktopWhitespaceOnlyTextSurvivesReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	writer := Open(path)
	if !historyOK(t)(writer.Push(" \n\t")) {
		t.Fatal("desktop whitespace was refused")
	}
	store := Open(path)
	if err := store.Load(); err != nil {
		t.Fatal(err)
	}
	historyExpectTexts(t, store, " \n\t")
	if historyOK(t)(store.PushMobile(" \n\t")) {
		t.Fatal("mobile whitespace was accepted")
	}
}

// failed_save_and_clear_keep_in_memory_history
func TestClipboardHistoryFailedSaveAndClearKeepInMemoryHistory(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "history.json")
	backup := filepath.Join(directory, "backup.json")
	store := Open(path)
	historyOK(t)(store.Push("synthetic-kept"))
	if err := os.Rename(path, backup); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Push("synthetic-rejected"); err == nil {
		t.Fatal("push over a directory succeeded")
	}
	historyExpectTexts(t, store, "synthetic-kept")
	if err := store.Clear(); err == nil {
		t.Fatal("clear of a directory succeeded")
	}
	historyExpectTexts(t, store, "synthetic-kept")
	saved := historySaved(t, backup)
	if len(saved) != 1 || saved[0].Text != "synthetic-kept" {
		t.Fatalf("backup holds %+v", saved)
	}
	// Backup, failed destination directory and persistent writer-lock sidecar.
	names, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 3 {
		t.Fatalf("directory holds %d entries, want 3", len(names))
	}
}

func historyFixture() []Entry {
	return []Entry{
		{Text: "synthetic older", TimestampMs: 10},
		{Text: "synthetic pinned", TimestampMs: 1, Pinned: true},
		{Text: "synthetic newer", TimestampMs: 20},
	}
}

// structured_history_sorts_pins_and_updates_duplicate_timestamps
func TestClipboardHistoryStructuredHistorySortsPinsAndUpdatesDuplicateTimestamps(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	historyWrite(t, path, historyMarshal(t, historyFixture()))
	store := Open(path)
	if err := store.Load(); err != nil {
		t.Fatal(err)
	}
	historyExpectTexts(t, store, "synthetic pinned", "synthetic newer", "synthetic older")
	if !historyOK(t)(store.Push("synthetic older")) {
		t.Fatal("push refused")
	}
	historyExpectTexts(t, store, "synthetic pinned", "synthetic older", "synthetic newer")
	historyOK(t)(store.SetPinned("synthetic newer", true))
	historyExpectTexts(t, store, "synthetic newer", "synthetic pinned", "synthetic older")
	historyOK(t)(store.SetPinned("synthetic newer", false))
	historyExpectTexts(t, store, "synthetic pinned", "synthetic older", "synthetic newer")
	encoded := string(historyMarshal(t, store.Entries()))
	if !strings.HasPrefix(encoded, `[{"text":"synthetic pinned","timestampMs":1,"pinned":true},`) {
		t.Fatalf("encoded %s", encoded)
	}
	if strings.Contains(encoded, "timestamp_ms") {
		t.Fatalf("encoded with a snake_case name: %s", encoded)
	}
}

// full_pinned_history_rejects_new_text_and_evicts_oldest_unpinned
func TestClipboardHistoryFullPinnedHistoryRejectsNewTextAndEvictsOldestUnpinned(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	var pinned []Entry
	for index := range 200 {
		pinned = append(pinned, Entry{Text: fmt.Sprintf("synthetic pinned %d", index), TimestampMs: uint64(index), Pinned: true})
	}
	historyWrite(t, path, historyMarshal(t, pinned))
	store := OpenWithLimit(path, 200)
	if historyOK(t)(store.Push("synthetic rejected")) {
		t.Fatal("a full pinned history accepted new text")
	}
	if len(store.Entries()) != 200 {
		t.Fatalf("%d entries", len(store.Entries()))
	}
	if strings.Contains(string(historyRead(t, path)), "synthetic rejected") {
		t.Fatal("the refused text was written")
	}
	if !historyOK(t)(store.SetPinned("synthetic pinned 0", false)) {
		t.Fatal("unpin found nothing")
	}
	if !historyOK(t)(store.Push("synthetic accepted")) {
		t.Fatal("push refused after unpinning")
	}
	if len(store.Entries()) != 200 {
		t.Fatalf("%d entries", len(store.Entries()))
	}
	if last := store.Entries()[len(store.Entries())-1].Text; last != "synthetic accepted" {
		t.Fatalf("last entry %q", last)
	}
	if slices.Contains(historyTexts(store), "synthetic pinned 0") {
		t.Fatal("the oldest unpinned entry was kept")
	}
}

// legacy_strings_load_without_rewrite_and_upgrade_on_mutation
func TestClipboardHistoryLegacyStringsLoadWithoutRewriteAndUpgradeOnMutation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	fixture := []byte(`["synthetic newest","synthetic older"]`)
	historyWrite(t, path, fixture)
	store := Open(path)
	if err := store.Load(); err != nil {
		t.Fatal(err)
	}
	historyExpectTexts(t, store, "synthetic newest", "synthetic older")
	if got := historyRead(t, path); string(got) != string(fixture) {
		t.Fatalf("load rewrote the file: %s", got)
	}
	if !historyOK(t)(store.SetPinned("synthetic older", true)) {
		t.Fatal("pin found nothing")
	}
	upgraded := historySaved(t, path)
	if upgraded[0].Text != "synthetic older" || !upgraded[0].Pinned {
		t.Fatalf("upgraded %+v", upgraded)
	}
	// The upgraded file is the structured form.
	var structured []storedEntry
	if err := sjson.Unmarshal(historyRead(t, path), &structured); err != nil || structured[0].TimestampMs == nil {
		t.Fatalf("upgraded file is not structured: %v", err)
	}
}

func historyReplaceFixture(t *testing.T, path string) {
	t.Helper()
	historyWrite(t, path, historyMarshal(t, historyFixture()))
}

// replace_keeps_position_timestamp_and_pin
func TestClipboardHistoryReplaceKeepsPositionTimestampAndPin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	historyReplaceFixture(t, path)
	store := Open(path)
	if outcome := historyOutcome(t)(store.Replace("synthetic older", "synthetic older, trimmed")); outcome != Replaced {
		t.Fatalf("outcome %v", outcome)
	}
	historyExpectTexts(t, store, "synthetic pinned", "synthetic newer", "synthetic older, trimmed")
	if edited := store.Entries()[2]; edited.TimestampMs != 10 || edited.Pinned {
		t.Fatalf("edited %+v", edited)
	}
	if outcome := historyOutcome(t)(store.Replace("synthetic pinned", "synthetic pinned, edited")); outcome != Replaced {
		t.Fatalf("outcome %v", outcome)
	}
	if pinned := store.Entries()[0]; pinned.Text != "synthetic pinned, edited" || !pinned.Pinned || pinned.TimestampMs != 1 {
		t.Fatalf("pinned %+v", pinned)
	}
	// The change is on disk; another host reloading reads the same.
	reloaded := Open(path)
	if err := reloaded.Load(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(reloaded.Entries(), store.Entries()) || !reflect.DeepEqual(historySaved(t, path), store.Entries()) {
		t.Fatalf("reloaded %+v, store %+v", reloaded.Entries(), store.Entries())
	}
}

// replace_with_existing_text_merges_into_the_edited_position
func TestClipboardHistoryReplaceWithExistingTextMergesIntoTheEditedPosition(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	historyReplaceFixture(t, path)
	store := Open(path)
	// The pinned entry takes another entry's text: one entry, still pinned, at its place.
	if outcome := historyOutcome(t)(store.Replace("synthetic pinned", "synthetic newer")); outcome != Merged {
		t.Fatalf("outcome %v", outcome)
	}
	historyExpectTexts(t, store, "synthetic newer", "synthetic older")
	if first := store.Entries()[0]; !first.Pinned || first.TimestampMs != 1 {
		t.Fatalf("merged %+v", first)
	}
	if !reflect.DeepEqual(historySaved(t, path), store.Entries()) {
		t.Fatal("disk and store differ")
	}

	// An unpinned entry takes the pinned entry's text: the merged entry inherits the pin.
	historyReplaceFixture(t, path)
	if outcome := historyOutcome(t)(store.Replace("synthetic older", "synthetic pinned")); outcome != Merged {
		t.Fatalf("outcome %v", outcome)
	}
	historyExpectTexts(t, store, "synthetic pinned", "synthetic newer")
	if first := store.Entries()[0]; !first.Pinned || first.TimestampMs != 10 {
		t.Fatalf("merged %+v", first)
	}
	if store.Entries()[1].Pinned {
		t.Fatal("the other entry became pinned")
	}
	if !reflect.DeepEqual(historySaved(t, path), store.Entries()) {
		t.Fatal("disk and store differ")
	}
}

// replace_leaves_history_untouched_when_nothing_changes
func TestClipboardHistoryReplaceLeavesHistoryUntouchedWhenNothingChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	historyReplaceFixture(t, path)
	original := historyRead(t, path)
	store := Open(path)
	// The old entry is gone (another host removed it or cleared the history).
	if outcome := historyOutcome(t)(store.Replace("synthetic absent", "synthetic replacement")); outcome != NotFound {
		t.Fatalf("outcome %v", outcome)
	}
	historyExpectTexts(t, store, "synthetic pinned", "synthetic newer", "synthetic older")
	if outcome := historyOutcome(t)(store.Replace("synthetic newer", "synthetic newer")); outcome != Unchanged {
		t.Fatalf("outcome %v", outcome)
	}
	// Unacceptable new text: blank, with NUL, over the character or byte limit.
	for _, invalid := range []string{" \n\t", "", "synthetic\x00nul", strings.Repeat("家", MaxMobileTextCharacters+1), strings.Repeat("😀", MaxMobileTextBytes/4+1)} {
		if outcome := historyOutcome(t)(store.Replace("synthetic newer", invalid)); outcome != Invalid {
			t.Fatalf("outcome %v for %.20q", outcome, invalid)
		}
	}
	if got := historyRead(t, path); string(got) != string(original) {
		t.Fatal("the history file changed")
	}
}

// replace_after_clear_reports_missing_without_creating_history
func TestClipboardHistoryReplaceAfterClearReportsMissingWithoutCreatingHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	// Nothing was ever recorded: no file.
	fresh := Open(path)
	if outcome := historyOutcome(t)(fresh.Replace("synthetic absent", "synthetic replacement")); outcome != NotFound {
		t.Fatalf("outcome %v", outcome)
	}
	if historyExists(path) || len(fresh.Entries()) != 0 {
		t.Fatal("replace created history")
	}

	// The user cleared the history after the editor opened: a host holding the old copy only learns the entry is gone, and does not write the history back.
	historyReplaceFixture(t, path)
	stale := Open(path)
	if err := stale.Load(); err != nil {
		t.Fatal(err)
	}
	if err := Open(path).Clear(); err != nil {
		t.Fatal(err)
	}
	if historyExists(path) {
		t.Fatal("clear left the file")
	}
	if outcome := historyOutcome(t)(stale.Replace("synthetic older", "synthetic older, edited")); outcome != NotFound {
		t.Fatalf("outcome %v", outcome)
	}
	if historyExists(path) || len(stale.Entries()) != 0 {
		t.Fatal("replace wrote the cleared history back")
	}
}

// replace_upgrades_legacy_string_history
func TestClipboardHistoryReplaceUpgradesLegacyStringHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	historyWrite(t, path, []byte(`["synthetic newest","synthetic older"]`))
	store := Open(path)
	if outcome := historyOutcome(t)(store.Replace("synthetic older", "synthetic older, edited")); outcome != Replaced {
		t.Fatalf("outcome %v", outcome)
	}
	historyExpectTexts(t, store, "synthetic newest", "synthetic older, edited")
	if !reflect.DeepEqual(historySaved(t, path), store.Entries()) {
		t.Fatal("disk and store differ")
	}
}

// replace_uses_latest_history_and_preserves_corrupt_files
func TestClipboardHistoryReplaceUsesLatestHistoryAndPreservesCorruptFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	first := Open(path)
	stale := Open(path)
	historyOK(t)(first.Push("synthetic first"))
	if err := stale.Load(); err != nil {
		t.Fatal(err)
	}
	historyOK(t)(first.Push("synthetic second"))
	// A stale copy does not lose the entry another host just recorded.
	if outcome := historyOutcome(t)(stale.Replace("synthetic first", "synthetic first, edited")); outcome != Replaced {
		t.Fatalf("outcome %v", outcome)
	}
	historyExpectTexts(t, stale, "synthetic second", "synthetic first, edited")
	// An entry another host removed is answered from the latest history.
	if !historyOK(t)(first.Remove("synthetic second")) {
		t.Fatal("remove found nothing")
	}
	if outcome := historyOutcome(t)(stale.Replace("synthetic second", "synthetic resurrected")); outcome != NotFound {
		t.Fatalf("outcome %v", outcome)
	}
	historyExpectTexts(t, stale, "synthetic first, edited")

	historyWrite(t, path, []byte("broken synthetic document"))
	if _, err := stale.Replace("synthetic first, edited", "synthetic rejected"); err == nil {
		t.Fatal("replace over a corrupt document succeeded")
	}
	historyExpectTexts(t, stale, "synthetic first, edited")
	if got := string(historyRead(t, path)); got != "broken synthetic document" {
		t.Fatalf("corrupt document became %q", got)
	}
}

// mobile_capture_preserves_text_within_apple_character_and_byte_limits
func TestClipboardHistoryMobileCapturePreservesTextWithinAppleCharacterAndByteLimits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	store := Open(path)
	text := strings.Repeat("家", 4_001)
	if !historyOK(t)(store.PushMobile(text)) || store.Entries()[0].Text != text {
		t.Fatal("mobile text was refused or changed")
	}
	family := "👩‍👩‍👧‍👦"
	byteBoundary := strings.Repeat(family, MaxMobileTextBytes/len(family))
	if !MobileTextIsValid(byteBoundary) {
		t.Fatal("text at the byte limit is invalid")
	}
	if MobileTextIsValid(byteBoundary + family) {
		t.Fatal("text over the byte limit is valid")
	}
	if historyOK(t)(store.PushMobile(" \n\t")) {
		t.Fatal("blank mobile text was accepted")
	}
	if historyOK(t)(store.PushMobile(strings.Repeat("家", MaxMobileTextCharacters+1))) {
		t.Fatal("text over the character limit was accepted")
	}
	if historyOK(t)(store.PushMobile(strings.Repeat("😀", MaxMobileTextBytes/4+1))) {
		t.Fatal("text over the byte limit was accepted")
	}

	desktop := Open(path)
	if !historyOK(t)(desktop.Push(strings.Repeat("家", 4_001))) {
		t.Fatal("desktop push refused")
	}
	index := slices.IndexFunc(desktop.Entries(), func(entry Entry) bool { return entry.Text != text })
	if index < 0 {
		t.Fatal("the desktop entry is missing")
	}
	if units := len(utf16.Encode([]rune(desktop.Entries()[index].Text))); units != MaxTextUTF16Units {
		t.Fatalf("desktop entry has %d UTF-16 units, want %d", units, MaxTextUTF16Units)
	}
}

// export_tests::export_preserves_long_unicode_text_order_and_history
func TestClipboardHistoryExportPreservesLongUnicodeTextOrderAndHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	store := Open(path)
	long := fmt.Sprintf("  合成😀\r\n%s\n尾行  ", strings.Repeat("家", 5_000))
	historyOK(t)(store.PushMobile(long))
	historyOK(t)(store.PushMobile("合成新记录"))
	historyOK(t)(store.SetPinned(long, true))
	before := historyRead(t, path)
	text := store.ExportText()
	if !strings.Contains(text, "共 2 条") {
		t.Fatalf("export header: %.40q", text)
	}
	if !strings.Contains(text, "1 · 已置顶 ==========\n"+long+"\n") {
		t.Fatal("the pinned long entry is not exported first and whole")
	}
	if strings.Index(text, long) >= strings.Index(text, "合成新记录") {
		t.Fatal("export order differs from the history order")
	}
	if got := historyRead(t, path); string(got) != string(before) {
		t.Fatal("export changed the history file")
	}
	if err := store.Clear(); err != nil {
		t.Fatal(err)
	}
	if got := store.ExportText(); got != "水杉剪贴板历史，共 0 条\n" {
		t.Fatalf("empty export %q", got)
	}
	if historyExists(path) {
		t.Fatal("clear left the file")
	}
}
