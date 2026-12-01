package sync

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"

	"golang.org/x/crypto/chacha20poly1305"
	"golang.org/x/crypto/hkdf"
	"msime/core/base/sjson"
)

const (
	dataKeyBytes   = 32
	nonceBytes     = chacha20poly1305.NonceSizeX
	keyInfo        = "msime-dictionary-v1-key"
	eventInfo      = "msime-dictionary-v1-event"
	checkpointInfo = "msime-dictionary-v1-checkpoint"
)

type CryptoPurpose uint8

const (
	CryptoEvent CryptoPurpose = iota
	CryptoCheckpoint
)

type DataKey struct {
	KeyID      string
	event      [dataKeyBytes]byte
	checkpoint [dataKeyBytes]byte
}

// ParseStoredDataKey 解析状态文件中保存的派生事件和检查点子密钥。
func ParseStoredDataKey(data []byte) (DataKey, bool) {
	var raw struct {
		_sjson     sjson.DenyUnknownFields
		KeyID      string `json:"key_id"`
		Event      string `json:"event"`
		Checkpoint string `json:"checkpoint"`
	}
	if sjson.Unmarshal(data, &raw) != nil || !ValidLowerHex(raw.KeyID, 32) || !ValidLowerHex(raw.Event, 64) || !ValidLowerHex(raw.Checkpoint, 64) {
		return DataKey{}, false
	}
	event, err := hex.DecodeString(raw.Event)
	if err != nil || len(event) != dataKeyBytes {
		return DataKey{}, false
	}
	checkpoint, err := hex.DecodeString(raw.Checkpoint)
	if err != nil || len(checkpoint) != dataKeyBytes {
		return DataKey{}, false
	}
	var key DataKey
	key.KeyID = raw.KeyID
	copy(key.event[:], event)
	copy(key.checkpoint[:], checkpoint)
	return key, true
}

func (key DataKey) MarshalJSON() ([]byte, error) {
	return sjson.Marshal(struct {
		KeyID      string `json:"key_id"`
		Event      string `json:"event"`
		Checkpoint string `json:"checkpoint"`
	}{key.KeyID, hex.EncodeToString(key.event[:]), hex.EncodeToString(key.checkpoint[:])})
}

var _ json.Marshaler = DataKey{}

func NewDataKey(keyID string, material [dataKeyBytes]byte) (DataKey, bool) {
	if !ValidLowerHex(keyID, 32) {
		return DataKey{}, false
	}
	return DataKey{KeyID: keyID, event: deriveKey(material, eventInfo), checkpoint: deriveKey(material, checkpointInfo)}, true
}

// DataKeyFromKeystore 派生词库同步使用的两把子密钥，不暴露密钥串原始材料。
func DataKeyFromKeystore(value string) (DataKey, bool) {
	if !ValidKeystore(value) {
		return DataKey{}, false
	}
	parts := splitKeystore(value)
	if len(parts) != 4 {
		return DataKey{}, false
	}
	materialBytes, err := base64.RawURLEncoding.DecodeString(parts[3])
	if err != nil || len(materialBytes) != dataKeyBytes {
		return DataKey{}, false
	}
	var material [dataKeyBytes]byte
	copy(material[:], materialBytes)
	return NewDataKey(parts[2], deriveKey(material, keyInfo))
}

func deriveKey(material [dataKeyBytes]byte, info string) [dataKeyBytes]byte {
	var output [dataKeyBytes]byte
	reader := hkdf.New(sha256.New, material[:], nil, []byte(info))
	_, _ = reader.Read(output[:])
	return output
}

func (key DataKey) Seal(purpose CryptoPurpose, plaintext, aad, nonce []byte) (string, error) {
	if len(nonce) != nonceBytes {
		return "", errors.New("invalid dictionary sync nonce")
	}
	cipher, err := key.cipher(purpose)
	if err != nil {
		return "", err
	}
	sealed := cipher.Seal(nil, nonce, plaintext, aad)
	envelope := make([]byte, 0, nonceBytes+len(sealed))
	envelope = append(envelope, nonce...)
	envelope = append(envelope, sealed...)
	return "v1." + base64.RawURLEncoding.EncodeToString(envelope), nil
}

func (key DataKey) Open(purpose CryptoPurpose, boxed string, aad []byte) ([]byte, bool) {
	encoded, ok := stringsCutPrefix(boxed, "v1.")
	if !ok {
		return nil, false
	}
	envelope, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil || len(envelope) < nonceBytes+chacha20poly1305.Overhead {
		return nil, false
	}
	cipher, err := key.cipher(purpose)
	if err != nil {
		return nil, false
	}
	plaintext, err := cipher.Open(nil, envelope[:nonceBytes], envelope[nonceBytes:], aad)
	return plaintext, err == nil
}

func (key DataKey) cipher(purpose CryptoPurpose) (cipherAEAD, error) {
	material := key.event
	if purpose == CryptoCheckpoint {
		material = key.checkpoint
	} else if purpose != CryptoEvent {
		return nil, errors.New("invalid dictionary sync crypto purpose")
	}
	return chacha20poly1305.NewX(material[:])
}

type cipherAEAD interface {
	Seal(dst, nonce, plaintext, additionalData []byte) []byte
	Open(dst, nonce, ciphertext, additionalData []byte) ([]byte, error)
}

func splitKeystore(value string) []string {
	parts := make([]string, 0, 4)
	start := 0
	for index := 0; index <= len(value); index++ {
		if index == len(value) || value[index] == '.' {
			parts = append(parts, value[start:index])
			start = index + 1
		}
	}
	return parts
}

func stringsCutPrefix(value, prefix string) (string, bool) {
	if len(value) < len(prefix) || value[:len(prefix)] != prefix {
		return "", false
	}
	return value[len(prefix):], true
}

func dataKeyID(material [dataKeyBytes]byte) string {
	extract := hmac.New(sha256.New, make([]byte, sha256.Size))
	_, _ = extract.Write(material[:])
	prk := extract.Sum(nil)
	expand := hmac.New(sha256.New, prk)
	_, _ = expand.Write([]byte("msime-clipboard-v1-key-id"))
	_, _ = expand.Write([]byte{1})
	return hex.EncodeToString(expand.Sum(nil)[:16])
}
