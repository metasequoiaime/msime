package sync

import (
	"encoding/json"

	"msime/core/base/sjson"
)

type relayCache struct {
	_sjson sjson.DenyUnknownFields
	Relay  string          `json:"relay"`
	Space  string          `json:"space"`
	Ledger json.RawMessage `json:"ledger"`
}

type cacheLedger struct {
	_sjson sjson.DenyUnknownFields
	State  cacheState `json:"state"`
}

type cacheState struct {
	_sjson  sjson.DenyUnknownFields
	KeyID   *string              `json:"key_id"`
	Devices []cacheDevice        `json:"devices"`
	Wraps   map[string]cacheWrap `json:"wraps"`
}

type cacheDevice struct {
	_sjson    sjson.DenyUnknownFields
	DeviceID  string `json:"device_id"`
	Name      string `json:"name"`
	CreatedAt string `json:"created_at"`
}

type cacheWrap struct {
	_sjson sjson.DenyUnknownFields
	KeyID  string `json:"key_id"`
}

type CachedDevice struct {
	DeviceID  string
	Name      string
	CreatedAt string
	Approved  bool
}

type CachedKeyring struct {
	Relay   string
	Space   string
	KeyID   *string
	Devices []CachedDevice
}

// ParseCachedKeyring 解析本机缓存的密钥环登记结果，不联网也不修改缓存。
func ParseCachedKeyring(data []byte, relay, space string) (CachedKeyring, bool) {
	var cache relayCache
	if sjson.Unmarshal(data, &cache) != nil || cache.Relay != relay || cache.Space != space {
		return CachedKeyring{}, false
	}
	var ledger cacheLedger
	if sjson.Unmarshal(cache.Ledger, &ledger) != nil || len(ledger.State.Devices) > 20 {
		return CachedKeyring{}, false
	}
	devices := make([]CachedDevice, 0, len(ledger.State.Devices))
	for _, device := range ledger.State.Devices {
		if !ValidLowerHex(device.DeviceID, 32) {
			return CachedKeyring{}, false
		}
		approved := false
		if ledger.State.KeyID != nil {
			if wrap, exists := ledger.State.Wraps[device.DeviceID]; exists {
				approved = wrap.KeyID == *ledger.State.KeyID
			}
		}
		devices = append(devices, CachedDevice{DeviceID: device.DeviceID, Name: device.Name, CreatedAt: device.CreatedAt, Approved: approved})
	}
	return CachedKeyring{Relay: cache.Relay, Space: cache.Space, KeyID: ledger.State.KeyID, Devices: devices}, true
}

// CacheHasDevice 校验同步缓存与配置空间一致，并判断设备是否已登记。
func CacheHasDevice(data []byte, relay, space, deviceID string) bool {
	cache, ok := ParseCachedKeyring(data, relay, space)
	if !ok {
		return false
	}
	for _, device := range cache.Devices {
		if device.DeviceID == deviceID {
			return true
		}
	}
	return false
}
