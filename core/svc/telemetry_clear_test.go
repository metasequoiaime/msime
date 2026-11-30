package svc

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"msime/core/prefs"
	"msime/core/prefs/authority"
)

func telemetryClearRequestJSON(t *testing.T, directory string, extra map[string]string) []byte {
	t.Helper()
	request := map[string]string{"directory": directory}
	for key, value := range extra {
		request[key] = value
	}
	data, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func telemetryClearQueue(t *testing.T, directory string) string {
	t.Helper()
	path := filepath.Join(directory, "telemetry.json")
	if err := os.WriteFile(path, []byte(`[synthetic]`), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTelemetryClearUsesGoForDisabledPreferences(t *testing.T) {
	telemetryDirectory := t.TempDir()
	preferencesDirectory := t.TempDir()
	preferences := prefs.DefaultPreferences()
	preferences.UsageReporting = false
	if _, err := prefs.NewPreferencesStore(preferencesDirectory).Save(0, preferences); err != nil {
		t.Fatal(err)
	}
	queue := telemetryClearQueue(t, telemetryDirectory)

	raw := telemetryClear(&Request{
		Ctx:    context.Background(),
		Method: "telemetry_clear",
		Params: telemetryClearRequestJSON(t, telemetryDirectory, map[string]string{"preferences_directory": preferencesDirectory}),
	})
	if string(raw) != `{"ok":true,"value":true}` {
		t.Fatalf("response=%s", raw)
	}
	if _, err := os.Stat(queue); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("queue still exists, err=%v", err)
	}
}

func TestTelemetryClearKeepsQueueForEnabledAuthority(t *testing.T) {
	telemetryDirectory := t.TempDir()
	sourceDirectory := t.TempDir()
	authorityDirectory := t.TempDir()
	source := prefs.NewPreferencesStore(sourceDirectory)
	if _, err := authority.New(authorityDirectory).PublishFrom(source, true, "synthetic-policy"); err != nil {
		t.Fatal(err)
	}
	queue := telemetryClearQueue(t, telemetryDirectory)

	raw := telemetryClear(&Request{
		Ctx:    context.Background(),
		Method: "telemetry_clear",
		Params: telemetryClearRequestJSON(t, telemetryDirectory, map[string]string{"authority_directory": authorityDirectory}),
	})
	if string(raw) != `{"ok":true,"value":false}` {
		t.Fatalf("response=%s", raw)
	}
	if _, err := os.Stat(queue); err != nil {
		t.Fatalf("queue was removed, err=%v", err)
	}
}

func TestTelemetryClearRejectsSuspendedAuthorityAndMixedSources(t *testing.T) {
	sourceDirectory := t.TempDir()
	authorityDirectory := t.TempDir()
	source := prefs.NewPreferencesStore(sourceDirectory)
	if _, err := authority.New(authorityDirectory).PublishFrom(source, true, "synthetic-policy"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source.Path(), []byte(`{`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := authority.New(authorityDirectory).PublishFrom(source, true, "synthetic-policy"); err != nil {
		t.Fatal(err)
	}

	raw := telemetryClear(&Request{
		Ctx:    context.Background(),
		Method: "telemetry_clear",
		Params: telemetryClearRequestJSON(t, t.TempDir(), map[string]string{"authority_directory": authorityDirectory}),
	})
	if !strings.Contains(string(raw), `"error":"reporting authority is suspended"`) {
		t.Fatalf("suspended response=%s", raw)
	}

	raw = telemetryClear(&Request{
		Ctx:    context.Background(),
		Method: "telemetry_clear",
		Params: telemetryClearRequestJSON(t, t.TempDir(), map[string]string{
			"authority_directory":   authorityDirectory,
			"preferences_directory": sourceDirectory,
		}),
	})
	if string(raw) != `{"error":"exactly one consent source is required","ok":false}` {
		t.Fatalf("mixed response=%s", raw)
	}
}
