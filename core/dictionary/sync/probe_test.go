package sync

import "testing"

func TestProbeErrorCodeMapsKnownErrors(t *testing.T) {
	cases := map[string]string{
		"relay_not_configured":    ErrorNotConfigured,
		"invalid_cloud_clipboard": ErrorInvalid,
		"relay_unauthorized":      ErrorUnauthorized,
		"webdav_unsupported":      ErrorUnsupported,
		"relay_storage":           ErrorStorage,
		"relay_unavailable":       ErrorUnavailable,
	}
	for input, want := range cases {
		if got := ProbeErrorCode(input); got != want {
			t.Fatalf("%q = %q, want %q", input, got, want)
		}
	}
}
