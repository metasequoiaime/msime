package svc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"uuid"

	"msime/core/account"
	"msime/core/wire"
)

const cloudSnapshotApplyTestVersion = "local-v1:legacy:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

type cloudSnapshotApplyTestProcessor struct {
	prepared  int
	activated bool
	version   string
}

func (p *cloudSnapshotApplyTestProcessor) PreviewLocalVersion([]byte) (string, error) {
	return p.version, nil
}

func (p *cloudSnapshotApplyTestProcessor) DurableLocalVersion([]byte) (string, error) {
	return p.version, nil
}

func (p *cloudSnapshotApplyTestProcessor) PrepareSnapshot(_ context.Context, request SnapshotPrepareRequest) (PreparedSnapshot, error) {
	p.prepared++
	if !request.KeepLocalLearning || request.ExpectedDigest != strings.Split(cloudSnapshotApplyTestVersion, ":")[2] || request.EngineRecords != 0 {
		return PreparedSnapshot{}, errors.New("invalid prepare request")
	}
	if file, err := os.ReadFile(request.SnapshotPath); err != nil || !strings.Contains(string(file), `"revision":7`) {
		return PreparedSnapshot{}, errors.New("snapshot not staged")
	}
	return PreparedSnapshot{
		Activate: func(string) (string, error) {
			p.activated = true
			p.version = "local-v1:" + request.ActivationID + ":" + request.ExpectedDigest
			return p.version, nil
		},
		Discard: func() error { return nil },
	}, nil
}

func TestCloudSnapshotApplyLifecycleUsesGoAndRetriesQueuedWork(t *testing.T) {
	f := newCloudDictionaryRestoreFixture(t)
	processor := &cloudSnapshotApplyTestProcessor{version: cloudSnapshotApplyTestVersion}
	tryMaintenance := false
	now := time.Now()
	deps := &Deps{
		SnapshotProcessor: processor,
		Now:               func() time.Time { return now },
		AcquireMaintenanceLease: func(string, string, time.Duration) (io.Closer, error) {
			if !tryMaintenance {
				return nil, errors.New("synthetic maintenance unavailable")
			}
			return io.NopCloser(strings.NewReader("")), nil
		},
	}
	call := newCloudSnapshotApplyTestCall(t, f, deps, false)
	token := previewCloudSnapshotInTest(t, call)
	if answer := call(`{"operation":"snapshot_enqueue","token":""}`); string(answer) != `{"error":"invalid_cloud_dictionary","ok":false}` {
		t.Fatalf("invalid token response: %s", answer)
	}

	answer := call(fmt.Sprintf(`{"operation":"snapshot_enqueue","token":%q}`, token))
	if got := cloudSnapshotApplyTestStatus(t, answer); got != "queued" || processor.prepared != 0 {
		t.Fatalf("snapshot did not remain queued: %s", answer)
	}
	tryMaintenance = true
	if answer := call(`{"operation":"snapshot_status"}`); cloudSnapshotApplyTestStatus(t, answer) != "queued" || processor.prepared != 0 {
		t.Fatalf("status retried before the minute elapsed: %s", answer)
	}
	now = now.Add(time.Minute)
	if answer := call(`{"operation":"snapshot_status"}`); cloudSnapshotApplyTestStatus(t, answer) != "applied" || !processor.activated || processor.prepared != 1 {
		t.Fatalf("snapshot was not activated: %s", answer)
	}
	if answer := call(`{"operation":"snapshot_status"}`); cloudSnapshotApplyTestStatus(t, answer) != "" {
		t.Fatalf("terminal state was not acknowledged: %s", answer)
	}
	if answer := call(fmt.Sprintf(`{"operation":"snapshot_enqueue","token":%q}`, token)); string(answer) != `{"error":"snapshot_invalid","ok":false}` {
		t.Fatalf("preview token was reusable: %s", answer)
	}
	f.assertClean(t)
}

func TestCloudSnapshotApplyRejectsReloginAndRemoteChanges(t *testing.T) {
	for _, remoteChanged := range []bool{false, true} {
		t.Run(fmt.Sprint("remote changed=", remoteChanged), func(t *testing.T) {
			f := newCloudDictionaryRestoreFixture(t)
			call := newCloudSnapshotApplyTestCall(t, f, &Deps{
				SnapshotProcessor: snapshotQueueProcessorFake{},
				AcquireMaintenanceLease: func(string, string, time.Duration) (io.Closer, error) {
					t.Error("stale preview tried to apply")
					return nil, errors.New("unexpected processing")
				},
			}, remoteChanged)
			token := previewCloudSnapshotInTest(t, call)
			want := "account_conflict"
			if !remoteChanged {
				store := account.NewFileSessionStorage(f.directory, account.NativeLayout)
				saved, err := store.Load()
				if err != nil || saved == nil {
					t.Fatalf("missing test account: %v", err)
				}
				newID := uuid.NewV4()
				saved.SessionID = &newID
				if err := store.Save(*saved); err != nil {
					t.Fatal(err)
				}
				want = "account_cancelled"
			}
			answer := call(fmt.Sprintf(`{"operation":"snapshot_enqueue","token":%q}`, token))
			if string(answer) != fmt.Sprintf(`{"error":%q,"ok":false}`, want) {
				t.Fatalf("stale preview response: %s", answer)
			}
			f.assertClean(t)
		})
	}
}

func TestCloudSnapshotApplyCancelClearsPendingWorkAndPreview(t *testing.T) {
	f := newCloudDictionaryRestoreFixture(t)
	call := newCloudSnapshotApplyTestCall(t, f, &Deps{
		SnapshotProcessor: snapshotQueueProcessorFake{},
		AcquireMaintenanceLease: func(string, string, time.Duration) (io.Closer, error) {
			return nil, errors.New("synthetic maintenance unavailable")
		},
	}, false)
	queued := previewCloudSnapshotInTest(t, call)
	if answer := call(fmt.Sprintf(`{"operation":"snapshot_enqueue","token":%q}`, queued)); cloudSnapshotApplyTestStatus(t, answer) != "queued" {
		t.Fatalf("snapshot did not queue: %s", answer)
	}
	unconfirmed := previewCloudSnapshotInTest(t, call)
	if answer := call(`{"operation":"snapshot_cancel"}`); cloudSnapshotApplyTestStatus(t, answer) != "" {
		t.Fatalf("cancel did not clear the acknowledged request: %s", answer)
	}
	if answer := call(fmt.Sprintf(`{"operation":"snapshot_enqueue","token":%q}`, unconfirmed)); string(answer) != `{"error":"snapshot_invalid","ok":false}` {
		t.Fatalf("cancel left an active preview: %s", answer)
	}
	f.assertClean(t)
}

func newCloudSnapshotApplyTestCall(t *testing.T, f cloudDictionaryRestoreFixture, deps *Deps, remoteChanged bool) func(string) []byte {
	t.Helper()
	deps.Network = pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer "+f.accessToken {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.RequestURI())
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch r.URL.RequestURI() {
		case "/v1/users/me":
			_, _ = io.WriteString(w, `{"user":{"id":"synthetic-user","display_name":"Synthetic","created_at":"2026-01-01T00:00:00Z"},"identities":[]}`)
		case "/v1/users/me/dictionary/snapshot":
			_, _ = io.WriteString(w, f.backup)
		case "/v1/users/me/dictionary/changes?after=7&limit=1":
			if remoteChanged {
				_, _ = io.WriteString(w, `{"changes":[{"revision":8}],"next":8,"has_more":false}`)
			} else {
				_, _ = io.WriteString(w, `{"changes":[],"next":7,"has_more":false}`)
			}
		default:
			t.Errorf("unexpected request URL: %s", r.URL.RequestURI())
			w.WriteHeader(http.StatusBadRequest)
		}
	})
	fallback := &remainingRustFake{}
	deps.Rust = fallback
	c := wire.New(wire.Options{})
	t.Cleanup(func() { _ = c.Close() })
	cloudDictionaryRegister(c, deps)
	root := t.TempDir()
	user, dictionaries := filepath.Join(root, "user"), filepath.Join(root, "user", "dictionaries")
	return func(action string) []byte {
		t.Helper()
		params := fmt.Appendf(nil, `{"directory":%q,"snapshot_directory":%q,"options":{"user_data":%q,"dictionaries":%q},"action":%s}`,
			f.directory, f.staging, user, dictionaries, action)
		raw, err := c.Call(context.Background(), "cloud_dictionary", params)
		if err != nil || fallback.called("cloud_dictionary") {
			t.Fatalf("cloud snapshot response=%s, err=%v, Rust=%t", raw, err, fallback.called("cloud_dictionary"))
		}
		return raw
	}
}

func previewCloudSnapshotInTest(t *testing.T, call func(string) []byte) string {
	t.Helper()
	answer := call(`{"operation":"snapshot_preview"}`)
	var result struct {
		OK    bool
		Value struct {
			PreviewToken string `json:"previewToken"`
			Snapshot     struct {
				Revision int64 `json:"cloudRevision"`
			} `json:"snapshot"`
		}
	}
	if err := json.Unmarshal(answer, &result); err != nil || !result.OK || result.Value.PreviewToken == "" || result.Value.Snapshot.Revision != 7 {
		t.Fatalf("wrong snapshot preview: %s, err=%v", answer, err)
	}
	return result.Value.PreviewToken
}

func cloudSnapshotApplyTestStatus(t *testing.T, raw []byte) string {
	t.Helper()
	envelope, err := wire.ParseEnvelope(raw)
	if err != nil || !envelope.OK {
		t.Fatalf("wrong queue reply: %s, err=%v", raw, err)
	}
	var state struct {
		Request *struct {
			Status string `json:"status"`
		} `json:"request"`
	}
	if err := json.Unmarshal(envelope.Value, &state); err != nil || strings.Contains(string(envelope.Value), `"accountId"`) {
		t.Fatalf("invalid public queue state: %s, err=%v", raw, err)
	}
	if state.Request == nil {
		return ""
	}
	return state.Request.Status
}
