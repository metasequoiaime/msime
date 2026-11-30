//go:build (darwin && !ios) || (linux && !android) || windows

package rust

import (
	"os"
	"path/filepath"
	"testing"

	"msime/core/base/sjson"
	"msime/core/resources"
)

func TestSnapshotContentIDMatchesResourceSetGeneration(t *testing.T) {
	root := t.TempDir()
	set := resources.ResourceSet{
		SourceCommit: "0123456789abcdef0123456789abcdef01234567",
		Artifacts: []resources.Artifact{{
			Name: "msime-pinyin.db", URL: "https://example.invalid/pinyin", SHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", Size: 1,
		}},
	}
	data, err := sjson.Marshal(set)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, snapshotResourceLockName), data, 0o600); err != nil {
		t.Fatal(err)
	}
	want, err := set.Generation()
	if err != nil {
		t.Fatal(err)
	}
	got, err := snapshotContentID(root)
	if err != nil || got != want {
		t.Fatalf("content id = %q, err=%v, want %q", got, err, want)
	}
}
