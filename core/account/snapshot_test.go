package account

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func syntheticSnapshot(t *testing.T) []byte {
	t.Helper()
	body := strings.Join([]string{
		`{"type":"header","format":"msime-dictionary-snapshot","version":1,"revision":7}`,
		`{"type":"entry","data":{"id":"synthetic-entry","kind":"quick","code":"test","word":"合成","weight":1,"revision":1,"updated_at":"2026-09-01T00:00:00Z"}}`,
		`{"type":"overlay","deleted":false,"data":{"id":"synthetic-entry","kind":"quick","code":"test","word":"合成","weight":1,"revision":1,"updated_at":"2026-09-01T00:00:00Z"}}`,
	}, "\n") + "\n"
	digest := sha256.Sum256([]byte(body))
	return []byte(body + `{"type":"footer","records":3,"sha256":"` + hex.EncodeToString(digest[:]) + `"}` + "\n")
}

func TestRestoreDictionarySnapshotFileStreamsValidatedRequest(t *testing.T) {
	content := syntheticSnapshot(t)
	path := filepath.Join(t.TempDir(), "snapshot.ndjson")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("a", 64)
	client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.String() != "/v1/users/me/dictionary/snapshot?revision=7" {
			t.Errorf("request = %s %s", r.Method, r.URL)
		}
		if got := r.Header.Get("Content-Type"); got != "application/x-ndjson" {
			t.Errorf("content type = %q", got)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer "+token {
			t.Errorf("authorization = %q", got)
		}
		got, err := io.ReadAll(r.Body)
		if err != nil || string(got) != string(content) {
			t.Errorf("body = %d bytes, err=%v", len(got), err)
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = io.WriteString(w, `{"revision":8,"reset":true}`)
	})
	got, err := client.RestoreDictionarySnapshotFile(context.Background(), path, 7, token)
	if err != nil || got.Revision != 8 || !got.Reset {
		t.Fatalf("result = %+v, err=%v", got, err)
	}
}

func TestRestoreDictionarySnapshotFileRejectsInvalidResponseAndInput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "snapshot.ndjson")
	if err := os.WriteFile(path, syntheticSnapshot(t), 0o600); err != nil {
		t.Fatal(err)
	}
	client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"revision":7,"reset":false}`)
	})
	if _, err := client.RestoreDictionarySnapshotFile(context.Background(), path, 7, strings.Repeat("a", 64)); err != Unavailable {
		t.Fatalf("non-advancing response error = %v", err)
	}
	if _, err := client.RestoreDictionarySnapshotFile(context.Background(), path, 7, "not-a-token"); err != Invalid {
		t.Fatalf("invalid token error = %v", err)
	}
	if _, err := client.RestoreDictionarySnapshotFile(context.Background(), filepath.Join(filepath.Dir(path), "missing"), 7, strings.Repeat("a", 64)); err != Invalid {
		t.Fatalf("missing file error = %v", err)
	}
}
