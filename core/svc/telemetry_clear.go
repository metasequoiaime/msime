package svc

import (
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/prefs"
	"msime/core/prefs/authority"
	"msime/core/telemetry"
	"msime/core/wire"
)

const telemetryClearRequestLimit = 1 << 20

func init() { addArea("telemetry_clear", telemetryClearRegister) }

type telemetryClearRequest struct {
	_                    sjson.DenyUnknownFields
	Directory            string  `json:"directory"`
	PreferencesDirectory *string `json:"preferences_directory,omitzero"`
	AuthorityDirectory   *string `json:"authority_directory,omitzero"`
}

func telemetryClearRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "telemetry_clear",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, telemetryClear)
}

func telemetryClear(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > telemetryClearRequestLimit {
		return Err("invalid telemetry input", nil)
	}
	var request telemetryClearRequest
	if sjson.Unmarshal(r.Params, &request) != nil || !pathtrust.IsAbs(request.Directory) {
		return Err("invalid telemetry input", nil)
	}
	if request.PreferencesDirectory != nil && request.AuthorityDirectory != nil {
		return Err("exactly one consent source is required", nil)
	}
	if request.PreferencesDirectory != nil {
		if !pathtrust.IsAbs(*request.PreferencesDirectory) {
			return Err("directory must be absolute", nil)
		}
		return telemetryClearWithPreferences(request.Directory, *request.PreferencesDirectory)
	}
	if request.AuthorityDirectory != nil {
		if !pathtrust.IsAbs(*request.AuthorityDirectory) {
			return Err("directory must be absolute", nil)
		}
		return telemetryClearWithAuthority(request.Directory, *request.AuthorityDirectory)
	}
	if err := telemetry.Clear(request.Directory); err != nil {
		return Err(err.Error(), nil)
	}
	return OK(true)
}

func telemetryClearWithPreferences(directory, preferencesDirectory string) []byte {
	var cleared bool
	var clearErr error
	err := prefs.NewPreferencesStore(preferencesDirectory).WithUsageReportingConsent(func(enabled bool, _ *prefs.UsageReportingConsent) {
		if enabled {
			return
		}
		clearErr = telemetry.Clear(directory)
		cleared = clearErr == nil
	})
	if err != nil {
		return Err(err.Error(), nil)
	}
	if clearErr != nil {
		return Err(clearErr.Error(), nil)
	}
	return OK(cleared)
}

func telemetryClearWithAuthority(directory, authorityDirectory string) []byte {
	var cleared bool
	var clearErr error
	var suspended bool
	err := authority.New(authorityDirectory).WithCurrent(func(status authority.Authorization) {
		switch status.Kind {
		case authority.AuthorizationEnabled:
			return
		case authority.AuthorizationSuspended:
			suspended = true
		default:
			clearErr = telemetry.Clear(directory)
			cleared = clearErr == nil
		}
	})
	if err != nil {
		return Err(err.Error(), nil)
	}
	if suspended {
		return Err("reporting authority is suspended", nil)
	}
	if clearErr != nil {
		return Err(clearErr.Error(), nil)
	}
	return OK(cleared)
}
