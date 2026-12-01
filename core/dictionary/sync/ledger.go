package sync

import (
	"encoding/json"
	"errors"
)

// ParseLedgerRecords 解析状态文件中 ledger.replica 的设备表和共享词条记录。
// 未加入这一版同步的类别会被跳过，其余结构或范围错误会使整份 ledger 无效。
func ParseLedgerRecords(seq uint64, head, keyID, lineage string, writers []string, devices, entries [][]json.RawMessage) (map[WordKey]Record, bool) {
	if head == "" || keyID == "" || lineage == "" || len(writers) > 64 || len(devices) > 64 || len(entries) > 300000 {
		return nil, false
	}
	for _, writer := range writers {
		if !ValidLowerHex(writer, 32) {
			return nil, false
		}
	}
	seenDevices := make(map[string]struct{}, len(devices))
	for _, tuple := range devices {
		if len(tuple) != 4 {
			return nil, false
		}
		var id string
		var ack uint64
		var seen int64
		var retired bool
		if unmarshalTuple(tuple, &id, &ack, &seen, &retired) != nil || !ValidLowerHex(id, 32) || ack > seq {
			return nil, false
		}
		if _, exists := seenDevices[id]; exists {
			return nil, false
		}
		seenDevices[id] = struct{}{}
	}
	records := make(map[WordKey]Record, len(entries))
	for _, tuple := range entries {
		if len(tuple) != 7 {
			return nil, false
		}
		var values [3]string
		var hlc, writer, entrySeq uint64
		var live bool
		if unmarshalTuple(tuple[:3], &values[0], &values[1], &values[2]) != nil || unmarshalTuple(tuple[3:], &hlc, &writer, &entrySeq, &live) != nil {
			return nil, false
		}
		if !ValidHLC(hlc) || entrySeq > seq || writer >= uint64(len(writers)) {
			return nil, false
		}
		if !IsSyncedKind(values[0]) {
			continue
		}
		key := WordKey{Kind: values[0], Code: values[1], Word: values[2]}
		if !ValidWordKey(key) {
			return nil, false
		}
		if _, exists := records[key]; exists {
			return nil, false
		}
		records[key] = Record{Live: live, HLC: hlc, Device: writers[writer], Seq: entrySeq}
	}
	return records, true
}

func unmarshalTuple(tuple []json.RawMessage, values ...any) error {
	if len(tuple) != len(values) {
		return errors.New("tuple length mismatch")
	}
	for index, raw := range tuple {
		if err := json.Unmarshal(raw, values[index]); err != nil {
			return err
		}
	}
	return nil
}
