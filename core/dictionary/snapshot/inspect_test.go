package snapshot

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInspectValidatesEnvelopeAndReturnsDigests(t *testing.T) {
	lines := []string{
		`{"type":"header","format":"msime-dictionary-snapshot","version":1,"revision":7}`,
		`{"type":"entry","data":{"id":"fixture","kind":"quick","code":"test","word":"合成","weight":1,"revision":1,"updated_at":"2026-09-01T00:00:00Z"}}`,
		`{"type":"overlay","deleted":false,"data":{"id":"fixture","kind":"quick","code":"test","word":"合成","weight":1,"revision":1,"updated_at":"2026-09-01T00:00:00Z"}}`,
	}
	body := ""
	for _, line := range lines {
		body += line + "\n"
	}
	digest := sha256.Sum256([]byte(body))
	content := body + `{"type":"footer","records":3,"sha256":"` + hex.EncodeToString(digest[:]) + `"}` + "\n"
	path := filepath.Join(t.TempDir(), "snapshot.ndjson")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	metadata, err := Inspect(path)
	if err != nil {
		t.Fatal(err)
	}
	if metadata.CloudRevision != 7 || metadata.Records != 3 || metadata.Entries != 1 || metadata.Overlays != 1 || metadata.EngineRecords != 1 {
		t.Fatalf("metadata = %+v", metadata)
	}
	fileDigest := sha256.Sum256([]byte(content))
	if metadata.FileSHA256 != hex.EncodeToString(fileDigest[:]) {
		t.Fatalf("file hash = %s", metadata.FileSHA256)
	}

	if err := os.WriteFile(path, []byte(strings.Replace(content, `"weight":1`, `"weight":2`, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Inspect(path); err == nil {
		t.Fatal("tampered overlay should fail")
	}
}

func TestInspectReaderStopsAtOverlongLine(t *testing.T) {
	source := strings.NewReader(strings.Repeat("x", 3*MaxLineBytes))
	if _, err := InspectReader(source); err == nil || source.Len() != 2*MaxLineBytes-1 {
		t.Fatalf("read %d bytes, err=%v", 3*MaxLineBytes-source.Len(), err)
	}
}
