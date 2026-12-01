package sync

import "testing"

func TestErrorCodesAndAttentionClassification(t *testing.T) {
	for _, code := range []string{ErrorUnauthorized, ErrorRollback, ErrorUnsupported, ErrorCorrupt} {
		if !IsAttentionError(code) {
			t.Fatalf("attention error not classified: %q", code)
		}
	}
	for _, code := range []string{ErrorUnavailable, ErrorRateLimited, ErrorTooLarge, ErrorStorage, ErrorNotConfigured, ErrorInvalid} {
		if IsAttentionError(code) {
			t.Fatalf("non-attention error misclassified: %q", code)
		}
	}
}
