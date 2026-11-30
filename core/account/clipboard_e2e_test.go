//go:build msime_engine_e2e

package account

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"msime/core/engine"
)

var _ E2ECodec = (*engine.Engine)(nil)

type clipboardTestServer struct {
	mu      sync.Mutex
	enabled bool
	keyID   *string
	devices []map[string]any
	wraps   map[string]string
	items   []map[string]any
	before  func(*http.Request)
}

func newClipboardTestServer() *clipboardTestServer {
	return &clipboardTestServer{enabled: true, devices: []map[string]any{}, wraps: map[string]string{}, items: []map[string]any{}}
}

func (s *clipboardTestServer) serve(w http.ResponseWriter, r *http.Request) {
	if s.before != nil {
		s.before(r)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var body map[string]any
	if r.Body != nil {
		data, _ := io.ReadAll(r.Body)
		if len(data) != 0 {
			_ = json.Unmarshal(data, &body)
		}
	}
	respond := func(status int, value any) {
		w.WriteHeader(status)
		if value != nil {
			_ = json.NewEncoder(w).Encode(value)
		}
	}
	fail := func(status int, code string) { respond(status, map[string]any{"error": map[string]any{"code": code}}) }
	switch {
	case r.Method == "GET" && r.URL.Path == clipboardPath+"/keys":
		devices := make([]map[string]any, 0, len(s.devices))
		for _, d := range s.devices {
			_, approved := s.wraps[d["device_id"].(string)]
			devices = append(devices, map[string]any{"device_id": d["device_id"], "public_key": d["public_key"], "name": d["name"], "created_at": "2026-01-01T00:00:00Z", "approved": approved})
		}
		var wrap *string
		if value, ok := s.wraps[r.URL.Query().Get("device_id")]; ok {
			wrap = &value
		}
		respond(200, map[string]any{"enabled": s.enabled, "key_id": s.keyID, "wrap": wrap, "devices": devices})
	case r.Method == "PUT" && strings.HasPrefix(r.URL.Path, clipboardPath+"/devices/"):
		id := strings.TrimPrefix(r.URL.Path, clipboardPath+"/devices/")
		for _, d := range s.devices {
			if d["device_id"] == id {
				respond(204, nil)
				return
			}
		}
		s.devices = append(s.devices, map[string]any{"device_id": id, "public_key": body["public_key"], "name": body["name"]})
		respond(204, nil)
	case r.Method == "POST" && r.URL.Path == clipboardPath+"/keys":
		var expected any
		if s.keyID != nil {
			expected = *s.keyID
		}
		if body["previous_key_id"] != expected {
			fail(409, "clipboard_key_conflict")
			return
		}
		id := body["key_id"].(string)
		s.keyID = &id
		s.wraps = map[string]string{}
		s.items = []map[string]any{}
		for _, item := range body["wraps"].([]any) {
			wrap := item.(map[string]any)
			s.wraps[wrap["device_id"].(string)] = wrap["wrap"].(string)
		}
		for _, id := range body["revoke"].([]any) {
			for i, d := range s.devices {
				if d["device_id"] == id {
					s.devices = append(s.devices[:i], s.devices[i+1:]...)
					break
				}
			}
		}
		respond(204, nil)
	case r.Method == "DELETE" && strings.HasPrefix(r.URL.Path, clipboardPath+"/devices/"):
		id := strings.TrimPrefix(r.URL.Path, clipboardPath+"/devices/")
		for i, device := range s.devices {
			if device["device_id"] == id {
				s.devices = append(s.devices[:i], s.devices[i+1:]...)
				delete(s.wraps, id)
				respond(204, nil)
				return
			}
		}
		fail(404, "not_found")
	case r.Method == "PUT" && strings.HasPrefix(r.URL.Path, clipboardPath+"/keys/"):
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, clipboardPath+"/keys/"), "/")
		if len(parts) != 3 || s.keyID == nil || parts[0] != *s.keyID {
			fail(409, "clipboard_key_conflict")
			return
		}
		s.wraps[parts[2]] = body["wrap"].(string)
		respond(204, nil)
	case r.Method == "GET" && r.URL.Path == clipboardPath:
		respond(200, map[string]any{"enabled": s.enabled, "retention_days": 0, "key_id": s.keyID, "items": s.items})
	case r.Method == "POST" && r.URL.Path == clipboardPath:
		if s.keyID == nil || body["key_id"] != *s.keyID {
			fail(409, "clipboard_key_conflict")
			return
		}
		item := map[string]any{"id": strings.Repeat("b", 64), "key_id": body["key_id"], "ciphertext": body["ciphertext"], "updated_at": "2026-01-01T00:00:00Z", "pinned": false, "device": "合成设备"}
		s.items = append(s.items, item)
		respond(200, item)
	default:
		fail(404, "not_found")
	}
}

func clipboardEngine(t *testing.T) *engine.Engine {
	t.Helper()
	path := os.Getenv("MSIME_ENGINE_LIB")
	if path == "" {
		t.Fatal("MSIME_ENGINE_LIB is required for E2E integration")
	}
	codec, err := engine.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return codec
}

func clipboardSession(t *testing.T, api *BackendClient, storage SessionStorage, codec *engine.Engine) *Session {
	t.Helper()
	return NewSessionWithEngine(api, storage, codec)
}

func TestClipboardE2EActualEngineTwoDevices(t *testing.T) {
	codec := clipboardEngine(t)
	server := newClipboardTestServer()
	api, _ := testClient(t, server.serve)
	aStore, bStore := NewFileSessionStorage(t.TempDir(), NativeLayout), NewFileSessionStorage(t.TempDir(), NativeLayout)
	seedSession(t, aStore, false, true)
	seedSession(t, bStore, false, true)
	a, b := clipboardSession(t, api, aStore, codec), clipboardSession(t, api, bStore, codec)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	aName, bName := "合成设备 A", "合成设备 B"
	aState, err := a.ClipboardDevices(ctx, &aName)
	if err != nil || aState.Status != ClipboardReady {
		t.Fatal("initial device was not ready", err)
	}
	const plain = "合成 E2E 剪贴板"
	item, err := a.AddClipboard(ctx, plain, &aName)
	if err != nil || item.Text != plain {
		t.Fatal("encrypted upload did not round trip", err)
	}
	bState, err := b.ClipboardDevices(ctx, &bName)
	if err != nil || bState.Status != ClipboardPending {
		t.Fatal("second device did not wait for approval", err)
	}
	pending, err := b.Clipboard(ctx, "", &bName)
	if err != nil || pending.E2E.Status != ClipboardPending || len(pending.Items) != 0 {
		t.Fatal("pending device exposed items", err)
	}
	if _, err := a.ApproveClipboardDevice(ctx, bState.DeviceID, &aName); err != nil {
		t.Fatal(err)
	}
	page, err := b.Clipboard(ctx, "E2E", &bName)
	if err != nil || len(page.Items) != 1 || page.Items[0].Text != plain || page.E2E.Status != ClipboardReady {
		t.Fatal("approved device did not decrypt shared item", err)
	}
	if valid, err := b.HasClipboardIdentity(); err != nil || !valid {
		t.Fatal("identity was not persisted", err)
	}
	server.mu.Lock()
	ciphertext := server.items[0]["ciphertext"].(string)
	server.mu.Unlock()
	if !strings.HasPrefix(ciphertext, "v1.") || strings.Contains(ciphertext, plain) {
		t.Fatal("server received plaintext")
	}
	if _, err := a.RemoveClipboardDevice(ctx, bState.DeviceID, &aName); err != nil {
		t.Fatal(err)
	}
	state, err := b.ClipboardDevices(ctx, &bName)
	if err != nil || state.Status != ClipboardPending {
		t.Fatal("removed device retained access", err)
	}
	if _, err := a.RejectClipboardDevice(ctx, state.DeviceID, &aName); err != nil {
		t.Fatal("pending device rejection failed", err)
	}
	if _, err := a.ResetClipboard(ctx, &aName); err != nil {
		t.Fatal(err)
	}
	page, err = a.Clipboard(ctx, "", &aName)
	if err != nil || len(page.Items) != 0 || page.E2E.Status != ClipboardReady {
		t.Fatal("reset did not clear remote ciphertext", err)
	}
}

type pausedClipboardRead struct {
	SessionStorage
	once   atomic.Bool
	read   chan struct{}
	resume chan struct{}
}

func (s *pausedClipboardRead) LoadClipboardKeystore() (*string, error) {
	value, err := s.SessionStorage.LoadClipboardKeystore()
	if s.once.CompareAndSwap(false, true) {
		close(s.read)
		<-s.resume
	}
	return value, err
}

func TestClipboardE2EActualEngineAdoptsFirstPublishedIdentity(t *testing.T) {
	codec := clipboardEngine(t)
	server := newClipboardTestServer()
	api, _ := testClient(t, server.serve)
	store := NewFileSessionStorage(t.TempDir(), NativeLayout)
	seedSession(t, store, false, true)
	paused := &pausedClipboardRead{SessionStorage: store, read: make(chan struct{}), resume: make(chan struct{})}
	a, b := clipboardSession(t, api, paused, codec), clipboardSession(t, api, store, codec)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	name := "合成共享设备"
	finished := make(chan error, 1)
	go func() { _, err := a.ClipboardDevices(ctx, &name); finished <- err }()
	select {
	case <-paused.read:
	case err := <-finished:
		close(paused.resume)
		t.Fatal("initial keystore read ended early", err)
	case <-ctx.Done():
		close(paused.resume)
		<-finished
		t.Fatal("initial keystore read did not arrive")
	}
	_, err := b.ClipboardDevices(ctx, &name)
	close(paused.resume)
	if firstErr := <-finished; err != nil || firstErr != nil {
		t.Fatal("first identity was not adopted", err, firstErr)
	}
	server.mu.Lock()
	defer server.mu.Unlock()
	if len(server.devices) != 1 {
		t.Fatal("first-use race registered duplicate device identities")
	}
}

func TestClipboardE2EActualEngineForeignLogoutPreventsKeystoreResurrection(t *testing.T) {
	codec := clipboardEngine(t)
	server := newClipboardTestServer()
	store := NewFileSessionStorage(t.TempDir(), NativeLayout)
	seedSession(t, store, false, true)
	var cleared atomic.Bool
	server.before = func(r *http.Request) {
		if r.Method == "POST" && r.URL.Path == clipboardPath+"/keys" && cleared.CompareAndSwap(false, true) {
			if err := store.Clear(); err != nil {
				t.Error(err)
			}
		}
	}
	api, _ := testClient(t, server.serve)
	session := clipboardSession(t, api, store, codec)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	name := "合成注销设备"
	if _, err := session.ClipboardDevices(ctx, &name); err != Cancelled {
		t.Fatal("old login persisted a new key after foreign logout", err)
	}
	if value, err := store.LoadClipboardKeystore(); err != nil || value != nil {
		t.Fatal("logout keystore was resurrected", err)
	}
}

func TestClipboardE2EActualEngineEscapedBodyWithinHTTPBound(t *testing.T) {
	codec := clipboardEngine(t)
	body, err := json.Marshal(map[string]any{"enabled": false, "key_id": nil, "wrap": nil, "devices": []any{}, "padding": strings.Repeat(`"`, 600_000)})
	if err != nil || len(body) >= 2*maxJSONBytes {
		t.Fatal("synthetic response does not fit the original HTTP bound", err)
	}
	encoded, err := json.Marshal(ClipboardHTTPResponse{Status: 200, Body: string(body)})
	if err != nil || len(encoded) <= 2*maxJSONBytes {
		t.Fatal("synthetic response does not exercise JSON expansion", err)
	}
	api, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != clipboardPath+"/keys" {
			t.Error("unexpected request for disabled clipboard")
		}
		_, _ = w.Write(body)
	})
	store := NewFileSessionStorage(t.TempDir(), NativeLayout)
	seedSession(t, store, false, true)
	session := clipboardSession(t, api, store, codec)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	name := "合成有界正文"
	page, err := session.Clipboard(ctx, "", &name)
	if err != nil || page.E2E.Status != ClipboardDisabled {
		t.Fatal("valid bounded HTTP response was rejected by the E2E ABI", err)
	}
}

func TestClipboardE2EActualEngineRefreshesEachRequestOnlyOnce(t *testing.T) {
	for _, secondUnauthorized := range []bool{false, true} {
		t.Run(map[bool]string{false: "refreshed", true: "second-401"}[secondUnauthorized], func(t *testing.T) {
			codec := clipboardEngine(t)
			server := newClipboardTestServer()
			var requests, refreshes atomic.Int32
			api, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/v1/auth/refresh" {
					refreshes.Add(1)
					_, _ = io.WriteString(w, strings.Replace(syntheticTokensJSON(), strings.Repeat("a", 64), strings.Repeat("c", 64), 1))
					return
				}
				count := requests.Add(1)
				want := "Bearer " + strings.Repeat("c", 64)
				if count == 1 {
					want = "Bearer " + strings.Repeat("a", 64)
				}
				if r.Header.Get("Authorization") != want {
					t.Error("clipboard request did not use its current credential")
				}
				if count == 1 || secondUnauthorized {
					w.WriteHeader(401)
					return
				}
				server.serve(w, r)
			})
			store := NewFileSessionStorage(t.TempDir(), NativeLayout)
			seedSession(t, store, false, true)
			session := clipboardSession(t, api, store, codec)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			name := "合成刷新设备"
			state, err := session.ClipboardDevices(ctx, &name)
			if refreshes.Load() != 1 {
				t.Fatal("clipboard request refreshed more than once")
			}
			if secondUnauthorized {
				failure, ok := err.(ClipboardError)
				if !ok || failure.Driver.Status != 401 || failure.Driver.Code != "http_401" || failure.Code() != "account_unauthorized" || requests.Load() != 2 {
					t.Fatal("second 401 was not passed back to the shared driver", err)
				}
				if saved, err := store.Load(); err != nil || saved == nil {
					t.Fatal("raw driver error unexpectedly cleared the session", err)
				}
			} else if err != nil || state.Status != ClipboardReady || requests.Load() < 2 {
				t.Fatal("refreshed E2E operation did not complete", err)
			}
		})
	}
}

func TestClipboardE2EActualEngineRejectsIdentityReplacementAfterSending(t *testing.T) {
	codec := clipboardEngine(t)
	data, err := codec.E2EDrive([]byte(`{"start":{"op":"status"},"device_name":"合成其他身份"}`))
	if err != nil {
		t.Fatal(err)
	}
	var other clipboardStep
	if err := json.Unmarshal(data, &other); err != nil || other.Keystore == "" {
		t.Fatal("shared engine did not create a synthetic competing identity", err)
	}
	store := NewFileSessionStorage(t.TempDir(), NativeLayout)
	seedSession(t, store, false, true)
	server := newClipboardTestServer()
	var replaced atomic.Bool
	server.before = func(r *http.Request) {
		if r.Method == "POST" && r.URL.Path == clipboardPath+"/keys" && replaced.CompareAndSwap(false, true) {
			if err := store.WithRefreshLock(r.Context(), func() error { return store.SaveClipboardKeystore(other.Keystore) }); err != nil {
				t.Error(err)
			}
		}
	}
	api, _ := testClient(t, server.serve)
	session := clipboardSession(t, api, store, codec)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	name := "合成操作中冲突"
	_, err = session.ClipboardDevices(ctx, &name)
	failure, ok := err.(ClipboardError)
	if !ok || failure.Code() != "clipboard_keystore_conflict" || !replaced.Load() {
		t.Fatal("identity changed after HTTP without a conflict", err)
	}
	if saved, err := store.LoadClipboardKeystore(); err != nil || saved == nil || *saved != other.Keystore {
		t.Fatal("operation overwrote another persisted identity", err)
	}
}
