package svc

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"msime/core/account"
)

type sessionStoreBackendFake struct{}

type sessionStoreEngineFake struct{ sessionStoreBackendFake }

func (sessionStoreEngineFake) SessionStore(ctx context.Context, request []byte) ([]byte, error) {
	return sessionStoreBackendFake{}.Call(ctx, "session_store", request)
}

func (sessionStoreBackendFake) Call(_ context.Context, method string, params []byte) ([]byte, error) {
	if method != "session_store" {
		return nil, context.Canceled
	}
	var request struct {
		Action struct {
			Operation string `json:"operation"`
		} `json:"action"`
	}
	if json.Unmarshal(params, &request) != nil {
		return []byte(`{"ok":false,"error":"invalid_session_store"}`), nil
	}
	switch request.Action.Operation {
	case "info":
		return []byte(`{"ok":true,"value":{"layout":0,"shared":true}}`), nil
	case "read":
		return []byte(`{"ok":true,"value":{"bytes_base64":null}}`), nil
	case "write":
		return []byte(`{"ok":true,"value":{"outcome":"written"}}`), nil
	case "lock":
		return []byte(`{"ok":true,"value":{"token":7}}`), nil
	case "unlock", "remove":
		return []byte(`{"ok":true,"value":null}`), nil
	default:
		return []byte(`{"ok":false,"error":"invalid_session_store"}`), nil
	}
}

func TestSessionStoreBackendUsesWirePrimitives(t *testing.T) {
	backend, locks, err := newSessionStoreBackend(context.Background(), sessionStoreBackendFake{}, 7)
	if err != nil {
		t.Fatal(err)
	}
	if backend.Layout() != account.NativeLayout || !backend.SharedAcrossProcesses() || locks == nil {
		t.Fatalf("metadata layout=%v shared=%v locks=%v", backend.Layout(), backend.SharedAcrossProcesses(), locks)
	}
	if data, err := backend.Read(account.StoreClipboardKeystore, account.StoreClipboardKeystore.Capacity()); err != nil || data != nil {
		t.Fatalf("read=%q err=%v", data, err)
	}
	if _, err := backend.Write(account.StoreClipboardKeystore, []byte("synthetic")); err != nil {
		t.Fatal(err)
	}
	if token, err := backend.Lock(account.StoreAccount, time.Second); err != nil || token != 7 {
		t.Fatalf("lock=%d err=%v", token, err)
	}
	backend.Unlock(account.StoreAccount, 7)
	if err := backend.Remove(account.StoreClipboardKeystore); err != nil {
		t.Fatal(err)
	}
}

func TestSessionStoreBackendAcceptsNarrowEngine(t *testing.T) {
	backend, locks, err := newSessionStoreBackend(context.Background(), sessionStoreEngineFake{}, 7)
	if err != nil || backend == nil || locks == nil {
		t.Fatalf("backend=%v locks=%v err=%v", backend, locks, err)
	}
}
