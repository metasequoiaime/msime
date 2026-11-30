package voice

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestImportLocalModelFromNetworkUsesLockedSources(t *testing.T) {
	previous := localModelsCatalogValue
	t.Cleanup(func() { localModelsCatalogValue = previous })
	digest := sha256.Sum256(syntheticModelArchive)
	localModelsCatalogValue = localModelsCatalog{
		Models: []localModelCatalogEntry{{
			ID:       "synthetic-network",
			Archive:  localModelArchive{Name: "model.tar.bz2", URL: "https://model.synthetic/archive", SHA256: hex.EncodeToString(digest[:]), Size: uint64(len(syntheticModelArchive)), Root: "synthetic-root"},
			Files:    map[string]string{"encoder": "encoder.int8.onnx", "tokens": "tokens.txt"},
			manifest: []byte(`{"id":"synthetic-network"}`),
		}},
	}
	var requested string
	root := t.TempDir()
	path, err := ImportLocalModelFromNetwork(context.Background(), filepath.Join(root, "models"), "synthetic-network", func(_ context.Context, url string) (io.ReadCloser, error) {
		requested = url
		return io.NopCloser(strings.NewReader(string(syntheticModelArchive))), nil
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if requested != "https://model.synthetic/archive" {
		t.Fatalf("requested URL = %q", requested)
	}
	if _, err := os.Stat(filepath.Join(path, "encoder.int8.onnx")); err != nil {
		t.Fatal(err)
	}
}

func TestImportLocalModelFromNetworkCanBeCancelledBeforeDownloadCompletes(t *testing.T) {
	previous := localModelsCatalogValue
	t.Cleanup(func() { localModelsCatalogValue = previous })
	localModelsCatalogValue = localModelsCatalog{Models: []localModelCatalogEntry{{
		ID:      "synthetic-network-cancel",
		Archive: localModelArchive{Name: "model.tar.bz2", URL: "https://model.synthetic/archive", Size: 1, Root: "synthetic-root"},
	}}}
	root := t.TempDir()
	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		_, err := ImportLocalModelFromNetwork(context.Background(), root, "synthetic-network-cancel", func(ctx context.Context, _ string) (io.ReadCloser, error) {
			close(started)
			<-ctx.Done()
			return nil, ctx.Err()
		}, nil)
		done <- err
	}()
	<-started
	if !CancelLocalModel("synthetic-network-cancel") {
		t.Fatal("network task was not registered")
	}
	if err := <-done; err != ErrLocalModelCancelled {
		t.Fatalf("cancel error = %v", err)
	}
}

//go:embed testdata/synthetic-model.tar.bz2
var syntheticModelArchive []byte

func TestMatchLocalModelFilesUsesSizeAndDigest(t *testing.T) {
	root := t.TempDir()
	good := filepath.Join(root, "good.bin")
	bad := filepath.Join(root, "bad.bin")
	if err := os.WriteFile(good, []byte("good"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bad, []byte("bad!"), 0o600); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256([]byte("good"))
	matched, err := matchLocalModelFiles(context.Background(), []localModelSource{{name: "model.tar.bz2", url: "https://model.synthetic/model", sha256: hex.EncodeToString(digest[:]), size: 4}}, []string{bad, good})
	if err != nil || matched["https://model.synthetic/model"] != good {
		t.Fatalf("matched = %#v, err=%v", matched, err)
	}
}

func TestCancelLocalModelCancelsOnlyMatchingTasks(t *testing.T) {
	first, releaseFirst := registerLocalModelTask(context.Background(), "first")
	second, releaseSecond := registerLocalModelTask(context.Background(), "second")
	defer releaseFirst()
	defer releaseSecond()

	if !CancelLocalModel("first") {
		t.Fatal("matching task was not reported")
	}
	select {
	case <-first.Done():
	default:
		t.Fatal("matching task was not cancelled")
	}
	select {
	case <-second.Done():
		t.Fatal("non-matching task was cancelled")
	default:
	}
	if !CancelLocalModel("") {
		t.Fatal("empty id did not report the remaining task")
	}
}

func TestImportLocalModelReportsMissingArchive(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "unrelated.bin")
	if err := os.WriteFile(file, []byte("synthetic"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := ImportLocalModel(context.Background(), filepath.Join(root, "models"), "x-asr-zh-en-streaming", []string{file}, nil)
	if err == nil || len(err.Error()) < len(ErrLocalModelImportMissing.Error()) || err.Error()[:len(ErrLocalModelImportMissing.Error())] != ErrLocalModelImportMissing.Error() {
		t.Fatalf("missing archive error = %v", err)
	}
}

func TestLocalModelArchiveExtractionKeepsOnlyRequiredMembers(t *testing.T) {
	root := t.TempDir()
	archive := filepath.Join(root, "model.tar.bz2")
	if err := os.WriteFile(archive, syntheticModelArchive, 0o600); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(syntheticModelArchive)
	model := localModelCatalogEntry{
		Installed: 1024,
		Archive:   localModelArchive{Root: "synthetic-root", SHA256: hex.EncodeToString(digest[:]), Size: uint64(len(syntheticModelArchive)), Name: "model.tar.bz2"},
		Files:     map[string]string{"encoder": "encoder.int8.onnx", "tokens": "tokens.txt"},
	}
	destination := filepath.Join(root, "model")
	if err := os.MkdirAll(destination, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := localModelWriteArchive(context.Background(), archive, destination, model, nil); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"encoder.int8.onnx", "tokens.txt"} {
		if _, err := os.Stat(filepath.Join(destination, name)); err != nil {
			t.Fatalf("required member %s missing: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(destination, "unused.txt")); !os.IsNotExist(err) {
		t.Fatalf("unneeded member exists, err=%v", err)
	}
}
