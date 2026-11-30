package account

import (
	"strings"
	"testing"

	"msime/core/base/sjson"
)

func TestPrepareDiagnosticUploadRedactsAndBoundsConfig(t *testing.T) {
	var nested any = map[string]any{"leaf": "合成深层内容"}
	for range 6 {
		nested = []any{nested}
	}
	config := map[string]any{
		"accessToken": "synthetic-not-for-upload",
		"description": "\x00" + strings.Repeat("字", 400),
		"nested":      nested,
	}
	prepared, err := PrepareDiagnosticUpload("linux", "1.2.3", "one_hour", map[string]any{
		"sections": map[string]any{"config_snapshot": config},
		"counts":   map[string]any{"config_snapshot": true},
	})
	if err != nil {
		t.Fatal(err)
	}
	body := string(prepared.body)
	if strings.Contains(body, "synthetic-not-for-upload") || strings.Contains(body, "合成深层内容") ||
		!strings.Contains(body, `"accessToken":"<redacted>"`) || !strings.Contains(body, `"<truncated>"`) ||
		!strings.Contains(body, strings.Repeat("字", 341)+`"`) || strings.Contains(body, `\u0000`) {
		t.Fatal("diagnostics config did not retain the sanitized structure")
	}
}

func TestPrepareDiagnosticUploadDropsOldestEventsAcrossSections(t *testing.T) {
	stack := strings.Repeat("a", 16*1024)
	crashes := make([]map[string]any, 126)
	for index := range crashes {
		crashes[index] = map[string]any{"at": "2026-01-01T00:00:00Z", "message": "SyntheticException", "stack": stack}
	}
	perf, input := make([]map[string]any, 2000), make([]map[string]any, 2000)
	for index := range perf {
		perf[index] = map[string]any{"t_ms": uint64(index * 2), "kind": "key_down", "duration_ms": uint64(5)}
		input[index] = map[string]any{"t_ms": uint64(index*2 + 1), "kind": "key_up"}
	}
	prepared, err := PrepareDiagnosticUpload("linux", "1.2.3", "one_day", map[string]any{
		"sections": map[string]any{"crash_logs": crashes, "perf_trace": perf, "input_events": input},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(prepared.body) > maxDiagnosticUploadBytes {
		t.Fatal("prepared diagnostics exceeds the upload limit")
	}
	var payload struct {
		Sections struct {
			Performance []diagnosticEventUpload `json:"perf_trace"`
			Input       []diagnosticEventUpload `json:"input_events"`
		} `json:"sections"`
	}
	if err := sjson.Unmarshal(prepared.body, &payload); err != nil {
		t.Fatal(err)
	}
	remainingPerf, remainingInput := payload.Sections.Performance, payload.Sections.Input
	if len(remainingPerf) == 0 || len(remainingInput) == 0 || len(remainingPerf) >= len(perf) || len(remainingInput) >= len(input) {
		t.Fatal("expected trimming of both event sections")
	}
	if delta := int64(remainingPerf[0].Timestamp) - int64(remainingInput[0].Timestamp); delta != 1 && delta != -1 {
		t.Fatal("trimming did not follow the events' combined time order")
	}
	for key, kept := range map[string]int{"performance_logs": len(remainingPerf), "input_events": len(remainingInput)} {
		if got := prepared.Counts[key]; got != (diagnosticUploadCount{Kept: kept, Truncated: 2000 - kept}) {
			t.Errorf("counts for %s: %+v", key, got)
		}
	}
}
