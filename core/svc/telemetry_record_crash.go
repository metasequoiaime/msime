package svc

import (
	"errors"
	"strings"
	"time"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/prefs"
	"msime/core/prefs/authority"
	"msime/core/telemetry"
	"msime/core/wire"
)

const telemetryCrashRequestLimit = 256 * 1024

func init() { addArea("telemetry_record_crash", telemetryRecordCrashRegister) }

type telemetryRecordCrashRequest struct {
	_                    sjson.DenyUnknownFields
	Directory            string  `json:"directory"`
	Message              string  `json:"message"`
	Stack                string  `json:"stack,omitzero"`
	Session              *string `json:"session,omitzero"`
	PID                  *uint32 `json:"pid,omitzero"`
	OutsideSession       bool    `json:"outside_session,omitzero"`
	CrashRecordHeader    *string `json:"crash_record_header,omitzero"`
	DiagnosticID         *string `json:"diagnostic_id,omitzero"`
	DiagnosticCapture    *string `json:"diagnostic_capture,omitzero"`
	ConsentEpoch         *string `json:"consent_epoch,omitzero"`
	PreferencesDirectory *string `json:"preferences_directory,omitzero"`
	AuthorityDirectory   *string `json:"authority_directory,omitzero"`
	DiagnosticBeginMS    *uint64 `json:"diagnostic_begin_unix_ms,omitzero"`
	DiagnosticEndMS      *uint64 `json:"diagnostic_end_unix_ms,omitzero"`
}

func telemetryRecordCrashRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "telemetry_record_crash",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return telemetryRecordCrash(r, d) })
}

func telemetryRecordCrash(r *Request, _ *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > telemetryCrashRequestLimit {
		return Err("invalid request document", nil)
	}
	var request telemetryRecordCrashRequest
	if sjson.Unmarshal(r.Params, &request) != nil || !pathtrust.IsAbs(request.Directory) || request.PreferencesDirectory != nil && !pathtrust.IsAbs(*request.PreferencesDirectory) || request.AuthorityDirectory != nil && !pathtrust.IsAbs(*request.AuthorityDirectory) {
		return Err("invalid telemetry input", nil)
	}
	if request.ConsentEpoch != nil {
		return telemetryRecordCrashWithConsent(request)
	}
	if request.DiagnosticCapture != nil || request.PreferencesDirectory != nil || request.AuthorityDirectory != nil || request.DiagnosticBeginMS != nil || request.DiagnosticEndMS != nil {
		return Err("diagnostic consent fields require consent_epoch", nil)
	}
	header := ""
	if request.CrashRecordHeader != nil {
		header = *request.CrashRecordHeader
	}
	if request.PID != nil || request.OutsideSession || request.DiagnosticID != nil {
		if request.Session != nil || (request.PID != nil) == request.OutsideSession {
			return Err("session, pid and outside_session are exclusive", nil)
		}
		recorded, err := telemetry.RecordDiagnosedCrash(telemetry.DiagnosedCrashRequest{
			Directory: request.Directory, Message: request.Message, Stack: request.Stack,
			PID: request.PID, OutsideSession: request.OutsideSession,
			CrashRecordHeader: header, DiagnosticID: request.DiagnosticID,
		})
		if err != nil {
			return Err(err.Error(), nil)
		}
		return OK(recorded)
	}
	recorded, err := telemetry.RecordCrash(telemetry.CrashRequest{Directory: request.Directory, Message: request.Message, Stack: request.Stack, Session: request.Session, CrashRecordHeader: header})
	if err != nil {
		return Err(err.Error(), nil)
	}
	return OK(recorded)
}

func telemetryRecordCrashWithConsent(request telemetryRecordCrashRequest) []byte {
	if request.Session != nil || (request.PID != nil) == request.OutsideSession {
		return Err("consent_epoch requires a system diagnostic", nil)
	}
	if request.DiagnosticBeginMS == nil || request.DiagnosticEndMS == nil {
		return Err("diagnostic_begin_unix_ms is required", nil)
	}
	if (request.PreferencesDirectory == nil) == (request.AuthorityDirectory == nil) {
		return Err("exactly one consent source is required", nil)
	}
	var consent *prefs.UsageReportingConsent
	var suspended bool
	var sourceErr error
	if request.PreferencesDirectory != nil {
		store := prefs.NewPreferencesStore(*request.PreferencesDirectory)
		var callbackErr error
		sourceErr = store.WithUsageReportingConsent(func(enabled bool, current *prefs.UsageReportingConsent) {
			if enabled && current == nil {
				callbackErr = errors.New("reporting consent is not initialized")
				return
			}
			if enabled {
				copy := *current
				consent = &copy
			}
		})
		if callbackErr != nil {
			sourceErr = callbackErr
		}
	} else {
		sourceErr = authority.New(*request.AuthorityDirectory).WithCurrent(func(status authority.Authorization) {
			switch status.Kind {
			case authority.AuthorizationEnabled:
				copy := status.Consent
				consent = &copy
			case authority.AuthorizationSuspended:
				suspended = true
			}
		})
	}
	if sourceErr != nil {
		return Err(sourceErr.Error(), nil)
	}
	if suspended {
		return Err("reporting authority is suspended", nil)
	}
	if consent == nil || !strings.EqualFold(consent.Epoch.String(), *request.ConsentEpoch) {
		return OK(false)
	}
	now := time.Now().UnixMilli()
	if now < 0 || *request.DiagnosticBeginMS < consent.SinceUnixMS || *request.DiagnosticEndMS < *request.DiagnosticBeginMS || *request.DiagnosticEndMS > uint64(now) {
		return OK(false)
	}
	header := ""
	if request.CrashRecordHeader != nil {
		header = *request.CrashRecordHeader
	}
	if header == "" {
		return Err("system diagnostic requires crash_record_header", nil)
	}
	if request.DiagnosticCapture != nil {
		if request.PID != nil || !request.OutsideSession || request.DiagnosticID != nil {
			return Err("diagnostic_capture requires an exclusive capture identity", nil)
		}
		recorded, err := telemetry.RecordDiagnosedCapture(telemetry.DiagnosedCaptureRequest{
			Directory: request.Directory, Capture: *request.DiagnosticCapture,
			Message: request.Message, Stack: request.Stack,
			CrashRecordHeader: header, ConsentEpoch: consent.Epoch.String(),
		})
		if err != nil {
			return Err(err.Error(), nil)
		}
		return OK(recorded)
	}
	recorded, err := telemetry.RecordDiagnosedCrash(telemetry.DiagnosedCrashRequest{
		Directory: request.Directory, Message: request.Message, Stack: request.Stack,
		PID: request.PID, OutsideSession: request.OutsideSession,
		CrashRecordHeader: header, DiagnosticID: request.DiagnosticID,
		ConsentEpoch: consent.Epoch.String(),
	})
	if err != nil {
		return Err(err.Error(), nil)
	}
	return OK(recorded)
}
