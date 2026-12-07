package svc

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"time"

	"msime/core/account"
	"msime/core/wire"
)

type sessionStoreBackend struct {
	ctx    context.Context
	callFn func(context.Context, []byte) ([]byte, error)
	store  uint64
	layout account.SessionFileLayout
	shared bool
}

func newHostSessionPair(ctx context.Context, d *Deps, store uint64) (*account.BackendClient, *account.Session, *account.Session, *sessionStoreBackend, error) {
	if d.Network == nil {
		return nil, nil, nil, nil, account.Unavailable
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	signedIn, anonymous, backend, err := newHostSessionPairWithAPI(ctx, d, store, api)
	if err != nil {
		api.Close()
		return nil, nil, nil, nil, err
	}
	return api, signedIn, anonymous, backend, nil
}

func newHostSessionPairWithAPI(ctx context.Context, d *Deps, store uint64, api *account.BackendClient) (*account.Session, *account.Session, *sessionStoreBackend, error) {
	backend, locks, err := newSessionStoreBackend(ctx, sessionStoreEngineFor(d), store)
	if err != nil {
		return nil, nil, nil, err
	}
	signedIn := account.NewSession(api, account.NewHostSessionStorage(backend, account.AccountSlot, locks))
	anonymous := account.NewSession(api, account.NewHostSessionStorage(backend, account.AnonymousSlot, locks))
	return signedIn, anonymous, backend, nil
}

func newSessionStoreBackend(ctx context.Context, caller any, store uint64) (*sessionStoreBackend, *account.HostStoreLocks, error) {
	if store == 0 {
		return nil, nil, account.Unavailable
	}
	callFn := sessionStoreCallFunction(caller)
	if callFn == nil {
		return nil, nil, account.Unavailable
	}
	backend := &sessionStoreBackend{ctx: ctx, callFn: callFn, store: store}
	value, err := backend.call(map[string]any{"operation": "info"})
	if err != nil {
		return nil, nil, err
	}
	var info struct {
		Layout uint8 `json:"layout"`
		Shared bool  `json:"shared"`
	}
	if json.Unmarshal(value, &info) != nil {
		return nil, nil, account.Storage
	}
	switch info.Layout {
	case 0:
		backend.layout = account.NativeLayout
	case 1:
		backend.layout = account.AppleLayout
	default:
		return nil, nil, account.Storage
	}
	backend.shared = info.Shared
	return backend, account.NewHostStoreLocks(), nil
}

func sessionStoreEngineFor(d *Deps) any {
	if d.SessionStoreEngine != nil {
		return d.SessionStoreEngine
	}
	return d.Rust
}

func sessionStoreCallFunction(caller any) func(context.Context, []byte) ([]byte, error) {
	switch value := caller.(type) {
	case SessionStoreEngine:
		return func(ctx context.Context, params []byte) ([]byte, error) {
			return value.SessionStore(ctx, params)
		}
	case interface {
		Call(context.Context, string, []byte) ([]byte, error)
	}:
		return func(ctx context.Context, params []byte) ([]byte, error) {
			return value.Call(ctx, "session_store", params)
		}
	default:
		return nil
	}
}

func (b *sessionStoreBackend) call(action map[string]any) (json.RawMessage, error) {
	params, err := json.Marshal(map[string]any{"session_store": b.store, "action": action})
	if err != nil {
		return nil, account.Invalid
	}
	answer, err := b.callFn(b.ctx, params)
	if err != nil {
		return nil, account.Unavailable
	}
	envelope, err := wire.ParseEnvelope(answer)
	if err != nil {
		return nil, account.Unavailable
	}
	if !envelope.OK {
		switch envelope.Err.Code {
		case "account_storage":
			return nil, account.Storage
		case "account_invalid", "invalid_session_store":
			return nil, account.Invalid
		default:
			return nil, account.Unavailable
		}
	}
	return envelope.Value, nil
}

func (b *sessionStoreBackend) Read(item account.SessionStoreItem, capacity int) ([]byte, error) {
	value, err := b.call(map[string]any{"operation": "read", "item": item, "capacity": capacity})
	if err != nil {
		return nil, err
	}
	var result struct {
		Bytes *string `json:"bytes_base64"`
	}
	if json.Unmarshal(value, &result) != nil || result.Bytes == nil {
		return nil, nil
	}
	data, err := base64.StdEncoding.DecodeString(*result.Bytes)
	if err != nil || len(data) > capacity {
		return nil, account.Storage
	}
	return data, nil
}

func (b *sessionStoreBackend) Write(item account.SessionStoreItem, data []byte) (account.WriteOutcome, error) {
	value, err := b.call(map[string]any{"operation": "write", "item": item, "bytes_base64": base64.StdEncoding.EncodeToString(data)})
	if err != nil {
		return account.Written, err
	}
	var result struct {
		Outcome string `json:"outcome"`
	}
	if json.Unmarshal(value, &result) != nil {
		return account.Written, account.Storage
	}
	if result.Outcome == "already_exists" {
		return account.AlreadyExists, nil
	}
	if result.Outcome != "written" {
		return account.Written, account.Storage
	}
	return account.Written, nil
}

func (b *sessionStoreBackend) Remove(item account.SessionStoreItem) error {
	_, err := b.call(map[string]any{"operation": "remove", "item": item})
	return err
}

func (b *sessionStoreBackend) Lock(item account.SessionStoreItem, timeout time.Duration) (uint64, error) {
	value, err := b.call(map[string]any{"operation": "lock", "item": item, "timeout_ms": timeout.Milliseconds()})
	if err != nil {
		return 0, err
	}
	var result struct {
		Token uint64 `json:"token"`
	}
	if json.Unmarshal(value, &result) != nil || result.Token == 0 {
		return 0, account.Storage
	}
	return result.Token, nil
}

func (b *sessionStoreBackend) Unlock(item account.SessionStoreItem, token uint64) {
	_, _ = b.call(map[string]any{"operation": "unlock", "item": item, "token": token})
}

func (b *sessionStoreBackend) SharedAcrossProcesses() bool       { return b.shared }
func (b *sessionStoreBackend) Layout() account.SessionFileLayout { return b.layout }

var _ account.SessionStoreBackend = (*sessionStoreBackend)(nil)
