package svc

import (
	"strings"
	"time"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/prefs"
	"msime/core/prefs/authority"
	"msime/core/telemetry"
	"msime/core/wire"
)

const telemetryBeginRequestLimit = 16 * 1024

func init() { addArea("telemetry_begin", telemetryBeginRegister) }

type telemetryBeginRequest struct {
	_                    sjson.DenyUnknownFields
	Directory            string  `json:"directory"`
	Platform             string  `json:"platform"`
	Version              string  `json:"version"`
	CaptureOnly          bool    `json:"capture_only,omitzero"`
	Component            string  `json:"component,omitzero"`
	Enabled              *bool   `json:"enabled,omitzero"`
	PreferencesDirectory *string `json:"preferences_directory,omitzero"`
	AuthorityDirectory   *string `json:"authority_directory,omitzero"`
	ConsentEpoch         *string `json:"consent_epoch,omitzero"`
}

func telemetryBeginRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "telemetry_begin",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return telemetryBegin(r, d) })
}

func telemetryBegin(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > telemetryBeginRequestLimit {
		return Err("invalid request document", nil)
	}
	var request telemetryBeginRequest
	if sjson.Unmarshal(r.Params, &request) != nil {
		return Err("invalid request document", nil)
	}
	if !pathtrust.IsAbs(request.Directory) || request.PreferencesDirectory != nil && !pathtrust.IsAbs(*request.PreferencesDirectory) || request.AuthorityDirectory != nil && !pathtrust.IsAbs(*request.AuthorityDirectory) {
		return Err("directory must be absolute", nil)
	}
	if request.AuthorityDirectory != nil {
		if request.ConsentEpoch == nil {
			return Err("authority_directory requires consent_epoch", nil)
		}
		if request.Enabled != nil {
			return Err("consent_epoch cannot be combined with enabled", nil)
		}
		return telemetryBeginWithAuthority(r, request)
	}
	if request.ConsentEpoch != nil && request.Enabled != nil {
		return Err("consent_epoch cannot be combined with enabled", nil)
	}
	enabled := false
	if request.Enabled != nil {
		enabled = *request.Enabled
	} else if request.PreferencesDirectory != nil {
		store := prefs.NewPreferencesStore(*request.PreferencesDirectory)
		consent, err := store.UsageReportingConsent()
		if err != nil {
			return Err(err.Error(), nil)
		}
		if consent == nil {
			if err := telemetry.Clear(request.Directory); err != nil {
				return Err(err.Error(), nil)
			}
			return OK(map[string]any{"enabled": false})
		}
		enabled = true
		epoch := consent.Epoch.String()
		request.ConsentEpoch = &epoch
	} else {
		return Err("enabled or preferences_directory is required", nil)
	}
	component := request.Component
	if component == "" {
		component = "input"
	}
	result, err := telemetry.Begin(telemetry.BeginRequest{
		Directory: request.Directory, Platform: request.Platform, Version: request.Version,
		Component: component, CaptureOnly: request.CaptureOnly, Enabled: enabled,
		ConsentEpoch: stringValue(request.ConsentEpoch),
	}, time.Now())
	if err != nil {
		return Err(err.Error(), nil)
	}
	return OK(result)
}

func telemetryBeginWithAuthority(r *Request, request telemetryBeginRequest) []byte {
	var result telemetry.BeginResult
	var beginErr error
	var enabled bool
	var suspended bool
	err := authority.New(*request.AuthorityDirectory).WithCurrent(func(status authority.Authorization) {
		switch status.Kind {
		case authority.AuthorizationEnabled:
			canonicalEpoch := status.Consent.Epoch.String()
			if !strings.EqualFold(canonicalEpoch, *request.ConsentEpoch) {
				return
			}
			component := request.Component
			if component == "" {
				component = "input"
			}
			result, beginErr = telemetry.Begin(telemetry.BeginRequest{
				Directory: request.Directory, Platform: request.Platform, Version: request.Version,
				Component: component, CaptureOnly: request.CaptureOnly, Enabled: true,
				ConsentEpoch: canonicalEpoch,
			}, time.Now())
			enabled = beginErr == nil
		case authority.AuthorizationSuspended:
			suspended = true
		}
	})
	if err != nil {
		return Err(err.Error(), nil)
	}
	if suspended {
		return Err("reporting authority is suspended", nil)
	}
	if beginErr != nil {
		return Err(beginErr.Error(), nil)
	}
	if !enabled {
		return OK(map[string]any{"enabled": false})
	}
	return OK(result)
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
