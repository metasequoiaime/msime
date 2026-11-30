package svc

import (
	"context"
	"strings"
	"testing"
)

func TestTelemetryConsentReadsDirectoryWithoutStartingHistory(t *testing.T) {
	raw := telemetryConsent(&Request{
		Ctx:    context.Background(),
		Method: "telemetry_consent",
		Params: []byte(`{"directory":"` + t.TempDir() + `"}`),
	}, &Deps{})
	if !strings.Contains(string(raw), `{"ok":true,"value":{"enabled":true,"epoch":"`) {
		t.Fatalf("response=%s", raw)
	}
}

func TestTelemetryConsentRejectsInvalidDirectoryAndEdition(t *testing.T) {
	for _, params := range []string{
		`{}`, `{"directory":"relative"}`, `{"directory":"/synthetic","edition":"unknown"}`,
	} {
		raw := telemetryConsent(&Request{Ctx: context.Background(), Method: "telemetry_consent", Params: []byte(params)}, &Deps{})
		if string(raw) == `{"ok":true,"value":{"enabled":false}}` {
			t.Fatalf("params=%s unexpectedly accepted", params)
		}
	}
}

func TestTelemetryConsentPublishesAuthorityInGo(t *testing.T) {
	source := t.TempDir()
	authorityDirectory := t.TempDir()
	raw := telemetryConsent(&Request{
		Ctx:    context.Background(),
		Method: "telemetry_consent",
		Params: []byte(`{"directory":"` + source + `","authority_directory":"` + authorityDirectory + `","publication":{"policy_allowed":true,"policy_identity":"synthetic-policy"}}`),
	}, &Deps{})
	if !strings.Contains(string(raw), `{"enabled":true,"epoch":"`) {
		t.Fatalf("publication response=%s", raw)
	}
	read := telemetryConsent(&Request{
		Ctx:    context.Background(),
		Method: "telemetry_consent",
		Params: []byte(`{"authority_directory":"` + authorityDirectory + `"}`),
	}, &Deps{})
	if !strings.Contains(string(read), `{"enabled":true,"epoch":"`) {
		t.Fatalf("authority read=%s", read)
	}
}

func TestTelemetryConsentRejectsPublicationWithoutAuthority(t *testing.T) {
	for _, params := range []string{
		`{"directory":"/synthetic","publication":{"policy_allowed":true,"policy_identity":"synthetic-policy"}}`,
		`{"publication":{"policy_allowed":true,"policy_identity":"synthetic-policy"}}`,
	} {
		raw := telemetryConsent(&Request{
			Ctx:    context.Background(),
			Method: "telemetry_consent",
			Params: []byte(params),
		}, &Deps{})
		if string(raw) != `{"error":"publication requires authority_directory","ok":false}` {
			t.Fatalf("params=%s response=%s", params, raw)
		}
	}
}
