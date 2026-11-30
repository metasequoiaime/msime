//go:build unix

package online

import (
	"net"
	"time"

	"msime/core/base/sjson"
	"msime/core/base/text"
)

const cloudClipboardQueryLimit = 65536

func ValidateCloudClipboardRequest(data []byte) string {
	if len(data) == 0 || len(data) > cloudClipboardQueryLimit {
		return "invalid cloud clipboard request"
	}
	var request map[string]any
	if sjson.Unmarshal(data, &request) != nil || request == nil || !validCloudClipboardRequest(request) {
		return "invalid cloud clipboard request"
	}
	return ""
}

func validCloudClipboardRequest(request map[string]any) bool {
	operation, ok := request["operation"].(string)
	if !ok {
		return false
	}
	switch operation {
	case "list":
		search, _ := request["search"].(string)
		return text.IsBoundedText(search, 1024)
	case "add":
		value, ok := request["text"].(string)
		return ok && value != "" && text.IsBoundedUTF16(value, 4000) && !text.HasDisallowedControl(value)
	case "delete":
		value, ok := request["id"].(string)
		return ok && text.IsBoundedASCIIIdentifier(value, 256)
	case "set_enabled":
		_, ok := request["enabled"].(bool)
		return ok
	case "devices", "reset":
		return true
	case "approve", "reject", "remove":
		value, ok := request["device_id"].(string)
		return ok && text.IsLowerHex(value, 32)
	default:
		return false
	}
}

func CloudClipboard(queryBytes []byte, socketPath string) (map[string]any, bool) {
	if ValidateCloudClipboardRequest(queryBytes) != "" || !validSocketPath(socketPath) || !safeSocket(socketPath) {
		return nil, false
	}
	var value any
	if err := sjson.Unmarshal(queryBytes, &value); err != nil {
		return nil, false
	}
	request, err := sjson.Marshal(struct {
		Version int    `json:"version"`
		Kind    string `json:"kind"`
		Request any    `json:"request"`
	}{Version: 1, Kind: "cloud_clipboard", Request: value})
	if err != nil || len(request) > cloudClipboardQueryLimit {
		return nil, false
	}
	connection, err := net.DialTimeout("unix", socketPath, 500*time.Millisecond)
	if err != nil {
		return nil, false
	}
	defer connection.Close()
	if err := writeRequest(connection, request); err != nil {
		return nil, false
	}
	response, err := readLineLimit(connection, 30*time.Second, cloudClipboardQueryLimit, true)
	if err != nil {
		return nil, false
	}
	var result map[string]any
	if sjson.Unmarshal(response, &result) != nil || result == nil {
		return nil, false
	}
	return result, true
}
