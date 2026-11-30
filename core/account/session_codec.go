package account

import (
	"math"
	"strings"
	"uuid"

	"msime/core/base/serde"
	"msime/core/base/sjson"
)

type SessionFileLayout uint8

const (
	NativeLayout SessionFileLayout = iota
	AppleLayout
	appleReferenceUnixSeconds = 978307200.0
)

type nativeSessionWire struct {
	_               serde.Serde `serde:"SavedAccountSession"`
	Tokens          Tokens      `serde:"tokens"`
	ExpiresAtUnixMS uint64      `serde:"expires_at_unix_ms"`
	SessionID       any         `serde:"session_id,default"`
}

func encodeSession(layout SessionFileLayout, saved SavedSession) ([]byte, error) {
	var data []byte
	var err error
	switch layout {
	case NativeLayout:
		data, err = sjson.Marshal(saved)
	case AppleLayout:
		wire := struct {
			Tokens    Tokens     `json:"tokens"`
			ExpiresAt float64    `json:"expiresAt"`
			SessionID *uuid.UUID `json:"sessionID,omitempty"`
		}{saved.Tokens, float64(saved.ExpiresAtUnixMS)/1000.0 - appleReferenceUnixSeconds, saved.SessionID}
		data, err = sjson.Marshal(wire)
	default:
		return nil, Storage
	}
	if err != nil {
		return nil, Storage
	}
	return data, nil
}

// decodeSessionAt 先按 serde_json::Value 读取再选择布局；此边界的重复键保留最后一个，与 HTTP 响应直接解到结构体时拒绝重复字段的规则不同。
func decodeSessionAt(data []byte, nowUnixMS uint64) (SavedSession, error) {
	value, err := serde.ParseValue(data)
	if err != nil {
		return SavedSession{}, Storage
	}
	if object, ok := value.(map[string]any); ok {
		_, tokens := object["tokens"]
		_, access := object["access_token"]
		if !tokens && access {
			var flat struct {
				_            serde.Serde `serde:"HarmonyFlatSession"`
				AccessToken  string      `serde:"access_token"`
				RefreshToken string      `serde:"refresh_token"`
				TokenType    string      `serde:"token_type"`
				ExpiresAt    uint64      `serde:"expires_at"`
				User         User        `serde:"user"`
			}
			if parseStoredValue(value, &flat) != nil {
				return SavedSession{}, Storage
			}
			tokens := Tokens{AccessToken: flat.AccessToken, RefreshToken: flat.RefreshToken, TokenType: flat.TokenType, ExpiresIn: flatExpiresIn(flat.ExpiresAt, nowUnixMS), User: flat.User}
			return SavedSession{Tokens: tokens, ExpiresAtUnixMS: flat.ExpiresAt}, nil
		}
		if expires, apple := object["expiresAt"]; apple {
			var wire struct {
				_         serde.Serde `serde:"AppleSavedSession"`
				Tokens    Tokens      `serde:"tokens"`
				SessionID any         `serde:"sessionID,default"`
			}
			// 从已解析的 Value 直接取 f64，不能把浮点数重新序列化、再解析一次改变舍入结果。
			timestamp, ok := storedFloat(expires)
			if !ok || parseStoredValue(onlyFields(object, "tokens", "sessionID"), &wire) != nil {
				return SavedSession{}, Storage
			}
			millis := (timestamp + appleReferenceUnixSeconds) * 1000.0
			if math.IsInf(millis, 0) || math.IsNaN(millis) || millis < 0 {
				return SavedSession{}, Storage
			}
			expiry := uint64(math.MaxUint64)
			if rounded := math.Round(millis); rounded < float64(math.MaxUint64) {
				expiry = uint64(rounded)
			}
			id, err := storedUUID(wire.SessionID)
			if err != nil {
				return SavedSession{}, err
			}
			return SavedSession{Tokens: wire.Tokens, ExpiresAtUnixMS: expiry, SessionID: id}, nil
		}
		value = onlyFields(object, "tokens", "expires_at_unix_ms", "session_id")
	}
	var wire nativeSessionWire
	if parseStoredValue(value, &wire) != nil {
		return SavedSession{}, Storage
	}
	id, err := storedUUID(wire.SessionID)
	if err != nil {
		return SavedSession{}, err
	}
	return SavedSession{Tokens: wire.Tokens, ExpiresAtUnixMS: wire.ExpiresAtUnixMS, SessionID: id}, nil
}

func onlyFields(object map[string]any, names ...string) map[string]any {
	selected := make(map[string]any, len(names))
	for _, name := range names {
		if value, ok := object[name]; ok {
			selected[name] = value
		}
	}
	return selected
}

func parseStoredValue(value, output any) error {
	data, err := sjson.Marshal(value)
	if err != nil {
		return Storage
	}
	if serde.Parse(data, output) != nil {
		return Storage
	}
	return nil
}

func storedFloat(value any) (float64, bool) {
	switch number := value.(type) {
	case float64:
		return number, true
	case uint64:
		return float64(number), true
	case int64:
		return float64(number), true
	}
	return 0, false
}

func storedUUID(value any) (*uuid.UUID, error) {
	if value == nil {
		return nil, nil
	}
	switch value := value.(type) {
	case string:
		// Rust uuid 允许 URN 前缀大小写混用；标准库负责 UUID 的全部解析和规范化。
		if len(value) >= 9 && strings.EqualFold(value[:9], "urn:uuid:") {
			value = "urn:uuid:" + value[9:]
		}
		id, err := uuid.Parse(value)
		if err != nil {
			return nil, Storage
		}
		return &id, nil
	}
	return nil, Storage
}

func flatExpiresIn(expiresAt, now uint64) uint64 {
	var remaining uint64
	if expiresAt > now {
		remaining = expiresAt - now
	}
	if remaining > math.MaxUint64-500 {
		remaining = math.MaxUint64
	} else {
		remaining += 500
	}
	return max(remaining/1000, 1)
}
