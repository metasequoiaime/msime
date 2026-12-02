package resources

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestImportResourcePackFromNetworkUsesLockedArtifactsAndPublishes(t *testing.T) {
	previous := resourcePackSets
	t.Cleanup(func() { resourcePackSets = previous })
	content := []byte("synthetic downloaded resource")
	digest := sha256.Sum256(content)
	resourcePackSets = func() map[string]ResourceSet {
		return map[string]ResourceSet{"synthetic": {
			SourceCommit: "0123456789012345678901234567890123456789",
			Artifacts:    []Artifact{{Name: "model.bin", URL: "https://resources.invalid/model.bin", SHA256: hex.EncodeToString(digest[:]), Size: uint64(len(content))}},
		}}
	}
	var requested string
	state := t.TempDir()
	path, err := ImportResourcePackFromNetwork(context.Background(), state, "synthetic", func(_ context.Context, url string) (io.ReadCloser, error) {
		requested = url
		return io.NopCloser(strings.NewReader(string(content))), nil
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if requested != "https://resources.invalid/model.bin" {
		t.Fatalf("requested URL = %q", requested)
	}
	if path != filepath.Join(state, "resource-packs", "synthetic") {
		t.Fatalf("path = %q", path)
	}
	if _, err := os.Stat(filepath.Join(path, "model.bin")); err != nil {
		t.Fatal(err)
	}
}

func TestMatchImportFilesUsesSizeAndDigestForAmbiguousCandidates(t *testing.T) {
	root := t.TempDir()
	good := filepath.Join(root, "good.bin")
	bad := filepath.Join(root, "bad.bin")
	if err := os.WriteFile(good, []byte("good"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bad, []byte("bad!"), 0o600); err != nil {
		t.Fatal(err)
	}
	goodDigest := "770e607624d689265ca6c44884d0807d9b054d23c473c0f6e7f5d5f6a4f6f1f8"
	// The fixture is intentionally synthetic; calculate the real digest through the same helper contract.
	got, err := hashImportFile(context.Background(), good)
	if err != nil {
		t.Fatal(err)
	}
	goodDigest = got
	matched, total, err := matchImportFiles(context.Background(), []Artifact{{Name: "model.bin", SHA256: goodDigest, Size: 4}}, []string{bad, good})
	if err != nil || len(matched) != 1 || matched[0].path != good || total != 4 {
		t.Fatalf("matched=%+v total=%d err=%v", matched, total, err)
	}
}

func TestMatchImportFilesReportsMissingAndCancellation(t *testing.T) {
	_, _, err := matchImportFiles(context.Background(), []Artifact{{Name: "model.bin", SHA256: strings.Repeat("a", 64), Size: 4}}, nil)
	if err == nil || !strings.HasPrefix(err.Error(), ErrResourcePackImportMissing.Error()) {
		t.Fatalf("missing error = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err = matchImportFiles(ctx, []Artifact{{Name: "model.bin", SHA256: strings.Repeat("a", 64), Size: 4}}, nil)
	if err != ErrResourcePackImportCancelled {
		t.Fatalf("cancel error = %v", err)
	}
}

func TestCancelResourcePackCancelsOnlyMatchingTasks(t *testing.T) {
	first, releaseFirst := registerResourcePackTask(context.Background(), "first")
	second, releaseSecond := registerResourcePackTask(context.Background(), "second")
	defer releaseFirst()
	defer releaseSecond()

	CancelResourcePack("first")
	select {
	case <-first.Done():
	default:
		t.Fatal("matching resource pack task was not cancelled")
	}
	select {
	case <-second.Done():
		t.Fatal("non-matching resource pack task was cancelled")
	default:
	}

	CancelResourcePack("")
	select {
	case <-second.Done():
	default:
		t.Fatal("empty pack cancellation did not cancel remaining tasks")
	}
}

func TestImportResourcePackFromNetworkCanBeCancelledDuringFetch(t *testing.T) {
	previous := resourcePackSets
	t.Cleanup(func() { resourcePackSets = previous })
	resourcePackSets = func() map[string]ResourceSet {
		return map[string]ResourceSet{"synthetic": {
			SourceCommit: "0123456789012345678901234567890123456789",
			Artifacts:    []Artifact{{Name: "model.bin", URL: "https://resources.invalid/model.bin", SHA256: strings.Repeat("a", 64), Size: 4}},
		}}
	}
	started := make(chan struct{})
	finished := make(chan error, 1)
	go func() {
		_, err := ImportResourcePackFromNetwork(context.Background(), t.TempDir(), "synthetic", func(ctx context.Context, _ string) (io.ReadCloser, error) {
			close(started)
			<-ctx.Done()
			return nil, ctx.Err()
		}, nil)
		finished <- err
	}()
	<-started
	CancelResourcePack("synthetic")
	select {
	case err := <-finished:
		if err != ErrResourcePackImportCancelled {
			t.Fatalf("cancelled network import error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("network import did not stop after cancellation")
	}
}
