//go:build unix

package online

import (
	"net"
	"time"

	"msime/core/base/sjson"
	"msime/core/base/text"
)

const cloudDictionaryQueryLimit = 65536

var cloudDictionaryOperations = map[string]bool{
	"snapshot_preview": true, "snapshot_export": true, "snapshot_restore_preview": true,
	"snapshot_restore": true, "snapshot_restore_native": true, "snapshot_restore_cancel": true,
	"snapshot_choose_restore": true, "snapshot_enqueue": true, "snapshot_status": true,
	"snapshot_cancel": true, "list": true, "catalog": true, "changes": true, "add": true,
	"update": true, "edit_catalog": true, "candidates": true, "rank": true,
	"remove_candidate": true, "fixed_positions": true, "set_fixed_position": true,
	"delete": true, "import": true, "export": true,
}

func ValidateCloudDictionaryRequest(data []byte) string {
	if len(data) == 0 || len(data) > cloudDictionaryQueryLimit {
		return "invalid cloud dictionary request"
	}
	var request map[string]any
	if sjson.Unmarshal(data, &request) != nil || request == nil || !validCloudDictionaryRequest(request) {
		return "invalid cloud dictionary request"
	}
	return ""
}

func validCloudDictionaryRequest(request map[string]any) bool {
	operation, ok := request["operation"].(string)
	if !ok || !cloudDictionaryOperations[operation] {
		return false
	}
	validKind := func(value any) bool {
		kind, ok := value.(string)
		return ok && (kind == "pinyin" || kind == "wubi" || kind == "wubi98" || kind == "quick" || kind == "english")
	}
	validCode := func(kind, code string) bool {
		if code == "" {
			return false
		}
		for _, b := range []byte(code) {
			valid := false
			switch kind {
			case "wubi", "wubi98":
				valid = b >= 'a' && b <= 'z'
			case "quick":
				valid = b >= 'a' && b <= 'z' || b >= '0' && b <= '9'
			case "english":
				valid = b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b == '-' || b == '\''
			default:
				valid = b >= 'a' && b <= 'z' || b == '\'' || b == ' '
			}
			if !valid {
				return false
			}
		}
		return true
	}
	validText := func(value any, limit int) bool {
		textValue, ok := value.(string)
		return ok && text.IsBoundedText(textValue, limit)
	}
	validNonNegative := func(value any) bool {
		switch number := value.(type) {
		case uint64:
			return true
		case int64:
			return number >= 0
		default:
			return false
		}
	}
	validCandidateQuery := func() bool {
		value, textOK := request["text"].(string)
		kind, kindOK := request["kind"].(string)
		scheme, schemeOK := request["scheme"].(string)
		profile, profileOK := request["profile"].(string)
		limit, limitOK := request["limit"].(uint64)
		return textOK && value != "" && text.IsBoundedText(value, 256) && kindOK && (kind == "pinyin" || kind == "jianpin" || kind == "wubi" || kind == "wubi98" || kind == "quick" || kind == "english") && schemeOK && (scheme == "pinyin" || scheme == "shuangpin") && profileOK && (profile == "xiaohe" || profile == "ziranma" || profile == "microsoft" || profile == "shoudao" || profile == "smart_abc") && limit >= 1 && limit <= 100 && limitOK
	}
	validCandidateValue := func() bool {
		code, codeOK := request["code"].(string)
		word, wordOK := request["word"].(string)
		return codeOK && wordOK && code != "" && word != "" && text.IsBoundedText(code, 256) && text.IsBoundedText(word, 1024)
	}
	switch operation {
	case "snapshot_restore_preview":
		return validText(request["text"], 512*1024*1024)
	case "snapshot_restore":
		return validText(request["text"], 512*1024*1024) && lowerHex(request["expected_sha256"], 64) && validNonNegative(request["revision"])
	case "snapshot_restore_native", "snapshot_enqueue":
		value, ok := request["token"].(string)
		return ok && text.IsBoundedASCIIIdentifier(value, 96)
	case "list":
		_, offsetOK := request["offset"].(uint64)
		return validKind(request["kind"]) && offsetOK && validText(request["search"], 1024)
	case "catalog":
		_, offsetOK := request["offset"].(uint64)
		return validKind(request["kind"]) && offsetOK && validText(request["code"], 256) && validText(request["scheme"], 64) && validText(request["profile"], 64) && request["scheme"] != "" && request["profile"] != ""
	case "changes":
		_, afterOK := nonNegativeInteger(request["after"])
		limit, limitOK := request["limit"].(uint64)
		return afterOK && limitOK && limit >= 1 && limit <= 100
	case "add":
		kind, kindOK := request["kind"].(string)
		code, codeOK := request["code"].(string)
		return kindOK && codeOK && validKind(kind) && validCode(kind, code) && validText(request["word"], 1024) && request["word"] != "" && validNonNegative(request["weight"])
	case "update":
		revision, revisionOK := signedInteger(request["revision"])
		kind, kindOK := request["kind"].(string)
		code, codeOK := request["code"].(string)
		return kindOK && codeOK && validKind(kind) && validCode(kind, code) && lowerHex(request["id"], 64) && validText(request["word"], 1024) && request["word"] != "" && validNonNegative(request["weight"]) && revisionOK && revision > 0
	case "delete":
		revision, revisionOK := signedInteger(request["revision"])
		return validKind(request["kind"]) && lowerHex(request["id"], 64) && revisionOK && revision > 0
	case "import":
		format, formatOK := request["format"].(string)
		value, valueOK := request["text"].(string)
		return validKind(request["kind"]) && formatOK && (format == "standard" || format == "windows" || format == "hans" && request["kind"] == "pinyin") && valueOK && value != "" && len(value) <= 16*1024*1024 && !text.HasDisallowedControlWithOptions(value, true)
	case "export":
		format, formatOK := request["format"].(string)
		return validKind(request["kind"]) && formatOK && (format == "standard" || format == "windows")
	case "candidates":
		return validCandidateQuery()
	case "rank", "remove_candidate":
		revision, revisionOK := nonNegativeInteger(request["revision"])
		return validCandidateQuery() && validCandidateValue() && revisionOK && revision >= 0 && request["kind"] != "quick"
	default:
		return true
	}
}

func lowerHex(value any, length int) bool {
	textValue, ok := value.(string)
	return ok && text.IsLowerHex(textValue, length)
}

func nonNegativeInteger(value any) (int64, bool) {
	switch number := value.(type) {
	case uint64:
		if number > uint64(^uint64(0)>>1) {
			return 0, false
		}
		return int64(number), true
	case int64:
		return number, number >= 0
	default:
		return 0, false
	}
}

func signedInteger(value any) (int64, bool) {
	switch number := value.(type) {
	case uint64:
		if number > uint64(^uint64(0)>>1) {
			return 0, false
		}
		return int64(number), true
	case int64:
		return number, true
	default:
		return 0, false
	}
}

func CloudDictionary(queryBytes []byte, socketPath string) (map[string]any, bool) {
	if ValidateCloudDictionaryRequest(queryBytes) != "" || !validSocketPath(socketPath) || !safeSocket(socketPath) {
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
	}{Version: 1, Kind: "cloud_dictionary", Request: value})
	if err != nil || len(request) > cloudDictionaryQueryLimit {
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
	response, err := readLineLimit(connection, 30*time.Second, cloudDictionaryQueryLimit, true)
	if err != nil {
		return nil, false
	}
	var result map[string]any
	if sjson.Unmarshal(response, &result) != nil || result == nil {
		return nil, false
	}
	return result, true
}
