package account

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"msime/core/base/sjson"
)

const (
	cloudDictionaryResponseLimit = 4 * 1024 * 1024
	cloudDictionaryExportLimit   = 384 * 1024 * 1024
)

// CloudDictionary 发送一条已完成校验的账号云词库操作。请求封装和本地校验由服务层负责，会话层继续负责账号令牌刷新以及响应和错误处理。
func (c *BackendClient) CloudDictionary(ctx context.Context, action []byte, token string) ([]byte, error) {
	var fields map[string]json.RawMessage
	if sjson.Unmarshal(action, &fields) != nil || fields == nil {
		return nil, Invalid
	}
	var operation string
	if sjson.Unmarshal(fields["operation"], &operation) != nil {
		return nil, Invalid
	}
	delete(fields, "operation")
	kind, _ := cloudDictionaryString(fields["kind"])
	var method = http.MethodPost
	path := ""
	var body []byte
	policy := requestPolicy{requestLimit: cloudDictionaryResponseLimit, responseLimit: cloudDictionaryResponseLimit, timeout: 30 * time.Second, accept: "application/json"}
	switch operation {
	case "list":
		search, _ := cloudDictionaryString(fields["search"])
		offset, _ := cloudDictionaryNumber(fields["offset"])
		path = "/v1/users/me/dictionaries/" + kind + "?q=" + accountPercentEncode(search) + "&offset=" + strconv.FormatInt(offset, 10) + "&limit=100"
		method, body = http.MethodGet, nil
	case "catalog":
		code, _ := cloudDictionaryString(fields["code"])
		scheme, _ := cloudDictionaryString(fields["scheme"])
		profile, _ := cloudDictionaryString(fields["profile"])
		offset, _ := cloudDictionaryNumber(fields["offset"])
		path = "/v1/users/me/dictionaries/" + kind + "/catalog?q=" + accountPercentEncode(code) + "&offset=" + strconv.FormatInt(offset, 10) + "&limit=100&scheme=" + accountPercentEncode(scheme) + "&profile=" + accountPercentEncode(profile)
		method, body = http.MethodGet, nil
	case "changes":
		after, _ := cloudDictionaryNumber(fields["after"])
		limit, _ := cloudDictionaryNumber(fields["limit"])
		path = "/v1/users/me/dictionary/changes?after=" + strconv.FormatInt(after, 10) + "&limit=" + strconv.FormatInt(limit, 10)
		method, body = http.MethodGet, nil
	case "candidates":
		path = "/v1/users/me/dictionary/candidates"
		body = cloudDictionaryBody(fields, "text", "kind", "scheme", "profile", "limit")
	case "rank":
		path = "/v1/users/me/dictionary/ranking"
		query := cloudDictionaryBody(fields, "text", "kind", "scheme", "profile", "limit")
		actionBody := cloudDictionaryBody(fields, "code", "word", "mode", "linear_step", "trigger_count", "force_top")
		body = cloudDictionaryObject(map[string]json.RawMessage{
			"revision": fields["revision"],
			"query":    query,
			"action":   actionBody,
		})
	case "remove_candidate":
		path, method = "/v1/users/me/dictionary/candidates", http.MethodDelete
		query := cloudDictionaryBody(fields, "text", "kind", "scheme", "profile", "limit")
		body = cloudDictionaryObject(map[string]json.RawMessage{
			"revision": fields["revision"],
			"query":    query,
			"code":     fields["code"],
			"word":     fields["word"],
		})
	case "fixed_positions":
		contextValue, _ := cloudDictionaryString(fields["context"])
		offset, _ := cloudDictionaryNumber(fields["offset"])
		path = "/v1/users/me/dictionary/positions?context=" + accountPercentEncode(contextValue) + "&offset=" + strconv.FormatInt(offset, 10) + "&limit=100"
		method, body = http.MethodGet, nil
	case "set_fixed_position":
		path = "/v1/users/me/dictionary/positions"
		body = cloudDictionaryBody(fields, "context", "code", "word", "position", "revision")
		if _, ok := fields["position"]; !ok {
			body = cloudDictionaryObject(map[string]json.RawMessage{
				"context":  fields["context"],
				"code":     fields["code"],
				"word":     fields["word"],
				"position": json.RawMessage("null"),
				"revision": fields["revision"],
			})
		}
		if raw, ok := fields["position"]; !ok || string(raw) == "null" {
			method = http.MethodDelete
		} else {
			method = http.MethodPut
		}
	case "add":
		path = "/v1/users/me/dictionaries/" + kind
		body = cloudDictionaryBody(fields, "code", "word", "weight")
	case "update", "delete":
		id, _ := cloudDictionaryString(fields["id"])
		path = "/v1/users/me/dictionaries/" + kind + "/" + id
		if operation == "update" {
			method = http.MethodPut
			body = cloudDictionaryBody(fields, "code", "word", "weight", "revision")
		} else {
			method = http.MethodDelete
			body = cloudDictionaryBody(fields, "revision")
		}
	case "edit_catalog":
		path = "/v1/users/me/dictionaries/" + kind + "/edit"
		previous := cloudDictionaryObject(map[string]json.RawMessage{"code": fields["code"], "word": fields["word"]})
		body = cloudDictionaryObject(map[string]json.RawMessage{
			"revision":    fields["revision"],
			"previous":    previous,
			"replacement": cloudDictionaryRawOrNull(fields["replacement"]),
		})
	case "import":
		format, _ := cloudDictionaryString(fields["format"])
		path = "/v1/users/me/dictionaries/" + kind + "/import"
		if format == "hans" {
			path += "-hans"
			weight := json.RawMessage("100000")
			body = cloudDictionaryObject(map[string]json.RawMessage{"text": fields["text"], "weight": weight})
		} else {
			body = cloudDictionaryBody(fields, "text", "format")
		}
	case "export":
		format, _ := cloudDictionaryString(fields["format"])
		path = "/v1/users/me/dictionaries/" + kind + "/export?format=" + accountPercentEncode(format)
		method, body = http.MethodGet, nil
		policy.responseLimit, policy.timeout, policy.accept = cloudDictionaryExportLimit, 10*time.Minute, "text/plain"
	default:
		return nil, Invalid
	}
	return c.requestDetailed(ctx, method, path, &token, body, policy)
}

func (s *Session) CloudDictionary(ctx context.Context, action []byte) ([]byte, error) {
	_, value, _, err := authenticatedWithUserAt(ctx, s, nil, true, func(api *BackendClient, token string) ([]byte, error) {
		return api.CloudDictionary(ctx, action, token)
	})
	return value, err
}

func cloudDictionaryString(raw json.RawMessage) (string, bool) {
	var value string
	return value, sjson.Unmarshal(raw, &value) == nil
}

func cloudDictionaryNumber(raw json.RawMessage) (int64, bool) {
	var value int64
	if sjson.Unmarshal(raw, &value) != nil || value < 0 {
		return 0, false
	}
	return value, true
}

func cloudDictionaryBody(fields map[string]json.RawMessage, names ...string) []byte {
	body := make(map[string]json.RawMessage, len(names))
	for _, name := range names {
		if value, ok := fields[name]; ok {
			body[name] = value
		}
	}
	return cloudDictionaryObject(body)
}

func cloudDictionaryObject(fields map[string]json.RawMessage) []byte {
	encoded, err := sjson.Marshal(fields)
	if err != nil {
		return nil
	}
	return encoded
}

func cloudDictionaryRawOrNull(value json.RawMessage) json.RawMessage {
	if len(value) == 0 {
		return json.RawMessage("null")
	}
	return value
}
