package sync

import "encoding/json"

const (
	MaxOpsPerEvent    = 1000
	MaxRetirePerEvent = MaxDeviceTable
)

type Payload struct {
	Device string
	Ack    uint64
	Ops    []Op
	Retire []string
}

// ParsePayload 解析事件加密明文的 JSON 容器，单条无效操作会被跳过。
func ParsePayload(data []byte) (Payload, bool) {
	var raw struct {
		Device string             `json:"device"`
		Ack    uint64             `json:"ack"`
		Ops    *[]json.RawMessage `json:"ops"`
		Retire []string           `json:"retire"`
	}
	if json.Unmarshal(data, &raw) != nil || raw.Ops == nil || !ValidLowerHex(raw.Device, 32) || len(*raw.Ops) > MaxOpsPerEvent || len(raw.Retire) > MaxRetirePerEvent {
		return Payload{}, false
	}
	ops := make([]Op, 0, len(*raw.Ops))
	for _, encoded := range *raw.Ops {
		if op, ok := ParseOperation(encoded); ok {
			ops = append(ops, op)
		}
	}
	retire := make([]string, 0, len(raw.Retire))
	for _, device := range raw.Retire {
		if device != raw.Device && ValidLowerHex(device, 32) {
			retire = append(retire, device)
		}
	}
	return Payload{Device: raw.Device, Ack: raw.Ack, Ops: ops, Retire: retire}, true
}
