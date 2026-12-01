package sync

import (
	"encoding/json"

	"msime/core/base/sjson"
)

// ParseOperation 解析事件 payload 内的 [类别, 编码, 词, HLC, live] 操作。
// 返回 false 表示该操作不合规或类别尚未加入 WebDAV 同步。
func ParseOperation(raw json.RawMessage) (Op, bool) {
	var tuple []json.RawMessage
	if sjson.Unmarshal(raw, &tuple) != nil || len(tuple) != 5 {
		return Op{}, false
	}
	var values [3]string
	for index := range values {
		if sjson.Unmarshal(tuple[index], &values[index]) != nil {
			return Op{}, false
		}
	}
	var hlc uint64
	var live bool
	if sjson.Unmarshal(tuple[3], &hlc) != nil || sjson.Unmarshal(tuple[4], &live) != nil || !ValidHLC(hlc) || !IsSyncedKind(values[0]) {
		return Op{}, false
	}
	key := WordKey{Kind: values[0], Code: values[1], Word: values[2]}
	if !ValidWordKey(key) {
		return Op{}, false
	}
	return Op{Key: key, HLC: hlc, Live: live}, true
}
