package resources

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"msime/core/base/sjson"
)

func resolutionWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func resolutionFixture(t *testing.T) (string, ResourceSet, string, string) {
	t.Helper()
	state, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	name := "msime-cantonese.db"
	data := []byte("synthetic-dictionary")
	hash := sha256.Sum256(data)
	set := ResourceSet{SourceCommit: strings.Repeat("a", 40), Artifacts: []Artifact{{Name: name, URL: languagedictsDownload + "dict-v9999.0.0/" + name, SHA256: hex.EncodeToString(hash[:]), Size: uint64(len(data))}}}
	generation, err := set.Generation()
	if err != nil {
		t.Fatal(err)
	}
	bundled, version := filepath.Join(state, "bundle"), "dict-v9999.0.0"
	selection := languagedictsSelection{BaselineGeneration: &generation, Version: &version, Desktop: &set, BundledResources: &bundled}
	encoded, err := sjson.Marshal(map[string]any{"active": selection, "previous": nil})
	if err != nil {
		t.Fatal(err)
	}
	resolutionWrite(t, filepath.Join(state, "dictionary-updates", "installed.json"), encoded)
	directory := filepath.Join(state, "dictionary-updates", "generations", generation)
	path := filepath.Join(directory, name)
	resolutionWrite(t, path, data)
	return state, set, directory, path
}

func TestDictionaryResolutionVerifiesAndCachesOnlyOneRequest(t *testing.T) {
	state, set, directory, path := resolutionFixture(t)
	calls := 0
	baseline := func() (ResourceSet, bool) { calls++; return set, true }
	resolution := NewDictionaryResolution(state, baseline)
	if got := resolution.UpdatedFile("msime-cantonese.db"); got != path {
		t.Fatalf("updated=%q", got)
	}
	generation, _ := set.Generation()
	markerPath := filepath.Join(state, "dictionary-updates", "verification", generation, "verified-resources.json")
	marker := ReadVerifiedMarker(markerPath)
	want, err := DescribeVerifiedMarker(directory, set)
	if err != nil || !want.Equal(marker) {
		t.Fatalf("marker=%+v want=%+v err=%v", marker, want, err)
	}
	encoded, err := sjson.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := os.ReadFile(markerPath)
	if err != nil || !bytes.Equal(actual, encoded) {
		t.Fatal("marker bytes do not match existing serializer")
	}
	if got := resolution.UpdatedFile("msime-cantonese.db"); got != path || calls != 1 {
		t.Fatalf("updated=%q calls=%d", got, calls)
	}
	// 字节长度不变、修改时间改变时，下一个请求必须重新校验，而当前请求不跨调用失效缓存。
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	resolutionWrite(t, path, bytes.Repeat([]byte("x"), int(set.Artifacts[0].Size)))
	if err := os.Chtimes(path, before.ModTime().Add(time.Second), before.ModTime().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if got := NewDictionaryResolution(state, baseline).UpdatedFile("msime-cantonese.db"); got != "" {
		t.Fatalf("damaged generation accepted: %q", got)
	}
	if got := NewDictionaryResolution(state, baseline).LanguageDictionaries(directory).Cantonese; got != "" {
		t.Fatalf("damaged update reentered as recorded: %q", got)
	}
}

func TestDictionaryResolutionRecordedPathCannotBypassRejectedGeneration(t *testing.T) {
	state, set, directory, path := resolutionFixture(t)
	if err := os.Remove(filepath.Join(state, "dictionary-updates", "installed.json")); err != nil {
		t.Fatal(err)
	}
	resolution := NewDictionaryResolution(state, func() (ResourceSet, bool) { return set, true })
	if got := resolution.LanguageDictionaries(directory).Cantonese; got != "" {
		t.Fatalf("unselected update accepted: %q", got)
	}
	outside := filepath.Join(state, "outside")
	resolutionWrite(t, filepath.Join(outside, "msime-cantonese.db"), []byte("synthetic-bundle"))
	if got := resolution.LanguageDictionaries(outside).Cantonese; got != filepath.Join(outside, "msime-cantonese.db") {
		t.Fatalf("recorded bundle=%q", got)
	}
	// 不规范化掉 ..；Rust starts_with 仍把它视为下载目录下的记录。
	recorded := state + "/dictionary-updates/../outside"
	if got := resolution.LanguageDictionaries(recorded).Cantonese; got != "" {
		t.Fatalf("parent path bypass: %q", got)
	}
	link := filepath.Join(state, "linked")
	if err := os.Symlink(filepath.Dir(path), link); err != nil {
		t.Fatal(err)
	}
	if got := resolution.LanguageDictionaries(link).Cantonese; got != "" {
		t.Fatalf("symlinked recorded directory: %q", got)
	}
}

func TestInstalledDictionaryFileUsesPublishedManifestAndTargetOnly(t *testing.T) {
	state, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var spec resourcePackSpec
	for _, candidate := range resourcePackSpecs() {
		if candidate.id == "language-dictionaries" {
			spec = candidate
			break
		}
	}
	if len(spec.set.Artifacts) < 2 {
		t.Fatal("language pack fixture needs multiple pinned artifacts")
	}
	name := spec.set.Artifacts[0].Name
	root := filepath.Join(state, "resource-packs", spec.id)
	path := filepath.Join(root, name)
	resolutionWrite(t, path, []byte("synthetic-published-file"))
	if got := InstalledDictionaryFile(state, spec.id, name); got != "" {
		t.Fatal("unpublished pack accepted")
	}
	manifest := struct {
		Pack      string     `json:"pack"`
		Artifacts []Artifact `json:"artifacts"`
	}{spec.id, spec.set.Artifacts}
	encoded, err := sjson.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	resolutionWrite(t, filepath.Join(root, "msime-model.json"), encoded)
	if got := InstalledDictionaryFile(state, spec.id, name); got != path {
		t.Fatalf("published target=%q", got)
	}
	if got := InstalledDictionaryFile(state, spec.id, "msime-model.json"); got != "" {
		t.Fatal("manifest treated as dictionary")
	}
	if got := InstalledDictionaryFile(state, spec.id, spec.set.Artifacts[1].Name); got != "" {
		t.Fatal("missing target accepted")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(state, "outside")
	resolutionWrite(t, target, []byte("synthetic"))
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	if got := InstalledDictionaryFile(state, spec.id, name); got != "" {
		t.Fatal("symlinked target accepted")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	resolutionWrite(t, path, []byte("synthetic"))
	manifest.Artifacts = append([]Artifact(nil), manifest.Artifacts...)
	manifest.Artifacts[0].SHA256 = strings.Repeat("0", 64)
	encoded, _ = sjson.Marshal(manifest)
	resolutionWrite(t, filepath.Join(root, "msime-model.json"), encoded)
	if got := InstalledDictionaryFile(state, spec.id, name); got != "" {
		t.Fatal("outdated manifest accepted")
	}
}

func TestResourcePackStatusUsesTheRustManifestLimit(t *testing.T) {
	state, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var spec resourcePackSpec
	for _, candidate := range resourcePackSpecs() {
		if candidate.id == "language-dictionaries" {
			spec = candidate
			break
		}
	}
	root := filepath.Join(state, "resource-packs", spec.id)
	for _, artifact := range spec.set.Artifacts {
		resolutionWrite(t, filepath.Join(root, artifact.Name), []byte("synthetic-published-file"))
	}
	manifest := map[string]any{"pack": spec.id, "artifacts": spec.set.Artifacts}
	encoded, err := sjson.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "msime-model.json")
	resolutionWrite(t, path, encoded)
	stateOf := func() PackState {
		for _, status := range ResourcePackStatuses(state) {
			if status.ID == spec.id {
				return status.State
			}
		}
		t.Fatal("missing language pack status")
		return PackMissing
	}
	if state := stateOf(); state != PackInstalled {
		t.Fatalf("published pack=%s", state)
	}
	manifest["padding"] = strings.Repeat("x", 64*1024)
	encoded, err = sjson.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	resolutionWrite(t, path, encoded)
	if state := stateOf(); state != PackOutdated {
		t.Fatalf("oversized manifest=%s", state)
	}
}
