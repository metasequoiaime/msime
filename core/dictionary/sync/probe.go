package sync

// ProbeErrorCode 将 WebDAV 探测层错误映射为同步入口错误码。
func ProbeErrorCode(code string) string {
	switch code {
	case "relay_not_configured":
		return "dictionary_sync_not_configured"
	case "invalid_cloud_clipboard":
		return "invalid_dictionary_sync"
	case "relay_unauthorized":
		return "dictionary_sync_unauthorized"
	case "webdav_unsupported":
		return "dictionary_sync_unsupported"
	case "relay_storage":
		return "dictionary_sync_storage"
	default:
		return "dictionary_sync_unavailable"
	}
}
