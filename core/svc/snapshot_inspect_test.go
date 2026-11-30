package svc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"msime/core/wire"
)

func TestSnapshotInspectUsesGoForValidFile(t *testing.T) {
	root := t.TempDir()
	body := "{\"type\":\"header\",\"format\":\"msime-dictionary-snapshot\",\"version\":1,\"revision\":7}\n"
	digest := sha256.Sum256([]byte(body))
	content := body + `{"type":"footer","records":1,"sha256":"` + hex.EncodeToString(digest[:]) + `"}` + "\n"
	path := filepath.Join(root, "snapshot.ndjson")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	c := wire.New(wire.Options{})
	defer c.Close()
	snapshotInspectRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "snapshot_inspect", []byte(`"`+path+`"`))
	if err != nil || !strings.Contains(string(raw), `"cloudRevision":7`) {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}
