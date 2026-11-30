package runtimeopts

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"msime/core/base/sjson"
	"msime/core/clipboard/history"
	"msime/core/prefs"
	"msime/core/skin/catalog"
	"msime/core/theme"
)

// The tests of crates/client-services/src/linux_runtime_options.rs (:184-526). The scan stays Rust in P2, so where a Rust test scans the skins it wrote, these build the catalog that scan lists for the same manifests (runtimeoptsTestSummary); the bridge test (bridge_test.go) checks the real scan and the bytes against Rust.

// runtimeoptsTestSummary is what scan lists for write_skin's manifest (:191-199): schema 1, base paper, both layouts and modes, min_width_dip 10, no decoration, and the given colours as the manifest wrote them.
func runtimeoptsTestSummary(id, name string, light, dark catalog.CandidatePalette) catalog.SkinSummary {
	return catalog.SkinSummary{
		SchemaVersion:            1,
		ID:                       id,
		Name:                     name,
		Version:                  "1.0",
		Base:                     theme.Paper,
		Layouts:                  []string{"vertical", "horizontal"},
		Themes:                   []string{"light", "dark"},
		MinWidthDip:              10,
		DecorationAlign:          catalog.DecorationAlignRight,
		DecorationMotion:         catalog.DecorationMotionNone,
		DecorationMotionPeriodMs: 3000,
		Candidate:                catalog.CandidateColors{Light: light, Dark: dark},
		Animation: catalog.SkinAnimation{
			Enter:     catalog.SkinAnimationNone,
			Exit:      catalog.SkinAnimationNone,
			Selection: catalog.SkinAnimationNone,
		},
	}
}

// runtimeoptsTestSkin is write_skin of linux_runtime_options.rs (:191-199).
func runtimeoptsTestSkin(id, name string) catalog.SkinSummary {
	return runtimeoptsTestSummary(id, name,
		catalog.CandidatePalette{Surface: new("#fff0f5"), Selected: new("#ff69b4"), Text: new("#301020")},
		catalog.CandidatePalette{Surface: new("#301020"), Text: new("#ffe4e1"), Border: new("#ff000080")},
	)
}

// runtimeoptsTestCatalog lists packages in scan's order, by folder name.
func runtimeoptsTestCatalog(packages ...catalog.SkinSummary) *catalog.SkinCatalog {
	return &catalog.SkinCatalog{Packages: packages, Issues: []catalog.SkinIssue{}}
}

// runtimeoptsTestPhoto is screen_keyboard_photo (:201-206): about 440 KiB once decoded, a PNG signature followed by zeros, which the preference validation accepts as a screen-keyboard photo.
func runtimeoptsTestPhoto(t *testing.T) string {
	photo := "iVBORw0KGgoA" + strings.Repeat("AAAA", 149_997)
	if len(photo) != 600_000 {
		t.Fatal(len(photo))
	}
	return photo
}

// runtimeoptsTestFixture is fixture (:208-221): runtime-options.json with the default preferences beside a skins directory of three packages.
func runtimeoptsTestFixture(t *testing.T, directory string) (string, *Catalog) {
	path := filepath.Join(directory, "runtime-options.json")
	skins := filepath.Join(directory, "skins")
	document := map[string]any{"api_version": 1, "resources": "/resources", "preferences": prefs.DefaultPreferences()}
	data, err := sjson.MarshalPretty(document)
	if err != nil {
		t.Fatal(err)
	}
	runtimeoptsTestWrite(t, path, data)
	// scan lists folders by name.
	return path, &Catalog{Root: skins, Skins: runtimeoptsTestCatalog(runtimeoptsTestSkin("bamboo", "竹"), runtimeoptsTestSkin("sakura", "樱花"), runtimeoptsTestSkin("sumi", "墨"))}
}

func runtimeoptsTestWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func runtimeoptsTestRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// runtimeoptsTestValue decodes JSON as serde_json::from_slice::<Value> does.
func runtimeoptsTestValue(t *testing.T, data []byte) any {
	t.Helper()
	var value any
	if err := sjson.Unmarshal(data, &value); err != nil {
		t.Fatalf("%v: %s", err, data)
	}
	return value
}

// runtimeoptsTestReadBack is read_back (:223-225).
func runtimeoptsTestReadBack(t *testing.T, path string) map[string]any {
	t.Helper()
	return runtimeoptsTestValue(t, runtimeoptsTestRead(t, path)).(map[string]any)
}

// runtimeoptsTestAt is Value::pointer over object members.
func runtimeoptsTestAt(value any, keys ...string) any {
	for _, key := range keys {
		value = member(value, key)
	}
	return value
}

func runtimeoptsTestEqual(t *testing.T, got, want any, what string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		g, _ := sjson.Marshal(got)
		w, _ := sjson.Marshal(want)
		t.Fatalf("%s:\n got %s\nwant %s", what, g, w)
	}
}

func runtimeoptsTestSync(t *testing.T, path string, skins *Catalog, preferences prefs.Preferences) map[string]any {
	t.Helper()
	written, err := Sync(path, skins, preferences)
	if err != nil {
		t.Fatal(err)
	}
	return written
}

func TestRuntimeOptionsSyncReplacesThePreferencesAndKeepsTheRest(t *testing.T) {
	// 对照 Rust：linux_runtime_options.rs::linux_runtime_options_sync_replaces_the_preferences_and_keeps_the_rest
	path := filepath.Join(t.TempDir(), "runtime-options.json")
	runtimeoptsTestWrite(t, path, []byte(`{"api_version":1,"resources":"/resources","preferences":{"candidate_page_size":5}}`))
	preferences := prefs.DefaultPreferences()
	preferences.CandidatePageSize = 9
	written := runtimeoptsTestSync(t, path, nil, preferences)
	updated := runtimeoptsTestReadBack(t, path)
	runtimeoptsTestEqual(t, updated, written, "written")
	runtimeoptsTestEqual(t, runtimeoptsTestAt(updated, "preferences", "candidate_page_size"), uint64(9), "candidate_page_size")
	runtimeoptsTestEqual(t, updated["resources"], "/resources", "resources")
	if _, has := updated[catalogKey]; has {
		t.Fatal("a sync without a skins directory published a catalog")
	}
}

func TestRuntimeOptionsSyncPublishesTheInstalledSkinCatalogAndARescanRepublishesIt(t *testing.T) {
	// 对照 Rust：linux_runtime_options.rs::linux_runtime_options_sync_publishes_the_installed_skin_catalog_and_a_rescan_republishes_it
	directory := t.TempDir()
	path := filepath.Join(directory, "runtime-options.json")
	skins := filepath.Join(directory, "skins")
	runtimeoptsTestWrite(t, path, []byte(`{"api_version":1,"resources":"/resources","preferences":{}}`))
	runtimeoptsTestSync(t, path, &Catalog{Root: skins, Skins: runtimeoptsTestCatalog(runtimeoptsTestSkin("sakura", "樱花"))}, prefs.DefaultPreferences())
	updated := runtimeoptsTestReadBack(t, path)
	// The shape CandidateSkinCatalog.h and CandidateColors.h read: the manifest name under the key title, and the colours per theme.
	runtimeoptsTestEqual(t, updated[catalogKey], runtimeoptsTestValue(t, []byte(`{"packages": [{
		"id": "sakura",
		"title": "樱花",
		"base": "paper",
		"layouts": ["vertical", "horizontal"],
		"candidate": {
			"light": {"surface": "#FFF0F5", "selected": "#FF69B4", "text": "#301020"},
			"dark": {"surface": "#301020", "text": "#FFE4E1", "border": "#FF000080"}
		}
	}]}`)), "catalog")
	runtimeoptsTestEqual(t, updated["resources"], "/resources", "resources")

	// A rescan after the user removes the package publishes the smaller list without a save.
	rescanned, err := PublishSkinCatalog(path, skins, runtimeoptsTestCatalog())
	if err != nil || rescanned == nil {
		t.Fatal(rescanned, err)
	}
	runtimeoptsTestEqual(t, runtimeoptsTestReadBack(t, path), rescanned, "rescanned")
	runtimeoptsTestEqual(t, rescanned[catalogKey], map[string]any{"packages": []any{}}, "empty catalog")
	runtimeoptsTestEqual(t, rescanned["preferences"], updated["preferences"], "preferences")

	// An unchanged rescan leaves the file alone, so the hosts watching it do not reload.
	written := runtimeoptsTestRead(t, path)
	old := time.Unix(1_000_000_000, 0)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := PublishSkinCatalog(path, skins, runtimeoptsTestCatalog()); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(runtimeoptsTestRead(t, path), written) {
		t.Fatal("an unchanged rescan rewrote the document")
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(old) {
		t.Fatalf("an unchanged rescan touched the document: %v", info.ModTime())
	}

	// Before setup there is no document to publish into, and that is not a failure.
	for _, absent := range []string{filepath.Join(directory, "absent.json"), filepath.Join(directory, "absent", "runtime-options.json")} {
		document, err := PublishSkinCatalog(absent, skins, &catalog.SkinCatalog{})
		if err != nil || document != nil {
			t.Fatalf("%s: %v %v", absent, document, err)
		}
	}
}

func TestRuntimeOptionsSyncKeepsTheScreenKeyboardPhotoOutOfTheHostCopy(t *testing.T) {
	// 对照 Rust：linux_runtime_options.rs::linux_runtime_options_sync_keeps_the_screen_keyboard_photo_out_of_the_host_copy
	path, skins := runtimeoptsTestFixture(t, t.TempDir())
	preferences := prefs.DefaultPreferences()
	preferences.CandidatePageSize = 9
	design := prefs.DefaultTouchKeyboardSkinDesign()
	design.Photo = new(runtimeoptsTestPhoto(t))
	design.PhotoShade = new(0.5)
	preferences.CustomTheme.Keyboard = &design
	runtimeoptsTestSync(t, path, skins, preferences)

	data := runtimeoptsTestRead(t, path)
	if len(data) > Limit {
		t.Fatal(len(data))
	}
	updated := runtimeoptsTestValue(t, data)
	runtimeoptsTestEqual(t, runtimeoptsTestAt(updated, "preferences", "candidate_page_size"), uint64(9), "candidate_page_size")
	keyboard, ok := runtimeoptsTestAt(updated, "preferences", "custom_theme", "keyboard").(map[string]any)
	if !ok {
		t.Fatal("no keyboard design in the host copy")
	}
	if _, has := keyboard["photo"]; has {
		t.Fatal("the host copy carries the photo")
	}
	runtimeoptsTestEqual(t, keyboard["photoShade"], 0.5, "photoShade")
	if packages := runtimeoptsTestAt(updated, catalogKey, "packages").([]any); len(packages) != 3 {
		t.Fatal(len(packages))
	}
	// The host copy is still a whole Preferences document to the Host API, which reads the missing photo as none.
	hostData, err := sjson.Marshal(runtimeoptsTestAt(updated, "preferences"))
	if err != nil {
		t.Fatal(err)
	}
	var host prefs.Preferences
	if err := sjson.Unmarshal(hostData, &host); err != nil {
		t.Fatal(err)
	}
	if host.CustomTheme.Keyboard != nil && host.CustomTheme.Keyboard.Photo != nil {
		t.Fatalf("%+v", host.CustomTheme.Keyboard)
	}
}

func TestRuntimeOptionsTheHostsCouldNotReadAreRefusedAndTheOldFileKept(t *testing.T) {
	// 对照 Rust：linux_runtime_options.rs::linux_runtime_options_the_hosts_could_not_read_are_refused_and_the_old_file_kept
	path, skins := runtimeoptsTestFixture(t, t.TempDir())
	original := runtimeoptsTestRead(t, path)
	preferences := prefs.DefaultPreferences()
	// Nothing strips a prompt from the host copy, so a long one is what still outgrows the hosts' read.
	preferences.VoiceInput.PolishPromptCustom1 = strings.Repeat("润色", 4000)
	// Both the path that publishes a skin catalog and the one without a skins directory are held to the same limit.
	for _, skins := range []*Catalog{skins, nil} {
		if _, err := Sync(path, skins, preferences); !errors.Is(err, ErrTooLarge) {
			t.Fatal(err)
		}
		if !bytes.Equal(runtimeoptsTestRead(t, path), original) {
			t.Fatal("a refused sync changed the document")
		}
	}
	if code := ErrorCode(ErrTooLarge); code != "runtime_options_too_large" {
		t.Fatal(code)
	}

	// A rescan cannot republish a file that is already past the limit either: the catalog is dropped, and what remains is still refused rather than rewritten.
	oversized := runtimeoptsTestValue(t, original).(map[string]any)
	runtimeoptsTestAt(oversized, "preferences", "voice_input").(map[string]any)["polish_prompt_custom_1"] = strings.Repeat("润色", 4000)
	data, err := sjson.MarshalPretty(oversized)
	if err != nil {
		t.Fatal(err)
	}
	runtimeoptsTestWrite(t, path, data)
	if _, err := PublishSkinCatalog(path, skins.Root, skins.Skins); !errors.Is(err, ErrTooLarge) {
		t.Fatal(err)
	}
	if !bytes.Equal(runtimeoptsTestRead(t, path), data) {
		t.Fatal("a refused rescan changed the document")
	}
}

func TestRuntimeOptionsReadsRefuseDamagedRedirectedAndOversizedDocuments(t *testing.T) {
	// 对照 Rust：linux_runtime_options.rs::linux_runtime_options_reads_refuse_damaged_redirected_and_oversized_documents
	directory := t.TempDir()
	path := filepath.Join(directory, "runtime-options.json")
	if _, err := Read(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	if _, err := Sync(path, nil, prefs.DefaultPreferences()); !errors.Is(err, fs.ErrNotExist) || ErrorCode(err) != "storage" {
		t.Fatal(err)
	}
	runtimeoptsTestWrite(t, path, []byte("[1]"))
	if _, err := Read(path); !errors.Is(err, ErrInvalidData) {
		t.Fatal(err)
	}
	runtimeoptsTestWrite(t, path, []byte("{not json"))
	if _, err := Read(path); !errors.Is(err, ErrInvalidData) {
		t.Fatal(err)
	}
	runtimeoptsTestWrite(t, path, bytes.Repeat([]byte{' '}, int(ReadLimit)+1))
	if _, err := Read(path); err == nil {
		t.Fatal("an oversized document was read")
	}
	if _, err := Read(filepath.Join("relative", "runtime-options.json")); err == nil {
		t.Fatal("a relative path was read")
	}

	if runtime.GOOS == "windows" {
		return
	}
	outside := t.TempDir()
	target := filepath.Join(outside, "runtime-options.json")
	runtimeoptsTestWrite(t, target, []byte(`{"api_version":1}`))
	linked := filepath.Join(directory, "linked.json")
	if err := os.Symlink(target, linked); err != nil {
		t.Fatal(err)
	}
	if _, err := Sync(linked, nil, prefs.DefaultPreferences()); err == nil {
		t.Fatal("a sync followed a linked document")
	}
	if got := runtimeoptsTestRead(t, target); string(got) != `{"api_version":1}` {
		t.Fatalf("%s", got)
	}
	linkedParent := filepath.Join(directory, "linked-parent")
	if err := os.Symlink(outside, linkedParent); err != nil {
		t.Fatal(err)
	}
	if _, err := Sync(filepath.Join(linkedParent, "runtime-options.json"), nil, prefs.DefaultPreferences()); err == nil {
		t.Fatal("a sync followed a linked parent")
	}
	if got := runtimeoptsTestRead(t, target); string(got) != `{"api_version":1}` {
		t.Fatalf("%s", got)
	}
}

// runtimeoptsTestStore is the preferences store with the clipboard history retention of PreferencesStore (capture_clipboard_text, preferences.rs:4782-4793; clear_disabled_clipboard_history, :4795-4799 and preferences/clipboard_retention.rs:10-20), which P2-37 ports into core/prefs; until then the tests read the preferences and then take the history's lock, without the store's lock around both.
type runtimeoptsTestStore struct {
	*prefs.PreferencesStore
}

func (s runtimeoptsTestStore) historyPath() string {
	return filepath.Join(s.Directory(), "clipboard_history.json")
}

func (s runtimeoptsTestStore) ClearDisabledClipboardHistory() error {
	current, err := s.Load()
	if err != nil {
		return err
	}
	if current.Preferences.ClipboardHistory {
		return nil
	}
	return history.Open(s.historyPath()).Clear()
}

func (s runtimeoptsTestStore) captureClipboardText(text string) (bool, error) {
	current, err := s.Load()
	if err != nil {
		return false, err
	}
	if !current.Preferences.ClipboardHistory {
		return false, nil
	}
	return history.OpenWithLimit(s.historyPath(), int(current.Preferences.ClipboardHistoryLimit)).Push(text)
}

func runtimeoptsTestLoad(t *testing.T, store SyncedStore) prefs.PreferencesSnapshot {
	t.Helper()
	snapshot, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

// runtimeoptsTestSame compares preferences by their encoding, which tells apart what the Rust PartialEq does.
func runtimeoptsTestSame(t *testing.T, got, want prefs.Preferences, what string) {
	t.Helper()
	g, err := sjson.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	w, err := sjson.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(g, w) {
		t.Fatalf("%s:\n got %s\nwant %s", what, g, w)
	}
}

func TestRuntimeOptionsASaveTheHostsCouldNotReadIsRefusedAndTheStoreKeepsItsPreferences(t *testing.T) {
	// 对照 Rust：linux_runtime_options.rs::linux_runtime_options_a_save_the_hosts_could_not_read_is_refused_and_the_store_keeps_its_preferences
	directory := t.TempDir()
	path, skins := runtimeoptsTestFixture(t, directory)
	store := runtimeoptsTestStore{prefs.NewPreferencesStore(filepath.Join(directory, "state"))}
	save := func(revision uint64, preferences prefs.Preferences) (prefs.PreferencesSnapshot, error) {
		return SaveSynced(store, revision, preferences, func(saved prefs.Preferences) error {
			_, err := Sync(path, skins, saved)
			return err
		})
	}

	// Picking a photo for the screen keyboard saves: the store keeps it, and the hosts get a copy they can still read.
	photographed := runtimeoptsTestLoad(t, store).Preferences
	design := prefs.DefaultTouchKeyboardSkinDesign()
	design.Photo = new(runtimeoptsTestPhoto(t))
	photographed.CustomTheme.Keyboard = &design
	saved, err := save(runtimeoptsTestLoad(t, store).Revision, photographed)
	if err != nil {
		t.Fatal(err)
	}
	if kept := runtimeoptsTestLoad(t, store).Preferences.CustomTheme.Keyboard; kept == nil || !reflect.DeepEqual(*kept, design) {
		t.Fatalf("%+v", kept)
	}
	published := runtimeoptsTestRead(t, path)
	if len(published) > Limit {
		t.Fatal(len(published))
	}

	// A save the hosts could not read is refused whole: the runtime options stay as they were, and so does the store.
	oversized := saved.Preferences
	oversized.VoiceInput.PolishPromptCustom1 = strings.Repeat("润色", 4000)
	_, err = save(saved.Revision, oversized)
	var refused *SyncedSaveError
	if !errors.As(err, &refused) || !refused.RuntimeOptions || !errors.Is(err, ErrTooLarge) {
		t.Fatal(err)
	}
	if !bytes.Equal(runtimeoptsTestRead(t, path), published) {
		t.Fatal("a refused save changed the runtime options")
	}
	current := runtimeoptsTestLoad(t, store)
	runtimeoptsTestSame(t, current.Preferences, saved.Preferences, "rolled back")
	if current.Revision <= saved.Revision {
		t.Fatal(current.Revision, saved.Revision)
	}

	// A save that lost the compare-and-swap publishes nothing.
	_, err = save(saved.Revision, prefs.DefaultPreferences())
	if !errors.As(err, &refused) || refused.RuntimeOptions || !errors.Is(err, &prefs.PreferencesError{Kind: prefs.PreferencesConflict}) {
		t.Fatal(err)
	}
	if !bytes.Equal(runtimeoptsTestRead(t, path), published) {
		t.Fatal("a stale save changed the runtime options")
	}
}

func TestRuntimeOptionsARefusedSaveKeepsTheClipboardHistoryItsRestoredPreferencesKeepOn(t *testing.T) {
	// 对照 Rust：linux_runtime_options.rs::linux_runtime_options_a_refused_save_keeps_the_clipboard_history_its_restored_preferences_keep_on
	directory := t.TempDir()
	path, _ := runtimeoptsTestFixture(t, directory)
	store := runtimeoptsTestStore{prefs.NewPreferencesStore(filepath.Join(directory, "state"))}
	publish := func(saved prefs.Preferences) error {
		_, err := Sync(path, nil, saved)
		return err
	}
	enabled := runtimeoptsTestLoad(t, store).Preferences
	enabled.ClipboardHistory = true
	saved, err := SaveSynced(store, runtimeoptsTestLoad(t, store).Revision, enabled, publish)
	if err != nil {
		t.Fatal(err)
	}
	if captured, err := store.captureClipboardText("kept"); err != nil || !captured {
		t.Fatal(captured, err)
	}
	if info, err := os.Stat(store.historyPath()); err != nil || !info.Mode().IsRegular() {
		t.Fatal(err)
	}

	// Turning history off in a save the hosts could not read: the save is rolled back, history stays on, and so does what it captured.
	disabled := saved.Preferences
	disabled.ClipboardHistory = false
	disabled.VoiceInput.PolishPromptCustom1 = strings.Repeat("润色", 4000)
	if _, err := SaveSynced(store, saved.Revision, disabled, publish); err == nil {
		t.Fatal("an oversized save was accepted")
	}
	if !runtimeoptsTestLoad(t, store).Preferences.ClipboardHistory {
		t.Fatal("the rollback left clipboard history off")
	}
	if info, err := os.Stat(store.historyPath()); err != nil || !info.Mode().IsRegular() {
		t.Fatal(err)
	}

	// Turning it off in a save that publishes clears the history.
	current := runtimeoptsTestLoad(t, store)
	disabled = current.Preferences
	disabled.ClipboardHistory = false
	if _, err := SaveSynced(store, current.Revision, disabled, publish); err != nil {
		t.Fatal(err)
	}
	if on, ok := runtimeoptsTestAt(runtimeoptsTestReadBack(t, path), "preferences", "clipboard_history").(bool); !ok || on {
		t.Fatal("the runtime options still have clipboard history on")
	}
	remaining, err := os.ReadFile(store.historyPath())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	if strings.Contains(string(remaining), "kept") {
		t.Fatalf("%s", remaining)
	}
}
