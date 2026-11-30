//go:build (darwin && !ios) || (linux && !android) || windows

package svc

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"msime/core/resources"
)

func TestSnapshotStageVerifiesShippedFilesButHashesTheFullLock(t *testing.T) {
	dir := t.TempDir()
	makeArtifact := func(name, contents string) resources.Artifact {
		return resources.Artifact{
			Name: name, URL: "https://example.invalid/" + name,
			Size: uint64(len(contents)), SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(contents))),
		}
	}
	const base = "fixture-resource"
	common := makeArtifact("msime-pinyin.db", base)
	wubi := makeArtifact(resources.OnDemandWubiArtifacts[0], "fixture-wubi")
	if err := os.WriteFile(filepath.Join(dir, common.Name), []byte(base), 0o600); err != nil {
		t.Fatal(err)
	}
	specification := resources.ResourceSet{
		SourceCommit: strings.Repeat("a", 40), Artifacts: []resources.Artifact{common, wubi},
	}
	want, err := specification.Generation()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := snapshotStageContentID(dir, specification); got != want || err != nil {
		t.Fatalf("staging content ID = %q, %v; want %q", got, err, want)
	}
	if err := os.WriteFile(filepath.Join(dir, wubi.Name), []byte("wrong"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := snapshotStageContentID(dir, specification); err == nil {
		t.Fatal("present but damaged optional resource accepted")
	}
}
