package svc

import (
	"encoding/json"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/edition"
	"msime/core/prefs"
	"msime/core/prefs/authority"
	"msime/core/wire"
)

const telemetryConsentRequestLimit = 16 * 1024

func init() { addArea("telemetry_consent", telemetryConsentRegister) }

type telemetryConsentRequest struct {
	_                  sjson.DenyUnknownFields
	Directory          *string         `json:"directory"`
	Edition            *string         `json:"edition"`
	AuthorityDirectory *string         `json:"authority_directory"`
	Publication        json.RawMessage `json:"publication"`
}

type telemetryConsentPublication struct {
	_              sjson.DenyUnknownFields
	PolicyAllowed  *bool   `json:"policy_allowed"`
	PolicyIdentity *string `json:"policy_identity"`
}

func telemetryConsentRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "telemetry_consent",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return telemetryConsent(r, d) })
}

func telemetryConsent(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > telemetryConsentRequestLimit {
		return Err("invalid telemetry consent request", nil)
	}
	var request telemetryConsentRequest
	if sjson.Unmarshal(r.Params, &request) != nil {
		return Err("invalid telemetry consent request", nil)
	}
	if request.Directory != nil && (len(*request.Directory) > 16384 || !pathtrust.IsAbs(*request.Directory)) || request.AuthorityDirectory != nil && (len(*request.AuthorityDirectory) > 16384 || !pathtrust.IsAbs(*request.AuthorityDirectory)) {
		return Err("invalid telemetry consent request", nil)
	}
	if request.AuthorityDirectory != nil {
		if len(request.Publication) != 0 && string(request.Publication) != "null" {
			var publication telemetryConsentPublication
			if sjson.Unmarshal(request.Publication, &publication) != nil || publication.PolicyAllowed == nil || publication.PolicyIdentity == nil {
				return Err("invalid telemetry consent publication", nil)
			}
			var source *prefs.PreferencesStore
			if request.Directory != nil {
				if request.Edition != nil {
					selected := edition.ByID(*request.Edition)
					if selected == nil {
						return Err("unknown edition", nil)
					}
					source = prefs.NewPreferencesStoreForEdition(*request.Directory, selected)
				} else {
					source = prefs.NewPreferencesStore(*request.Directory)
				}
			} else if request.Edition != nil {
				return Err("directory is required", nil)
			}
			if source == nil {
				return Err("directory is required", nil)
			}
			value, err := authority.New(*request.AuthorityDirectory).PublishFrom(source, *publication.PolicyAllowed, *publication.PolicyIdentity)
			if err != nil {
				return Err(err.Error(), nil)
			}
			return OK(telemetryAuthorizationValue(value))
		}
		if request.Directory != nil || request.Edition != nil {
			return Err("authority reads cannot include a preferences directory or edition", nil)
		}
		var result authority.Authorization
		if err := authority.New(*request.AuthorityDirectory).WithCurrent(func(value authority.Authorization) { result = value }); err != nil {
			return Err(err.Error(), nil)
		}
		return OK(telemetryAuthorizationValue(result))
	}
	if len(request.Publication) != 0 && string(request.Publication) != "null" {
		return Err("publication requires authority_directory", nil)
	}
	if request.Directory == nil {
		return Err("directory is required", nil)
	}
	store := prefs.NewPreferencesStore(*request.Directory)
	if request.Edition != nil {
		selected := edition.ByID(*request.Edition)
		if selected == nil {
			return Err("unknown edition", nil)
		}
		store = prefs.NewPreferencesStoreForEdition(*request.Directory, selected)
	}
	consent, err := store.UsageReportingConsent()
	if err != nil {
		return Err(err.Error(), nil)
	}
	if consent == nil {
		return OK(map[string]any{"enabled": false})
	}
	return OK(map[string]any{"enabled": true, "epoch": consent.Epoch.String(), "since_unix_ms": consent.SinceUnixMS})
}

func telemetryAuthorizationValue(value authority.Authorization) map[string]any {
	switch value.Kind {
	case authority.AuthorizationEnabled:
		return map[string]any{"enabled": true, "epoch": value.Consent.Epoch.String(), "since_unix_ms": value.Consent.SinceUnixMS}
	case authority.AuthorizationSuspended:
		return map[string]any{"enabled": false, "suspended": true}
	default:
		return map[string]any{"enabled": false}
	}
}
