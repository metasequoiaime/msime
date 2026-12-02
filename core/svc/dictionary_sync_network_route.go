package svc

import (
	"context"
	"crypto/rand"
	"strings"

	"msime/core/base/filelock"
	"msime/core/base/serde"
	"msime/core/base/storage"
	"msime/core/clipboard/webdav"
	dictionarysync "msime/core/dictionary/sync"
)

type dictionarySyncWebDAVRemote struct {
	ctx   context.Context
	store *webdav.DictionaryStore
}

func (remote dictionarySyncWebDAVRemote) Get(path string, limit int64) ([]byte, error) {
	return remote.store.Get(remote.ctx, path, limit)
}

func (remote dictionarySyncWebDAVRemote) Create(path string, body []byte) (bool, error) {
	return remote.store.Create(remote.ctx, path, body)
}

func dictionarySyncNetworkRun(r *Request, d *Deps, request dictionarySyncBoundaryRequest, action dictionarySyncRunAction) ([]byte, bool) {
	if action.Trigger == "local_change" || !dictionarySyncOptionsConfigured(request) {
		return nil, false
	}
	if d == nil || d.PersonalDictionaryEngine == nil || d.Network == nil {
		return Err(dictionarysync.ErrorUnavailable, nil), true
	}
	var options dictionaryHostOptions
	if serde.Parse(request.HostOptions, &options) != nil {
		return nil, false
	}
	configURL := strings.TrimRight(options.Preferences.DictionarySyncWebDav.URL, "/")
	space := dictionarysync.ConfigSpaceID(configURL, options.Preferences.DictionarySyncWebDav.Username)
	if _, err := storage.CreateDirectoryAndCheck(request.AccountDirectory); err != nil {
		return Err(dictionarysync.ErrorStorage, nil), true
	}
	lockFile, err := storage.OpenPrivateLockFile(request.AccountDirectory + "/dictionary-sync.lock")
	if err != nil {
		return Err(dictionarysync.ErrorStorage, nil), true
	}
	lock, err := filelock.TryExclusiveWithGrace(lockFile)
	if err != nil || lock == nil {
		return Err(dictionarysync.ErrorUnavailable, nil), true
	}
	defer lock.Release()
	stored, err := dictionarysync.ReadStoredState(request.AccountDirectory)
	if (err != nil || stored.Relay != configURL || stored.Space != space) && (request.CreateIdentity == nil || *request.CreateIdentity) && dictionarySyncKeystoreMissingOrInvalid(request) {
		if initErr := dictionarySyncInitializeIdentity(r, d, request); initErr != nil {
			return Err(initErr.Error(), nil), true
		}
		stored, err = dictionarysync.ReadStoredState(request.AccountDirectory)
	}
	if err != nil || stored.Relay != configURL || stored.Space != space {
		initial, ok := dictionarySyncInitialState(request, configURL, space)
		if !ok || dictionarysync.WriteStoredState(request.AccountDirectory, configURL, space, initial) != nil {
			return Err(dictionarysync.ErrorStorage, nil), true
		}
		stored, err = dictionarysync.ReadStoredState(request.AccountDirectory)
		if err != nil || stored.Relay != configURL || stored.Space != space {
			return Err(dictionarysync.ErrorStorage, nil), true
		}
	}
	file, err := dictionarysync.LoadStateFile(stored.State)
	if err != nil || file.Capture.KeyID == "" || len(file.Capture.Keys) == 0 {
		initial, ok := dictionarySyncInitialState(request, configURL, space)
		if !ok || dictionarysync.WriteStoredState(request.AccountDirectory, configURL, space, initial) != nil {
			return Err(dictionarysync.ErrorStorage, nil), true
		}
		stored, err = dictionarysync.ReadStoredState(request.AccountDirectory)
		if err != nil || stored.Relay != configURL || stored.Space != space {
			return Err(dictionarysync.ErrorStorage, nil), true
		}
		file, err = dictionarysync.LoadStateFile(stored.State)
		if err != nil || file.Capture.KeyID == "" || len(file.Capture.Keys) == 0 {
			return Err(dictionarysync.ErrorStorage, nil), true
		}
	}
	store, err := webdav.NewDictionaryStore(d.Network, configURL, options.Preferences.DictionarySyncWebDav.Username, options.Preferences.DictionarySyncWebDav.Password)
	if err != nil {
		return Err(dictionarysync.ProbeErrorCode(webdavErrorCode(err)), nil), true
	}
	defer store.Close()
	local := newDictionarySyncLocal(options, d.PersonalDictionaryEngine, d.AcquireMaintenanceLease)
	nonce := make([]byte, 24)
	if _, err := rand.Read(nonce); err != nil {
		return Err(dictionarysync.ErrorUnavailable, nil), true
	}
	report, runErr := dictionarysync.RunNetwork(&file.Capture, local, dictionarySyncWebDAVRemote{ctx: r.Ctx, store: store}, int64(dictionarySyncNowMS(d)), nonce)
	if runErr != nil {
		return Err(dictionarysync.ProbeErrorCode(webdavErrorCode(runErr)), nil), true
	}
	if err := file.Update(file.Capture); err != nil {
		return Err(dictionarysync.ErrorStorage, nil), true
	}
	inner, err := file.Marshal()
	if err != nil || dictionarysync.WriteStoredState(request.AccountDirectory, configURL, space, inner) != nil {
		return Err(dictionarysync.ErrorStorage, nil), true
	}
	status, ok := dictionarysync.StateStatus(inner, dictionarySyncNowMS(d))
	if !ok {
		return Err(dictionarysync.ErrorStorage, nil), true
	}
	return OK(map[string]any{
		"network": true, "next_check_ms": dictionarysync.PullIntervalMS,
		"status": status,
		"report": map[string]any{
			"captured": report.Captured, "received_events": report.ReceivedEvents, "applied": report.Applied,
			"deferred": report.Deferred, "published_ops": report.PublishedOps,
			"pending_key": false, "compacted": false, "rejoined": false,
		},
	}), true
}

func webdavErrorCode(err error) string {
	if code, ok := err.(*webdav.CodeError); ok {
		return code.Code
	}
	return "relay_unavailable"
}
