package svc

import (
	"io"
	"strings"

	"msime/core/base/serde"
	"msime/core/base/storage"
	dictionarysync "msime/core/dictionary/sync"
)

func dictionarySyncLocalRun(r *Request, d *Deps, request dictionarySyncBoundaryRequest, action dictionarySyncRunAction) ([]byte, bool) {
	if action.Trigger != "local_change" || !dictionarySyncOptionsConfigured(request) {
		return nil, false
	}
	if d == nil || d.PersonalDictionaryEngine == nil {
		return Err(dictionarysync.ErrorUnavailable, nil), true
	}
	var options dictionaryHostOptions
	if serde.Parse(request.HostOptions, &options) != nil {
		return nil, false
	}
	configURL := strings.TrimRight(options.Preferences.DictionarySyncWebDav.URL, "/")
	space := dictionarysync.ConfigSpaceID(configURL, options.Preferences.DictionarySyncWebDav.Username)
	stored, err := dictionarysync.ReadStoredState(request.AccountDirectory)
	if err != nil {
		if initial, ok := dictionarySyncInitialState(request, configURL, space); ok {
			if err := dictionarysync.WriteStoredState(request.AccountDirectory, configURL, space, initial); err != nil {
				return Err(dictionarysync.ErrorStorage, nil), true
			}
			stored, err = dictionarysync.ReadStoredState(request.AccountDirectory)
		}
	}
	if err != nil || stored.Relay != configURL || stored.Space != space {
		return Err(dictionarysync.ErrorStorage, nil), true
	}
	file, err := dictionarysync.LoadStateFile(stored.State)
	if err != nil {
		initial, ok := dictionarySyncInitialState(request, configURL, space)
		if !ok || dictionarysync.WriteStoredState(request.AccountDirectory, configURL, space, initial) != nil {
			return Err(dictionarysync.ErrorStorage, nil), true
		}
		stored, err = dictionarysync.ReadStoredState(request.AccountDirectory)
		if err != nil || stored.Relay != configURL || stored.Space != space {
			return Err(dictionarysync.ErrorStorage, nil), true
		}
		file, err = dictionarysync.LoadStateFile(stored.State)
		if err != nil {
			return Err(dictionarysync.ErrorStorage, nil), true
		}
	}
	local := newDictionarySyncLocal(options, d.PersonalDictionaryEngine, d.AcquireMaintenanceLease)
	report, runErr := dictionarysync.RunLocal(&file.Capture, local, dictionarysync.LocalRunOptions{
		NowMS:            dictionarySyncNowMS(d),
		ConfirmDeletions: action.ConfirmDeletions,
		RestoreDeletions: action.RestoreDeletions,
	})
	if runErr != nil && !report.Deferred {
		return Err(dictionarySyncLocalErrorCode(runErr), nil), true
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
	if identity, registered := dictionarySyncLocalIdentity(request); registered {
		status["device_id"] = identity.DeviceID
		status["code"] = identity.Code
		status["approved"] = identity.Approved
	}
	return OK(map[string]any{
		"network":       false,
		"next_check_ms": min(dictionarysync.PushDebounceMS, dictionarysync.PullIntervalMS),
		"status":        status,
		"report": map[string]any{
			"captured": report.Captured, "received_events": 0, "applied": report.Applied,
			"deferred": report.Deferred, "published_ops": 0, "pending_key": false,
			"compacted": false, "rejoined": false,
		},
	}), true
}

func dictionarySyncInitialState(request dictionarySyncBoundaryRequest, relay, space string) ([]byte, bool) {
	private, err := storage.OpenPrivateDirectory(request.AccountDirectory)
	if err != nil {
		return nil, false
	}
	defer private.Close()
	file, err := private.OpenFile("cloud-clipboard-relay-keystore")
	if err != nil {
		return nil, false
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, dictionarysync.MaxKeystoreFileBytes+1))
	if err != nil || len(data) > dictionarysync.MaxKeystoreFileBytes {
		return nil, false
	}
	stored, err := dictionarysync.ParseStoredKeystore(data, relay, space)
	if err != nil {
		return nil, false
	}
	identity, ok := dictionarysync.IdentityFromKeystore(stored.Keystore)
	if !ok || !identity.Approved {
		return nil, false
	}
	key, ok := dictionarysync.DataKeyFromKeystore(stored.Keystore)
	if !ok {
		return nil, false
	}
	initial, err := dictionarysync.NewStateBytes(identity.DeviceID, key)
	return initial, err == nil
}

func dictionarySyncLocalErrorCode(err error) string {
	if err == dictionarysync.LocalErrorBusy {
		return dictionarysync.ErrorUnavailable
	}
	return dictionarysync.ErrorUnavailable
}
