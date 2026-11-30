package svc

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"msime/core/prefs"
	"msime/core/telemetry"
)

func TestTelemetryRecordDiagnosedCrashUsesGoWithoutRust(t *testing.T) {
	directory := t.TempDir()
	started, err := telemetry.Begin(telemetry.BeginRequest{Directory: directory, Platform: "linux", Version: "1.2.3", Component: "input", Enabled: true}, time.Unix(1_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	request, err := json.Marshal(map[string]any{
		"directory": directory,
		"message":   "synthetic diagnostic",
		"stack":     "module.so+0x12",
		"pid":       os.Getpid(),
	})
	if err != nil {
		t.Fatal(err)
	}
	raw := telemetryRecordCrash(&Request{Ctx: context.Background(), Method: "telemetry_record_crash", Params: request}, &Deps{})
	if string(raw) != `{"ok":true,"value":true}` {
		t.Fatalf("response=%s", raw)
	}
	if _, err := os.Stat(filepath.Join(directory, "telemetry-crashes", started.SessionID+".crash")); err != nil {
		t.Fatalf("session crash record = %v", err)
	}
}

func TestTelemetryRecordDiagnosedCrashChecksPreferencesConsentInGo(t *testing.T) {
	preferencesDirectory := t.TempDir()
	preferences := prefs.NewPreferencesStore(preferencesDirectory)
	consent, err := preferences.UsageReportingConsent()
	if err != nil || consent == nil {
		t.Fatalf("consent=%+v, err=%v", consent, err)
	}
	telemetryDirectory := t.TempDir()
	started, err := telemetry.Begin(telemetry.BeginRequest{Directory: telemetryDirectory, Platform: "linux", Version: "1.2.3", Component: "input", Enabled: true, ConsentEpoch: consent.Epoch.String()}, time.Unix(1_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	now := uint64(time.Now().UnixMilli())
	request, err := json.Marshal(map[string]any{
		"directory":                telemetryDirectory,
		"message":                  "synthetic diagnostic",
		"outside_session":          true,
		"diagnostic_id":            "synthetic-diagnostic",
		"consent_epoch":            consent.Epoch.String(),
		"preferences_directory":    preferencesDirectory,
		"crash_record_header":      started.CrashRecordHeader,
		"diagnostic_begin_unix_ms": consent.SinceUnixMS,
		"diagnostic_end_unix_ms":   now,
	})
	if err != nil {
		t.Fatal(err)
	}
	raw := telemetryRecordCrash(&Request{Ctx: context.Background(), Method: "telemetry_record_crash", Params: request}, &Deps{})
	if string(raw) != `{"ok":true,"value":true}` {
		t.Fatalf("response=%s", raw)
	}
}
