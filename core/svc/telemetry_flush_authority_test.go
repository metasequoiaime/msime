package svc

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

type telemetryFlushRustMustNotRun struct{}

func (telemetryFlushRustMustNotRun) Call(context.Context, string, []byte) ([]byte, error) {
	return []byte(`{"ok":true,"value":"rust"}`), nil
}

func TestTelemetryFlushUsesGoForAuthorityAndDoesNotCallRust(t *testing.T) {
	telemetryDirectory, authorityDirectory, _ := telemetryBeginAuthorityFixture(t, true)
	epoch := telemetryBeginAuthorityEpoch(t, authorityDirectory)
	request, err := json.Marshal(map[string]any{
		"directory":           telemetryDirectory,
		"platform":            "linux",
		"version":             "1.2.3",
		"authority_directory": authorityDirectory,
		"consent_epoch":       epoch,
	})
	if err != nil {
		t.Fatal(err)
	}
	raw := telemetryFlush(&Request{Ctx: context.Background(), Method: "telemetry_flush", Params: request}, &Deps{Rust: telemetryFlushRustMustNotRun{}})
	if !strings.Contains(string(raw), `"error":"telemetry storage is unavailable"`) || strings.Contains(string(raw), `"rust"`) {
		t.Fatalf("response=%s", raw)
	}
}

func TestTelemetryFlushAuthorityRequiresConsentEpoch(t *testing.T) {
	telemetryDirectory, authorityDirectory, _ := telemetryBeginAuthorityFixture(t, true)
	request, err := json.Marshal(map[string]any{
		"directory":           telemetryDirectory,
		"platform":            "linux",
		"version":             "1.2.3",
		"authority_directory": authorityDirectory,
	})
	if err != nil {
		t.Fatal(err)
	}
	raw := telemetryFlush(&Request{Ctx: context.Background(), Method: "telemetry_flush", Params: request}, &Deps{Rust: telemetryFlushRustMustNotRun{}})
	if string(raw) != `{"error":"authority_directory requires consent_epoch","ok":false}` {
		t.Fatalf("response=%s", raw)
	}
}
