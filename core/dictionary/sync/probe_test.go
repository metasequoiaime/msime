package sync

import "testing"

func TestProbeErrorCodeMapsKnownErrors(t *testing.T) {
	cases := map[string]string{
		"relay_not_configured":    "dictionary_sync_not_configured",
		"invalid_cloud_clipboard": "invalid_dictionary_sync",
		"relay_unauthorized":      "dictionary_sync_unauthorized",
		"webdav_unsupported":      "dictionary_sync_unsupported",
		"relay_storage":           "dictionary_sync_storage",
		"relay_unavailable":       "dictionary_sync_unavailable",
	}
	for input, want := range cases {
		if got := ProbeErrorCode(input); got != want {
			t.Fatalf("%q = %q, want %q", input, got, want)
		}
	}
}
