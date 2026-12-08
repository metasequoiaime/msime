package svc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"msime/core/wire"
)

func TestCloudSnapshotSessionStoreQueueUsesGoWhenEngineIsAvailable(t *testing.T) {
	rust, token := cloudDictionarySessionStoreFixture(t)
	root := t.TempDir()
	userData := filepath.Join(root, "user")
	dictionaries := filepath.Join(userData, "dictionaries")
	staging := filepath.Join(root, "staging")
	processor := &cloudSnapshotApplyTestProcessor{version: cloudSnapshotApplyTestVersion}
	native := &cloudDictionaryNativeFake{answer: []byte(`{"ok":true,"value":{"native":true}}`)}
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			t.Fatalf("unexpected token")
		}
		switch r.Method + " " + r.URL.RequestURI() {
		case "GET /v1/users/me":
			_, _ = io.WriteString(w, `{"user":{"id":"synthetic-user","display_name":"Synthetic","created_at":"2026-01-01T00:00:00Z"},"identities":[]}`)
		case "GET /v1/users/me/dictionary/snapshot":
			backup, _ := syntheticCloudDictionaryBackup(7)
			_, _ = io.WriteString(w, backup)
		case "GET /v1/users/me/dictionary/changes?after=7&limit=1":
			_, _ = io.WriteString(w, `{"changes":[],"next":7,"has_more":false}`)
		default:
			t.Fatalf("unexpected snapshot request: %s %s", r.Method, r.URL.RequestURI())
		}
	})
	deps := &Deps{
		Network:               network,
		Rust:                  rust,
		SessionStoreEngine:    rust,
		CloudDictionaryEngine: native,
		SnapshotProcessor:     processor,
		AcquireMaintenanceLease: func(string, string, time.Duration) (io.Closer, error) {
			return nil, errors.New("synthetic maintenance unavailable")
		},
	}
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudDictionaryRegister(c, deps)
	call := func(action string) []byte {
		t.Helper()
		params := fmt.Appendf(nil, `{"session_store":7,"snapshot_directory":%q,"options":{"user_data":%q,"dictionaries":%q},"action":%s}`, staging, userData, dictionaries, action)
		raw, err := c.Call(context.Background(), "cloud_dictionary", params)
		if err != nil || rust.called("cloud_dictionary") || native.calls != 0 {
			t.Fatalf("snapshot queue response=%s, err=%v, Rust=%v, native_calls=%d", raw, err, rust.called("cloud_dictionary"), native.calls)
		}
		return raw
	}
	preview := call(`{"operation":"snapshot_preview"}`)
	var result struct {
		OK    bool `json:"ok"`
		Value struct {
			PreviewToken string `json:"previewToken"`
		} `json:"value"`
	}
	if err := json.Unmarshal(preview, &result); err != nil || !result.OK || result.Value.PreviewToken == "" {
		t.Fatalf("unexpected session store preview: %s", preview)
	}
	queued := call(fmt.Sprintf(`{"operation":"snapshot_enqueue","token":%q}`, result.Value.PreviewToken))
	if cloudSnapshotApplyTestStatus(t, queued) != "queued" || processor.prepared != 0 {
		t.Fatalf("unexpected session store queue state: %s", queued)
	}
	if strings.Contains(string(queued), `"accountId"`) {
		t.Fatalf("queue leaked account id: %s", queued)
	}
}
