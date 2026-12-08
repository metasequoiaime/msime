package svc

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"msime/core/account"
	"msime/core/netx"
	"msime/core/wire"
	"uuid"
)

type cloudSyncNativeFake struct {
	answer []byte
	calls  int
}

func (f *cloudSyncNativeFake) CloudSync([]byte) ([]byte, error) {
	f.calls++
	return f.answer, nil
}

func TestCloudSyncRunAndCommitUseNativeBoundary(t *testing.T) {
	fake := &cloudSyncNativeFake{answer: []byte(`{"ok":true,"value":{"native":true}}`)}
	for _, request := range [][]byte{
		[]byte(`{"state_directory":"/synthetic/state","action":{"operation":"run","trigger":"manual","capabilities":{}}}`),
		[]byte(`{"state_directory":"/synthetic/state","action":{"operation":"commit","run_id":"synthetic-run"}}`),
	} {
		answer := cloudSync(&Request{Ctx: context.Background(), Method: "cloud_sync", Params: request}, &Deps{CloudSyncEngine: fake, Rust: &cloudSyncRustRecorder{}})
		if string(answer) != string(fake.answer) {
			t.Fatalf("answer=%s", answer)
		}
	}
	if fake.calls != 2 {
		t.Fatalf("native calls=%d, want 2", fake.calls)
	}
}

func TestCloudSyncRunEnvelopeKeepsNativeFields(t *testing.T) {
	fake := &cloudSyncNativeFake{answer: []byte(`{"ok":true,"value":{"native":true}}`)}
	request := []byte(`{"state_directory":"/synthetic/state","preferences_directory":"/synthetic/preferences","options":{"preferences_directory":"/synthetic/preferences"},"snapshot_queue_directory":"/synthetic/queue","action":{"operation":"run","trigger":"manual","capabilities":{}}}`)
	answer := cloudSync(&Request{Ctx: context.Background(), Method: "cloud_sync", Params: request}, &Deps{CloudSyncEngine: fake})
	if string(answer) != string(fake.answer) || fake.calls != 1 {
		t.Fatalf("answer=%s calls=%d", answer, fake.calls)
	}
}

func TestCloudSyncNativeActionRejectsUnknownOrMissingFields(t *testing.T) {
	fake := &cloudSyncNativeFake{answer: []byte(`{"ok":true}`)}
	for _, request := range []string{
		`{"state_directory":"/synthetic/state","action":{"operation":"run","trigger":"manual","capabilities":{},"unexpected":true}}`,
		`{"state_directory":"/synthetic/state","action":{"operation":"run","trigger":"manual"}}`,
		`{"state_directory":"/synthetic/state","action":{"operation":"run","trigger":"unknown","capabilities":{}}}`,
		`{"state_directory":"/synthetic/state","action":{"operation":"run","trigger":"manual","choice":"disable","capabilities":{}}}`,
		`{"state_directory":"/synthetic/state","action":{"operation":"commit","host_results":{}}}`,
		`{"state_directory":"/synthetic/state","action":{"operation":"commit","run_id":""}}`,
	} {
		answer := cloudSync(&Request{Ctx: context.Background(), Method: "cloud_sync", Params: []byte(request)}, &Deps{CloudSyncEngine: fake})
		if string(answer) != `{"error":"cloud_sync_invalid","ok":false}` || fake.calls != 0 {
			t.Fatalf("request=%s answer=%s calls=%d", request, answer, fake.calls)
		}
	}
}

func TestCloudSyncDisableChoiceStaysInGoBoundary(t *testing.T) {
	fake := &cloudSyncNativeFake{answer: []byte(`{"ok":true,"value":{"native":true}}`)}
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudSyncRegister(c, &Deps{CloudSyncEngine: fake})
	raw, err := c.Call(context.Background(), "cloud_sync", []byte(`{"directory":"`+t.TempDir()+`","state_directory":"`+t.TempDir()+`","action":{"operation":"run","trigger":"choice","choice":"disable","capabilities":{}}}`))
	if err != nil || string(raw) != `{"error":"account_unauthorized","ok":false}` || fake.calls != 0 {
		t.Fatalf("response=%s err=%v calls=%d", raw, err, fake.calls)
	}
}

func TestCloudSyncMarkDirtyUsesGo(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudSyncRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "cloud_sync", []byte(`{"state_directory":"`+t.TempDir()+`","action":{"operation":"mark_dirty","section":"settings"}}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"marked":false}}` {
		t.Fatalf("response=%s err=%v", raw, err)
	}
}

func TestCloudSyncStatusWithoutSessionUsesGo(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	fallback := &cloudSyncRustRecorder{}
	cloudSyncRegister(c, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	raw, err := c.Call(context.Background(), "cloud_sync", []byte(`{"state_directory":"`+t.TempDir()+`","action":{"operation":"status"}}`))
	if err != nil || !bytes.Contains(raw, []byte(`"ok":true`)) || fallback.called {
		t.Fatalf("response=%s err=%v rust=%v", raw, err, fallback.called)
	}
}

func TestCloudSyncUnboundStateOperationsUseGo(t *testing.T) {
	for _, operation := range []string{"set_enabled", "sign_out"} {
		c := wire.New(wire.Options{})
		fallback := &cloudSyncRustRecorder{}
		cloudSyncRegister(c, &Deps{Rust: fallback, SessionStoreEngine: fallback})
		params := `{"state_directory":"` + t.TempDir() + `","action":{"operation":"` + operation + `"`
		if operation == "set_enabled" {
			params += `,"enabled":false`
		}
		params += `}}`
		raw, err := c.Call(context.Background(), "cloud_sync", []byte(params))
		c.Close()
		if err != nil || !bytes.Contains(raw, []byte(`"ok":true`)) || fallback.called {
			t.Fatalf("operation=%s response=%s err=%v rust=%v", operation, raw, err, fallback.called)
		}
	}
}

func TestCloudSyncSessionStoreUsesGoLocalState(t *testing.T) {
	for _, operation := range []string{"status", "set_enabled", "sign_out"} {
		stateDirectory := t.TempDir()
		params := `{"session_store":7,"state_directory":"` + stateDirectory + `","action":{"operation":"` + operation + `"`
		if operation == "set_enabled" {
			params += `,"enabled":false`
		}
		params += `}}`
		rust := &hostSessionStoreRustFake{}
		backend, locks, err := newSessionStoreBackend(context.Background(), rust, 7)
		if err != nil {
			t.Fatal(err)
		}
		id := uuid.MustParse("11111111-1111-4111-8111-111111111111")
		store := account.NewHostSessionStorage(backend, account.AccountSlot, locks)
		if err := store.Save(account.SavedSession{SessionID: &id, ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()), Tokens: account.Tokens{AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 900, User: account.User{ID: "synthetic-user"}}}); err != nil {
			t.Fatal(err)
		}
		raw := cloudSync(&Request{Ctx: context.Background(), Method: "cloud_sync", Params: []byte(params)}, &Deps{Rust: rust, SessionStoreEngine: rust, Now: func() time.Time { return time.UnixMilli(1_700_000_000_000) }})
		if !bytes.Contains(raw, []byte(`"ok":true`)) || !rust.called("session_store") || rust.called("account_access_token") || rust.called("cloud_sync") {
			t.Fatalf("operation=%s response=%s calls=%v", operation, raw, rust.calls)
		}
	}
}

func TestCloudSyncSessionStoreStateDoesNotRefreshExpiredToken(t *testing.T) {
	rust := &hostSessionStoreRustFake{}
	backend, locks, err := newSessionStoreBackend(context.Background(), rust, 7)
	if err != nil {
		t.Fatal(err)
	}
	store := account.NewHostSessionStorage(backend, account.AccountSlot, locks)
	if err := store.Save(account.SavedSession{
		ExpiresAtUnixMS: 1,
		Tokens: account.Tokens{
			AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 900,
			User: account.User{ID: "synthetic-expired-user"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	raw := cloudSync(&Request{Ctx: context.Background(), Method: "cloud_sync", Params: []byte(`{"session_store":7,"state_directory":"` + t.TempDir() + `","action":{"operation":"status"}}`)}, &Deps{Rust: rust, SessionStoreEngine: rust, Now: func() time.Time { return time.UnixMilli(1_700_000_000_000) }})
	if !bytes.Contains(raw, []byte(`"ok":true`)) || !rust.called("session_store") || rust.called("account_access_token") || rust.called("cloud_sync") {
		t.Fatalf("response=%s calls=%v", raw, rust.calls)
	}
}

func TestCloudSyncLocalStateDoesNotNeedNetworkClient(t *testing.T) {
	network := &netx.Service{}
	if err := network.Close(); err != nil {
		t.Fatal(err)
	}
	fallback := &cloudSyncRustRecorder{}
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudSyncRegister(c, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback})
	raw, err := c.Call(context.Background(), "cloud_sync", []byte(`{"directory":"`+t.TempDir()+`","state_directory":"`+t.TempDir()+`","action":{"operation":"status"}}`))
	if err != nil || fallback.called || !bytes.Contains(raw, []byte(`"status_line":"云同步已关闭"`)) {
		t.Fatalf("response=%s err=%v rust=%v", raw, err, fallback.called)
	}
}

func TestCloudSyncStatusUsesGoForDirectorySession(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudSyncRegister(c, &Deps{Network: &netx.Service{}, Rust: cloudSyncRustFake{}})
	raw, err := c.Call(context.Background(), "cloud_sync", []byte(`{"directory":"`+t.TempDir()+`","state_directory":"`+t.TempDir()+`","action":{"operation":"status"}}`))
	if err != nil || !bytes.Contains(raw, []byte(`"status_line":"云同步已关闭"`)) {
		t.Fatalf("response=%s err=%v", raw, err)
	}
}

func TestCloudSyncDirectoryStateUsesGoForLegacyDirectorySession(t *testing.T) {
	for _, operation := range []string{"status", "set_enabled", "sign_out"} {
		fallback := &cloudSyncRustRecorder{}
		c := wire.New(wire.Options{})
		stateDirectory := t.TempDir()
		params := `{"directory":"` + t.TempDir() + `","legacy_directory":"` + t.TempDir() + `","state_directory":"` + stateDirectory + `","action":{"operation":"` + operation + `"`
		if operation == "set_enabled" {
			params += `,"enabled":false`
		}
		params += `}}`
		cloudSyncRegister(c, &Deps{Network: &netx.Service{}, Rust: fallback, SessionStoreEngine: fallback})
		raw, err := c.Call(context.Background(), "cloud_sync", []byte(params))
		c.Close()
		if err != nil || fallback.called || bytes.Contains(raw, []byte(`"from":"rust"`)) {
			t.Fatalf("operation=%s response=%s err=%v rust=%v", operation, raw, err, fallback.called)
		}
	}
}

func TestCloudSyncRejectsInvalidLegacyDirectoryWithoutRust(t *testing.T) {
	fallback := &cloudSyncRustRecorder{}
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudSyncRegister(c, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	raw, err := c.Call(context.Background(), "cloud_sync", []byte(`{"directory":"/synthetic/current","legacy_directory":"relative","state_directory":"/synthetic/state","action":{"operation":"status"}}`))
	if err != nil || string(raw) != `{"error":"cloud_sync_invalid","ok":false}` || fallback.called {
		t.Fatalf("response=%s err=%v rust=%v", raw, err, fallback.called)
	}
}

func TestCloudSyncRunWithoutEngineStaysInGoBoundary(t *testing.T) {
	fallback := &cloudSyncRustRecorder{}
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudSyncRegister(c, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	raw, err := c.Call(context.Background(), "cloud_sync", []byte(`{"directory":"/synthetic/current","legacy_directory":"/synthetic/legacy","state_directory":"/synthetic/state","action":{"operation":"run","trigger":"manual","capabilities":{"settings":true,"skins":false,"phrases":false,"dictionary":false}}}`))
	if err != nil || string(raw) != `{"error":"account_unavailable","ok":false}` || fallback.called {
		t.Fatalf("response=%s err=%v rust=%v", raw, err, fallback.called)
	}
}

func TestCloudSyncDirectoryStateWithoutNetworkDoesNotUseRust(t *testing.T) {
	for _, operation := range []string{"status", "set_enabled", "sign_out"} {
		fallback := &cloudSyncRustRecorder{}
		c := wire.New(wire.Options{})
		stateDirectory := t.TempDir()
		params := `{"directory":"` + t.TempDir() + `","state_directory":"` + stateDirectory + `","action":{"operation":"` + operation + `"`
		if operation == "set_enabled" {
			params += `,"enabled":false`
		}
		params += `}}`
		raw, err := func() ([]byte, error) {
			defer c.Close()
			cloudSyncRegister(c, &Deps{Rust: fallback, SessionStoreEngine: fallback})
			return c.Call(context.Background(), "cloud_sync", []byte(params))
		}()
		if err != nil || fallback.called || bytes.Contains(raw, []byte(`"from":"rust"`)) {
			t.Fatalf("operation=%s response=%s err=%v rust=%v", operation, raw, err, fallback.called)
		}
	}
}

func TestCloudSyncDirectorySessionReadFailureDoesNotUseRust(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, account.AccountSessionFile), []byte("synthetic-invalid-session"), 0o600); err != nil {
		t.Fatal(err)
	}
	fallback := &cloudSyncRustRecorder{}
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudSyncRegister(c, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	raw, err := c.Call(context.Background(), "cloud_sync", []byte(`{"directory":"`+directory+`","state_directory":"`+t.TempDir()+`","action":{"operation":"status"}}`))
	if err != nil || string(raw) != `{"error":"account_storage","ok":false}` || fallback.called {
		t.Fatalf("response=%s err=%v fallback=%v", raw, err, fallback.called)
	}
}

func TestCloudSyncSetEnabledUsesGoForDirectorySession(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudSyncRegister(c, &Deps{Network: &netx.Service{}, Rust: cloudSyncRustFake{}})
	raw, err := c.Call(context.Background(), "cloud_sync", []byte(`{"directory":"`+t.TempDir()+`","state_directory":"`+t.TempDir()+`","action":{"operation":"set_enabled","enabled":false}}`))
	if err != nil || !bytes.Contains(raw, []byte(`"enabled":false`)) {
		t.Fatalf("response=%s err=%v", raw, err)
	}
}

func TestCloudSyncSetEnabledWithoutValueDoesNotUseRust(t *testing.T) {
	fallback := &cloudSyncRustRecorder{}
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudSyncRegister(c, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	raw, err := c.Call(context.Background(), "cloud_sync", []byte(`{"directory":"`+t.TempDir()+`","state_directory":"`+t.TempDir()+`","action":{"operation":"set_enabled"}}`))
	if err != nil || string(raw) != `{"error":"cloud_sync_invalid","ok":false}` || fallback.called {
		t.Fatalf("response=%s err=%v fallback=%v", raw, err, fallback.called)
	}
}

func TestCloudSyncSignOutUsesGoForDirectorySession(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudSyncRegister(c, &Deps{Network: &netx.Service{}, Rust: cloudSyncRustFake{}})
	raw, err := c.Call(context.Background(), "cloud_sync", []byte(`{"directory":"`+t.TempDir()+`","state_directory":"`+t.TempDir()+`","action":{"operation":"sign_out"}}`))
	if err != nil || !bytes.Contains(raw, []byte(`"snapshots_cancelled":true`)) {
		t.Fatalf("response=%s err=%v", raw, err)
	}
}

func TestCloudSyncImportIOSLegacyUsesGo(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudSyncRegister(c, &Deps{Rust: cloudSyncRustFake{}})
	stateDirectory := t.TempDir()
	raw, err := c.Call(context.Background(), "cloud_sync", []byte(`{"state_directory":"`+stateDirectory+`","action":{"operation":"import_legacy","ios_v1":{"version":1,"enabled":true,"accountID":"account-synthetic","cursors":{"settings":"7","phrases":"8"},"generations":{"settings":3,"phrases":4},"cleans":{"settings":2,"phrases":3},"unheldPhrases":["synthetic phrase"],"lastAttempt":"2026-11-21T01:02:03Z"}}}`))
	if err != nil || !bytes.Contains(raw, []byte(`"imported":true`)) || !bytes.Contains(raw, []byte(`"account_id":"account-synthetic"`)) {
		t.Fatalf("response=%s err=%v", raw, err)
	}
}

func TestCloudSyncImportAndroidLegacyUsesGo(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudSyncRegister(c, &Deps{Rust: cloudSyncRustFake{}})
	stateDirectory := t.TempDir()
	raw, err := c.Call(context.Background(), "cloud_sync", []byte(`{"state_directory":"`+stateDirectory+`","action":{"operation":"import_legacy","android":{"sync_v1":{"enabled":true,"account_id":"account-synthetic","login_kind":"google","binding_generation":6,"cursor_settings":"7","gen_settings":3,"clean_settings":2,"last_synced_at":1700000000000},"cloud_sync_status":{"binding_generation":6,"last_attempt":1700000001000}}}}`))
	if err != nil || !bytes.Contains(raw, []byte(`"imported":true`)) || bytes.Contains(raw, []byte(`"from":"rust"`)) {
		t.Fatalf("response=%s err=%v", raw, err)
	}
}

func TestCloudSyncImportIOSLegacyReturnsImportedFalseForUnreadableRecord(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudSyncRegister(c, &Deps{Rust: cloudSyncRustFake{}})
	raw, err := c.Call(context.Background(), "cloud_sync", []byte(`{"state_directory":"`+t.TempDir()+`","action":{"operation":"import_legacy","ios_v1":{"version":2}}}`))
	if err != nil || !bytes.Contains(raw, []byte(`"imported":false`)) || bytes.Contains(raw, []byte(`"from":"rust"`)) {
		t.Fatalf("response=%s err=%v", raw, err)
	}
}

func TestCloudSyncDictionaryResetUsesGoWithoutSnapshotQueue(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudSyncRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "cloud_sync", []byte(`{"state_directory":"`+t.TempDir()+`","action":{"operation":"dictionary_reset"}}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"marked":false}}` {
		t.Fatalf("response=%s err=%v", raw, err)
	}
}

func TestCloudSyncDictionaryResetWithSnapshotQueueUsesGo(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudSyncRegister(c, &Deps{Rust: cloudSyncRustFake{}})
	raw, err := c.Call(context.Background(), "cloud_sync", []byte(`{"state_directory":"`+t.TempDir()+`","snapshot_queue_directory":"`+t.TempDir()+`","action":{"operation":"dictionary_reset"}}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"marked":false}}` {
		t.Fatalf("response=%s err=%v", raw, err)
	}
}

func TestCloudSyncPeekUsesGo(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudSyncRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "cloud_sync", []byte(`{"state_directory":"`+t.TempDir()+`","action":{"operation":"peek"}}`))
	if err != nil || !bytes.Contains(raw, []byte(`"status_line":"云同步已关闭"`)) {
		t.Fatalf("response=%s err=%v", raw, err)
	}
}

type cloudSyncRustFake struct{}

func (cloudSyncRustFake) Call(context.Context, string, []byte) ([]byte, error) {
	return []byte(`{"ok":true,"value":{"from":"rust"}}`), nil
}

type cloudSyncRustRecorder struct{ called bool }

func (f *cloudSyncRustRecorder) Call(context.Context, string, []byte) ([]byte, error) {
	f.called = true
	return []byte(`{"ok":true,"value":{"from":"rust"}}`), nil
}

func TestCloudSyncMalformedBoundaryDoesNotFallBackToRust(t *testing.T) {
	fallback := &cloudSyncRustRecorder{}
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudSyncRegister(c, &Deps{Rust: fallback, SessionStoreEngine: fallback})
	for _, params := range [][]byte{nil, []byte(`{}`), []byte(`{"state_directory":"/state","action":`)} {
		raw, err := c.Call(context.Background(), "cloud_sync", params)
		if err != nil || string(raw) != `{"error":"cloud_sync_invalid","ok":false}` || fallback.called {
			t.Fatalf("params=%s raw=%s err=%v fallback=%v", params, raw, err, fallback.called)
		}
	}
}
