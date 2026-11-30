package svc

import (
	"strings"
	"time"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/netx"
	"msime/core/prefs"
	"msime/core/prefs/authority"
	"msime/core/telemetry"
	"msime/core/wire"
)

const telemetryFlushRequestLimit = 16 * 1024

func init() { addArea("telemetry_flush", telemetryFlushRegister) }

type telemetryFlushRequest struct {
	_                    sjson.DenyUnknownFields
	Directory            string  `json:"directory"`
	Platform             string  `json:"platform"`
	Version              string  `json:"version"`
	Component            string  `json:"component,omitzero"`
	Enabled              *bool   `json:"enabled,omitzero"`
	PreferencesDirectory *string `json:"preferences_directory,omitzero"`
	AuthorityDirectory   *string `json:"authority_directory,omitzero"`
	ConsentEpoch         *string `json:"consent_epoch,omitzero"`
}

func telemetryFlushRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "telemetry_flush",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return telemetryFlush(r, d) })
}

func telemetryFlush(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > telemetryFlushRequestLimit {
		return Err("invalid request document", nil)
	}
	var request telemetryFlushRequest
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
		return telemetryFlushWithAuthority(r, request, d.Network)
	}
	if request.ConsentEpoch != nil && request.Enabled != nil {
		return Err("consent_epoch cannot be combined with enabled", nil)
	}
	enabled := false
	var epoch string
	if request.Enabled != nil {
		enabled = *request.Enabled
	} else if request.PreferencesDirectory != nil {
		consent, err := prefs.NewPreferencesStore(*request.PreferencesDirectory).UsageReportingConsent()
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
		epoch = consent.Epoch.String()
	} else {
		return Err("enabled or preferences_directory is required", nil)
	}
	if request.ConsentEpoch != nil {
		epoch = *request.ConsentEpoch
	}
	component := request.Component
	if component == "" {
		component = "input"
	}
	result, err := telemetry.Flush(r.Ctx, telemetry.BeginRequest{Directory: request.Directory, Platform: request.Platform, Version: request.Version, Component: component, Enabled: enabled, ConsentEpoch: epoch}, d.Network, time.Now())
	if err != nil {
		return Err(err.Error(), nil)
	}
	return OK(result)
}

func telemetryFlushWithAuthority(r *Request, request telemetryFlushRequest, network *netx.Service) []byte {
	authorityDirectory := *request.AuthorityDirectory
	epoch := *request.ConsentEpoch
	var enabled bool
	var suspended bool
	canonicalEpoch := ""
	err := authority.New(authorityDirectory).WithCurrent(func(status authority.Authorization) {
		switch status.Kind {
		case authority.AuthorizationEnabled:
			canonicalEpoch = status.Consent.Epoch.String()
			enabled = strings.EqualFold(canonicalEpoch, epoch)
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
	if !enabled {
		return OK(map[string]any{"enabled": false})
	}
	component := request.Component
	if component == "" {
		component = "input"
	}
	result, err := telemetry.Flush(r.Ctx, telemetry.BeginRequest{
		Directory: request.Directory, Platform: request.Platform, Version: request.Version,
		Component: component, Enabled: true, ConsentEpoch: canonicalEpoch,
		BeforeSend: func() bool {
			allowed := false
			_ = authority.New(authorityDirectory).WithCurrent(func(status authority.Authorization) {
				allowed = status.Kind == authority.AuthorizationEnabled && status.Consent.Epoch.String() == canonicalEpoch
			})
			return allowed
		},
	}, network, time.Now())
	if err != nil {
		return Err(err.Error(), nil)
	}
	return OK(result)
}
