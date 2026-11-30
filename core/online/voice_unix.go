//go:build unix

package online

import (
	"errors"
	"math"
	"net"
	"time"

	"msime/core/base/sjson"
	"msime/core/base/text"
)

const voiceQueryLimit = 16384

type voiceQuery struct {
	Language   string `json:"language"`
	Generation uint64 `json:"generation"`
	Options    any    `json:"options,omitempty"`
}

func ValidateVoiceQuery(data []byte) string {
	if len(data) == 0 || len(data) > voiceQueryLimit {
		return "invalid voice provider buffer"
	}
	if _, err := decodeVoiceQuery(data); err != nil {
		return "invalid voice query document"
	}
	return ""
}

func decodeVoiceQuery(data []byte) (voiceQuery, error) {
	var query voiceQuery
	if err := sjson.Unmarshal(data, &query); err != nil || query.Generation == 0 || !text.IsBoundedText(query.Language, 64) {
		return voiceQuery{}, errors.New("invalid voice query document")
	}
	return query, nil
}

func Voice(queryBytes []byte, socketPath string) (string, bool) {
	query, err := decodeVoiceQuery(queryBytes)
	if err != nil || !validSocketPath(socketPath) || !safeSocket(socketPath) {
		return "", false
	}
	requestValue := map[string]any{"language": query.Language, "generation": query.Generation, "stream": true}
	if query.Options != nil {
		if options, ok := query.Options.(map[string]any); !ok || len(options) > 0 {
			requestValue["options"] = query.Options
		}
	}
	request, err := sjson.Marshal(struct {
		Version int            `json:"version"`
		Kind    string         `json:"kind"`
		Query   map[string]any `json:"query"`
	}{Version: 1, Kind: "voice", Query: requestValue})
	if err != nil || len(request) > voiceQueryLimit {
		return "", false
	}
	connection, err := net.DialTimeout("unix", socketPath, 500*time.Millisecond)
	if err != nil {
		return "", false
	}
	defer connection.Close()
	if err := writeRequest(connection, request); err != nil {
		return "", false
	}
	deadline := 730 * time.Second
	for {
		line, err := readLineLimit(connection, deadline, voiceQueryLimit, false)
		if err != nil {
			return "", false
		}
		var event map[string]any
		if sjson.Unmarshal(line, &event) != nil || event == nil || event["generation"] != uint64(query.Generation) {
			return "", false
		}
		if ok, present := event["ok"].(bool); !present || !ok {
			return "", false
		}
		value, _ := event["text"].(string)
		if !text.IsBoundedTextWithOptions(value, 4096, true) {
			return "", false
		}
		kind, _ := event["type"].(string)
		if kind == "status" {
			phase, ok := event["phase"].(string)
			if !ok || (phase != "recording" && phase != "recognizing" && phase != "polishing") {
				return "", false
			}
			continue
		}
		if kind == "level" {
			level, ok := event["level"].(float64)
			if !ok || math.IsNaN(level) || math.IsInf(level, 0) || level < 0 || level > 1 {
				return "", false
			}
			continue
		}
		if kind == "partial" || kind == "interim" || kind == "update" {
			continue
		}
		final := kind == "final" || kind == "done" || kind == "commit"
		if !final {
			if flag, ok := event["final"].(bool); ok {
				final = flag
			} else {
				return "", false
			}
		}
		if final {
			if value == "" {
				return "", false
			}
			return value, true
		}
	}
}
