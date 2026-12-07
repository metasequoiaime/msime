package svc

import (
	"context"
	"sync"

	"msime/core/account"
	"msime/core/base/sjson"
	"msime/core/netx"
	"msime/core/wire"
)

type googleStoreSessionKey struct {
	store   uint64
	network *netx.Service
}

type googleStoreSessionValue struct {
	api     *account.BackendClient
	account *account.Session
}

var googleStoreSessions = struct {
	sync.Mutex
	values map[googleStoreSessionKey]*googleStoreSessionValue
}{values: make(map[googleStoreSessionKey]*googleStoreSessionValue)}

func googleStoreSession(d *Deps, store uint64) (*googleStoreSessionValue, error) {
	if d.Network == nil {
		return nil, account.Unavailable
	}
	key := googleStoreSessionKey{store: store, network: d.Network}
	googleStoreSessions.Lock()
	defer googleStoreSessions.Unlock()
	if value := googleStoreSessions.values[key]; value != nil {
		return value, nil
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return nil, err
	}
	signedIn, _, _, err := newHostSessionPairWithAPI(context.Background(), d, store, api)
	if err != nil {
		api.Close()
		return nil, err
	}
	value := &googleStoreSessionValue{api: api, account: signedIn}
	googleStoreSessions.values[key] = value
	return value, nil
}

func accountGoogleCancelStoreCall(r *Request, d *Deps, raw []byte, store uint64) []byte {
	var action accountEmptyAction
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != "google_cancel" {
		return Err(account.Invalid.Code(), nil)
	}
	if _, _, err := newSessionStoreBackend(r.Ctx, sessionStoreEngineFor(d), store); err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	googleStoreSessions.Lock()
	for key, value := range googleStoreSessions.values {
		if key.store == store {
			value.account.CancelGoogleSignIn()
		}
	}
	googleStoreSessions.Unlock()
	return OK(nil)
}

func accountGoogleLoginStoreCall(r *Request, d *Deps, raw []byte, store uint64, c *wire.Core) []byte {
	var action accountEmptyAction
	if sjson.Unmarshal(raw, &action) != nil || action.Operation != "google_login" {
		return Err(account.Invalid.Code(), nil)
	}
	if c == nil {
		return Err(account.Unavailable.Code(), nil)
	}
	value, err := googleStoreSession(d, store)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	openBrowser := func(url string) error {
		_, err := c.HostCall(r.Ctx, "open_url", map[string]string{"url": url}, 0)
		return err
	}
	user, err := value.account.SignInGoogleWithBrowser(r.Ctx, openBrowser)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(account.StatusForPage(&user))
}
