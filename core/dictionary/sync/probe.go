package sync

// ProbeErrorCode 将 WebDAV 探测层错误映射为同步入口错误码。
func ProbeErrorCode(code string) string {
	switch code {
	case "relay_not_configured":
		return ErrorNotConfigured
	case "invalid_cloud_clipboard":
		return ErrorInvalid
	case "relay_unauthorized":
		return ErrorUnauthorized
	case "webdav_unsupported":
		return ErrorUnsupported
	case "relay_storage":
		return ErrorStorage
	default:
		return ErrorUnavailable
	}
}
