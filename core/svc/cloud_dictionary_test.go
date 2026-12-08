package svc

import (
	"bytes"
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

type cloudDictionaryNativeFake struct {
	answer []byte
	calls  int
}

func (f *cloudDictionaryNativeFake) CloudDictionary([]byte) ([]byte, error) {
	f.calls++
	return f.answer, nil
}

func TestCloudDictionaryNativeBoundaryHandlesRustOnlySnapshotOperation(t *testing.T) {
	fake := &cloudDictionaryNativeFake{answer: []byte(`{"ok":true,"value":{"native":true}}`)}
	request := []byte(`{"directory":"/tmp/synthetic-account","options":{"resources":"/synthetic/resources"},"snapshot_directory":"/tmp/synthetic-snapshots","action":{"operation":"snapshot_preview"}}`)
	answer := cloudDictionary(&Request{Ctx: context.Background(), Method: "cloud_dictionary", Params: request}, &Deps{CloudDictionaryEngine: fake}, newCloudSnapshotApplications())
	if string(answer) != string(fake.answer) || fake.calls != 1 {
		t.Fatalf("answer=%s calls=%d", answer, fake.calls)
	}
}

func TestCloudDictionaryNativeRestoreOperationsStayUnavailable(t *testing.T) {
	fake := &cloudDictionaryNativeFake{answer: []byte(`{"ok":true,"value":{"native":true}}`)}
	for _, operation := range []string{"snapshot_restore_native", "snapshot_restore_cancel", "snapshot_choose_restore"} {
		request := []byte(`{"directory":"/synthetic-account","options":{"resources":"/synthetic/resources"},"snapshot_directory":"/synthetic-snapshots","action":{"operation":"` + operation + `"}}`)
		answer := cloudDictionary(&Request{Ctx: context.Background(), Method: "cloud_dictionary", Params: request}, &Deps{CloudDictionaryEngine: fake}, newCloudSnapshotApplications())
		if string(answer) != `{"error":"snapshot_unavailable","ok":false}` || fake.calls != 0 {
			t.Fatalf("operation=%s answer=%s calls=%d", operation, answer, fake.calls)
		}
	}
}

func TestCloudDictionaryNativeSnapshotWithoutEngineDoesNotUseRust(t *testing.T) {
	fallback := &remainingRustFake{}
	got := cloudDictionary(&Request{
		Ctx:    context.Background(),
		Method: "cloud_dictionary",
		Params: []byte(`{"directory":"/synthetic","action":{"operation":"snapshot_export"}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback}, newCloudSnapshotApplications())
	if string(got) != `{"error":"snapshot_unavailable","ok":false}` || fallback.called("cloud_dictionary") {
		t.Fatalf("response=%s rust=%v", got, fallback.called("cloud_dictionary"))
	}
}

func TestCloudDictionaryDirectorySnapshotStateUsesGoWithNativeEngine(t *testing.T) {
	fake := &cloudDictionaryNativeFake{answer: []byte(`{"ok":true,"value":{"native":true}}`)}
	fallback := &remainingRustFake{}
	directory := t.TempDir()
	for _, operation := range []string{"snapshot_status", "snapshot_cancel"} {
		params := fmt.Sprintf(`{"directory":%q,"snapshot_directory":%q,"options":{"user_data":%q,"dictionaries":%q},"action":{"operation":%q}}`, directory, t.TempDir(), filepath.Join(directory, "user-data"), filepath.Join(directory, "dictionaries"), operation)
		answer := cloudDictionary(&Request{Ctx: context.Background(), Method: "cloud_dictionary", Params: []byte(params)}, &Deps{CloudDictionaryEngine: fake, Rust: fallback}, newCloudSnapshotApplications())
		if fake.calls != 0 || fallback.called("cloud_dictionary") || operation == "snapshot_status" && !bytes.Contains(answer, []byte(`"ok":true`)) || operation == "snapshot_cancel" && !bytes.Contains(answer, []byte(`"error":"account_unavailable"`)) {
			t.Fatalf("operation=%s answer=%s native_calls=%d rust=%v", operation, answer, fake.calls, fallback.called("cloud_dictionary"))
		}
	}
}

func TestCloudDictionaryDirectoryTextSnapshotUsesGo(t *testing.T) {
	directory := t.TempDir()
	staging := t.TempDir()
	if err := account.NewFileSessionStorage(directory, account.NativeLayout).Save(account.SavedSession{
		Tokens:          account.Tokens{AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 3600, User: account.User{ID: "synthetic-user"}},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	body, digest := syntheticCloudDictionaryBackup(7)
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.RequestURI() != "/v1/users/me/dictionary/snapshot" || r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
			t.Fatalf("unexpected snapshot request: %s %s", r.Method, r.URL.RequestURI())
		}
		_, _ = io.WriteString(w, body)
	})
	native := &cloudDictionaryNativeFake{answer: []byte(`{"ok":true,"value":{"native":true}}`)}
	fallback := &remainingRustFake{}
	request := fmt.Appendf(nil, `{"directory":%q,"snapshot_directory":%q,"action":{"operation":"snapshot_export"}}`, directory, staging)
	answer := cloudDictionary(&Request{Ctx: context.Background(), Method: "cloud_dictionary", Params: request}, &Deps{Network: network, CloudDictionaryEngine: native, Rust: fallback}, newCloudSnapshotApplications())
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
	if err := json.Unmarshal(answer, &envelope); err != nil || !envelope.OK || envelope.Value.Text != body || envelope.Value.Filename != "msime-dictionary-snapshot.ndjson" || envelope.Value.Snapshot.SHA256 != digest || native.calls != 0 || fallback.called("cloud_dictionary") {
		t.Fatalf("answer=%s err=%v native_calls=%d rust=%v", answer, err, native.calls, fallback.called("cloud_dictionary"))
	}
}

func TestCloudDictionaryBoundaryValidatesBeforeNetwork(t *testing.T) {
	fake := &remainingRustFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudDictionaryRegister(c, &Deps{Rust: fake})

	valid := []byte(`{"directory":"/tmp/synthetic-account","action":{"operation":"list","kind":"pinyin","offset":0,"search":""}}`)
	raw, err := c.Call(context.Background(), "cloud_dictionary", valid)
	if err != nil || string(raw) != `{"error":"account_unavailable","ok":false}` || fake.called("cloud_dictionary") {
		t.Fatalf("valid request without network = %s, err=%v", raw, err)
	}

	for _, input := range []string{
		`{"directory":"/tmp/synthetic-account","action":{"operation":"list","kind":"klingon","offset":0,"search":""}}`,
		`{"directory":"relative","action":{"operation":"list","kind":"pinyin","offset":0,"search":""}}`,
		`{"directory":"/tmp/synthetic-account","action":{"operation":"list","kind":"pinyin","offset":0,"search":"","extra":true}}`,
		`{"directory":"/tmp/synthetic-account","action":{"operation":"rank","text":"nih","kind":"pinyin","scheme":"shuangpin","profile":"unknown","limit":10,"code":"ni","word":"你","revision":0,"mode":"pin","linear_step":1,"trigger_count":1,"force_top":false}}`,
	} {
		fake.mu.Lock()
		before := len(fake.calls)
		fake.mu.Unlock()
		got, err := c.Call(context.Background(), "cloud_dictionary", []byte(input))
		if err != nil || string(got) != `{"error":"invalid_cloud_dictionary","ok":false}` {
			t.Fatalf("invalid input %s = %s, err=%v", input, got, err)
		}
		fake.mu.Lock()
		after := len(fake.calls)
		fake.mu.Unlock()
		if after != before {
			t.Fatalf("invalid input reached Rust: %s", input)
		}
	}
}

func TestCloudDictionaryOversizedRequestDoesNotFallBackToRust(t *testing.T) {
	fake := &remainingRustFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudDictionaryRegister(c, &Deps{Rust: fake})
	got, err := c.Call(context.Background(), "cloud_dictionary", bytes.Repeat([]byte("x"), cloudDictionaryGoRequestLimit+1))
	if err != nil || string(got) != `{"error":"invalid_cloud_dictionary","ok":false}` || fake.called("cloud_dictionary") {
		t.Fatalf("oversized request = %s, err=%v rust=%v", got, err, fake.called("cloud_dictionary"))
	}
}

func TestCloudDictionaryBoundaryUsesGoForSessionStoreAndReportsUnavailableSnapshot(t *testing.T) {
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.RequestURI() != "/v1/users/me/dictionaries/pinyin?q=&offset=0&limit=100" || r.Header.Get("Authorization") == "" {
			t.Errorf("unexpected session store request: %s %s", r.Method, r.URL.RequestURI())
		}
		_, _ = io.WriteString(w, `{"entries":[],"has_more":false}`)
	})
	storeRust := &hostSessionStoreRustFake{}
	backend, locks, err := newSessionStoreBackend(context.Background(), storeRust, 7)
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	store := account.NewHostSessionStorage(backend, account.AccountSlot, locks)
	if err := store.Save(account.SavedSession{SessionID: &id, ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()), Tokens: account.Tokens{AccessToken: strings.Repeat("a", 64), RefreshToken: strings.Repeat("b", 64), TokenType: "Bearer", ExpiresIn: 900, User: account.User{ID: "synthetic-user"}}}); err != nil {
		t.Fatal(err)
	}
	got := cloudDictionary(&Request{Ctx: context.Background(), Method: "cloud_dictionary", Params: []byte(`{"session_store":7,"action":{"operation":"list","kind":"pinyin","offset":0,"search":""}}`)}, &Deps{Network: network, Rust: storeRust, SessionStoreEngine: storeRust}, nil)
	if string(got) != `{"ok":true,"value":{"entries":[],"has_more":false}}` || !storeRust.called("session_store") || storeRust.called("account_access_token") || storeRust.called("cloud_dictionary") {
		t.Fatalf("session store wrapper = %s, calls=%v", got, storeRust.calls)
	}

	fake := &remainingRustFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudDictionaryRegister(c, &Deps{Rust: fake})
	raw, err := c.Call(context.Background(), "cloud_dictionary", []byte(`{"directory":"/tmp/synthetic-account","options":{"resources":"/synthetic/resources"},"snapshot_directory":"/tmp/synthetic-snapshots","action":{"operation":"snapshot_status"}}`))
	if err != nil || string(raw) != `{"error":"snapshot_unavailable","ok":false}` || fake.called("cloud_dictionary") {
		t.Fatalf("snapshot wrapper = %s, err=%v", raw, err)
	}
}

func TestCloudDictionarySessionStoreRestoreCancelIsUnavailableWithoutRustFallback(t *testing.T) {
	fake := &remainingRustFake{}
	got := cloudDictionary(&Request{Ctx: context.Background(), Method: "cloud_dictionary", Params: []byte(`{"session_store":7,"action":{"operation":"snapshot_restore_cancel"}}`)}, &Deps{Rust: fake}, newCloudSnapshotApplications())
	if string(got) != `{"error":"snapshot_unavailable","ok":false}` || fake.called("cloud_dictionary") {
		t.Fatalf("restore cancel = %s, rust=%v", got, fake.called("cloud_dictionary"))
	}
}

func TestCloudDictionarySessionStoreSnapshotQueueNeedsGoProcessorWithoutRustFallback(t *testing.T) {
	fallback := &remainingRustFake{}
	for _, operation := range []string{"snapshot_preview", "snapshot_enqueue"} {
		got := cloudDictionary(&Request{
			Ctx:    context.Background(),
			Method: "cloud_dictionary",
			Params: []byte(`{"session_store":7,"action":{"operation":"` + operation + `"}}`),
		}, &Deps{Rust: fallback, SessionStoreEngine: fallback}, newCloudSnapshotApplications())
		if string(got) != `{"error":"snapshot_unavailable","ok":false}` || fallback.called("cloud_dictionary") {
			t.Fatalf("%s = %s, rust=%v", operation, got, fallback.called("cloud_dictionary"))
		}
	}
}

func TestCloudDictionaryDirectorySnapshotQueueNeedsGoProcessorWithoutRustFallback(t *testing.T) {
	fallback := &remainingRustFake{}
	directory := t.TempDir()
	for _, operation := range []string{"snapshot_preview", "snapshot_enqueue"} {
		got := cloudDictionary(&Request{
			Ctx:    context.Background(),
			Method: "cloud_dictionary",
			Params: []byte(`{"directory":"` + directory + `","action":{"operation":"` + operation + `"}}`),
		}, &Deps{Rust: fallback, SessionStoreEngine: fallback}, newCloudSnapshotApplications())
		if string(got) != `{"error":"snapshot_unavailable","ok":false}` || fallback.called("cloud_dictionary") {
			t.Fatalf("%s = %s, rust=%v", operation, got, fallback.called("cloud_dictionary"))
		}
	}
}

func TestCloudDictionarySessionStoreNativeRestoreIsUnavailableWithoutRustFallback(t *testing.T) {
	fake := &remainingRustFake{}
	got := cloudDictionary(&Request{Ctx: context.Background(), Method: "cloud_dictionary", Params: []byte(`{"session_store":7,"action":{"operation":"snapshot_restore_native","token":"synthetic-token"}}`)}, &Deps{Rust: fake}, newCloudSnapshotApplications())
	if string(got) != `{"error":"snapshot_unavailable","ok":false}` || fake.called("cloud_dictionary") {
		t.Fatalf("native restore = %s, rust=%v", got, fake.called("cloud_dictionary"))
	}
}

func TestCloudDictionarySessionStoreChooseRestoreIsUnavailableWithoutRustFallback(t *testing.T) {
	fake := &remainingRustFake{}
	got := cloudDictionary(&Request{Ctx: context.Background(), Method: "cloud_dictionary", Params: []byte(`{"session_store":7,"action":{"operation":"snapshot_choose_restore"}}`)}, &Deps{Rust: fake}, newCloudSnapshotApplications())
	if string(got) != `{"error":"snapshot_unavailable","ok":false}` || fake.called("cloud_dictionary") {
		t.Fatalf("choose restore = %s, rust=%v", got, fake.called("cloud_dictionary"))
	}
}

func TestCloudDictionaryBoundaryRoutesLegacyAndOptionalWrappersToGo(t *testing.T) {
	fake := &remainingRustFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudDictionaryRegister(c, &Deps{Rust: fake})
	for _, input := range []string{
		`{"directory":"/tmp/synthetic-account","legacy_directory":"/tmp/synthetic-legacy","action":{"operation":"list","kind":"pinyin","offset":0,"search":""}}`,
		`{"directory":"/tmp/synthetic-account","options":{},"action":{"operation":"list","kind":"pinyin","offset":0,"search":""}}`,
		`{"directory":"/tmp/synthetic-account","snapshot_directory":"/tmp/synthetic-snapshots","action":{"operation":"list","kind":"pinyin","offset":0,"search":""}}`,
	} {
		got, err := c.Call(context.Background(), "cloud_dictionary", []byte(input))
		if err != nil || string(got) != `{"error":"account_unavailable","ok":false}` {
			t.Fatalf("Go wrapper path %s = %s, err=%v", input, got, err)
		}
		if fake.called("cloud_dictionary") {
			t.Fatalf("Go wrapper path reached Rust: %s", input)
		}
	}
}

func TestCloudDictionaryBoundaryRejectsInvalidOptionalWrappersWithoutRust(t *testing.T) {
	fake := &remainingRustFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudDictionaryRegister(c, &Deps{Rust: fake})
	for _, input := range []string{
		`{"action":{"operation":"list","kind":"pinyin","offset":0,"search":""}}`,
		`{"directory":"/tmp/synthetic-account","options":null,"action":{"operation":"list","kind":"pinyin","offset":0,"search":""}}`,
		`{"directory":"/tmp/synthetic-account","options":[],"action":{"operation":"list","kind":"pinyin","offset":0,"search":""}}`,
		`{"directory":"/tmp/synthetic-account","snapshot_directory":"relative","action":{"operation":"list","kind":"pinyin","offset":0,"search":""}}`,
	} {
		got, err := c.Call(context.Background(), "cloud_dictionary", []byte(input))
		if err != nil || string(got) != `{"error":"invalid_cloud_dictionary","ok":false}` {
			t.Fatalf("invalid wrapper %s = %s, err=%v", input, got, err)
		}
		if fake.called("cloud_dictionary") {
			t.Fatalf("invalid wrapper reached Rust: %s", input)
		}
	}
}

func TestCloudDictionaryWithoutNetworkDoesNotCallRust(t *testing.T) {
	fallback := wire.New(wire.Options{})
	defer fallback.Close()
	method := wire.Method{Name: "cloud_dictionary", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}
	called := false
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		called = true
		return map[string]string{"owner": "rust"}, nil
	})
	raw := cloudDictionary(&Request{
		Ctx:    context.Background(),
		Method: "cloud_dictionary",
		Params: []byte(`{"directory":"/synthetic","action":{"operation":"changes","after":0,"limit":1}}`),
	}, &Deps{Rust: fallback, SessionStoreEngine: fallback}, nil)
	if string(raw) != `{"error":"account_unavailable","ok":false}` {
		t.Fatalf("response=%s", raw)
	}
	if called {
		t.Fatal("cloud_dictionary called Rust after network fallback removal")
	}
}

func TestCloudDictionaryLegacyDirectoryUsesGoAfterAdoption(t *testing.T) {
	legacy, directory := t.TempDir(), t.TempDir()
	if err := account.NewFileSessionStorage(legacy, account.NativeLayout).Save(account.SavedSession{
		Tokens: account.Tokens{
			AccessToken:  strings.Repeat("a", 64),
			RefreshToken: strings.Repeat("b", 64),
			TokenType:    "Bearer",
			ExpiresIn:    3600,
			User:         account.User{ID: "legacy-user", DisplayName: "旧合成用户", CreatedAt: "2026-01-01T00:00:00Z"},
		},
		ExpiresAtUnixMS: uint64(time.Now().Add(time.Hour).UnixMilli()),
	}); err != nil {
		t.Fatal(err)
	}
	network := pluginInstallTestNetwork(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.RequestURI() != "/v1/users/me/dictionaries/pinyin?q=&offset=0&limit=100" || r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
			t.Errorf("unexpected cloud dictionary request: method=%s uri=%s authorization=%q", r.Method, r.URL.RequestURI(), r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"entries":[],"has_more":false}`))
	})
	fallback := &accountRustRecorder{}
	raw := cloudDictionary(&Request{
		Ctx:    context.Background(),
		Method: "cloud_dictionary",
		Params: []byte(`{"directory":"` + directory + `","legacy_directory":"` + legacy + `","action":{"operation":"list","kind":"pinyin","offset":0,"search":""}}`),
	}, &Deps{Network: network, Rust: fallback, SessionStoreEngine: fallback}, nil)
	if fallback.called || !json.Valid(raw) || !strings.Contains(string(raw), `"entries"`) {
		t.Fatalf("response=%s, rust=%v", raw, fallback.called)
	}
	if _, err := os.Stat(filepath.Join(directory, account.AccountSessionFile)); err != nil {
		t.Fatalf("new session missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacy, account.AccountSessionFile)); err == nil {
		t.Fatal("legacy session unexpectedly remains")
	}
}
