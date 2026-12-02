package sync

import "errors"

var ErrCheckpointInvalid = errors.New("invalid dictionary sync checkpoint")

const (
	ErrorUnavailable     = "dictionary_sync_unavailable"
	ErrorUnauthorized    = "dictionary_sync_unauthorized"
	ErrorRateLimited     = "dictionary_sync_rate_limited"
	ErrorTooLarge        = "dictionary_sync_too_large"
	ErrorRollback        = "dictionary_sync_rollback"
	ErrorUnsupported     = "dictionary_sync_unsupported"
	ErrorCorrupt         = "dictionary_sync_corrupt"
	ErrorStorage         = "dictionary_sync_storage"
	ErrorNotConfigured   = "dictionary_sync_not_configured"
	ErrorInvalid         = "invalid_dictionary_sync"
	ErrorIdentityMissing = "clipboard_identity_missing"
)

// IsAttentionError 返回需要用户处理、自动同步应放慢的错误类别。
func IsAttentionError(code string) bool {
	switch code {
	case ErrorUnauthorized, ErrorRollback, ErrorUnsupported, ErrorCorrupt:
		return true
	default:
		return false
	}
}
