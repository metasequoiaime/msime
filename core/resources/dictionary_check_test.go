package resources

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckDictionaryUpdateInstallsVerifiedRelease(t *testing.T) {
	root := t.TempDir()
	resourcesDir := filepath.Join(root, "resources")
	if err := os.Mkdir(resourcesDir, 0o700); err != nil {
		t.Fatal(err)
	}
	original := []byte("original synthetic dictionary")
	if err := os.WriteFile(filepath.Join(resourcesDir, "msime-pinyin.db"), original, 0o600); err != nil {
		t.Fatal(err)
	}
	baseline := ResourceSet{SourceCommit: strings.Repeat("a", 40), Artifacts: []Artifact{{Name: "msime-pinyin.db", URL: dictionaryDownloadPrefix + "dict-v2.0.9/msime-pinyin.db", SHA256: dictionaryDigest(original), Size: uint64(len(original))}}}
	updated := []byte("updated synthetic dictionary")
	manifest := []byte(`{"manifest_version":1,"profile":"desktop","format_version":1,"custom_dictionary_commit":"` + strings.Repeat("b", 40) + `","engine_compatibility":{"dictionary_format":1,"japanese_model_magic":"MSJPDT1"},"licensing":{"includes_unlicensed_inputs":false},"files":{"msime-pinyin.db":{"sha256":"` + dictionaryDigest(updated) + `","size":` + itoa(uint64(len(updated))) + `}}}`)
	tag := "dict-v2.0.10"
	assetURL := func(name string) string { return dictionaryDownloadPrefix + tag + "/" + name }
	files := map[string][]byte{
		dictionaryReleaseAPI:             []byte(`[{"tag_name":"` + tag + `","draft":false,"prerelease":false,"assets":[{"name":"` + dictionaryManifestName + `","size":` + itoa(uint64(len(manifest))) + `,"digest":"sha256:` + dictionaryDigest(manifest) + `","browser_download_url":"` + assetURL(dictionaryManifestName) + `"},{"name":"msime-pinyin.db","size":` + itoa(uint64(len(updated))) + `,"digest":"sha256:` + dictionaryDigest(updated) + `","browser_download_url":"` + assetURL("msime-pinyin.db") + `"}]}]`),
		assetURL(dictionaryManifestName): manifest,
		assetURL("msime-pinyin.db"):      updated,
	}
	fetch := func(_ context.Context, url string) (io.ReadCloser, error) {
		data, ok := files[url]
		if !ok {
			return nil, os.ErrNotExist
		}
		return io.NopCloser(strings.NewReader(string(data))), nil
	}
	status, err := CheckDictionaryUpdate(context.Background(), DictionaryUpdateContext{StateRoot: root, Resources: resourcesDir, Baseline: baseline, Format: 1, Fetch: fetch}, false)
	if err != nil || status.Phase != "ready" || status.Version != tag || !status.CanRollback {
		t.Fatalf("status=%+v err=%v", status, err)
	}
	installed, ok := readDictionaryUpdateInstalled(root)
	if !ok || installed.Active == nil {
		t.Fatalf("installed=%+v ok=%v", installed, ok)
	}
	generation, err := installed.Active.Desktop.Generation()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(root, "dictionary-updates", "generations", generation, "msime-pinyin.db")); err != nil || string(got) != string(updated) {
		t.Fatalf("installed bytes=%q err=%v", got, err)
	}
}

func TestCheckDictionaryUpdateDoesNotDowngradeBundledBaseline(t *testing.T) {
	root := t.TempDir()
	resourcesDir := filepath.Join(root, "resources")
	if err := os.Mkdir(resourcesDir, 0o700); err != nil {
		t.Fatal(err)
	}
	data := []byte("bundled")
	if err := os.WriteFile(filepath.Join(resourcesDir, "msime-pinyin.db"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	baseline := ResourceSet{SourceCommit: strings.Repeat("a", 40), Artifacts: []Artifact{{Name: "msime-pinyin.db", URL: dictionaryDownloadPrefix + "dict-v2.0.9/msime-pinyin.db", SHA256: dictionaryDigest(data), Size: uint64(len(data))}}}
	files := map[string][]byte{dictionaryReleaseAPI: []byte(`[{"tag_name":"dict-v2.0.8","draft":false,"prerelease":false,"assets":[]}]`)}
	fetch := func(_ context.Context, url string) (io.ReadCloser, error) {
		content, ok := files[url]
		if !ok {
			return nil, os.ErrNotExist
		}
		return io.NopCloser(strings.NewReader(string(content))), nil
	}
	status, err := CheckDictionaryUpdate(context.Background(), DictionaryUpdateContext{StateRoot: root, Resources: resourcesDir, Baseline: baseline, Format: 1, Fetch: fetch}, false)
	if err != nil || status.Phase != "current" || status.Version != "dict-v2.0.9" {
		t.Fatalf("status=%+v err=%v", status, err)
	}
}

func TestDictionaryFetchPartialResumesFromSavedPrefix(t *testing.T) {
	root := t.TempDir()
	data := []byte("0123456789")
	digest := dictionaryDigest(data)
	artifact := Artifact{Name: "synthetic.db", URL: dictionaryDownloadPrefix + "dict-v2.0.10/synthetic.db", SHA256: digest, Size: uint64(len(data))}
	var offsets []uint64
	firstPass := true
	fetch := func(_ context.Context, _ string, offset uint64) (io.ReadCloser, bool, error) {
		offsets = append(offsets, offset)
		if firstPass {
			if offset > 0 {
				return nil, false, os.ErrNotExist
			}
			return io.NopCloser(strings.NewReader(string(data[:4]))), true, nil
		}
		return io.NopCloser(strings.NewReader(string(data[offset:]))), true, nil
	}
	update := DictionaryUpdateContext{StateRoot: root, Fetch: func(context.Context, string) (io.ReadCloser, error) { return nil, os.ErrNotExist }, RangeFetch: fetch}
	if _, err := dictionaryFetchPartial(context.Background(), update, artifact); err == nil {
		t.Fatal("incomplete download unexpectedly succeeded")
	}
	firstPass = false
	got, err := dictionaryFetchPartial(context.Background(), update, artifact)
	if err != nil || string(got) != string(data) || len(offsets) < 2 || offsets[1] != 4 {
		t.Fatalf("data=%q err=%v offsets=%v", got, err, offsets)
	}
}

func TestDictionaryFetchPartialRestartsWhenSourceIgnoresRange(t *testing.T) {
	root := t.TempDir()
	data := []byte("0123456789")
	artifact := Artifact{Name: "synthetic.db", URL: dictionaryDownloadPrefix + "dict-v2.0.10/synthetic.db", SHA256: dictionaryDigest(data), Size: uint64(len(data))}
	calls := 0
	fetch := func(_ context.Context, _ string, _ uint64) (io.ReadCloser, bool, error) {
		calls++
		if calls == 1 {
			return io.NopCloser(strings.NewReader(string(data[:4]))), true, nil
		}
		if calls < 4 {
			return nil, false, os.ErrNotExist
		}
		return io.NopCloser(strings.NewReader(string(data))), false, nil
	}
	update := DictionaryUpdateContext{StateRoot: root, Fetch: func(context.Context, string) (io.ReadCloser, error) { return nil, os.ErrNotExist }, RangeFetch: fetch}
	if _, err := dictionaryFetchPartial(context.Background(), update, artifact); err == nil {
		t.Fatal("incomplete download unexpectedly succeeded")
	}
	got, err := dictionaryFetchPartial(context.Background(), update, artifact)
	if err != nil || string(got) != string(data) {
		t.Fatalf("data=%q err=%v", got, err)
	}
}

func TestCheckDictionaryUpdateCancellationLeavesStatusCancelled(t *testing.T) {
	root := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	fetch := func(context.Context, string) (io.ReadCloser, error) { return nil, context.Canceled }
	baseline := ResourceSet{SourceCommit: strings.Repeat("a", 40), Artifacts: []Artifact{{Name: "synthetic.db", URL: "https://example.test/synthetic.db", SHA256: strings.Repeat("b", 64), Size: 1}}}
	status, err := CheckDictionaryUpdate(ctx, DictionaryUpdateContext{StateRoot: root, Baseline: baseline, Format: 1, Fetch: fetch}, false)
	if err != nil || status.Phase != "cancelled" || status.Error != nil {
		t.Fatalf("status=%+v err=%v", status, err)
	}
}

func TestDictionarySourceStopsWhenAutomaticUpdateIsDisabled(t *testing.T) {
	state := t.TempDir()
	folder := filepath.Join(state, "dictionary-updates")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "config.json"), []byte(`{"enabled":false}`), 0o600); err != nil {
		t.Fatal(err)
	}
	artifact := Artifact{Name: "synthetic.db", URL: "https://example.test/synthetic.db", SHA256: strings.Repeat("b", 64), Size: 1}
	update := DictionaryUpdateContext{StateRoot: state, EnabledAtStart: true, Fetch: func(context.Context, string) (io.ReadCloser, error) {
		t.Fatal("network was used after disabling updates")
		return nil, nil
	}}
	if _, err := dictionarySourceBytes(context.Background(), update, artifact); !errors.Is(err, ErrDictionaryUpdateCancelled) {
		t.Fatalf("error=%v", err)
	}
}

func TestCleanupRetainedDictionaryGenerationsRemovesUnreferencedVersions(t *testing.T) {
	state := t.TempDir()
	generations := filepath.Join(state, "dictionary-updates", "generations")
	if err := os.MkdirAll(generations, 0o700); err != nil {
		t.Fatal(err)
	}
	kept := strings.Repeat("a", 64)
	orphan := strings.Repeat("b", 64)
	if err := os.Mkdir(filepath.Join(generations, kept), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(generations, orphan), 0o700); err != nil {
		t.Fatal(err)
	}
	installed := `{"active":{"baseline_generation":"` + strings.Repeat("c", 64) + `","version":"dict-v2.0.10","desktop":{"source_commit":"` + strings.Repeat("d", 40) + `","artifacts":[]},"languages":null,"bundled_resources":"/synthetic"},"previous":null}`
	// Make the kept name discoverable through a manifest file, matching the retained-generation contract.
	if err := os.WriteFile(filepath.Join(generations, kept+".json"), []byte(installed), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := CleanupRetainedDictionaryGenerations(state); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(generations, orphan)); !os.IsNotExist(err) {
		t.Fatalf("orphan still exists: %v", err)
	}
}

func dictionaryDigest(data []byte) string {
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

func itoa(value uint64) string {
	if value == 0 {
		return "0"
	}
	var digits [20]byte
	index := len(digits)
	for value > 0 {
		index--
		digits[index] = byte('0' + value%10)
		value /= 10
	}
	return string(digits[index:])
}
