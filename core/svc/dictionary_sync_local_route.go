package svc

import (
	"strings"

	"msime/core/base/serde"
	dictionarysync "msime/core/dictionary/sync"
)

func dictionarySyncLocalRun(r *Request, d *Deps, request dictionarySyncBoundaryRequest, action dictionarySyncRunAction) ([]byte, bool) {
	if action.Trigger != "local_change" || !dictionarySyncOptionsConfigured(request) || d.PersonalDictionaryEngine == nil {
		return nil, false
	}
	var options dictionaryHostOptions
	if serde.Parse(request.HostOptions, &options) != nil {
		return nil, false
	}
	configURL := strings.TrimRight(options.Preferences.DictionarySyncWebDav.URL, "/")
	space := dictionarysync.ConfigSpaceID(configURL, options.Preferences.DictionarySyncWebDav.Username)
	stored, err := dictionarysync.ReadStoredState(request.AccountDirectory)
	if err != nil || stored.Relay != configURL || stored.Space != space {
		return nil, false
	}
	file, err := dictionarysync.LoadStateFile(stored.State)
	if err != nil {
		return nil, false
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

func dictionarySyncLocalErrorCode(err error) string {
	if err == dictionarysync.LocalErrorBusy {
		return dictionarysync.ErrorUnavailable
	}
	return dictionarysync.ErrorUnavailable
}
