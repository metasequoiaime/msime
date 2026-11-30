package account

import (
	"context"
	"maps"
	"math"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/text"
)

const maxDiagnosticUploadBytes = 2 * 1024 * 1024

var diagnosticLabelPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$`)

type diagnosticUploadCount struct {
	Dropped   int `json:"dropped"`
	Kept      int `json:"kept"`
	Truncated int `json:"truncated"`
}

type DiagnosticUpload struct {
	body   []byte
	Counts map[string]any
}

type DiagnosticUploadReceipt struct {
	_         serde.Serde `serde:"DiagnosticUploadReceipt"`
	ID        string      `serde:"id"`
	MCPURL    string      `serde:"mcp_url"`
	Token     string      `serde:"token"`
	ExpiresAt string      `serde:"expires_at"`
}

func ValidDiagnosticUploadMetadata(platform, appVersion, ttl string) bool {
	return diagnosticLabelPattern.MatchString(platform) && diagnosticLabelPattern.MatchString(appVersion) &&
		(ttl == "one_hour" || ttl == "one_day" || ttl == "seven_days")
}

// PrepareDiagnosticUpload 把本地诊断包重建为云端支持的四类数据。
func PrepareDiagnosticUpload(platform, appVersion, ttl string, bundle map[string]any) (DiagnosticUpload, error) {
	if !ValidDiagnosticUploadMetadata(platform, appVersion, ttl) {
		return DiagnosticUpload{}, Invalid
	}
	sections, _ := bundle["sections"].(map[string]any)
	localCounts, _ := bundle["counts"].(map[string]any)
	hasConfig, _ := localCounts["config_snapshot"].(bool)
	counts := map[string]any{"config_snapshot": hasConfig}
	rebuilt := make(map[string]any, len(sections))
	if source, ok := sections["crash_logs"].([]map[string]any); ok {
		records, count := rebuildDiagnosticCrashes(source, diagnosticCount(localCounts["crash_logs"]))
		rebuilt["crash_logs"], counts["crash_logs"] = records, count
	}
	if config, ok := sections["config_snapshot"]; ok {
		object, _ := config.(map[string]any)
		entries := 0
		rebuilt["config_snapshot"] = rebuildDiagnosticConfig(object, 1, &entries)
	}

	perf := rebuildDiagnosticEvents(sections, localCounts, "perf_trace", "performance_logs", true)
	input := rebuildDiagnosticEvents(sections, localCounts, "input_events", "input_events", false)
	if len(rebuilt) == 0 && perf == nil && input == nil {
		return DiagnosticUpload{}, Invalid
	}
	for {
		perf.publish(rebuilt, counts)
		input.publish(rebuilt, counts)
		body, err := sjson.Marshal(struct {
			AppVersion string         `json:"app_version"`
			Platform   string         `json:"platform"`
			Sections   map[string]any `json:"sections"`
			TTL        string         `json:"ttl"`
		}{appVersion, platform, rebuilt, ttl})
		if err != nil {
			return DiagnosticUpload{}, Invalid
		}
		excess := len(body) - maxDiagnosticUploadBytes
		if excess <= 0 {
			return DiagnosticUpload{body: body, Counts: counts}, nil
		}
		oldest := perf
		if oldest.length() == 0 {
			oldest = input
		}
		if oldest.length() == 0 {
			return DiagnosticUpload{}, TooLarge()
		}
		sample, err := sjson.Marshal(oldest.records[0])
		if err != nil {
			return DiagnosticUpload{}, Invalid
		}
		recordBytes := len(sample) + 1
		removals := min((excess+recordBytes-1)/recordBytes, perf.length()+input.length())
		for range removals {
			if perf.length() != 0 && (input.length() == 0 || perf.records[0].Timestamp <= input.records[0].Timestamp) {
				perf.trim(1)
			} else {
				input.trim(1)
			}
		}
	}
}

func diagnosticCount(raw any) diagnosticUploadCount {
	initial, _ := raw.(map[string]any)
	dropped, _ := initial["dropped"].(int)
	truncated, _ := initial["truncated"].(int)
	return diagnosticUploadCount{Dropped: dropped, Truncated: truncated}
}

type diagnosticEventUpload struct {
	Duration  *uint64 `json:"duration_ms,omitempty"`
	Kind      string  `json:"kind"`
	Timestamp uint64  `json:"t_ms"`
}

type diagnosticEventSection struct {
	sectionKey string
	countKey   string
	records    []diagnosticEventUpload
	count      diagnosticUploadCount
}

func (s *diagnosticEventSection) length() int {
	if s == nil {
		return 0
	}
	return len(s.records)
}

func (s *diagnosticEventSection) trim(n int) {
	s.records = s.records[n:]
	s.count.Truncated += n
}

func (s *diagnosticEventSection) publish(sections, counts map[string]any) {
	if s != nil {
		s.count.Kept = len(s.records)
		sections[s.sectionKey], counts[s.countKey] = s.records, s.count
	}
}

func rebuildDiagnosticEvents(sections, counts map[string]any, sectionKey, countKey string, durationRequired bool) *diagnosticEventSection {
	records, ok := sections[sectionKey].([]map[string]any)
	if !ok {
		return nil
	}
	s := &diagnosticEventSection{sectionKey: sectionKey, countKey: countKey, records: make([]diagnosticEventUpload, 0, len(records)), count: diagnosticCount(counts[countKey])}
	for _, value := range records {
		kind, _ := value["kind"].(string)
		timestamp, ok := value["t_ms"].(uint64)
		if !ok || timestamp > math.MaxInt64 || !validDiagnosticUploadEvent(kind) {
			s.count.Dropped++
			continue
		}
		event := diagnosticEventUpload{Kind: kind, Timestamp: timestamp}
		if raw, present := value["duration_ms"]; present || durationRequired {
			duration, valid := raw.(uint64)
			if present && (!valid || duration > math.MaxInt64) {
				s.count.Dropped++
				continue
			}
			event.Duration = &duration
		}
		s.records = append(s.records, event)
	}
	if len(s.records) > 5000 {
		s.trim(len(s.records) - 5000)
	}
	return s
}

func validDiagnosticUploadEvent(kind string) bool {
	switch kind {
	case "key_down", "key_up", "candidate_shown", "candidate_selected", "commit", "backspace", "panel_open", "panel_close", "ime_start", "ime_finish":
		return true
	default:
		return false
	}
}

type diagnosticCrashUpload struct {
	At      string `json:"at"`
	Message string `json:"message"`
	Stack   string `json:"stack"`
}

func rebuildDiagnosticCrashes(source []map[string]any, count diagnosticUploadCount) ([]diagnosticCrashUpload, diagnosticUploadCount) {
	type crash struct {
		record diagnosticCrashUpload
		at     time.Time
	}
	records := make([]crash, 0, len(source))
	for _, value := range source {
		at, _ := value["at"].(string)
		timestamp, ok := parseAccountTimestamp(at)
		message, messageOK := value["message"].(string)
		stack, stackOK := value["stack"].(string)
		if !ok || !messageOK || !stackOK || strings.IndexByte(message, 0) >= 0 || strings.IndexByte(stack, 0) >= 0 {
			count.Dropped++
			continue
		}
		records = append(records, crash{
			at: timestamp,
			record: diagnosticCrashUpload{
				At: timestamp.Format(time.RFC3339Nano), Message: truncateDiagnosticText(message, 2*1024), Stack: truncateDiagnosticText(stack, 16*1024),
			},
		})
	}
	sort.SliceStable(records, func(i, j int) bool { return records[i].at.Before(records[j].at) })
	if len(records) > 200 {
		discard := len(records) - 200
		count.Truncated += discard
		records = records[discard:]
	}
	result := make([]diagnosticCrashUpload, len(records))
	for index, record := range records {
		result[index] = record.record
	}
	count.Kept = len(result)
	return result, count
}

func rebuildDiagnosticConfig(value any, depth int, entries *int) any {
	switch node := value.(type) {
	case map[string]any:
		if depth >= 8 && len(node) != 0 {
			return "<truncated>"
		}
		output := make(map[string]any)
		for _, key := range slices.Sorted(maps.Keys(node)) {
			if *entries >= 2000 {
				break
			}
			if len(key) > 128 || strings.IndexByte(key, 0) >= 0 {
				continue
			}
			(*entries)++
			lower := strings.ToLower(key)
			if strings.Contains(lower, "token") || strings.Contains(lower, "secret") || strings.Contains(lower, "password") ||
				strings.Contains(lower, "api_key") || strings.HasSuffix(lower, "key") {
				output[key] = "<redacted>"
			} else {
				output[key] = rebuildDiagnosticConfig(node[key], depth+1, entries)
			}
		}
		return output
	case []any:
		if depth >= 8 && len(node) != 0 {
			return "<truncated>"
		}
		output := make([]any, 0, min(len(node), 2000-*entries))
		for _, child := range node {
			if *entries >= 2000 {
				break
			}
			(*entries)++
			output = append(output, rebuildDiagnosticConfig(child, depth+1, entries))
		}
		return output
	case string:
		return truncateDiagnosticText(strings.ReplaceAll(node, "\x00", ""), 1024)
	default:
		return value
	}
}

func truncateDiagnosticText(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	for !utf8.RuneStart(value[limit]) {
		limit--
	}
	return value[:limit]
}

func (c *BackendClient) SendDiagnosticUpload(ctx context.Context, upload DiagnosticUpload, token string) (DiagnosticUploadReceipt, error) {
	if !text.IsLowerHex(token, 64) || len(upload.body) == 0 {
		return DiagnosticUploadReceipt{}, Invalid
	}
	policy := diagnosticsManagementPolicy(diagnosticsManagementLimit)
	policy.requestLimit = maxDiagnosticUploadBytes
	body, err := c.requestDetailed(ctx, http.MethodPost, diagnosticsPath, &token, upload.body, policy)
	if err != nil {
		return DiagnosticUploadReceipt{}, err
	}
	var receipt DiagnosticUploadReceipt
	if serde.Parse(body, &receipt) != nil || !text.IsLowerHex(receipt.ID, 24) ||
		!strings.HasPrefix(receipt.MCPURL, "https://") || !text.IsBoundedText(receipt.MCPURL, 512) ||
		!validDiagnosticToken(receipt.Token) || !validAccountTimestamp(receipt.ExpiresAt) {
		return DiagnosticUploadReceipt{}, Unavailable
	}
	return receipt, nil
}
