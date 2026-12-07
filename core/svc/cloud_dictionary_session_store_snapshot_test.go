package svc

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"msime/core/account"
	"msime/core/wire"
	"uuid"
)

func cloudDictionarySessionStoreFixture(t *testing.T) (*hostSessionStoreRustFake, string) {
	t.Helper()
	rust := &hostSessionStoreRustFake{}
	backend, locks, err := newSessionStoreBackend(context.Background(), rust, 7)
	if err != nil {
		t.Fatal(err)
	}
	store := account.NewHostSessionStorage(backend, account.AccountSlot, locks)
	sessionID := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	if err := store.Save(account.SavedSession{
		SessionID:       &sessionID,
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
		Tokens: account.Tokens{
			AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64),
			TokenType: "Bearer", ExpiresIn: 900, User: account.User{ID: "synthetic-user"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	return rust, strings.Repeat("a", 64)
}

func TestCloudDictionarySnapshotExportFileUsesGoForSessionStore(t *testing.T) {
	rust, token := cloudDictionarySessionStoreFixture(t)
	root := t.TempDir()
	staging := filepath.Join(root, "staging")
	destination := filepath.Join(root, "backup.ndjson")
	body, _ := syntheticCloudDictionaryBackup(7)
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/users/me/dictionary/snapshot" || r.Header.Get("Authorization") != "Bearer "+token {
			t.Fatalf("unexpected snapshot request: %s %s", r.Method, r.URL.RequestURI())
		}
		_, _ = io.WriteString(w, body)
	})
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudDictionaryRegister(c, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	params := fmt.Appendf(nil, `{"session_store":7,"snapshot_directory":%q,"options":null,"action":{"operation":"snapshot_export_file","path":%q}}`, staging, destination)
	raw, err := c.Call(context.Background(), "cloud_dictionary", params)
	if err != nil || rust.called("cloud_dictionary") {
		t.Fatalf("snapshot export response=%s, err=%v, Rust=%v", raw, err, rust.called("cloud_dictionary"))
	}
	var envelope struct {
		OK bool `json:"ok"`
	}
	if json.Unmarshal(raw, &envelope) != nil || !envelope.OK {
		t.Fatalf("snapshot export failed: %s", raw)
	}
	if got, err := os.ReadFile(destination); err != nil || string(got) != body {
		t.Fatalf("snapshot export file=%q, err=%v", got, err)
	}
}

func TestCloudDictionarySnapshotExportUsesGoForSessionStore(t *testing.T) {
	rust, token := cloudDictionarySessionStoreFixture(t)
	root := t.TempDir()
	staging := filepath.Join(root, "staging")
	body, digest := syntheticCloudDictionaryBackup(7)
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/users/me/dictionary/snapshot" || r.Header.Get("Authorization") != "Bearer "+token {
			t.Fatalf("unexpected snapshot request: %s %s", r.Method, r.URL.RequestURI())
		}
		_, _ = io.WriteString(w, body)
	})
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudDictionaryRegister(c, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	params := fmt.Appendf(nil, `{"session_store":7,"snapshot_directory":%q,"action":{"operation":"snapshot_export"}}`, staging)
	raw, err := c.Call(context.Background(), "cloud_dictionary", params)
	if err != nil || rust.called("cloud_dictionary") {
		t.Fatalf("snapshot export response=%s, err=%v, Rust=%v", raw, err, rust.called("cloud_dictionary"))
	}
	var envelope struct {
		OK    bool `json:"ok"`
		Value struct {
			Text     string `json:"text"`
			Filename string `json:"filename"`
			Snapshot struct {
				SHA256 string `json:"sha256"`
			} `json:"snapshot"`
		} `json:"value"`
	}
	if json.Unmarshal(raw, &envelope) != nil || !envelope.OK || envelope.Value.Text != body || envelope.Value.Filename != "msime-dictionary-snapshot.ndjson" || envelope.Value.Snapshot.SHA256 != digest {
		t.Fatalf("unexpected snapshot export: %s", raw)
	}
	if entries, readErr := os.ReadDir(staging); readErr != nil || len(entries) != 0 {
		t.Fatalf("staging files left behind: %v, err=%v", entries, readErr)
	}
}

func TestCloudDictionarySnapshotRestorePreviewUsesGoForSessionStore(t *testing.T) {
	rust, token := cloudDictionarySessionStoreFixture(t)
	root := t.TempDir()
	staging := filepath.Join(root, "staging")
	body, digest := syntheticCloudDictionaryBackup(7)
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			t.Fatalf("unexpected token")
		}
		if r.Method != http.MethodGet || r.URL.RequestURI() != "/v1/users/me/dictionaries/quick/catalog?q=&offset=0&limit=100&scheme=pinyin&profile=xiaohe" {
			t.Fatalf("unexpected restore preview request: %s %s", r.Method, r.URL.RequestURI())
		}
		_, _ = io.WriteString(w, `{"entries":[],"has_more":false,"offset":0,"revision":11,"normalized":""}`)
	})
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudDictionaryRegister(c, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	params := fmt.Appendf(nil, `{"session_store":7,"snapshot_directory":%q,"action":{"operation":"snapshot_restore_preview","text":%q}}`, staging, body)
	raw, err := c.Call(context.Background(), "cloud_dictionary", params)
	if err != nil || rust.called("cloud_dictionary") {
		t.Fatalf("snapshot restore preview response=%s, err=%v, Rust=%v", raw, err, rust.called("cloud_dictionary"))
	}
	var envelope struct {
		OK    bool `json:"ok"`
		Value struct {
			ExpectedRevision int64 `json:"expectedRevision"`
			Snapshot         struct {
				SHA256 string `json:"sha256"`
			} `json:"snapshot"`
		} `json:"value"`
	}
	if json.Unmarshal(raw, &envelope) != nil || !envelope.OK || envelope.Value.ExpectedRevision != 11 || envelope.Value.Snapshot.SHA256 != digest {
		t.Fatalf("unexpected snapshot restore preview: %s", raw)
	}
	if entries, readErr := os.ReadDir(staging); readErr != nil || len(entries) != 0 {
		t.Fatalf("staging files left behind: %v, err=%v", entries, readErr)
	}
}

func TestCloudDictionarySnapshotRestoreUsesGoForSessionStore(t *testing.T) {
	rust, token := cloudDictionarySessionStoreFixture(t)
	root := t.TempDir()
	staging := filepath.Join(root, "staging")
	body, digest := syntheticCloudDictionaryBackup(7)
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			t.Fatalf("unexpected token")
		}
		switch r.Method + " " + r.URL.RequestURI() {
		case "GET /v1/users/me/dictionaries/quick/catalog?q=&offset=0&limit=100&scheme=pinyin&profile=xiaohe":
			_, _ = io.WriteString(w, `{"entries":[],"has_more":false,"offset":0,"revision":11,"normalized":""}`)
		case "PUT /v1/users/me/dictionary/snapshot?revision=11":
			data, _ := io.ReadAll(r.Body)
			if string(data) != body {
				t.Fatalf("uploaded snapshot = %q", data)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"revision":12,"reset":true}`)
		default:
			t.Fatalf("unexpected restore request: %s %s", r.Method, r.URL.RequestURI())
		}
	})
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudDictionaryRegister(c, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	params := fmt.Appendf(nil, `{"session_store":7,"snapshot_directory":%q,"action":{"operation":"snapshot_restore","text":%q,"expected_sha256":%q,"revision":11}}`, staging, body, digest)
	raw, err := c.Call(context.Background(), "cloud_dictionary", params)
	if err != nil || rust.called("cloud_dictionary") {
		t.Fatalf("snapshot restore response=%s, err=%v, Rust=%v", raw, err, rust.called("cloud_dictionary"))
	}
	var envelope struct {
		OK    bool `json:"ok"`
		Value struct {
			Revision int64 `json:"revision"`
			Reset    bool  `json:"reset"`
		} `json:"value"`
	}
	if json.Unmarshal(raw, &envelope) != nil || !envelope.OK || envelope.Value.Revision != 12 || !envelope.Value.Reset {
		t.Fatalf("unexpected snapshot restore: %s", raw)
	}
	if entries, readErr := os.ReadDir(staging); readErr != nil || len(entries) != 0 {
		t.Fatalf("staging files left behind: %v, err=%v", entries, readErr)
	}
}

func TestCloudDictionarySnapshotRestoreFileUsesGoForSessionStore(t *testing.T) {
	rust, token := cloudDictionarySessionStoreFixture(t)
	root := t.TempDir()
	staging := filepath.Join(root, "staging")
	source := filepath.Join(root, "backup.ndjson")
	backup, digest := syntheticCloudDictionaryBackup(7)
	if err := os.WriteFile(source, []byte(backup), 0o600); err != nil {
		t.Fatal(err)
	}
	uploaded := false
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			t.Fatalf("unexpected token")
		}
		switch r.Method + " " + r.URL.RequestURI() {
		case "GET /v1/users/me/dictionaries/quick/catalog?q=&offset=0&limit=100&scheme=pinyin&profile=xiaohe":
			_, _ = io.WriteString(w, `{"entries":[],"has_more":false,"offset":0,"revision":11,"normalized":""}`)
		case "PUT /v1/users/me/dictionary/snapshot?revision=11":
			data, _ := io.ReadAll(r.Body)
			uploaded = string(data) == backup
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"revision":12,"reset":true}`)
		default:
			t.Fatalf("unexpected restore request: %s %s", r.Method, r.URL.RequestURI())
		}
	})
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudDictionaryRegister(c, &Deps{Network: network, Rust: rust, SessionStoreEngine: rust})
	call := func(action string) []byte {
		t.Helper()
		params := fmt.Appendf(nil, `{"session_store":7,"snapshot_directory":%q,"options":null,"action":%s}`, staging, action)
		raw, err := c.Call(context.Background(), "cloud_dictionary", params)
		if err != nil || rust.called("cloud_dictionary") {
			t.Fatalf("snapshot restore response=%s, err=%v, Rust=%v", raw, err, rust.called("cloud_dictionary"))
		}
		return raw
	}
	preview := call(fmt.Sprintf(`{"operation":"snapshot_restore_preview_file","path":%q}`, source))
	if !strings.Contains(string(preview), `"expectedRevision":11`) || !strings.Contains(string(preview), digest) {
		t.Fatalf("unexpected restore preview: %s", preview)
	}
	answer := call(fmt.Sprintf(`{"operation":"snapshot_restore_file","path":%q,"expected_sha256":%q,"revision":11}`, source, digest))
	if !strings.Contains(string(answer), `"revision":12`) || !uploaded {
		t.Fatalf("unexpected restore answer=%s uploaded=%v", answer, uploaded)
	}
}
