package svc

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"msime/core/prefs"
	"msime/core/wire"
)

type remainingRustFake struct {
	mu    sync.Mutex
	calls []string
}

func (f *remainingRustFake) Call(_ context.Context, method string, _ []byte) ([]byte, error) {
	f.mu.Lock()
	f.calls = append(f.calls, method)
	f.mu.Unlock()
	return []byte(`{"ok":true,"value":{"from":"rust"}}`), nil
}

func (f *remainingRustFake) called(method string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, call := range f.calls {
		if call == method {
			return true
		}
	}
	return false
}

func remainingJobResult(t *testing.T, c *wire.Core, method string, params any) []byte {
	t.Helper()
	rawParams, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	started, err := c.Call(context.Background(), "job.start", []byte(fmt.Sprintf(`{"method":%q,"params":%s}`, method, rawParams)))
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		Value struct {
			Job uint64 `json:"job"`
		} `json:"value"`
	}
	if err := json.Unmarshal(started, &envelope); err != nil || envelope.Value.Job == 0 {
		t.Fatalf("job.start %s = %s, err=%v", method, started, err)
	}
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		result, err := c.Call(context.Background(), "job.result", []byte(fmt.Sprintf(`{"job":%d}`, envelope.Value.Job)))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(result, []byte(`"error":"dispatch_job_pending"`)) {
			return result
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("job.result %s remained pending", method)
	return nil
}

func TestRemainingRustRoutesUseGoBoundaries(t *testing.T) {
	fake := &remainingRustFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	rustRouteBoundariesRegister(c, &Deps{Rust: fake})
	for _, method := range []string{"community"} {
		raw, err := c.Call(context.Background(), method, []byte(`{}`))
		if err != nil || string(raw) != `{"ok":true,"value":{"from":"rust"}}` {
			t.Fatalf("%s = %s, err=%v", method, raw, err)
		}
		if !fake.called(method) {
			t.Fatalf("%s did not reach the Rust fallback", method)
		}
	}
	for _, method := range []string{"dictionary_sync"} {
		result := remainingJobResult(t, c, method, map[string]any{"host_options": "/synthetic/options.json", "account_directory": "/synthetic/account", "action": map[string]any{"operation": "status"}})
		if !bytes.Contains(result, []byte(`"ok":true`)) {
			t.Fatalf("job.result %s = %s", method, result)
		}
		if !fake.called(method) {
			t.Fatalf("%s did not reach the Rust fallback", method)
		}
	}
}

func TestRemainingRustRoutesRejectInvalidBuffersBeforeFallback(t *testing.T) {
	fake := &remainingRustFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	rustRouteBoundariesRegister(c, &Deps{Rust: fake})
	cases := []struct {
		method string
		input  []byte
		want   string
	}{
		{"community", []byte("[]"), `{"error":"community_invalid","ok":false}`},
		{"dictionary_sync", []byte("[]"), `{"error":"invalid_dictionary_sync","ok":false}`},
		{"user_words_mirror", []byte("[]"), `{"error":"invalid_user_words_mirror","ok":false}`},
	}
	for _, test := range cases {
		var raw []byte
		var err error
		if test.method == "dictionary_sync" {
			raw = remainingJobResult(t, c, test.method, json.RawMessage(test.input))
		} else {
			raw, err = c.Call(context.Background(), test.method, test.input)
		}
		want := test.want
		if test.method == "dictionary_sync" {
			want = `{"ok":true,"value":` + test.want + `}`
		}
		if err != nil || string(raw) != want {
			t.Fatalf("%s = %s, err=%v", test.method, raw, err)
		}
		if fake.called(test.method) {
			t.Fatalf("%s sent invalid input to the Rust fallback", test.method)
		}
	}
	tooLarge := bytes.Repeat([]byte{'x'}, communityRequestLimit+1)
	raw, err := c.Call(context.Background(), "community", tooLarge)
	if err != nil || string(raw) != `{"error":"community_storage","ok":false}` {
		t.Fatalf("community oversized = %s, err=%v", raw, err)
	}
	if fake.called("community") {
		t.Fatal("community oversized input reached the Rust fallback")
	}
}

func TestDictionarySyncRejectsInvalidActionsBeforeFallback(t *testing.T) {
	fake := &remainingRustFake{}
	request := func(action string) []byte {
		return dictionarySyncBoundary(&Request{Ctx: context.Background(), Method: "dictionary_sync", Params: []byte(`{"host_options":{},"account_directory":"/synthetic/account","action":` + action)}, &Deps{Rust: fake})
	}
	for _, action := range []string{
		`{"operation":"status","extra":true}`,
		`{"operation":"run","trigger":"later"}`,
		`{"operation":"approve","device_id":"bad"}`,
		`{"operation":"future"}`,
	} {
		raw := request(action)
		if string(raw) != `{"error":"invalid_dictionary_sync","ok":false}` {
			t.Fatalf("action %s = %s", action, raw)
		}
	}
	if fake.called("dictionary_sync") {
		t.Fatal("invalid dictionary action reached Rust fallback")
	}
}

func TestRemainingRustRoutesReportUnavailableWithoutFallback(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	rustRouteBoundariesRegister(c, &Deps{})
	for _, method := range []string{
		"community",
	} {
		raw, err := c.Call(context.Background(), method, []byte(`{}`))
		if err != nil || string(raw) != `{"error":"host_unavailable","ok":false}` {
			t.Fatalf("%s = %s, err=%v", method, raw, err)
		}
	}
	raw := remainingJobResult(t, c, "dictionary_sync", map[string]any{"host_options": "/synthetic/options.json", "account_directory": "/synthetic/account", "action": map[string]any{"operation": "status"}})
	if string(raw) != `{"ok":true,"value":{"error":"host_unavailable","ok":false}}` {
		t.Fatalf("dictionary_sync = %s", raw)
	}
}

func TestDictionarySyncProbeWithoutNetworkDoesNotUseRust(t *testing.T) {
	fake := &remainingRustFake{}
	raw := dictionarySyncBoundary(&Request{
		Ctx: context.Background(), Method: "dictionary_sync",
		Params: []byte(`{"host_options":"/synthetic/options.json","account_directory":"/synthetic/account","action":{"operation":"probe","url":"https://dav.example.test/dav","username":"synthetic@example.test","password":"synthetic-password"}}`),
	}, &Deps{Rust: fake})
	if string(raw) != `{"error":"dictionary_sync_unavailable","ok":false}` || fake.called("dictionary_sync") {
		t.Fatalf("probe response=%s rust=%v", raw, fake.called("dictionary_sync"))
	}
}

func TestDictionarySyncStatusUsesGoForAnUninitializedConfiguredDirectory(t *testing.T) {
	fake := &remainingRustFake{}
	directory := t.TempDir()
	options := dictionaryTestOptions(t)
	preferences := prefs.DefaultPreferences()
	preferences.DictionarySyncWebDav.URL = "https://dav.example.test/dav"
	preferences.DictionarySyncWebDav.Username = "synthetic@example.test"
	preferences.DictionarySyncWebDav.Password = "synthetic-password"
	options["preferences"] = preferences
	params, err := json.Marshal(map[string]any{
		"host_options":      options,
		"account_directory": directory,
		"action":            map[string]any{"operation": "status"},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw := dictionarySyncBoundary(&Request{Ctx: context.Background(), Method: "dictionary_sync", Params: params}, &Deps{Rust: fake})
	want := `{"ok":true,"value":{"approved":false,"budget_wait_until":null,"clock_skew":false,"code":null,"device_id":null,"held_deletions":null,"joined":false,"last_error":null,"last_success_ms":null,"pending_apply":0,"pending_upload":0,"words":0}}`
	if string(raw) != want {
		t.Fatalf("status = %s", raw)
	}
	if fake.called("dictionary_sync") {
		t.Fatal("uninitialized local status called Rust")
	}
}

func TestDictionarySyncStatusUsesGoForMalformedLocalState(t *testing.T) {
	fake := &remainingRustFake{}
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "dictionary-sync-state"), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	options := dictionaryTestOptions(t)
	preferences := prefs.DefaultPreferences()
	preferences.DictionarySyncWebDav.URL = "https://dav.example.test/dav"
	preferences.DictionarySyncWebDav.Username = "synthetic@example.test"
	preferences.DictionarySyncWebDav.Password = "synthetic-password"
	options["preferences"] = preferences
	params, err := json.Marshal(map[string]any{
		"host_options":      options,
		"account_directory": directory,
		"action":            map[string]any{"operation": "status"},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw := dictionarySyncBoundary(&Request{Ctx: context.Background(), Method: "dictionary_sync", Params: params}, &Deps{Rust: fake})
	want := `{"ok":true,"value":{"approved":false,"budget_wait_until":null,"clock_skew":false,"code":null,"device_id":null,"held_deletions":null,"joined":false,"last_error":null,"last_success_ms":null,"pending_apply":0,"pending_upload":0,"words":0}}`
	if string(raw) != want || fake.called("dictionary_sync") {
		t.Fatalf("malformed status = %s, fallback=%v", raw, fake.called("dictionary_sync"))
	}
}

func TestDictionarySyncRunWithoutIdentityUsesGoWhenStateIsUninitialized(t *testing.T) {
	fake := &remainingRustFake{}
	directory := t.TempDir()
	options := dictionaryTestOptions(t)
	preferences := prefs.DefaultPreferences()
	preferences.DictionarySyncWebDav.URL = "https://dav.example.test/dav"
	preferences.DictionarySyncWebDav.Username = "synthetic@example.test"
	preferences.DictionarySyncWebDav.Password = "synthetic-password"
	options["preferences"] = preferences
	createIdentity := false
	params, err := json.Marshal(map[string]any{
		"host_options": options, "account_directory": directory, "create_identity": createIdentity,
		"action": map[string]any{"operation": "run", "trigger": "periodic"},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw := dictionarySyncBoundary(&Request{Ctx: context.Background(), Method: "dictionary_sync", Params: params}, &Deps{Rust: fake})
	var envelope struct {
		OK    bool           `json:"ok"`
		Value map[string]any `json:"value"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil || !envelope.OK || envelope.Value["error"] != "clipboard_identity_missing" || envelope.Value["network"] != false {
		t.Fatalf("run = %s, err=%v", raw, err)
	}
	if fake.called("dictionary_sync") {
		t.Fatal("missing identity run called Rust")
	}
}

func TestDictionarySyncRunWithoutIdentityUsesGoWhenStateExists(t *testing.T) {
	fake := &remainingRustFake{}
	directory := t.TempDir()
	options := dictionaryTestOptions(t)
	preferences := prefs.DefaultPreferences()
	preferences.DictionarySyncWebDav.URL = "https://dav.example.test/dav"
	preferences.DictionarySyncWebDav.Username = "synthetic@example.test"
	preferences.DictionarySyncWebDav.Password = "synthetic-password"
	options["preferences"] = preferences
	digest := sha256.Sum256([]byte("webdav\x00https://dav.example.test/dav\x00synthetic@example.test"))
	state := fmt.Sprintf(`{"relay":"https://dav.example.test/dav","space":"%x","state":{"format":1,"device":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","clock":0,"ledger":null,"outbox":[],"applied":null,"unappliable":[],"acked":0,"retire":[],"keys":[],"guard":null,"cleanup":[],"last_event_at":0,"skew":false,"schedule":{"last_success_ms":0,"last_error":null}}}`, digest[:16])
	if err := os.WriteFile(filepath.Join(directory, "dictionary-sync-state"), []byte(state), 0o600); err != nil {
		t.Fatal(err)
	}
	params, err := json.Marshal(map[string]any{
		"host_options": options, "account_directory": directory, "create_identity": false,
		"action": map[string]any{"operation": "run", "trigger": "periodic"},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw := dictionarySyncBoundary(&Request{Ctx: context.Background(), Method: "dictionary_sync", Params: params}, &Deps{Rust: fake})
	if !bytes.Contains(raw, []byte(`"error":"clipboard_identity_missing"`)) || fake.called("dictionary_sync") {
		t.Fatalf("run = %s, fallback=%v", raw, fake.called("dictionary_sync"))
	}
}

func TestDictionarySyncRunWithoutIdentityUsesGoForInvalidIdentityFile(t *testing.T) {
	fake := &remainingRustFake{}
	directory := t.TempDir()
	options := dictionaryTestOptions(t)
	preferences := prefs.DefaultPreferences()
	preferences.DictionarySyncWebDav.URL = "https://dav.example.test/dav"
	preferences.DictionarySyncWebDav.Username = "synthetic@example.test"
	preferences.DictionarySyncWebDav.Password = "synthetic-password"
	options["preferences"] = preferences
	digest := sha256.Sum256([]byte("webdav\x00https://dav.example.test/dav\x00synthetic@example.test"))
	keystore := fmt.Sprintf(`{"relay":"https://dav.example.test/dav","space":"%x","keystore":"not-a-keystore"}`, digest[:16])
	if err := os.WriteFile(filepath.Join(directory, "cloud-clipboard-relay-keystore"), []byte(keystore), 0o600); err != nil {
		t.Fatal(err)
	}
	params, err := json.Marshal(map[string]any{
		"host_options": options, "account_directory": directory, "create_identity": false,
		"action": map[string]any{"operation": "run", "trigger": "periodic"},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw := dictionarySyncBoundary(&Request{Ctx: context.Background(), Method: "dictionary_sync", Params: params}, &Deps{Rust: fake})
	if !bytes.Contains(raw, []byte(`"error":"clipboard_identity_missing"`)) || fake.called("dictionary_sync") {
		t.Fatalf("run = %s, fallback=%v", raw, fake.called("dictionary_sync"))
	}
}

func TestDictionarySyncDeviceActionsWithoutIdentityUseGo(t *testing.T) {
	fake := &remainingRustFake{}
	directory := t.TempDir()
	options := dictionaryTestOptions(t)
	preferences := prefs.DefaultPreferences()
	preferences.DictionarySyncWebDav.URL = "https://dav.example.test/dav"
	preferences.DictionarySyncWebDav.Username = "synthetic@example.test"
	preferences.DictionarySyncWebDav.Password = "synthetic-password"
	options["preferences"] = preferences
	for _, operation := range []string{"devices", "approve", "reject", "remove", "reset", "restart"} {
		action := map[string]any{"operation": operation}
		if operation == "approve" || operation == "reject" || operation == "remove" {
			action["device_id"] = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		}
		params, err := json.Marshal(map[string]any{
			"host_options": options, "account_directory": directory, "create_identity": false,
			"action": action,
		})
		if err != nil {
			t.Fatal(err)
		}
		raw := dictionarySyncBoundary(&Request{Ctx: context.Background(), Method: "dictionary_sync", Params: params}, &Deps{Rust: fake})
		if string(raw) != `{"error":"clipboard_identity_missing","ok":false}` {
			t.Fatalf("%s = %s", operation, raw)
		}
	}
	if fake.called("dictionary_sync") {
		t.Fatal("device action without identity reached Rust fallback")
	}
}

func TestDictionarySyncDeviceActionsCreatingIdentityWithoutNetworkDoNotUseRust(t *testing.T) {
	fake := &remainingRustFake{}
	directory := t.TempDir()
	options := dictionaryTestOptions(t)
	preferences := prefs.DefaultPreferences()
	preferences.DictionarySyncWebDav.URL = "https://dav.example.test/dav"
	preferences.DictionarySyncWebDav.Username = "synthetic@example.test"
	preferences.DictionarySyncWebDav.Password = "synthetic-password"
	options["preferences"] = preferences
	for _, operation := range []string{"approve", "reject"} {
		params, err := json.Marshal(map[string]any{
			"host_options":      options,
			"account_directory": directory,
			"action":            map[string]any{"operation": operation, "device_id": strings.Repeat("a", 32)},
		})
		if err != nil {
			t.Fatal(err)
		}
		raw := dictionarySyncBoundary(&Request{Ctx: context.Background(), Method: "dictionary_sync", Params: params}, &Deps{Rust: fake})
		if string(raw) != `{"error":"dictionary_sync_unavailable","ok":false}` {
			t.Fatalf("%s = %s", operation, raw)
		}
	}
	if fake.called("dictionary_sync") {
		t.Fatal("identity-creating device action reached Rust fallback")
	}
}

func TestDictionarySyncRekeyActionsCreatingIdentityWithoutNetworkDoNotUseRust(t *testing.T) {
	fake := &remainingRustFake{}
	directory := t.TempDir()
	options := dictionaryTestOptions(t)
	preferences := prefs.DefaultPreferences()
	preferences.DictionarySyncWebDav.URL = "https://dav.example.test/dav"
	preferences.DictionarySyncWebDav.Username = "synthetic@example.test"
	preferences.DictionarySyncWebDav.Password = "synthetic-password"
	options["preferences"] = preferences
	for _, operation := range []string{"remove", "reset", "restart"} {
		action := map[string]any{"operation": operation}
		if operation == "remove" {
			action["device_id"] = strings.Repeat("a", 32)
		}
		params, err := json.Marshal(map[string]any{
			"host_options":      options,
			"account_directory": directory,
			"action":            action,
		})
		if err != nil {
			t.Fatal(err)
		}
		raw := dictionarySyncBoundary(&Request{Ctx: context.Background(), Method: "dictionary_sync", Params: params}, &Deps{Rust: fake})
		if string(raw) != `{"error":"dictionary_sync_unavailable","ok":false}` {
			t.Fatalf("%s = %s", operation, raw)
		}
	}
	if fake.called("dictionary_sync") {
		t.Fatal("identity-creating rekey action reached Rust fallback")
	}
}

func TestDictionarySyncStatusReadsUnjoinedLocalStateInGo(t *testing.T) {
	directory := t.TempDir()
	options := dictionaryTestOptions(t)
	preferences := prefs.DefaultPreferences()
	preferences.DictionarySyncWebDav.URL = "https://dav.example.test/dav"
	preferences.DictionarySyncWebDav.Username = "synthetic@example.test"
	preferences.DictionarySyncWebDav.Password = "synthetic-password"
	options["preferences"] = preferences
	digest := sha256.Sum256([]byte("webdav\x00https://dav.example.test/dav\x00synthetic@example.test"))
	state := fmt.Sprintf(`{"relay":"https://dav.example.test/dav","space":"%x","state":{"format":1,"device":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","clock":0,"ledger":null,"outbox":[[["quick","word1","合成词"],{"live":true,"hlc":1024}]],"applied":null,"unappliable":[],"acked":0,"retire":[],"keys":[],"guard":{"deletions":2},"cleanup":[],"last_event_at":0,"skew":true,"schedule":{"last_success_ms":123,"last_error":"dictionary_sync_unavailable"}}}`, digest[:16])
	if err := os.WriteFile(filepath.Join(directory, "dictionary-sync-state"), []byte(state), 0o600); err != nil {
		t.Fatal(err)
	}
	fallback := &remainingRustFake{}
	params, err := json.Marshal(map[string]any{"host_options": options, "account_directory": directory, "action": map[string]any{"operation": "status"}})
	if err != nil {
		t.Fatal(err)
	}
	raw := dictionarySyncBoundary(&Request{Ctx: context.Background(), Method: "dictionary_sync", Params: params}, &Deps{Rust: fallback})
	want := `{"ok":true,"value":{"approved":false,"budget_wait_until":null,"clock_skew":true,"code":null,"device_id":null,"held_deletions":2,"joined":false,"last_error":"dictionary_sync_unavailable","last_success_ms":123,"pending_apply":0,"pending_upload":1,"words":0}}`
	if string(raw) != want || fallback.called("dictionary_sync") {
		t.Fatalf("status = %s, fallback=%v", raw, fallback.called("dictionary_sync"))
	}
}

func TestDictionarySyncStatusReadsJoinedLedgerAndPendingApplyInGo(t *testing.T) {
	directory := t.TempDir()
	options := dictionaryTestOptions(t)
	preferences := prefs.DefaultPreferences()
	preferences.DictionarySyncWebDav.URL = "https://dav.example.test/dav"
	preferences.DictionarySyncWebDav.Username = "synthetic@example.test"
	preferences.DictionarySyncWebDav.Password = "synthetic-password"
	options["preferences"] = preferences
	digest := sha256.Sum256([]byte("webdav\x00https://dav.example.test/dav\x00synthetic@example.test"))
	state := fmt.Sprintf(`{"relay":"https://dav.example.test/dav","space":"%x","state":{"format":1,"device":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","clock":0,"ledger":{"epoch":0,"seq":3,"head":"synthetic-head","events":1,"bytes":64,"sealed":null,"key_id":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","generation":0,"lineage":"cccccccccccccccccccccccccccccccc","replica":{"writers":["aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"],"devices":[],"entries":[["pinyin","ni'hao","你好",2048,0,1,true],["quick","word2","第二词",4096,0,2,true]]}},"outbox":[[["pinyin","ni'hao","你好"],{"live":true,"hlc":3072}]],"applied":[["pinyin","ni'hao","你好"]],"unappliable":[],"acked":0,"retire":[],"keys":[],"guard":null,"cleanup":[],"last_event_at":0,"skew":false,"schedule":{"last_success_ms":456,"last_error":null}}}`, digest[:16])
	if err := os.WriteFile(filepath.Join(directory, "dictionary-sync-state"), []byte(state), 0o600); err != nil {
		t.Fatal(err)
	}
	fallback := &remainingRustFake{}
	params, err := json.Marshal(map[string]any{"host_options": options, "account_directory": directory, "action": map[string]any{"operation": "status"}})
	if err != nil {
		t.Fatal(err)
	}
	raw := dictionarySyncBoundary(&Request{Ctx: context.Background(), Method: "dictionary_sync", Params: params}, &Deps{Rust: fallback})
	want := `{"ok":true,"value":{"approved":false,"budget_wait_until":null,"clock_skew":false,"code":null,"device_id":null,"held_deletions":null,"joined":true,"last_error":null,"last_success_ms":456,"pending_apply":1,"pending_upload":1,"words":2}}`
	if string(raw) != want || fallback.called("dictionary_sync") {
		t.Fatalf("status = %s, fallback=%v", raw, fallback.called("dictionary_sync"))
	}
}

func TestDictionarySyncStatusReadsIdentityFromGo(t *testing.T) {
	directory := t.TempDir()
	options := dictionaryTestOptions(t)
	preferences := prefs.DefaultPreferences()
	preferences.DictionarySyncWebDav.URL = "https://dav.example.test/dav"
	preferences.DictionarySyncWebDav.Username = "synthetic@example.test"
	preferences.DictionarySyncWebDav.Password = "synthetic-password"
	options["preferences"] = preferences
	digest := sha256.Sum256([]byte("webdav\x00https://dav.example.test/dav\x00synthetic@example.test"))
	secret := bytes.Repeat([]byte{5}, 32)
	key := bytes.Repeat([]byte{7}, 32)
	keyID := "1801d896b20d50b2b69e810fcec97551"
	keystore := fmt.Sprintf("v1.%s.%s.%s", base64.RawURLEncoding.EncodeToString(secret), keyID, base64.RawURLEncoding.EncodeToString(key))
	identity, ok := dictionarySyncIdentityFromKeystore(keystore)
	if !ok {
		t.Fatal("synthetic keystore was rejected")
	}
	stored := fmt.Sprintf(`{"relay":"https://dav.example.test/dav","space":"%x","keystore":%q}`, digest[:16], keystore)
	if err := os.WriteFile(filepath.Join(directory, "cloud-clipboard-relay-keystore"), []byte(stored), 0o600); err != nil {
		t.Fatal(err)
	}
	state := fmt.Sprintf(`{"relay":"https://dav.example.test/dav","space":"%x","state":{"format":1,"device":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","clock":0,"ledger":null,"outbox":[],"applied":null,"unappliable":[],"acked":0,"retire":[],"keys":[],"guard":null,"cleanup":[],"last_event_at":0,"skew":false,"schedule":{"last_success_ms":0,"last_error":null}}}`, digest[:16])
	if err := os.WriteFile(filepath.Join(directory, "dictionary-sync-state"), []byte(state), 0o600); err != nil {
		t.Fatal(err)
	}
	cache := fmt.Sprintf(`{"relay":"https://dav.example.test/dav","space":"%x","ledger":{"state":{"key_id":%q,"devices":[{"device_id":%q}]}}}`, digest[:16], keyID, identity.DeviceID)
	if err := os.WriteFile(filepath.Join(directory, "cloud-clipboard-webdav-state"), []byte(cache), 0o600); err != nil {
		t.Fatal(err)
	}
	params, err := json.Marshal(map[string]any{"host_options": options, "account_directory": directory, "action": map[string]any{"operation": "status"}})
	if err != nil {
		t.Fatal(err)
	}
	raw := dictionarySyncBoundary(&Request{Ctx: context.Background(), Method: "dictionary_sync", Params: params}, &Deps{})
	var envelope struct {
		Value map[string]any `json:"value"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Value["device_id"] != identity.DeviceID || envelope.Value["code"] != identity.Code || envelope.Value["approved"] != true {
		t.Fatalf("identity status = %s", raw)
	}
}

func TestDictionarySyncStatusProjectsBudgetWaitUntilInGo(t *testing.T) {
	directory := t.TempDir()
	options := dictionaryTestOptions(t)
	preferences := prefs.DefaultPreferences()
	preferences.DictionarySyncWebDav.URL = "https://dav.example.test/dav"
	preferences.DictionarySyncWebDav.Username = "synthetic@example.test"
	preferences.DictionarySyncWebDav.Password = "synthetic-password"
	options["preferences"] = preferences
	digest := sha256.Sum256([]byte("webdav\x00https://dav.example.test/dav\x00synthetic@example.test"))
	now := uint64(2_000_000_000_000)
	requests := strings.TrimSuffix(strings.Repeat(fmt.Sprintf(",%d", now-1000), 60), ",")
	automatic := strings.TrimSuffix(strings.Repeat(fmt.Sprintf(",%d", now-1000), 40), ",")
	state := fmt.Sprintf(`{"relay":"https://dav.example.test/dav","space":"%x","state":{"format":1,"device":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","clock":0,"ledger":null,"outbox":[],"applied":[],"unappliable":[],"acked":0,"retire":[],"keys":[],"guard":null,"cleanup":[],"last_event_at":0,"skew":false,"schedule":{"requests":[%s],"automatic_requests":[%s],"last_success_ms":0,"last_error":null}}}`, digest[:16], strings.TrimPrefix(requests, ","), strings.TrimPrefix(automatic, ","))
	if err := os.WriteFile(filepath.Join(directory, "dictionary-sync-state"), []byte(state), 0o600); err != nil {
		t.Fatal(err)
	}
	params, err := json.Marshal(map[string]any{"host_options": options, "account_directory": directory, "action": map[string]any{"operation": "status"}})
	if err != nil {
		t.Fatal(err)
	}
	raw := dictionarySyncBoundary(&Request{Ctx: context.Background(), Method: "dictionary_sync", Params: params}, &Deps{Now: func() time.Time { return time.UnixMilli(int64(now)) }})
	var envelope struct {
		Value map[string]any `json:"value"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatal(err)
	}
	if got, want := envelope.Value["budget_wait_until"], float64(now-1000+30*60*1000); got != want {
		t.Fatalf("budget_wait_until = %v, want %v", got, want)
	}
}
