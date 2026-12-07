package msimeengine

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
)

var errE2EUnknownDomain = errors.New("engine: unknown E2E domain")

const (
	e2eVersionPrefix   = "v1"
	clipboardKeyIDInfo = "msime-clipboard-v1-key-id"
	learningKeyIDInfo  = "msime-learning-v1-key-id"
)

// E2EHasIdentity 校验不透明 E2E 密钥串，不需要加载 Engine 动态库。
func E2EHasIdentity(domain, value string) (bool, error) {
	_, valid, err := validE2EIdentity(domain, value)
	return valid, err
}

// E2EOtherIdentity 返回不能被 value 覆盖的原存储身份，nil 表示可以保存。
func E2EOtherIdentity(domain string, stored *string, value string) (*string, error) {
	if stored == nil {
		if _, _, err := validE2EIdentity(domain, value); err != nil {
			return nil, err
		}
		return nil, nil
	}
	_, storedValid, err := validE2EIdentity(domain, *stored)
	if err != nil {
		return nil, err
	}
	if !storedValid {
		return nil, nil
	}
	same, err := sameE2EIdentity(domain, *stored, value)
	if err != nil {
		return nil, err
	}
	if same {
		return nil, nil
	}
	return stored, nil
}

func validE2EIdentity(domain, value string) ([]byte, bool, error) {
	switch domain {
	case "clipboard":
		return parseClipboardIdentity(value)
	case "learning":
		return parseLearningIdentity(value)
	default:
		return nil, false, errE2EUnknownDomain
	}
}

func parseClipboardIdentity(value string) ([]byte, bool, error) {
	parts := strings.Split(value, ".")
	if len(parts) != 2 && len(parts) != 4 || parts[0] != e2eVersionPrefix {
		return nil, false, nil
	}
	secret, ok := decodeE2EBytes(parts[1], 32)
	if !ok {
		return nil, false, nil
	}
	if len(parts) == 4 {
		if !isLowerHex(parts[2], 32) {
			return nil, false, nil
		}
		key, ok := decodeE2EBytes(parts[3], 32)
		if !ok || !hmac.Equal([]byte(parts[2]), []byte(deriveClipboardKeyID(key))) {
			return nil, false, nil
		}
	}
	return secret, true, nil
}

func parseLearningIdentity(value string) ([]byte, bool, error) {
	parts := strings.Split(value, ".")
	if len(parts) != 2 && len(parts) != 6 || parts[0] != e2eVersionPrefix {
		return nil, false, nil
	}
	secret, ok := decodeE2EBytes(parts[1], 32)
	if !ok || len(parts) == 2 {
		return secret, ok, nil
	}
	if !isLowerHex(parts[2], 32) || !isLearningState(parts[5]) {
		return nil, false, nil
	}
	if parts[3] == "-" {
		if parts[5] != "rejected" && parts[5] != "rotated" {
			return nil, false, nil
		}
	} else {
		if parts[5] == "rejected" || parts[5] == "rotated" {
			return nil, false, nil
		}
		key, valid := decodeE2EBytes(parts[3], 32)
		if !valid || !hmac.Equal([]byte(parts[2]), []byte(deriveLearningKeyID(key))) {
			return nil, false, nil
		}
	}
	if _, ok := decodeE2EBytes(parts[4], 32); !ok {
		return nil, false, nil
	}
	return secret, true, nil
}

func decodeE2EBytes(value string, size int) ([]byte, bool) {
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	return decoded, err == nil && len(decoded) == size
}

func deriveClipboardKeyID(key []byte) string {
	return deriveE2EKeyID(key, clipboardKeyIDInfo)
}

func deriveLearningKeyID(key []byte) string {
	return deriveE2EKeyID(key, learningKeyIDInfo)
}

func deriveE2EKeyID(key []byte, info string) string {
	extract := hmac.New(sha256.New, make([]byte, sha256.Size))
	_, _ = extract.Write(key)
	prk := extract.Sum(nil)
	expand := hmac.New(sha256.New, prk)
	_, _ = expand.Write([]byte(info))
	_, _ = expand.Write([]byte{1})
	return hex.EncodeToString(expand.Sum(nil)[:16])
}

func isLearningState(value string) bool {
	switch value {
	case "confirmed", "unconfirmed", "rejected", "rotated":
		return true
	default:
		return false
	}
}

func isLowerHex(value string, length int) bool {
	if len(value) != length {
		return false
	}
	for _, char := range value {
		if !(char >= '0' && char <= '9' || char >= 'a' && char <= 'f') {
			return false
		}
	}
	return true
}

func sameE2EIdentity(domain, left, right string) (bool, error) {
	leftSecret, leftValid, err := validE2EIdentity(domain, left)
	if err != nil {
		return false, err
	}
	rightSecret, rightValid, err := validE2EIdentity(domain, right)
	if err != nil {
		return false, err
	}
	return leftValid && rightValid && hmac.Equal(leftSecret, rightSecret), nil
}
