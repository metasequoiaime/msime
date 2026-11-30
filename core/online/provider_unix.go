//go:build unix

package online

import (
	"encoding/hex"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/text"
	"msime/core/prefs"
)

const (
	maxQueryBytes    = 131072
	maxResponseBytes = 1589248
)

type Candidate struct {
	Text   string `json:"text"`
	Source uint8  `json:"source"`
}

type cloudHTTPRequest struct {
	URL              string            `json:"url"`
	Method           string            `json:"method"`
	Headers          map[string]string `json:"headers"`
	Body             string            `json:"body_utf8"`
	TimeoutMS        uint64            `json:"timeout_ms"`
	ConnectTimeoutMS uint64            `json:"connect_timeout_ms"`
	MaxResponseBytes uint64            `json:"max_response_bytes"`
	ProviderID       string            `json:"provider_id"`
	CacheKey         string            `json:"cache_key"`
	CacheEnabled     bool              `json:"cache_enabled"`
	ResponseFormat   string            `json:"response_format"`
	ResponsePath     string            `json:"response_path"`
	CachedResponse   *string           `json:"cached_response,omitempty"`
}

type assistantConfig struct {
	Enabled        bool  `json:"enabled"`
	CandidateLimit uint8 `json:"candidate_limit"`
}

func (config *assistantConfig) UnmarshalJSON(data []byte) error {
	type plain assistantConfig
	value := plain{CandidateLimit: 3}
	if err := sjson.Unmarshal(data, &value); err != nil {
		return err
	}
	*config = assistantConfig(value)
	return nil
}

type query struct {
	Mode            string            `json:"mode,omitempty"`
	AIContext       string            `json:"ai_context,omitempty"`
	Scheme          uint8             `json:"scheme"`
	Generation      uint64            `json:"generation"`
	Identity        string            `json:"identity"`
	QueryText       string            `json:"query_text"`
	CacheKey        string            `json:"cache_key"`
	PinyinSegments  []string          `json:"pinyin_segments"`
	CloudEligible   bool              `json:"cloud_eligible"`
	AIEligible      bool              `json:"ai_eligible"`
	CloudCandidates bool              `json:"cloud_candidates"`
	CloudRequest    *cloudHTTPRequest `json:"cloud_request,omitempty"`
	SessionID       uint64            `json:"session_id"`
	AIAssistant     *assistantConfig  `json:"ai_assistant,omitempty"`
	AICacheOnly     bool              `json:"ai_cache_only,omitempty"`
}

func Query(queryBytes []byte, socketPath string) ([]Candidate, bool) {
	request, err := decodeQuery(queryBytes)
	if err != nil || !validSocketPath(socketPath) {
		return nil, false
	}
	if !request.AIEligible || request.AIAssistant == nil || !request.AIAssistant.Enabled {
		request.AIContext = ""
	}
	queryJSON, err := sjson.Marshal(struct {
		Version int    `json:"version"`
		Kind    string `json:"kind"`
		Query   query  `json:"query"`
	}{Version: 1, Kind: "online", Query: request})
	if err != nil || len(queryJSON) > maxQueryBytes {
		return nil, false
	}
	if !safeSocket(socketPath) {
		return nil, false
	}
	connection, err := net.DialTimeout("unix", socketPath, 500*time.Millisecond)
	if err != nil {
		return nil, false
	}
	defer connection.Close()
	if err := writeRequest(connection, queryJSON); err != nil {
		return nil, false
	}
	response, err := readLine(connection, providerTimeout(request))
	if err != nil {
		return nil, false
	}
	candidates := parseResponse(response, request)
	if candidates == nil {
		return nil, false
	}
	return candidates, true
}

// ValidateQuery reports the Rust boundary error for a serialized OnlineQuery.
func ValidateQuery(queryBytes []byte) string {
	if len(queryBytes) == 0 || len(queryBytes) > maxQueryBytes {
		return "invalid online provider buffer"
	}
	if _, err := decodeQuery(queryBytes); err != nil {
		return "invalid online query document"
	}
	return ""
}

// ValidateSocketPath reports the Rust boundary error for the path argument.
func ValidateSocketPath(path string) string {
	if len(path) > 4096 {
		return "invalid online provider buffer"
	}
	if !pathtrust.IsAbs(path) {
		return "socket path must be absolute"
	}
	return ""
}

func decodeQuery(queryBytes []byte) (query, error) {
	if len(queryBytes) == 0 || len(queryBytes) > maxQueryBytes {
		return query{}, errors.New("invalid online query buffer")
	}
	var members map[string]any
	if err := sjson.Unmarshal(queryBytes, &members); err != nil || members == nil {
		return query{}, errors.New("invalid online query document")
	}
	for _, name := range []string{"scheme", "generation", "identity", "query_text", "cache_key", "pinyin_segments", "cloud_eligible", "ai_eligible", "session_id"} {
		if _, ok := members[name]; !ok {
			return query{}, errors.New("invalid online query document")
		}
	}
	var request query
	if err := sjson.Unmarshal(queryBytes, &request); err != nil || !validQuery(request) {
		return query{}, errors.New("invalid online query document")
	}
	if _, present := members["cloud_candidates"]; !present {
		request.CloudCandidates = true
	}
	return request, nil
}

func writeRequest(connection net.Conn, request []byte) error {
	line := make([]byte, len(request)+1)
	copy(line, request)
	line[len(request)] = '\n'
	if err := connection.SetWriteDeadline(time.Now().Add(500 * time.Millisecond)); err != nil {
		return err
	}
	for len(line) > 0 {
		count, err := connection.Write(line)
		if err != nil {
			return err
		}
		if count == 0 {
			return errors.New("online provider write returned zero")
		}
		line = line[count:]
	}
	return nil
}

func validQuery(request query) bool {
	if request.Mode != "" && request.Mode != "pinyin" && request.Mode != "english" {
		return false
	}
	if !text.IsBoundedTextWithOptions(request.AIContext, 1024, true) || !text.IsBoundedText(request.QueryText, 4096) || !text.IsBoundedText(request.Identity, 4096) || !text.IsBoundedText(request.CacheKey, 4096) || len(request.PinyinSegments) > 128 {
		return false
	}
	for _, segment := range request.PinyinSegments {
		if segment == "" || !text.IsBoundedText(segment, 32) {
			return false
		}
	}
	return request.PinyinSegments != nil && (request.CloudRequest == nil || validCloudRequest(*request.CloudRequest))
}

func providerTimeout(request query) time.Duration {
	if request.AICacheOnly {
		return 500 * time.Millisecond
	}
	timeout := 500 * time.Millisecond
	if request.AIAssistant != nil && request.AIAssistant.Enabled && request.AIEligible {
		timeout = 9 * time.Second
	}
	if request.CloudRequest != nil {
		cloudTimeout := time.Duration(request.CloudRequest.TimeoutMS+500) * time.Millisecond
		if cloudTimeout > timeout {
			timeout = cloudTimeout
		}
	}
	return timeout
}

func readLine(connection net.Conn, timeout time.Duration) ([]byte, error) {
	return readLineLimit(connection, timeout, maxResponseBytes, false)
}

func readLineLimit(connection net.Conn, timeout time.Duration, limit int, acceptEOF bool) ([]byte, error) {
	result := make([]byte, 0, 1024)
	buffer := make([]byte, 1024)
	deadline := time.Now().Add(timeout)
	for len(result) < limit {
		if err := connection.SetReadDeadline(deadline); err != nil {
			return nil, err
		}
		count, err := connection.Read(buffer)
		if count > 0 {
			if index := indexByte(buffer[:count], '\n'); index >= 0 {
				if len(result)+index+1 > limit {
					return nil, errors.New("online provider response too large")
				}
				result = append(result, buffer[:index]...)
				return result, nil
			}
			if len(result)+count > limit {
				return nil, errors.New("online provider response too large")
			}
			result = append(result, buffer[:count]...)
		}
		if err != nil {
			if err == io.EOF && acceptEOF && len(result) > 0 {
				return result, nil
			}
			return nil, err
		}
	}
	return nil, errors.New("online provider response too large")
}

func indexByte(value []byte, target byte) int {
	for index, current := range value {
		if current == target {
			return index
		}
	}
	return -1
}

func parseResponse(data []byte, request query) []Candidate {
	var members map[string]any
	if sjson.Unmarshal(data, &members) != nil || members == nil {
		return nil
	}
	var batch struct {
		Candidates    []Candidate `json:"candidates"`
		CloudResponse *string     `json:"cloud_response"`
	}
	if _, isBatch := members["candidates"]; isBatch {
		if members["candidates"] == nil || sjson.Unmarshal(data, &batch) != nil {
			return nil
		}
		rows, ok := members["candidates"].([]any)
		if !ok {
			return nil
		}
		for _, raw := range rows {
			row, ok := raw.(map[string]any)
			if !ok {
				return nil
			}
			if _, ok := row["text"]; !ok {
				return nil
			}
			if _, ok := row["source"]; !ok {
				return nil
			}
		}
	} else {
		var single Candidate
		if _, hasText := members["text"]; !hasText {
			return nil
		}
		if _, hasSource := members["source"]; !hasSource || sjson.Unmarshal(data, &single) != nil {
			return nil
		}
		batch.Candidates = []Candidate{single}
	}
	if batch.CloudResponse != nil {
		if candidate, ok := parseCloudResponse(request.CloudRequest, *batch.CloudResponse); ok {
			batch.Candidates = append([]Candidate{{Text: candidate, Source: 0}}, batch.Candidates...)
		}
	}
	if len(batch.Candidates) > 11 {
		return nil
	}
	limit := 0
	if request.CloudCandidates && request.CloudEligible {
		limit = 1
	}
	aiLimit := 0
	if request.AIEligible && request.AIAssistant != nil && request.AIAssistant.Enabled {
		aiLimit = int(request.AIAssistant.CandidateLimit)
		if aiLimit < 1 {
			aiLimit = 1
		}
		if aiLimit > 10 {
			aiLimit = 10
		}
	}
	counts := [2]int{}
	result := make([]Candidate, 0, len(batch.Candidates))
	for _, candidate := range batch.Candidates {
		if candidate.Text == "" || !text.IsBoundedText(candidate.Text, 4096) || candidate.Source > 1 {
			return nil
		}
		allowed := (candidate.Source == 0 && limit > 0) || (candidate.Source == 1 && aiLimit > 0)
		if !allowed || contains(result, candidate.Text) {
			continue
		}
		counts[candidate.Source]++
		if candidate.Source == 0 && counts[0] > limit || candidate.Source == 1 && counts[1] > aiLimit {
			return nil
		}
		result = append(result, candidate)
	}
	return result
}

func contains(values []Candidate, text string) bool {
	for _, value := range values {
		if value.Text == text {
			return true
		}
	}
	return false
}

func safeSocket(path string) bool {
	for current := path; current != "." && current != string(filepath.Separator); current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if err != nil || (info.Mode()&os.ModeSymlink != 0 && !pathtrust.IsTrustedSystemAlias(current)) {
			return false
		}
	}
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSocket == 0 {
		return false
	}
	parent, err := os.Stat(filepath.Dir(path))
	if err != nil || !parent.IsDir() {
		return false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return false
	}
	parentStat, ok := parent.Sys().(*syscall.Stat_t)
	if !ok {
		return false
	}
	return parentStat.Uid == uint32(os.Getuid()) && stat.Uid == parentStat.Uid && parentStat.Mode&0o77 == 0
}

func validSocketPath(path string) bool {
	return len(path) <= 4096 && pathtrust.IsAbs(path)
}

func validCloudRequest(request cloudHTTPRequest) bool {
	if request.Headers == nil || !prefs.CloudCandidateValidEndpoint(request.URL) || (request.Method != "GET" && request.Method != "POST") || (request.ResponseFormat != "candidates" && request.ResponseFormat != "google" && request.ResponseFormat != "json_path") || len(request.Body) > 8192 || request.TimeoutMS < 100 || request.TimeoutMS > 10000 || request.ConnectTimeoutMS == 0 || request.ConnectTimeoutMS > request.TimeoutMS || request.MaxResponseBytes != 256*1024 || !validHex(request.ProviderID) || !validHex(request.CacheKey) || !validResponsePath(request.ResponsePath) || request.CachedResponse != nil && len(*request.CachedResponse) > 256*1024 {
		return false
	}
	if request.Method != "POST" && request.Body != "" {
		return false
	}
	if len(request.Headers) > 18 {
		return false
	}
	total := 0
	for name, value := range request.Headers {
		if name == "" || len(name) > 128 || !validHeaderName(name) || len(value) > 4096 || !text.IsBoundedText(value, 4096) || !ascii(value) {
			return false
		}
		lower := strings.ToLower(name)
		for _, forbidden := range []string{"host", "cookie", "cookie2", "content-length", "connection", "transfer-encoding", "proxy-authorization", "proxy-connection", "accept-encoding"} {
			if lower == forbidden {
				return false
			}
		}
		total += len(name) + len(value)
		if total > 4352 {
			return false
		}
	}
	return true
}

func validHex(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func validResponsePath(path string) bool {
	if path == "" || len(path) > 128 || strings.Count(path, ".") >= 16 {
		return false
	}
	for _, segment := range strings.Split(path, ".") {
		if segment == "" || !text.IsASCIIIdentifier(segment) {
			return false
		}
	}
	return true
}

func validHeaderName(value string) bool {
	for i := range value {
		if !strings.ContainsRune("!#$%&'*+-.^_`|~", rune(value[i])) && !(value[i] >= 'a' && value[i] <= 'z') && !(value[i] >= 'A' && value[i] <= 'Z') && !(value[i] >= '0' && value[i] <= '9') {
			return false
		}
	}
	return true
}

func ascii(value string) bool {
	for i := range value {
		if value[i] >= 128 {
			return false
		}
	}
	return true
}

func parseCloudResponse(request *cloudHTTPRequest, body string) (string, bool) {
	if request == nil || !validCloudRequest(*request) || len(body) > 256*1024 {
		return "", false
	}
	if request.ResponseFormat == "google" {
		var root []any
		if sjson.Unmarshal([]byte(body), &root) != nil || len(root) < 2 {
			return "", false
		}
		if status, ok := root[0].(string); !ok || status != "SUCCESS" {
			return "", false
		}
		return cloudText(rootAt(root, 1, 0, 1, 0))
	}
	var root any
	if sjson.Unmarshal([]byte(body), &root) != nil {
		return "", false
	}
	var value any
	if request.ResponseFormat == "candidates" {
		object, ok := root.(map[string]any)
		if !ok {
			return "", false
		}
		rows, ok := object["candidates"].([]any)
		if !ok || len(rows) == 0 {
			return "", false
		}
		row, ok := rows[0].(map[string]any)
		if !ok {
			return "", false
		}
		value = row["text"]
	} else if request.ResponseFormat == "json_path" {
		value = root
		for _, segment := range strings.Split(request.ResponsePath, ".") {
			switch current := value.(type) {
			case map[string]any:
				value = current[segment]
			case []any:
				index, err := strconv.Atoi(segment)
				if err != nil || index < 0 || index >= len(current) {
					return "", false
				}
				value = current[index]
			default:
				return "", false
			}
		}
	} else {
		return "", false
	}
	return cloudText(value)
}

func rootAt(root any, indexes ...int) any {
	value := root
	for _, index := range indexes {
		rows, ok := value.([]any)
		if !ok || index < 0 || index >= len(rows) {
			return nil
		}
		value = rows[index]
	}
	return value
}

func cloudText(value any) (string, bool) {
	textValue, ok := value.(string)
	if !ok || !text.IsBoundedText(textValue, 512) {
		return "", false
	}
	textValue = strings.TrimSpace(textValue)
	if textValue == "" || !text.IsBoundedText(textValue, 512) {
		return "", false
	}
	return textValue, true
}
