package svc

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"msime/core/prefs"
	"msime/core/prefs/authority"
)

func telemetryBeginAuthorityFixture(t *testing.T, enabled bool) (string, string, string) {
	t.Helper()
	sourceDirectory := t.TempDir()
	authorityDirectory := t.TempDir()
	telemetryDirectory := t.TempDir()
	source := prefs.NewPreferencesStore(sourceDirectory)
	if !enabled {
		preferences := prefs.DefaultPreferences()
		preferences.UsageReporting = false
		if _, err := source.Save(0, preferences); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := authority.New(authorityDirectory).PublishFrom(source, enabled, "synthetic-policy"); err != nil {
		t.Fatal(err)
	}
	return telemetryDirectory, authorityDirectory, sourceDirectory
}

func telemetryBeginAuthorityEpoch(t *testing.T, directory string) string {
	t.Helper()
	var epoch string
	if err := authority.New(directory).WithCurrent(func(status authority.Authorization) {
		if status.Kind != authority.AuthorizationEnabled {
			t.Fatalf("authority status=%d", status.Kind)
		}
		epoch = status.Consent.Epoch.String()
	}); err != nil {
		t.Fatal(err)
	}
	return epoch
}

func TestTelemetryBeginUsesGoForEnabledAuthority(t *testing.T) {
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
	raw := telemetryBegin(&Request{Ctx: context.Background(), Method: "telemetry_begin", Params: request}, &Deps{})
	if !strings.Contains(string(raw), `{"ok":true,"value":{"enabled":true`) {
		t.Fatalf("response=%s", raw)
	}
}

func TestTelemetryBeginAuthorityMismatchReturnsDisabledWithoutRust(t *testing.T) {
	telemetryDirectory, authorityDirectory, _ := telemetryBeginAuthorityFixture(t, true)
	request, err := json.Marshal(map[string]any{
		"directory":           telemetryDirectory,
		"platform":            "linux",
		"version":             "1.2.3",
		"authority_directory": authorityDirectory,
		"consent_epoch":       "11111111-1111-4111-8111-111111111111",
	})
	if err != nil {
		t.Fatal(err)
	}
	raw := telemetryBegin(&Request{Ctx: context.Background(), Method: "telemetry_begin", Params: request}, &Deps{})
	if string(raw) != `{"ok":true,"value":{"enabled":false}}` {
		t.Fatalf("response=%s", raw)
	}
	if _, err := os.Stat(telemetryDirectory + "/telemetry.json"); !os.IsNotExist(err) {
		t.Fatalf("mismatched epoch changed queue, err=%v", err)
	}
}

func TestTelemetryBeginRejectsSuspendedAuthority(t *testing.T) {
	telemetryDirectory, authorityDirectory, sourceDirectory := telemetryBeginAuthorityFixture(t, true)
	source := prefs.NewPreferencesStore(sourceDirectory)
	if err := os.WriteFile(source.Path(), []byte(`{`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := authority.New(authorityDirectory).PublishFrom(source, true, "synthetic-policy"); err != nil {
		t.Fatal(err)
	}
	request := []byte(`{"directory":"` + telemetryDirectory + `","platform":"linux","version":"1.2.3","authority_directory":"` + authorityDirectory + `","consent_epoch":"11111111-1111-4111-8111-111111111111"}`)
	raw := telemetryBegin(&Request{Ctx: context.Background(), Method: "telemetry_begin", Params: request}, &Deps{})
	if !strings.Contains(string(raw), `"error":"reporting authority is suspended"`) {
		t.Fatalf("response=%s", raw)
	}
}
