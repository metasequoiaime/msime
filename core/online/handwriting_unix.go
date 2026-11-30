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

const handwritingQueryLimit = 262144

type handwritingPoint struct {
	X float32 `json:"x"`
	Y float32 `json:"y"`
}

type handwritingQuery struct {
	Language string               `json:"language"`
	Strokes  [][]handwritingPoint `json:"strokes"`
}

func ValidateHandwritingQuery(data []byte) string {
	if len(data) == 0 || len(data) > handwritingQueryLimit {
		return "invalid handwriting provider buffer"
	}
	if _, err := decodeHandwritingQuery(data); err != nil {
		return "invalid handwriting query document"
	}
	return ""
}

func decodeHandwritingQuery(data []byte) (handwritingQuery, error) {
	var query handwritingQuery
	if err := sjson.Unmarshal(data, &query); err != nil {
		return handwritingQuery{}, err
	}
	if !text.IsBoundedText(query.Language, 64) || len(query.Strokes) == 0 || len(query.Strokes) > 32 {
		return handwritingQuery{}, errors.New("invalid handwriting query document")
	}
	for _, stroke := range query.Strokes {
		if len(stroke) == 0 || len(stroke) > 512 {
			return handwritingQuery{}, errors.New("invalid handwriting query document")
		}
		for _, point := range stroke {
			if math.IsNaN(float64(point.X)) || math.IsInf(float64(point.X), 0) || math.IsNaN(float64(point.Y)) || math.IsInf(float64(point.Y), 0) {
				return handwritingQuery{}, errors.New("invalid handwriting query document")
			}
		}
	}
	return query, nil
}

func Handwriting(queryBytes []byte, socketPath string) ([]string, bool) {
	query, err := decodeHandwritingQuery(queryBytes)
	if err != nil || !validSocketPath(socketPath) || !safeSocket(socketPath) {
		return nil, false
	}
	request, err := sjson.Marshal(struct {
		Version int              `json:"version"`
		Kind    string           `json:"kind"`
		Query   handwritingQuery `json:"query"`
	}{Version: 1, Kind: "handwriting", Query: query})
	if err != nil || len(request) > handwritingQueryLimit {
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
	response, err := readLineLimit(connection, 500*time.Millisecond, 524288, true)
	if err != nil {
		return nil, false
	}
	return parseHandwritingResponse(response)
}

func parseHandwritingResponse(data []byte) ([]string, bool) {
	var members map[string]any
	if sjson.Unmarshal(data, &members) != nil || members == nil {
		return nil, false
	}
	raw, ok := members["candidates"].([]any)
	if !ok || len(raw) > 12 {
		return nil, false
	}
	var reply struct {
		Candidates []string `json:"candidates"`
	}
	if err := sjson.Unmarshal(data, &reply); err != nil || len(reply.Candidates) != len(raw) {
		return nil, false
	}
	for index, rawCandidate := range raw {
		if _, ok := rawCandidate.(string); !ok || reply.Candidates[index] == "" || !text.IsBoundedText(reply.Candidates[index], 4096) {
			return nil, false
		}
	}
	return orderHandwritingCandidates(reply.Candidates), true
}

func orderHandwritingCandidates(candidates []string) []string {
	result := make([]string, 0, 12)
	for _, cjk := range []bool{true, false} {
		for _, candidate := range candidates {
			if len(result) == 12 || containsString(result, candidate) || candidate == "" || len(candidate) > 4096 || containsCJK(candidate) != cjk {
				continue
			}
			result = append(result, candidate)
		}
	}
	return result
}

func containsCJK(value string) bool {
	for _, r := range value {
		if r >= '\u3400' && r <= '\u4DBF' || r >= '\u4E00' && r <= '\u9FFF' || r >= '\uF900' && r <= '\uFAFF' {
			return true
		}
	}
	return false
}
