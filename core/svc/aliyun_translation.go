package svc

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"time"

	"msime/core/base/sjson"
	"msime/core/prefs"
	"msime/core/providers/translation"
	"msime/core/wire"
)

const aliyunTranslationRequestLimit = 65536

func init() { addArea("aliyun_translation", aliyunTranslationRegister) }

func aliyunTranslationRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{Name: "aliyun_translation", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, func(r *Request) []byte {
		return aliyunTranslation(r, d)
	})
}

func aliyunTranslation(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > aliyunTranslationRequestLimit {
		return Err("invalid Aliyun translation request", nil)
	}
	var operation struct {
		Operation string `json:"operation"`
	}
	if err := sjson.Unmarshal(r.Params, &operation); err != nil {
		return Err("invalid Aliyun translation request", nil)
	}
	switch operation.Operation {
	case "catalog":
		var request struct {
			sjson.DenyUnknownFields
			Operation string `json:"operation"`
		}
		if err := sjson.Unmarshal(r.Params, &request); err != nil || request.Operation != operation.Operation || !aliyunRequiredFields(r.Params, "operation") {
			return Err("invalid Aliyun translation request", nil)
		}
		return OK(map[string]any{
			"regions":  prefs.AliyunRegions,
			"editions": prefs.AliyunEditions,
			"scenes":   prefs.AliyunScenes,
			"defaults": prefs.DefaultAliyunTranslationPreferences(),
		})
	case "validate":
		var request struct {
			sjson.DenyUnknownFields
			Operation string                             `json:"operation"`
			Config    prefs.AliyunTranslationPreferences `json:"config"`
		}
		if err := sjson.Unmarshal(r.Params, &request); err != nil || request.Operation != operation.Operation || !aliyunRequiredFields(r.Params, "operation", "config") {
			return Err("invalid Aliyun translation request", nil)
		}
		issue, hasIssue := request.Config.Issue()
		var value any
		if hasIssue {
			value = issue
		}
		return OK(map[string]any{"issue": value, "ready": request.Config.Ready()})
	case "request":
		var request struct {
			sjson.DenyUnknownFields
			Operation      string                             `json:"operation"`
			Config         prefs.AliyunTranslationPreferences `json:"config"`
			Text           string                             `json:"text"`
			SourceLanguage string                             `json:"source_language"`
			TargetLanguage string                             `json:"target_language"`
		}
		if err := sjson.Unmarshal(r.Params, &request); err != nil || request.Operation != operation.Operation || !aliyunRequiredFields(r.Params, "operation", "config", "text", "source_language", "target_language") {
			return Err("invalid Aliyun translation request", nil)
		}
		now := timeNow(d)
		nonce := aliyunNonce()
		descriptor, ok := translation.BuildAliyunDescriptor(request.Config, request.Text, request.SourceLanguage, request.TargetLanguage, now, nonce)
		if !ok {
			return OK(nil)
		}
		return OK(descriptor)
	case "parse":
		var request struct {
			sjson.DenyUnknownFields
			Operation  string `json:"operation"`
			BodyBase64 string `json:"body_base64"`
		}
		if err := sjson.Unmarshal(r.Params, &request); err != nil || request.Operation != operation.Operation || !aliyunRequiredFields(r.Params, "operation", "body_base64") {
			return Err("invalid Aliyun translation request", nil)
		}
		body, err := base64.StdEncoding.DecodeString(request.BodyBase64)
		if err != nil {
			return Err("invalid Aliyun response encoding", nil)
		}
		value, valid := translation.ParseAliyunResponse(body)
		var result any
		if valid {
			result = value
		}
		return OK(map[string]any{"valid": valid, "translation": result})
	default:
		return Err("invalid Aliyun translation request", nil)
	}
}

func aliyunRequiredFields(data []byte, fields ...string) bool {
	var members map[string]json.RawMessage
	if sjson.Unmarshal(data, &members) != nil {
		return false
	}
	for _, field := range fields {
		if raw, ok := members[field]; !ok || len(raw) == 0 {
			return false
		}
	}
	return true
}

func aliyunNonce() string {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return ""
	}
	return hex.EncodeToString(bytes[:])
}

func timeNow(d *Deps) int64 {
	if d != nil && d.Now != nil {
		return d.Now().Unix()
	}
	return time.Now().Unix()
}
