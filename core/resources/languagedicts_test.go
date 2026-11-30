package resources_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"msime/core/base/sjson"
	"msime/core/edition"
	"msime/core/resources"
)

// languagedictsDownload is DOWNLOAD of the Rust test helper (crates/host-api/src/tests.rs:21554).
const languagedictsDownload = "https://github.com/metasequoiaime/msime-dictionary/releases/download/"

// languagedictsBaseline is the edition's resource set as recorded_bundled_resources reads it.
func languagedictsBaseline(e *edition.Edition) func() (resources.ResourceSet, bool) {
	return func() (resources.ResourceSet, bool) {
		set, err := e.ResourceSet()
		return set, err == nil
	}
}

// languagedictsBaselineTag is dictionary_updates::baseline_version: the highest dict-v tag of the set's download URLs.
func languagedictsBaselineTag(t *testing.T, set resources.ResourceSet) string {
	t.Helper()
	best := ""
	for _, a := range set.Artifacts {
		rest, ok := strings.CutPrefix(a.URL, languagedictsDownload)
		if !ok {
			continue
		}
		tag, _, _ := strings.Cut(rest, "/")
		if strings.HasPrefix(tag, "dict-v") && tag > best {
			best = tag
		}
	}
	if best == "" {
		t.Fatal("the baseline has no dict-v download URL")
	}
	return best
}

// languagedictsRecordUpdate is record_dictionary_update (crates/host-api/src/tests.rs:21552-21576): an update record under state naming the edition's current lock, with bundled as the original package's resources. It writes only the record, no generation directory.
func languagedictsRecordUpdate(t *testing.T, state string, e *edition.Edition, bundled string) {
	t.Helper()
	baseline, err := e.ResourceSet()
	if err != nil {
		t.Fatal(err)
	}
	version := languagedictsBaselineTag(t, baseline)
	desktop := resources.ResourceSet{SourceCommit: baseline.SourceCommit, Artifacts: slices.Clone(baseline.Artifacts)}
	for i, file := range desktop.Artifacts {
		if strings.HasPrefix(file.URL, languagedictsDownload) {
			desktop.Artifacts[i].URL = languagedictsDownload + version + "/" + file.Name
		}
	}
	generation, err := baseline.Generation()
	if err != nil {
		t.Fatal(err)
	}
	type selection struct {
		BaselineGeneration string                 `json:"baseline_generation"`
		Version            string                 `json:"version"`
		Desktop            resources.ResourceSet  `json:"desktop"`
		Languages          *resources.ResourceSet `json:"languages"`
		BundledResources   string                 `json:"bundled_resources"`
	}
	record := map[string]any{"active": selection{generation, version, desktop, nil, bundled}, "previous": nil}
	data, err := sjson.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	languagedictsWrite(t, filepath.Join(state, "dictionary-updates", "installed.json"), data)
}

func languagedictsWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestLanguagedictsPackagedNeedAllThreeInTheRecordedDirectory is packaged_language_dictionaries_need_all_three_in_the_recorded_directory (crates/host-api/src/tests.rs:21495-21509).
func TestLanguagedictsPackagedNeedAllThreeInTheRecordedDirectory(t *testing.T) {
	root := t.TempDir()
	recorded := filepath.Join(root, "language-dictionaries")
	document := map[string]any{"language_dictionaries": recorded}
	never := func() (resources.ResourceSet, bool) {
		t.Fatal("a recorded directory outside the dictionary updates needs no baseline")
		return resources.ResourceSet{}, false
	}
	if resources.PackagedLanguageDictionaries(map[string]any{}, never) {
		t.Error("an empty document ships them")
	}
	if resources.PackagedLanguageDictionaries(document, never) {
		t.Error("a missing directory ships them")
	}
	languagedictsWrite(t, filepath.Join(recorded, "msime-cantonese.db"), []byte("bundled"))
	languagedictsWrite(t, filepath.Join(recorded, "msime-zhuyin.db"), []byte("bundled"))
	if resources.PackagedLanguageDictionaries(document, never) {
		t.Error("two of three ship them")
	}
	languagedictsWrite(t, filepath.Join(recorded, "msime-stroke.db"), []byte("bundled"))
	if !resources.PackagedLanguageDictionaries(document, never) {
		t.Error("all three do not ship them")
	}
	// A relative directory, a symbolic link to the directory and a document that is not an object never count.
	if resources.PackagedLanguageDictionaries(map[string]any{"language_dictionaries": "language-dictionaries"}, never) {
		t.Error("a relative directory ships them")
	}
	link := filepath.Join(root, "linked")
	if err := os.Symlink(recorded, link); err != nil {
		t.Fatal(err)
	}
	if resources.PackagedLanguageDictionaries(map[string]any{"language_dictionaries": link}, never) {
		t.Error("a symbolic link to the directory ships them")
	}
	if resources.PackagedLanguageDictionaries([]any{recorded}, never) {
		t.Error("an array ships them")
	}
}

// TestLanguagedictsPackagedIgnoreDictionaryUpdateGenerations is packaged_language_dictionaries_ignore_dictionary_update_generations (crates/host-api/src/tests.rs:21511-21550).
func TestLanguagedictsPackagedIgnoreDictionaryUpdateGenerations(t *testing.T) {
	root := t.TempDir()
	state := filepath.Join(root, "state")
	generation := filepath.Join(state, "dictionary-updates", "generations", strings.Repeat("b", 64))
	for _, name := range []string{"msime-cantonese.db", "msime-zhuyin.db", "msime-stroke.db"} {
		languagedictsWrite(t, filepath.Join(generation, name), []byte("downloaded"))
	}
	document := map[string]any{"language_dictionaries": generation, "preferences_directory": state}
	baseline := languagedictsBaseline(edition.Full())
	if resources.PackagedLanguageDictionaries(document, baseline) {
		t.Error("a downloaded generation ships them")
	}
	// Without a state directory a downloaded generation cannot be told apart, so its files count.
	if !resources.PackagedLanguageDictionaries(map[string]any{"language_dictionaries": generation}, baseline) {
		t.Error("without a state directory the files do not count")
	}
	// The original package the update record names carries all three beside its resources.
	bundled := filepath.Join(root, "bundle", "resources")
	beside := filepath.Join(root, "bundle", "language-dictionaries")
	if err := os.MkdirAll(bundled, 0o700); err != nil {
		t.Fatal(err)
	}
	languagedictsRecordUpdate(t, state, edition.Full(), bundled)
	for _, name := range []string{"msime-cantonese.db", "msime-zhuyin.db"} {
		languagedictsWrite(t, filepath.Join(beside, name), []byte("bundled"))
	}
	if resources.PackagedLanguageDictionaries(document, baseline) {
		t.Error("two of three beside the bundle ship them")
	}
	languagedictsWrite(t, filepath.Join(beside, "msime-stroke.db"), []byte("bundled"))
	if !resources.PackagedLanguageDictionaries(document, baseline) {
		t.Error("all three beside the bundle do not ship them")
	}
	if resources.PackagedLanguageDictionaries(document, func() (resources.ResourceSet, bool) { return resources.ResourceSet{}, false }) {
		t.Error("without an edition baseline the record counted")
	}
	// Another edition's lock does not validate the record.
	if resources.PackagedLanguageDictionaries(document, languagedictsBaseline(edition.ByID("wubi"))) {
		t.Error("the wubi baseline accepted the full record")
	}
	// Once the lock changes the record is no longer valid, so no package directory is found.
	installed := filepath.Join(state, "dictionary-updates", "installed.json")
	data, err := os.ReadFile(installed)
	if err != nil {
		t.Fatal(err)
	}
	var stale map[string]any
	if err := sjson.Unmarshal(data, &stale); err != nil {
		t.Fatal(err)
	}
	stale["active"].(map[string]any)["baseline_generation"] = strings.Repeat("0", 64)
	data, err = sjson.Marshal(stale)
	if err != nil {
		t.Fatal(err)
	}
	languagedictsWrite(t, installed, data)
	if resources.PackagedLanguageDictionaries(document, baseline) {
		t.Error("a stale record still counted")
	}
}

// TestLanguagedictsBundledResourcesValidatesTheRecord shows what dictionary_updates::bundled_resources accepts (dictionary_updates.rs:370-440): the first valid of active and previous; nothing for an unknown member, a missing required member, a version below the baseline's, a relative bundle, a desktop file the baseline does not pin or a pinned file left out, or a record behind a symbolic link.
func TestLanguagedictsBundledResourcesValidatesTheRecord(t *testing.T) {
	baseline, err := edition.Full().ResourceSet()
	if err != nil {
		t.Fatal(err)
	}
	version := languagedictsBaselineTag(t, baseline)
	generation, err := baseline.Generation()
	if err != nil {
		t.Fatal(err)
	}
	desktop := func() []any {
		var out []any
		for _, a := range baseline.Artifacts {
			url := a.URL
			if strings.HasPrefix(url, languagedictsDownload) {
				url = languagedictsDownload + version + "/" + a.Name
			}
			out = append(out, map[string]any{"name": a.Name, "url": url, "sha256": a.SHA256, "size": a.Size})
		}
		return out
	}
	selection := func(bundled string) map[string]any {
		return map[string]any{
			"baseline_generation": generation,
			"version":             version,
			"desktop":             map[string]any{"source_commit": baseline.SourceCommit, "artifacts": desktop()},
			"bundled_resources":   bundled,
		}
	}
	cases := []struct {
		name   string
		record func() map[string]any
		want   string
	}{
		{"active", func() map[string]any { return map[string]any{"active": selection("/bundle/a")} }, "/bundle/a"},
		{"previous after an invalid active", func() map[string]any {
			active := selection("relative")
			return map[string]any{"active": active, "previous": selection("/bundle/b")}
		}, "/bundle/b"},
		{"neither", func() map[string]any { return map[string]any{} }, ""},
		{"unknown member", func() map[string]any { return map[string]any{"active": selection("/bundle/a"), "other": 1} }, ""},
		{"unknown selection member", func() map[string]any {
			s := selection("/bundle/a")
			s["other"] = 1
			return map[string]any{"active": s}
		}, ""},
		{"missing version", func() map[string]any {
			s := selection("/bundle/a")
			delete(s, "version")
			return map[string]any{"active": s}
		}, ""},
		{"null bundle", func() map[string]any {
			s := selection("/bundle/a")
			s["bundled_resources"] = nil
			return map[string]any{"previous": selection("/bundle/b"), "active": s}
		}, ""},
		{"older version", func() map[string]any {
			s := selection("/bundle/a")
			s["version"] = "dict-v0.0.0"
			return map[string]any{"active": s}
		}, ""},
		{"not a version", func() map[string]any {
			s := selection("/bundle/a")
			s["version"] = "v9.9.9"
			return map[string]any{"active": s}
		}, ""},
		{"unpinned desktop file", func() map[string]any {
			s := selection("/bundle/a")
			d := s["desktop"].(map[string]any)
			d["artifacts"] = append(d["artifacts"].([]any), map[string]any{"name": "msime-extra.db", "url": "https://example.invalid/x", "sha256": strings.Repeat("a", 64), "size": 1})
			return map[string]any{"active": s}
		}, ""},
		{"pinned file left out", func() map[string]any {
			s := selection("/bundle/a")
			d := s["desktop"].(map[string]any)
			var kept []any
			for _, a := range d["artifacts"].([]any) {
				if a.(map[string]any)["name"] != "msime-pinyin.db" {
					kept = append(kept, a)
				}
			}
			d["artifacts"] = kept
			return map[string]any{"active": s}
		}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			state := t.TempDir()
			data, err := sjson.Marshal(c.record())
			if err != nil {
				t.Fatal(err)
			}
			languagedictsWrite(t, filepath.Join(state, "dictionary-updates", "installed.json"), data)
			got, ok := resources.BundledResources(state, baseline)
			if got != c.want || ok != (c.want != "") {
				t.Errorf("got %q %v, want %q", got, ok, c.want)
			}
		})
	}
	t.Run("symbolic link", func(t *testing.T) {
		state := t.TempDir()
		data, err := sjson.Marshal(map[string]any{"active": selection("/bundle/a")})
		if err != nil {
			t.Fatal(err)
		}
		real := filepath.Join(state, "real.json")
		languagedictsWrite(t, real, data)
		if err := os.MkdirAll(filepath.Join(state, "dictionary-updates"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(real, filepath.Join(state, "dictionary-updates", "installed.json")); err != nil {
			t.Fatal(err)
		}
		if got, ok := resources.BundledResources(state, baseline); ok {
			t.Errorf("a linked record gave %q", got)
		}
	})
}

// TestLanguagedictsDirectoryIsBesideTheResources is language_dictionaries_directory (lib.rs:1968-1970).
func TestLanguagedictsDirectoryIsBesideTheResources(t *testing.T) {
	if got, ok := resources.LanguageDictionariesDirectory("/opt/msime/resources"); !ok || got != filepath.FromSlash("/opt/msime/language-dictionaries") {
		t.Errorf("got %q %v", got, ok)
	}
	if got, ok := resources.LanguageDictionariesDirectory("/"); ok {
		t.Errorf("the root has a parent: %q", got)
	}
}

// TestPacksLanguageDictionarySchemesAreThePinnedOnes is ResourcePack::LanguageDictionaries.schemes(): the three schemes whose dictionaries resources/language-dictionaries.lock.json pins.
func TestPacksLanguageDictionarySchemesAreThePinnedOnes(t *testing.T) {
	got := resources.LanguageDictionaryPackSchemes()
	if want := []string{"cantonese", "zhuyin", "stroke"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	got[0] = "changed"
	if resources.LanguageDictionaryPackSchemes()[0] != "cantonese" {
		t.Error("the result is shared")
	}
}
