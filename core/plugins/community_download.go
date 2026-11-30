package plugins

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"

	"msime/core/base/serde"
)

type CommunityDownload struct {
	_        serde.Serde `serde:"CommunityPluginDownload,deny_unknown_fields"`
	ID       string      `serde:"id" json:"id"`
	Kind     Kind        `serde:"kind" json:"kind"`
	PluginID string      `serde:"plugin_id" json:"plugin_id"`
	Version  string      `serde:"version" json:"version"`
	Size     uint64      `serde:"size" json:"size"`
	SHA256   string      `serde:"sha256" json:"sha256"`
	Archive  string      `serde:"archive" json:"archive"`
}

// VerifyCommunityDownload 先匹配用户确认的包，再核对同一份归档的长度和摘要。
func VerifyCommunityDownload(download *CommunityDownload, kind Kind, id string) ([]byte, error) {
	if download.Kind != kind || download.PluginID != id || !download.Kind.ValidExternalID(download.PluginID) {
		return nil, &Error{Code: "plugin_community_mismatch"}
	}
	if len(download.Archive) > base64.StdEncoding.EncodedLen(MaxCommunityArchiveBytes) || download.Size > MaxCommunityArchiveBytes {
		return nil, &Error{Code: "plugin_community_too_large"}
	}
	// Go 的 base64 解码器会忽略 CR/LF，Rust STANDARD 则拒绝它们。
	if strings.ContainsAny(download.Archive, "\r\n") {
		return nil, &Error{Code: "plugin_community_checksum"}
	}
	archive, err := base64.StdEncoding.Strict().DecodeString(download.Archive)
	if err != nil {
		return nil, &Error{Code: "plugin_community_checksum"}
	}
	digest := sha256.Sum256(archive)
	if uint64(len(archive)) != download.Size || hex.EncodeToString(digest[:]) != download.SHA256 {
		return nil, &Error{Code: "plugin_community_checksum"}
	}
	return archive, nil
}

func CheckCommunityPackage(pack *Package, download *CommunityDownload) error {
	if pack.Kind != download.Kind || pack.ID != download.PluginID || pack.Summary["version"] != download.Version {
		return &Error{Code: "plugin_community_mismatch"}
	}
	return nil
}
