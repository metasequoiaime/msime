package sync

import (
	"encoding/json"

	"msime/core/base/sjson"
)

type Action struct {
	Operation        string
	Trigger          string
	DeviceID         string
	ConfirmDeletions bool
	RestoreDeletions bool
}

// ValidAction 校验同步入口的操作名、触发器和设备编号边界。
func ValidAction(raw []byte) (Action, bool) {
	var object map[string]json.RawMessage
	if sjson.Unmarshal(raw, &object) != nil || object == nil {
		return Action{}, false
	}
	var operation string
	if sjson.Unmarshal(object["operation"], &operation) != nil {
		return Action{}, false
	}
	switch operation {
	case "probe":
		var action struct {
			_sjson      sjson.DenyUnknownFields
			Operation   string `json:"operation"`
			URL         string `json:"url"`
			Username    string `json:"username"`
			Password    string `json:"password"`
			TrustRemote bool   `json:"trust_remote"`
		}
		if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation {
			return Action{}, false
		}
		return Action{Operation: operation}, true
	case "run":
		var action struct {
			_sjson           sjson.DenyUnknownFields
			Operation        string `json:"operation"`
			Trigger          string `json:"trigger"`
			ConfirmDeletions bool   `json:"confirm_deletions"`
			RestoreDeletions bool   `json:"restore_deletions"`
		}
		if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation {
			return Action{}, false
		}
		switch action.Trigger {
		case "local_change", "opened", "periodic", "manual":
			return Action{Operation: operation, Trigger: action.Trigger, ConfirmDeletions: action.ConfirmDeletions, RestoreDeletions: action.RestoreDeletions}, true
		default:
			return Action{}, false
		}
	case "approve", "reject", "remove":
		var action struct {
			_sjson    sjson.DenyUnknownFields
			Operation string `json:"operation"`
			DeviceID  string `json:"device_id"`
		}
		if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation {
			return Action{}, false
		}
		if !ValidLowerHex(action.DeviceID, 32) {
			return Action{}, false
		}
		return Action{Operation: operation, DeviceID: action.DeviceID}, true
	case "status", "devices", "reset", "restart":
		var action struct {
			_sjson    sjson.DenyUnknownFields
			Operation string `json:"operation"`
		}
		if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation {
			return Action{}, false
		}
		return Action{Operation: operation}, true
	default:
		return Action{}, false
	}
}
