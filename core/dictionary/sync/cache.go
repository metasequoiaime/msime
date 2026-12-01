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
	KeyID   *string       `json:"key_id"`
	Devices []cacheDevice `json:"devices"`
}

type cacheDevice struct {
	_sjson   sjson.DenyUnknownFields
	DeviceID string `json:"device_id"`
}

// CacheHasDevice 校验同步缓存与配置空间一致，并判断设备是否已登记。
func CacheHasDevice(data []byte, relay, space, deviceID string) bool {
	var cache relayCache
	if sjson.Unmarshal(data, &cache) != nil || cache.Relay != relay || cache.Space != space {
		return false
	}
	var ledger cacheLedger
	if sjson.Unmarshal(cache.Ledger, &ledger) != nil {
		return false
	}
	for _, device := range ledger.State.Devices {
		if device.DeviceID == deviceID {
			return true
		}
	}
	return false
}
