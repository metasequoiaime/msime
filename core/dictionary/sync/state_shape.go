package sync

import "encoding/json"

type StateKey struct {
	KeyID      string
	Event      string
	Checkpoint string
}

func hasFields(raw json.RawMessage, fields ...string) (map[string]json.RawMessage, bool) {
	var object map[string]json.RawMessage
	if json.Unmarshal(raw, &object) != nil || object == nil {
		return nil, false
	}
	for _, field := range fields {
		if _, ok := object[field]; !ok {
			return nil, false
		}
	}
	return object, true
}

// ValidStateShape 校验同步状态的字段形状和密钥索引边界。
// 具体字段值由调用方的严格反序列化负责，这里只处理 Rust serde 默认值无法表达的存在性约束。
func ValidStateShape(raw json.RawMessage, hasLedger, hasSealed, hasGuard bool, keys []StateKey) bool {
	object, ok := hasFields(raw, "format", "device", "clock")
	if !ok {
		return false
	}
	if hasLedger {
		ledgerRaw, ok := object["ledger"]
		if !ok {
			return false
		}
		ledgerObject, ok := hasFields(ledgerRaw, "epoch", "seq", "head", "events", "bytes", "sealed", "key_id", "generation", "lineage", "replica")
		if !ok {
			return false
		}
		replicaRaw, ok := ledgerObject["replica"]
		if !ok {
			return false
		}
		if _, ok := hasFields(replicaRaw, "writers", "devices", "entries"); !ok {
			return false
		}
		if hasSealed {
			sealedRaw, ok := ledgerObject["sealed"]
			if !ok {
				return false
			}
			if _, ok := hasFields(sealedRaw, "upgrade"); !ok {
				return false
			}
		}
	}
	if hasGuard {
		guardRaw, ok := object["guard"]
		if !ok {
			return false
		}
		if _, ok := hasFields(guardRaw, "deletions"); !ok {
			return false
		}
	}
	for _, key := range keys {
		if !ValidLowerHex(key.KeyID, 32) || !ValidLowerHex(key.Event, 64) || !ValidLowerHex(key.Checkpoint, 64) {
			return false
		}
	}
	return true
}
