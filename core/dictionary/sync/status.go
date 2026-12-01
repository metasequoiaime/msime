package sync

import (
	"encoding/json"

	"msime/core/base/sjson"
)

// EmptyStatus 返回未初始化同步状态的稳定响应字段。
func EmptyStatus() map[string]any {
	return map[string]any{
		"device_id": nil, "code": nil, "approved": false, "joined": false,
		"words": 0, "pending_upload": 0, "pending_apply": 0, "held_deletions": nil,
		"clock_skew": false, "last_success_ms": nil, "last_error": nil, "budget_wait_until": nil,
	}
}

type statusState struct {
	_sjson      sjson.DenyUnknownFields
	Format      uint32               `json:"format"`
	Device      string               `json:"device"`
	Clock       uint64               `json:"clock"`
	Ledger      *statusLedger        `json:"ledger"`
	Outbox      [][]json.RawMessage  `json:"outbox"`
	Applied     *[][]json.RawMessage `json:"applied"`
	Unappliable []json.RawMessage    `json:"unappliable"`
	Acked       uint64               `json:"acked"`
	Retire      []string             `json:"retire"`
	Keys        []statusKey          `json:"keys"`
	Cleanup     []statusCleanup      `json:"cleanup"`
	LastEventAt int64                `json:"last_event_at"`
	Schedule    statusSchedule       `json:"schedule"`
	Guard       *statusGuard         `json:"guard"`
	Skew        bool                 `json:"skew"`
}

type statusSchedule struct {
	_sjson            sjson.DenyUnknownFields
	Requests          []uint64 `json:"requests"`
	AutomaticRequests []uint64 `json:"automatic_requests"`
	LastChangeMS      uint64   `json:"last_change_ms"`
	DirtySinceMS      uint64   `json:"dirty_since_ms"`
	LastPushMS        uint64   `json:"last_push_ms"`
	LastPullMS        uint64   `json:"last_pull_ms"`
	Failures          uint32   `json:"failures"`
	RetryAtMS         uint64   `json:"retry_at_ms"`
	BusyRetries       uint32   `json:"busy_retries"`
	ApplyRetryAtMS    uint64   `json:"apply_retry_at_ms"`
	LastSuccessMS     uint64   `json:"last_success_ms"`
	LastError         *string  `json:"last_error"`
}

type statusKey struct {
	_sjson     sjson.DenyUnknownFields
	KeyID      string `json:"key_id"`
	Event      string `json:"event"`
	Checkpoint string `json:"checkpoint"`
}

type statusCleanup struct {
	_sjson    sjson.DenyUnknownFields
	Epoch     uint64 `json:"epoch"`
	NotBefore int64  `json:"not_before"`
}

type statusGuard struct {
	_sjson    sjson.DenyUnknownFields
	Deletions uint64 `json:"deletions"`
}

type statusLedger struct {
	_sjson     sjson.DenyUnknownFields
	Epoch      uint64         `json:"epoch"`
	Seq        uint64         `json:"seq"`
	Head       string         `json:"head"`
	Events     uint32         `json:"events"`
	Bytes      uint64         `json:"bytes"`
	KeyID      string         `json:"key_id"`
	Generation uint64         `json:"generation"`
	Lineage    string         `json:"lineage"`
	Replica    *statusReplica `json:"replica"`
	Sealed     *statusSealed  `json:"sealed"`
}

type statusSealed struct {
	_sjson  sjson.DenyUnknownFields
	Upgrade *uint32 `json:"upgrade"`
}

type statusReplica struct {
	_sjson  sjson.DenyUnknownFields
	Writers []string            `json:"writers"`
	Devices [][]json.RawMessage `json:"devices"`
	Entries [][]json.RawMessage `json:"entries"`
}

// StateStatus returns the stable status projection for a validated local state.
func StateStatus(data []byte, nowMS uint64) (map[string]any, bool) {
	var state statusState
	if sjson.Unmarshal(data, &state) != nil || !ValidStateMetadata(state.Format, state.Device) || len(state.Unappliable) != 0 {
		return nil, false
	}
	outbox, ok := ParseOutbox(state.Outbox)
	if !ok {
		return nil, false
	}
	var applied map[WordKey]struct{}
	if state.Applied == nil {
		applied = nil
	} else {
		applied, ok = ParseApplied(*state.Applied)
	}
	if !ok {
		return nil, false
	}
	var records map[WordKey]Record
	if state.Ledger != nil {
		if state.Ledger.Replica == nil || !ValidStateShape(data, true, state.Ledger.Sealed != nil, state.Guard != nil, nil) {
			return nil, false
		}
		replica := state.Ledger.Replica
		records, ok = ParseLedgerRecords(state.Ledger.Seq, state.Ledger.Head, state.Ledger.KeyID, state.Ledger.Lineage, replica.Writers, replica.Devices, replica.Entries)
		if !ok {
			return nil, false
		}
	} else {
		records = map[WordKey]Record{}
	}
	if !ValidStateShape(data, state.Ledger != nil, state.Ledger != nil && state.Ledger.Sealed != nil, state.Guard != nil, nil) {
		return nil, false
	}
	words, pendingApply := ProjectionCounts(records, outbox, applied, state.Device)
	var lastSuccess any
	if state.Schedule.LastSuccessMS > 0 {
		lastSuccess = state.Schedule.LastSuccessMS
	}
	var held any
	if state.Guard != nil {
		held = state.Guard.Deletions
	}
	schedule := Schedule{Requests: state.Schedule.Requests, AutomaticRequests: state.Schedule.AutomaticRequests, RetryAtMS: state.Schedule.RetryAtMS}
	if state.Schedule.LastError != nil {
		schedule.LastError = *state.Schedule.LastError
	}
	var budget any
	if until, waiting := BudgetWaitUntil(schedule, nowMS, state.Applied != nil); waiting {
		budget = until
	}
	return map[string]any{
		"device_id": nil, "code": nil, "approved": false,
		"joined": state.Applied != nil, "words": words,
		"pending_upload": len(outbox), "pending_apply": pendingApply,
		"held_deletions": held, "clock_skew": state.Skew,
		"last_success_ms": lastSuccess, "last_error": state.Schedule.LastError,
		"budget_wait_until": budget,
	}, true
}
