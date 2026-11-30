package svc

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"msime/core/account"
	"msime/core/wire"
)

func TestCloudDictionaryFileRestoreChecksPreviewAndUploadsStagedBytes(t *testing.T) {
	restore := newCloudDictionaryRestoreFixture(t)
	changed, _ := syntheticCloudDictionaryBackup(8)
	var catalogCalls, uploadCalls atomic.Int32
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+restore.accessToken {
			t.Error("cloud restoration must use the signed-in account")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.Method + " " + r.URL.RequestURI() {
		case "GET /v1/users/me/dictionaries/quick/catalog?q=&offset=0&limit=100&scheme=pinyin&profile=xiaohe":
			catalogCalls.Add(1)
			_, _ = io.WriteString(w, `{"entries":[{"kind":"quick","code":"test1","word":"合成","weight":1}],"has_more":false,"offset":0,"revision":11,"normalized":""}`)
		case "PUT /v1/users/me/dictionary/snapshot?revision=11":
			uploadCalls.Add(1)
			if err := os.WriteFile(restore.path, []byte(changed), 0o600); err != nil {
				t.Error(err)
			}
			restore.assertUpload(t, r)
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"revision":12,"reset":true}`)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.RequestURI())
			w.WriteHeader(http.StatusBadRequest)
		}
	})
	fallback := &remainingRustFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudDictionaryRegister(c, &Deps{Network: network, Rust: fallback})
	call := func(action string) []byte {
		t.Helper()
		raw, err := c.Call(context.Background(), "cloud_dictionary", restore.params(action))
		if err != nil || fallback.called("cloud_dictionary") {
			t.Fatalf("restore response=%s, err=%v, Rust=%t", raw, err, fallback.called("cloud_dictionary"))
		}
		return raw
	}

	preview := call(fmt.Sprintf(`{"operation":"snapshot_restore_preview_file","path":%q}`, restore.path))
	var parsed struct {
		OK    bool
		Value struct {
			ExpectedRevision int64                      `json:"expectedRevision"`
			Snapshot         map[string]json.RawMessage `json:"snapshot"`
		}
	}
	if err := json.Unmarshal(preview, &parsed); err != nil || !parsed.OK || parsed.Value.ExpectedRevision != 11 ||
		string(parsed.Value.Snapshot["sha256"]) != fmt.Sprintf("%q", restore.digest) ||
		string(parsed.Value.Snapshot["cloudRevision"]) != "7" ||
		parsed.Value.Snapshot["fileSha256"] != nil || parsed.Value.Snapshot["engineRecords"] != nil {
		t.Fatalf("wrong preview: %s, err=%v", preview, err)
	}

	action := restore.confirmAction()
	if err := os.WriteFile(restore.path, []byte(changed), 0o600); err != nil {
		t.Fatal(err)
	}
	if raw := call(action); string(raw) != `{"error":"account_invalid","ok":false}` || uploadCalls.Load() != 0 {
		t.Fatalf("sent a file changed since preview: %s", raw)
	}
	if err := os.WriteFile(restore.path, []byte(restore.backup), 0o600); err != nil {
		t.Fatal(err)
	}
	if raw := call(action); string(raw) != `{"ok":true,"value":{"revision":12,"reset":true}}` && string(raw) != `{"ok":true,"value":{"reset":true,"revision":12}}` {
		t.Fatalf("wrong restore receipt: %s", raw)
	}
	if catalogCalls.Load() != 1 || uploadCalls.Load() != 1 {
		t.Fatalf("catalog=%d, restore=%d", catalogCalls.Load(), uploadCalls.Load())
	}
	restore.assertClean(t)
}

func TestCloudDictionaryFileRestoreRewindsUploadAfterTokenRefresh(t *testing.T) {
	restore := newCloudDictionaryRestoreFixture(t)
	freshToken := strings.Repeat("c", 64)
	changed, _ := syntheticCloudDictionaryBackup(8)
	var uploads atomic.Int32
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.RequestURI() {
		case "POST /v1/auth/refresh":
			if err := os.WriteFile(restore.path, []byte(changed), 0o600); err != nil {
				t.Error(err)
			}
			body, err := io.ReadAll(r.Body)
			if err != nil || string(body) != fmt.Sprintf(`{"refresh_token":%q}`, restore.refreshToken) {
				t.Errorf("unexpected refresh body: %s, err=%v", body, err)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"access_token":%q,"refresh_token":%q,"token_type":"Bearer","expires_in":3600,"user":{"id":"synthetic-user","display_name":"Synthetic","created_at":"2026-01-01T00:00:00Z"}}`, freshToken, strings.Repeat("d", 64))
		case "PUT /v1/users/me/dictionary/snapshot?revision=11":
			restore.assertUpload(t, r)
			switch uploads.Add(1) {
			case 1:
				if r.Header.Get("Authorization") != "Bearer "+restore.accessToken {
					t.Error("expected current access token")
				}
				http.Error(w, "expired", http.StatusUnauthorized)
			case 2:
				if r.Header.Get("Authorization") != "Bearer "+freshToken {
					t.Error("expected refreshed access token")
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusConflict)
				_, _ = io.WriteString(w, `{"error":{"code":"revision_conflict"}}`)
			default:
				t.Error("unexpected further upload")
				w.WriteHeader(http.StatusBadRequest)
			}
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.RequestURI())
			w.WriteHeader(http.StatusBadRequest)
		}
	})
	fallback := &remainingRustFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudDictionaryRegister(c, &Deps{Network: network, Rust: fallback})
	answer, err := c.Call(context.Background(), "cloud_dictionary", restore.params(restore.confirmAction()))
	if err != nil || string(answer) != `{"error":"account_conflict","ok":false}` || uploads.Load() != 2 || fallback.called("cloud_dictionary") {
		t.Fatalf("expected conflict after one retry: %s, uploads=%d, err=%v", answer, uploads.Load(), err)
	}
	restore.assertClean(t)
}

func TestCloudDictionaryFileRestoreRejectsUnreadableBackupBeforeNetwork(t *testing.T) {
	restore := newCloudDictionaryRestoreFixture(t)
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request: %s %s", r.Method, r.URL.RequestURI())
		w.WriteHeader(http.StatusBadRequest)
	})
	fallback := &remainingRustFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudDictionaryRegister(c, &Deps{Network: network, Rust: fallback})
	preview := fmt.Sprintf(`{"operation":"snapshot_restore_preview_file","path":%q}`, restore.path)
	for _, text := range []string{"\xff", "\x00", "\u0085"} {
		if err := os.WriteFile(restore.path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		answer, err := c.Call(context.Background(), "cloud_dictionary", restore.params(preview))
		if err != nil || string(answer) != `{"error":"invalid_cloud_dictionary","ok":false}` || fallback.called("cloud_dictionary") {
			t.Fatalf("expected invalid backup: %s, err=%v", answer, err)
		}
		restore.assertClean(t)
	}
}

type cloudDictionaryRestoreFixture struct {
	directory, staging, path, backup, digest, accessToken, refreshToken string
}

func newCloudDictionaryRestoreFixture(t *testing.T) cloudDictionaryRestoreFixture {
	t.Helper()
	root := t.TempDir()
	backup, digest := syntheticCloudDictionaryBackup(7)
	f := cloudDictionaryRestoreFixture{
		directory: filepath.Join(root, "account"), staging: filepath.Join(root, "staging"),
		path: filepath.Join(root, "backup.ndjson"), backup: backup, digest: digest,
		accessToken: strings.Repeat("a", 64), refreshToken: strings.Repeat("b", 64),
	}
	if err := os.WriteFile(f.path, []byte(f.backup), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := account.NewFileSessionStorage(f.directory, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken: f.accessToken, RefreshToken: f.refreshToken, TokenType: "Bearer", ExpiresIn: 3600,
			User: account.User{ID: "synthetic-user"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	return f
}

func syntheticCloudDictionaryBackup(revision int64) (string, string) {
	header := fmt.Sprintf(`{"type":"header","format":"msime-dictionary-snapshot","version":1,"revision":%d}`+"\n", revision)
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(header)))
	return header + fmt.Sprintf(`{"type":"footer","records":1,"sha256":%q}`+"\n", digest), digest
}

func (f cloudDictionaryRestoreFixture) params(action string) []byte {
	return fmt.Appendf(nil, `{"directory":%q,"snapshot_directory":%q,"options":null,"action":%s}`, f.directory, f.staging, action)
}

func (f cloudDictionaryRestoreFixture) confirmAction() string {
	return fmt.Sprintf(`{"operation":"snapshot_restore_file","path":%q,"expected_sha256":%q,"revision":11}`, f.path, f.digest)
}

func (f cloudDictionaryRestoreFixture) assertUpload(t *testing.T, r *http.Request) {
	t.Helper()
	raw, err := io.ReadAll(r.Body)
	if err != nil || string(raw) != f.backup || r.ContentLength != int64(len(f.backup)) ||
		r.Header.Get("Content-Type") != "application/x-ndjson" {
		t.Errorf("invalid snapshot upload: bytes=%d, err=%v", len(raw), err)
	}
}

func (f cloudDictionaryRestoreFixture) assertClean(t *testing.T) {
	t.Helper()
	if entries, err := os.ReadDir(f.staging); err != nil || len(entries) != 0 {
		t.Fatalf("restore left staging files: %v, err=%v", entries, err)
	}
}
