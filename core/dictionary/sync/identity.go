package sync

import (
	"crypto/ecdh"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"
)

type Identity struct {
	DeviceID string
	Code     string
	Approved bool
}

// ValidKeystore 校验词库同步共用的 v1 密钥串，不读取文件也不访问网络。
func ValidKeystore(value string) bool {
	parts := strings.Split(value, ".")
	if (len(parts) != 2 && len(parts) != 4) || parts[0] != "v1" {
		return false
	}
	secret, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || len(secret) != 32 {
		return false
	}
	if len(parts) == 2 {
		return true
	}
	if !ValidLowerHex(parts[2], 32) {
		return false
	}
	key, err := base64.RawURLEncoding.DecodeString(parts[3])
	if err != nil || len(key) != 32 {
		return false
	}
	extract := hmac.New(sha256.New, make([]byte, sha256.Size))
	_, _ = extract.Write(key)
	prk := extract.Sum(nil)
	expand := hmac.New(sha256.New, prk)
	_, _ = expand.Write([]byte("msime-clipboard-v1-key-id"))
	_, _ = expand.Write([]byte{1})
	derived := expand.Sum(nil)[:16]
	return hmac.Equal([]byte(parts[2]), []byte(hex.EncodeToString(derived)))
}

// IdentityFromKeystore 从密钥串派生设备编号、核对码和批准状态。
func IdentityFromKeystore(value string) (Identity, bool) {
	parts := strings.Split(value, ".")
	if (len(parts) != 2 && len(parts) != 4) || parts[0] != "v1" {
		return Identity{}, false
	}
	secret, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || len(secret) != 32 {
		return Identity{}, false
	}
	private, err := ecdh.X25519().NewPrivateKey(secret)
	if err != nil {
		return Identity{}, false
	}
	public := private.PublicKey().Bytes()
	digest := sha256.Sum256(public)
	codeDigest := sha256.Sum256(append([]byte("msime-clipboard-v1-code"), public...))
	codeNumber := binary.BigEndian.Uint64(codeDigest[:8]) % 10_000_000_000_000_000
	identity := Identity{
		DeviceID: hex.EncodeToString(digest[:16]),
		Code:     fmt.Sprintf("%04d %04d %04d %04d", codeNumber/1_000_000_000_000, codeNumber/100_000_000%10_000, codeNumber/10_000%10_000, codeNumber%10_000),
	}
	if len(parts) == 4 && ValidKeystore(value) {
		identity.Approved = true
	}
	return identity, true
}

// CodeFromPublicKey 从缓存里的 X25519 公钥派生设备核对码。
func CodeFromPublicKey(deviceID, value string) (string, bool) {
	public, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(public) != 32 {
		return "", false
	}
	digest := sha256.Sum256(public)
	if hex.EncodeToString(digest[:16]) != deviceID {
		return "", false
	}
	codeDigest := sha256.Sum256(append([]byte("msime-clipboard-v1-code"), public...))
	codeNumber := binary.BigEndian.Uint64(codeDigest[:8]) % 10_000_000_000_000_000
	return fmt.Sprintf("%04d %04d %04d %04d", codeNumber/1_000_000_000_000, codeNumber/100_000_000%10_000, codeNumber/10_000%10_000, codeNumber%10_000), true
}
