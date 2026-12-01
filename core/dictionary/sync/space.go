package sync

import (
	"crypto/sha256"
	"encoding/hex"
)

// ConfigSpaceID 根据规范化后的 WebDAV URL 和用户名生成配置空间标识。
func ConfigSpaceID(url, username string) string {
	digest := sha256.New()
	digest.Write([]byte("webdav\x00"))
	digest.Write([]byte(url))
	digest.Write([]byte("\x00"))
	digest.Write([]byte(username))
	return hex.EncodeToString(digest.Sum(nil)[:16])
}
