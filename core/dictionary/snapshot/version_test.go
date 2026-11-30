package snapshot

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadLocalVersionFramesPathsAndReadsActivation(t *testing.T) {
	root := t.TempDir()
	paths := VersionPaths{
		Resources:    filepath.Join(root, "词库"),
		UserData:     filepath.Join(root, "user"),
		Cache:        filepath.Join(root, "cache"),
		Dictionaries: filepath.Join(root, "dictionaries"),
	}
	framed := []byte("msime-host-dictionary-version-v1")
	for _, path := range []string{paths.Resources, paths.UserData, paths.Cache, paths.Dictionaries} {
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
		canonical, err := canonicalVersionPath(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(canonical) > 65535 {
			t.Fatal("temporary path exceeds test framing")
		}
		framed = append(framed, 0, 0, 0, 0, 0, 0, byte(len(canonical)>>8), byte(len(canonical)))
		framed = append(framed, canonical...)
	}
	revision := strings.Repeat("ab", 32)
	framed = append(framed, revision...)
	digest := fmt.Sprintf("%x", sha256.Sum256(framed))
	readRevision := func() (string, error) { return revision, nil }
	check := func(generation string) {
		t.Helper()
		got, err := ReadLocalVersion(paths, readRevision)
		if err != nil || got != "local-v1:"+generation+":"+digest {
			t.Fatalf("version = %q, err = %v", got, err)
		}
	}
	check("legacy")
	receipt := filepath.Join(paths.UserData, activationReceiptName)
	const generation = "12345678-1234-4234-8234-123456789abc"
	if err := os.WriteFile(receipt, []byte(generation), 0o600); err != nil {
		t.Fatal(err)
	}
	check(generation)
	if err := os.WriteFile(receipt, bytes.Repeat([]byte{'x'}, 37), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadLocalVersion(paths, readRevision); err == nil {
		t.Fatal("accepted an oversized activation receipt")
	}
}
