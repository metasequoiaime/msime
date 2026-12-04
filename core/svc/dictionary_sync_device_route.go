package svc

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"msime/core/account"
	"msime/core/base/filelock"
	"msime/core/base/serde"
	"msime/core/base/storage"
	"msime/core/clipboard/webdav"
	dictionarysync "msime/core/dictionary/sync"
)

// dictionarySyncDevicesFromCache 投影已经同步到本机的密钥环缓存，不联网也不生成新身份。
// 缓存缺失或无法证明与当前密钥串属于同一个空间时返回 Go 的不可用错误，避免状态在两套实现间交错写入。
func dictionarySyncDevicesFromCache(request dictionarySyncBoundaryRequest) ([]byte, bool) {
	if !dictionarySyncOptionsConfigured(request) {
		return nil, false
	}
	var options dictionaryHostOptions
	if serde.Parse(request.HostOptions, &options) != nil {
		return Err(dictionarysync.ErrorInvalid, nil), true
	}
	relay := strings.TrimRight(options.Preferences.DictionarySyncWebDav.URL, "/")
	space := dictionarysync.ConfigSpaceID(relay, options.Preferences.DictionarySyncWebDav.Username)
	private, err := storage.OpenPrivateDirectory(request.AccountDirectory)
	if err != nil {
		return nil, false
	}
	defer private.Close()
	keystoreFile, err := private.OpenFile("cloud-clipboard-relay-keystore")
	if err != nil {
		return nil, false
	}
	keystoreBytes, readErr := io.ReadAll(io.LimitReader(keystoreFile, dictionarysync.MaxKeystoreFileBytes+1))
	_ = keystoreFile.Close()
	if readErr != nil || len(keystoreBytes) > dictionarysync.MaxKeystoreFileBytes {
		return nil, false
	}
	stored, err := dictionarysync.ParseStoredKeystore(keystoreBytes, relay, space)
	if err != nil {
		return nil, false
	}
	identity, ok := dictionarysync.IdentityFromKeystore(stored.Keystore)
	if !ok {
		return nil, false
	}
	cacheFile, err := private.OpenFile("cloud-clipboard-webdav-state")
	if err != nil {
		return nil, false
	}
	cacheBytes, readErr := io.ReadAll(io.LimitReader(cacheFile, 4<<20+1))
	_ = cacheFile.Close()
	if readErr != nil || len(cacheBytes) > 4<<20 {
		return nil, false
	}
	cache, ok := dictionarysync.ParseCachedKeyring(cacheBytes, relay, space)
	if !ok {
		return nil, false
	}
	current, ok := cachedCurrentDevice(cache, identity.DeviceID)
	if !ok {
		return nil, false
	}
	devices := make([]map[string]any, 0, len(cache.Devices))
	for _, device := range cache.Devices {
		code := ""
		if device.DeviceID == identity.DeviceID {
			code = identity.Code
		} else if derived, valid := dictionarysync.CodeFromPublicKey(device.DeviceID, device.PublicKey); valid {
			code = derived
		}
		devices = append(devices, map[string]any{
			"device_id":  device.DeviceID,
			"name":       device.Name,
			"created_at": device.CreatedAt,
			"approved":   device.Approved,
			"current":    device.DeviceID == identity.DeviceID,
			"code":       code,
		})
	}
	status := "pending"
	if !cache.Enabled {
		status = "disabled"
	} else if current.Approved && cache.KeyID != nil {
		status = "ready"
	}
	return OK(map[string]any{
		"enabled":   cache.Enabled,
		"status":    status,
		"device_id": identity.DeviceID,
		"code":      identity.Code,
		"devices":   devices,
	}), true
}

func dictionarySyncDevices(r *Request, d *Deps, request dictionarySyncBoundaryRequest) ([]byte, bool) {
	if request.CreateIdentity != nil && !*request.CreateIdentity && dictionarySyncKeystoreMissingOrInvalid(request) {
		return Err("clipboard_identity_missing", nil), true
	}
	if answer, handled := dictionarySyncInitialDevices(r, d, request); handled {
		return answer, true
	}
	if !dictionarySyncOptionsConfigured(request) {
		return nil, false
	}
	if d == nil || d.Network == nil {
		if answer, handled := dictionarySyncDevicesFromCache(request); handled {
			return answer, true
		}
		return Err(dictionarysync.ErrorUnavailable, nil), true
	}
	{
		var options dictionaryHostOptions
		if serde.Parse(request.HostOptions, &options) == nil {
			relay := strings.TrimRight(options.Preferences.DictionarySyncWebDav.URL, "/")
			space := dictionarysync.ConfigSpaceID(relay, options.Preferences.DictionarySyncWebDav.Username)
			if lock := dictionarySyncDeviceRefreshLock(request.AccountDirectory); lock != nil {
				defer lock.Release()
				store, err := webdav.NewDictionaryStore(d.Network, relay, options.Preferences.DictionarySyncWebDav.Username, options.Preferences.DictionarySyncWebDav.Password)
				if err != nil {
					return Err(dictionarysync.ProbeErrorCode(webdavErrorCode(err)), nil), true
				}
				defer store.Close()
				data, refreshErr := dictionarysync.RefreshCachedKeyring(dictionarySyncWebDAVKeyringRemote{ctx: r.Ctx, store: store}, relay, space)
				if refreshErr != nil {
					if answer, handled := dictionarySyncDevicesFromCache(request); handled {
						return answer, true
					}
					return Err(dictionarysync.ProbeErrorCode(webdavErrorCode(refreshErr)), nil), true
				}
				if err := dictionarySyncWriteKeyringCache(request.AccountDirectory, data); err != nil {
					return Err(dictionarysync.ErrorStorage, nil), true
				}
				if answer, handled := dictionarySyncDevicesFromCache(request); handled {
					return answer, true
				}
				return Err(dictionarysync.ErrorStorage, nil), true
			}
			return Err(dictionarysync.ErrorUnavailable, nil), true
		}
		return Err(dictionarysync.ErrorInvalid, nil), true
	}
}

func dictionarySyncInitialDevices(r *Request, d *Deps, request dictionarySyncBoundaryRequest) ([]byte, bool) {
	if request.CreateIdentity != nil && !*request.CreateIdentity || d == nil || d.Network == nil || !dictionarySyncOptionsConfigured(request) || !dictionarySyncKeystoreMissingOrInvalid(request) {
		return nil, false
	}
	lock := dictionarySyncDeviceRefreshLock(request.AccountDirectory)
	if lock == nil {
		return Err(dictionarysync.ErrorUnavailable, nil), true
	}
	defer lock.Release()
	if !dictionarySyncKeystoreMissingOrInvalid(request) {
		return nil, false
	}
	if err := dictionarySyncInitializeIdentity(r, d, request); err != nil {
		return Err(err.Error(), nil), true
	}
	return dictionarySyncDevicesFromCache(request)
}

func dictionarySyncInitializeIdentity(r *Request, d *Deps, request dictionarySyncBoundaryRequest) error {
	if d == nil || d.Network == nil || !dictionarySyncOptionsConfigured(request) || !dictionarySyncKeystoreMissingOrInvalid(request) {
		return errors.New(dictionarysync.ErrorUnavailable)
	}
	var options dictionaryHostOptions
	if serde.Parse(request.HostOptions, &options) != nil {
		return errors.New(dictionarysync.ErrorInvalid)
	}
	relay := strings.TrimRight(options.Preferences.DictionarySyncWebDav.URL, "/")
	space := dictionarysync.ConfigSpaceID(relay, options.Preferences.DictionarySyncWebDav.Username)
	store, err := webdav.NewDictionaryStore(d.Network, relay, options.Preferences.DictionarySyncWebDav.Username, options.Preferences.DictionarySyncWebDav.Password)
	if err != nil {
		return errors.New(dictionarysync.ProbeErrorCode(webdavErrorCode(err)))
	}
	defer store.Close()
	keystore, cache, err := dictionarysync.RegisterInitialKeyring(dictionarySyncWebDAVRekeyRemote{ctx: r.Ctx, store: store}, relay, space, account.CloudClipboardDeviceName())
	if err != nil {
		return errors.New(dictionarysync.ProbeErrorCode(webdavErrorCode(err)))
	}
	if err := dictionarysync.WriteStoredKeystore(request.AccountDirectory, relay, space, keystore); err != nil || dictionarysync.WriteCachedKeyring(request.AccountDirectory, cache) != nil {
		return errors.New(dictionarysync.ErrorStorage)
	}
	return nil
}

func dictionarySyncReject(r *Request, d *Deps, request dictionarySyncBoundaryRequest, deviceID string) ([]byte, bool) {
	if !dictionarySyncOptionsConfigured(request) {
		return nil, false
	}
	if answer, handled := dictionarySyncEnsureIdentity(r, d, request); handled {
		return answer, true
	}
	if dictionarySyncKeystoreMissingOrInvalid(request) {
		return nil, false
	}
	if d == nil || d.Network == nil {
		return Err(dictionarysync.ErrorUnavailable, nil), true
	}
	var options dictionaryHostOptions
	if serde.Parse(request.HostOptions, &options) != nil {
		return nil, false
	}
	relay := strings.TrimRight(options.Preferences.DictionarySyncWebDav.URL, "/")
	space := dictionarysync.ConfigSpaceID(relay, options.Preferences.DictionarySyncWebDav.Username)
	lock := dictionarySyncDeviceRefreshLock(request.AccountDirectory)
	if lock == nil {
		return Err(dictionarysync.ErrorUnavailable, nil), true
	}
	defer lock.Release()
	store, err := webdav.NewDictionaryStore(d.Network, relay, options.Preferences.DictionarySyncWebDav.Username, options.Preferences.DictionarySyncWebDav.Password)
	if err != nil {
		return Err(dictionarysync.ProbeErrorCode(webdavErrorCode(err)), nil), true
	}
	defer store.Close()
	data, err := dictionarysync.RejectKeyringDevice(dictionarySyncWebDAVKeyringRemote{ctx: r.Ctx, store: store}, relay, space, deviceID)
	if errors.Is(err, dictionarysync.ErrKeyringNotFound) {
		return Err("not_found", nil), true
	}
	if err != nil {
		return Err(dictionarySyncKeyringErrorCode(err), nil), true
	}
	if err := dictionarysync.WriteCachedKeyring(request.AccountDirectory, data); err != nil {
		return Err(dictionarysync.ErrorStorage, nil), true
	}
	return dictionarySyncDevicesFromCache(request)
}

func dictionarySyncApprove(r *Request, d *Deps, request dictionarySyncBoundaryRequest, deviceID string) ([]byte, bool) {
	if !dictionarySyncOptionsConfigured(request) {
		return nil, false
	}
	if answer, handled := dictionarySyncEnsureIdentity(r, d, request); handled {
		return answer, true
	}
	if dictionarySyncKeystoreMissingOrInvalid(request) {
		return nil, false
	}
	if d == nil || d.Network == nil {
		return Err(dictionarysync.ErrorUnavailable, nil), true
	}
	var options dictionaryHostOptions
	if serde.Parse(request.HostOptions, &options) != nil {
		return nil, false
	}
	relay := strings.TrimRight(options.Preferences.DictionarySyncWebDav.URL, "/")
	space := dictionarysync.ConfigSpaceID(relay, options.Preferences.DictionarySyncWebDav.Username)
	keystore, ok := dictionarySyncLoadKeystore(request, relay, space)
	if !ok {
		return nil, false
	}
	lock := dictionarySyncDeviceRefreshLock(request.AccountDirectory)
	if lock == nil {
		return Err(dictionarysync.ErrorUnavailable, nil), true
	}
	defer lock.Release()
	store, err := webdav.NewDictionaryStore(d.Network, relay, options.Preferences.DictionarySyncWebDav.Username, options.Preferences.DictionarySyncWebDav.Password)
	if err != nil {
		return Err(dictionarysync.ProbeErrorCode(webdavErrorCode(err)), nil), true
	}
	defer store.Close()
	data, err := dictionarysync.ApproveKeyringDevice(dictionarySyncWebDAVKeyringRemote{ctx: r.Ctx, store: store}, relay, space, deviceID, keystore)
	if errors.Is(err, dictionarysync.ErrKeyringNotFound) {
		return Err("not_found", nil), true
	}
	if errors.Is(err, dictionarysync.ErrKeyringPending) {
		return Err("clipboard_device_pending", nil), true
	}
	if err != nil {
		return Err(dictionarySyncKeyringErrorCode(err), nil), true
	}
	if err := dictionarysync.WriteCachedKeyring(request.AccountDirectory, data); err != nil {
		return Err(dictionarysync.ErrorStorage, nil), true
	}
	return dictionarySyncDevicesFromCache(request)
}

func dictionarySyncRotate(r *Request, d *Deps, request dictionarySyncBoundaryRequest, revoke string) ([]byte, bool) {
	if !dictionarySyncOptionsConfigured(request) {
		return nil, false
	}
	if answer, handled := dictionarySyncEnsureIdentity(r, d, request); handled {
		return answer, true
	}
	if dictionarySyncKeystoreMissingOrInvalid(request) {
		return nil, false
	}
	if d == nil || d.Network == nil || d.PersonalDictionaryEngine == nil {
		return Err(dictionarysync.ErrorUnavailable, nil), true
	}
	var options dictionaryHostOptions
	if serde.Parse(request.HostOptions, &options) != nil {
		return nil, false
	}
	relay := strings.TrimRight(options.Preferences.DictionarySyncWebDav.URL, "/")
	space := dictionarysync.ConfigSpaceID(relay, options.Preferences.DictionarySyncWebDav.Username)
	keystore, ok := dictionarySyncLoadKeystore(request, relay, space)
	if !ok {
		return Err(dictionarysync.ErrorStorage, nil), true
	}
	stored, err := dictionarysync.ReadStoredState(request.AccountDirectory)
	if err != nil || stored.Relay != relay || stored.Space != space {
		return Err(dictionarysync.ErrorStorage, nil), true
	}
	file, err := dictionarysync.LoadStateFile(stored.State)
	if err != nil {
		return Err(dictionarysync.ErrorStorage, nil), true
	}
	generation, lineage, ok := file.RekeyMetadata()
	if !ok {
		return Err(dictionarysync.ErrorStorage, nil), true
	}
	lock := dictionarySyncDeviceRefreshLock(request.AccountDirectory)
	if lock == nil {
		return Err(dictionarysync.ErrorUnavailable, nil), true
	}
	defer lock.Release()
	store, err := webdav.NewDictionaryStore(d.Network, relay, options.Preferences.DictionarySyncWebDav.Username, options.Preferences.DictionarySyncWebDav.Password)
	if err != nil {
		return Err(dictionarysync.ProbeErrorCode(webdavErrorCode(err)), nil), true
	}
	defer store.Close()
	remote := dictionarySyncWebDAVRekeyRemote{ctx: r.Ctx, store: store}
	rotated, err := dictionarysync.RotateKeyring(remote, relay, space, keystore, revoke)
	if errors.Is(err, dictionarysync.ErrKeyringNotFound) {
		return Err("not_found", nil), true
	}
	if errors.Is(err, dictionarysync.ErrKeyringPending) {
		return Err("clipboard_device_pending", nil), true
	}
	if err != nil {
		return Err(dictionarySyncKeyringErrorCode(err), nil), true
	}
	newKey, ok := dictionarysync.DataKeyFromKeystore(rotated.Keystore)
	if !ok {
		return Err(dictionarysync.ErrorStorage, nil), true
	}
	sealNonce, checkpointNonce := make([]byte, 16), make([]byte, 24)
	if _, err := rand.Read(sealNonce); err != nil {
		return Err(dictionarysync.ErrorUnavailable, nil), true
	}
	if _, err := rand.Read(checkpointNonce); err != nil {
		return Err(dictionarysync.ErrorUnavailable, nil), true
	}
	result, err := dictionarysync.SealAndWriteCheckpoint(remote, file.Capture, newKey, generation+1, lineage, int64(dictionarySyncNowMS(d)/1000), sealNonce, checkpointNonce)
	if err != nil {
		return Err(dictionarySyncKeyringErrorCode(err), nil), true
	}
	if err := file.RekeyState(result.Epoch, result.Seq, result.Head, newKey, generation+1, lineage, revoke); err != nil {
		return Err(dictionarysync.ErrorStorage, nil), true
	}
	inner, err := file.Marshal()
	if err != nil || dictionarysync.WriteStoredState(request.AccountDirectory, relay, space, inner) != nil || dictionarysync.WriteStoredKeystore(request.AccountDirectory, relay, space, rotated.Keystore) != nil || dictionarysync.WriteCachedKeyring(request.AccountDirectory, rotated.Cache) != nil {
		return Err(dictionarysync.ErrorStorage, nil), true
	}
	lock.Release()
	lock = nil
	runRaw, handled := dictionarySyncNetworkRun(r, d, request, dictionarySyncRunAction{Operation: "run", Trigger: "manual"})
	if !handled {
		return Err(dictionarysync.ErrorUnavailable, nil), true
	}
	var runEnvelope struct {
		OK    bool            `json:"ok"`
		Value json.RawMessage `json:"value"`
	}
	if json.Unmarshal(runRaw, &runEnvelope) != nil || !runEnvelope.OK {
		return runRaw, true
	}
	var devicesEnvelope struct {
		Value json.RawMessage `json:"value"`
	}
	devicesRaw, handled := dictionarySyncDevicesFromCache(request)
	if !handled || json.Unmarshal(devicesRaw, &devicesEnvelope) != nil {
		return Err(dictionarysync.ErrorStorage, nil), true
	}
	return OK(map[string]any{"devices": json.RawMessage(devicesEnvelope.Value), "run": json.RawMessage(runEnvelope.Value)}), true
}

func dictionarySyncRestart(r *Request, d *Deps, request dictionarySyncBoundaryRequest) ([]byte, bool) {
	if !dictionarySyncOptionsConfigured(request) {
		return nil, false
	}
	if answer, handled := dictionarySyncEnsureIdentity(r, d, request); handled {
		return answer, true
	}
	if dictionarySyncKeystoreMissingOrInvalid(request) {
		return nil, false
	}
	if d == nil || d.Network == nil || d.PersonalDictionaryEngine == nil {
		return Err(dictionarysync.ErrorUnavailable, nil), true
	}
	if _, registered := dictionarySyncLocalIdentity(request); !registered {
		return Err(dictionarysync.ErrorStorage, nil), true
	}
	var options dictionaryHostOptions
	if serde.Parse(request.HostOptions, &options) != nil {
		return Err(dictionarysync.ErrorInvalid, nil), true
	}
	relay := strings.TrimRight(options.Preferences.DictionarySyncWebDav.URL, "/")
	space := dictionarysync.ConfigSpaceID(relay, options.Preferences.DictionarySyncWebDav.Username)
	stored, err := dictionarysync.ReadStoredState(request.AccountDirectory)
	if err != nil || stored.Relay != relay || stored.Space != space {
		return Err(dictionarysync.ErrorStorage, nil), true
	}
	file, err := dictionarysync.LoadStateFile(stored.State)
	if err != nil {
		return Err(dictionarysync.ErrorStorage, nil), true
	}
	generation, _, ok := file.RekeyMetadata()
	if !ok {
		return Err(dictionarysync.ErrorStorage, nil), true
	}
	keystore, ok := dictionarySyncLoadKeystore(request, relay, space)
	if !ok {
		return Err(dictionarysync.ErrorStorage, nil), true
	}
	key, ok := dictionarysync.DataKeyFromKeystore(keystore)
	if !ok {
		return Err(dictionarysync.ErrorStorage, nil), true
	}
	local := newDictionarySyncLocal(options, d.PersonalDictionaryEngine, d.AcquireMaintenanceLease)
	words, err := local.Words()
	if err != nil {
		return Err(dictionarysync.ErrorUnavailable, nil), true
	}
	lock := dictionarySyncDeviceRefreshLock(request.AccountDirectory)
	if lock == nil {
		return Err(dictionarysync.ErrorUnavailable, nil), true
	}
	defer lock.Release()
	store, err := webdav.NewDictionaryStore(d.Network, relay, options.Preferences.DictionarySyncWebDav.Username, options.Preferences.DictionarySyncWebDav.Password)
	if err != nil {
		return Err(dictionarysync.ProbeErrorCode(webdavErrorCode(err)), nil), true
	}
	defer store.Close()
	lineage, err := dictionarysync.NewLineage()
	if err != nil {
		return Err(dictionarysync.ErrorUnavailable, nil), true
	}
	_, next, err := dictionarysync.RestartFromLocal(dictionarySyncWebDAVRekeyRemote{ctx: r.Ctx, store: store}, file.Capture, words, int64(dictionarySyncNowMS(d)), key, generation+1, lineage)
	if err != nil {
		return Err(dictionarySyncKeyringErrorCode(err), nil), true
	}
	if err := file.RestartState(next, generation+1, lineage); err != nil {
		return Err(dictionarysync.ErrorStorage, nil), true
	}
	inner, err := file.Marshal()
	if err != nil || dictionarysync.WriteStoredState(request.AccountDirectory, relay, space, inner) != nil {
		return Err(dictionarysync.ErrorStorage, nil), true
	}
	status, ok := dictionarysync.StateStatus(inner, dictionarySyncNowMS(d))
	if !ok {
		return Err(dictionarysync.ErrorStorage, nil), true
	}
	if identity, registered := dictionarySyncLocalIdentity(request); registered {
		status["device_id"], status["code"], status["approved"] = identity.DeviceID, identity.Code, identity.Approved
	}
	return OK(status), true
}

func dictionarySyncLoadKeystore(request dictionarySyncBoundaryRequest, relay, space string) (string, bool) {
	private, err := storage.OpenPrivateDirectory(request.AccountDirectory)
	if err != nil {
		return "", false
	}
	defer private.Close()
	file, err := private.OpenFile("cloud-clipboard-relay-keystore")
	if err != nil {
		return "", false
	}
	data, readErr := io.ReadAll(io.LimitReader(file, dictionarysync.MaxKeystoreFileBytes+1))
	_ = file.Close()
	if readErr != nil || len(data) > dictionarysync.MaxKeystoreFileBytes {
		return "", false
	}
	stored, err := dictionarysync.ParseStoredKeystore(data, relay, space)
	if err != nil {
		return "", false
	}
	return stored.Keystore, true
}

func dictionarySyncDeviceRefreshLock(directory string) *filelock.Scoped {
	if _, err := storage.CreateDirectoryAndCheck(directory); err != nil {
		return nil
	}
	file, err := storage.OpenPrivateLockFile(directory + "/dictionary-sync.lock")
	if err != nil {
		return nil
	}
	lock, err := filelock.TryExclusiveWithGrace(file)
	if err != nil || lock == nil {
		return nil
	}
	return lock
}

type dictionarySyncWebDAVKeyringRemote struct {
	ctx   context.Context
	store *webdav.DictionaryStore
}

type dictionarySyncWebDAVRekeyRemote struct {
	ctx   context.Context
	store *webdav.DictionaryStore
}

func (remote dictionarySyncWebDAVRekeyRemote) List(path string) ([]string, error) {
	return remote.store.List(remote.ctx, path)
}

func (remote dictionarySyncWebDAVRekeyRemote) Get(path string, limit int64) ([]byte, error) {
	return remote.store.Get(remote.ctx, path, limit)
}

func (remote dictionarySyncWebDAVRekeyRemote) Create(path string, body []byte) (bool, error) {
	return remote.store.Create(remote.ctx, path, body)
}

func (remote dictionarySyncWebDAVRekeyRemote) Mkcol(path string) error {
	return remote.store.Mkcol(remote.ctx, path)
}

func (remote dictionarySyncWebDAVKeyringRemote) List(path string) ([]string, error) {
	return remote.store.List(remote.ctx, path)
}

func (remote dictionarySyncWebDAVKeyringRemote) Get(path string, limit int64) ([]byte, error) {
	return remote.store.Get(remote.ctx, path, limit)
}

func (remote dictionarySyncWebDAVKeyringRemote) Create(path string, body []byte) (bool, error) {
	return remote.store.Create(remote.ctx, path, body)
}

func dictionarySyncWriteKeyringCache(directory string, data []byte) error {
	if len(data) == 0 {
		return nil
	}
	return dictionarysync.WriteCachedKeyring(directory, data)
}

func cachedCurrentDevice(cache dictionarysync.CachedKeyring, deviceID string) (dictionarysync.CachedDevice, bool) {
	for _, device := range cache.Devices {
		if device.DeviceID == deviceID {
			return device, true
		}
	}
	return dictionarysync.CachedDevice{}, false
}

func dictionarySyncKeyringErrorCode(err error) string {
	switch {
	case errors.Is(err, dictionarysync.ErrKeyringNotFound):
		return "not_found"
	case errors.Is(err, dictionarysync.ErrKeyringConflict):
		return "clipboard_key_conflict"
	case errors.Is(err, dictionarysync.ErrKeyringPending):
		return "clipboard_device_pending"
	default:
		return dictionarysync.ErrorUnavailable
	}
}

func dictionarySyncEnsureIdentity(r *Request, d *Deps, request dictionarySyncBoundaryRequest) ([]byte, bool) {
	if !dictionarySyncKeystoreMissingOrInvalid(request) {
		return nil, false
	}
	if request.CreateIdentity != nil && !*request.CreateIdentity {
		return nil, false
	}
	if d == nil || d.Network == nil {
		return Err(dictionarysync.ErrorUnavailable, nil), true
	}
	lock := dictionarySyncDeviceRefreshLock(request.AccountDirectory)
	if lock == nil {
		return Err(dictionarysync.ErrorUnavailable, nil), true
	}
	defer lock.Release()
	if !dictionarySyncKeystoreMissingOrInvalid(request) {
		return nil, false
	}
	if err := dictionarySyncInitializeIdentity(r, d, request); err != nil {
		return Err(err.Error(), nil), true
	}
	return nil, false
}
