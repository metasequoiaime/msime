package svc

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"msime/core/wire"
)

func typingStatisticsRequest(t *testing.T, directory string, action any, status bool) []byte {
	t.Helper()
	request, err := json.Marshal(map[string]any{"directory": directory, "action": action, "status": status})
	if err != nil {
		t.Fatal(err)
	}
	return request
}

func typingStatisticsCall(t *testing.T, directory string, action any, status bool) map[string]any {
	t.Helper()
	value := typingStatistics(&Request{Method: "typing_statistics", Params: typingStatisticsRequest(t, directory, action, status)}, &Deps{})
	var envelope map[string]any
	if err := json.Unmarshal(value, &envelope); err != nil {
		t.Fatalf("response = %s: %v", value, err)
	}
	if envelope["ok"] != true {
		t.Fatalf("action %#v response = %s", action, value)
	}
	return envelope["value"].(map[string]any)
}

func TestTypingStatisticsFreshLoadAndStatus(t *testing.T) {
	directory := t.TempDir()
	statistics := typingStatisticsCall(t, directory, map[string]any{"operation": "load"}, false)
	if statistics["enabled"] != false || statistics["total"] != float64(0) || statistics["retention"] != "forever" {
		t.Fatalf("fresh statistics = %#v", statistics)
	}
	status := typingStatisticsCall(t, directory, map[string]any{"operation": "load"}, true)
	if status["availability"] != "neverWritten" || status["lastWrittenMs"] != nil {
		t.Fatalf("fresh status = %#v", status)
	}
	if _, err := os.Stat(filepath.Join(directory, "typing-statistics.json")); !os.IsNotExist(err) {
		t.Fatalf("fresh load wrote statistics file: %v", err)
	}
}

func TestTypingStatisticsSetEnabledAndReset(t *testing.T) {
	directory := t.TempDir()
	set := typingStatisticsCall(t, directory, map[string]any{"operation": "set_enabled", "enabled": true}, true)
	if set["availability"] != "ready" || set["lastWrittenMs"] == nil || set["statistics"].(map[string]any)["enabled"] != true {
		t.Fatalf("set status = %#v", set)
	}
	document := set["statistics"].(map[string]any)
	if document["total"] != float64(0) {
		t.Fatalf("set document = %#v", document)
	}
	if err := os.WriteFile(filepath.Join(directory, "typing-statistics.json"), []byte(`{"enabled":true,"total":9,"days":{"2026-11-19":9},"detail":{"characters":{"a":9},"sources":{"english":9}},"dailyDetails":{"2026-11-19":{"characters":{"a":9},"sources":{"english":9}}},"selections":{"ranks":[9],"beyond":2},"dailyActiveMs":{"2026-11-19":3},"dailyHours":{"2026-11-19":[9]},"lastCommitMs":4,"dailyKeys":{"2026-11-19":{"KeyA":9}},"retention":"30d","lastPrunedDay":"2026-11-19","efficiency":{"commits":9},"dailyVoiceMs":{"2026-11-19":4},"achievements":{"first":"2026-11-19"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	reset := typingStatisticsCall(t, directory, map[string]any{"operation": "reset"}, false)
	if reset["enabled"] != true || reset["total"] != float64(0) || reset["days"].(map[string]any) == nil || reset["retention"] != "forever" {
		t.Fatalf("reset document = %#v", reset)
	}
	if reset["generation"] == nil || reset["generation"] == float64(0) {
		t.Fatalf("reset did not publish a non-zero generation = %#v", reset)
	}
	if _, ok := reset["efficiency"]; ok {
		t.Fatalf("reset kept efficiency = %#v", reset)
	}
}

func TestTypingStatisticsSetRetentionPrunesOldDays(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "typing-statistics.json"), []byte(`{"enabled":true,"total":5,"days":{"2026-10-01":2,"2026-11-01":3},"detail":{"characters":{"a":5},"sources":{"english":5}},"dailyDetails":{"2026-10-01":{"characters":{"a":2},"sources":{"english":2}},"2026-11-01":{"characters":{"a":3},"sources":{"english":3}}},"dailyActiveMs":{"2026-10-01":1,"2026-11-01":2},"retention":"forever","lastPrunedDay":""}`), 0o600); err != nil {
		t.Fatal(err)
	}
	result := typingStatisticsCall(t, directory, map[string]any{"operation": "set_retention", "retention": "30d", "day": "2026-11-19"}, false)
	if result["retention"] != "30d" || result["lastPrunedDay"] != "2026-11-19" || result["total"] != float64(3) {
		t.Fatalf("retention result = %#v", result)
	}
	if _, ok := result["days"].(map[string]any)["2026-10-01"]; ok {
		t.Fatalf("old day retained = %#v", result["days"])
	}
	if result["detail"].(map[string]any)["characters"].(map[string]any)["a"] != float64(3) {
		t.Fatalf("detail after retention = %#v", result["detail"])
	}
}

func TestTypingStatisticsRecordsVoiceAndSkin(t *testing.T) {
	directory := t.TempDir()
	typingStatisticsCall(t, directory, map[string]any{"operation": "set_enabled", "enabled": true}, false)
	voice := typingStatisticsCall(t, directory, map[string]any{"operation": "record_voice", "day": "2026-11-19", "milliseconds": 1500}, false)
	if voice["recorded"] != float64(1500) {
		t.Fatalf("voice result = %#v", voice)
	}
	voice = typingStatisticsCall(t, directory, map[string]any{"operation": "record_voice", "day": "2026-11-19", "milliseconds": 1500}, false)
	if voice["recorded"] != float64(1500) {
		t.Fatalf("second voice result = %#v", voice)
	}
	skin := typingStatisticsCall(t, directory, map[string]any{"operation": "record_skin", "id": "chunya"}, false)
	if skin["recorded"] != true {
		t.Fatalf("skin result = %#v", skin)
	}
	skin = typingStatisticsCall(t, directory, map[string]any{"operation": "record_skin", "id": "chunya"}, false)
	if skin["recorded"] != false {
		t.Fatalf("duplicate skin result = %#v", skin)
	}
	status := typingStatistics(&Request{Method: "typing_statistics", Params: typingStatisticsRequest(t, directory, map[string]any{"operation": "record_voice", "day": "2026-11-19", "milliseconds": 1}, true)}, &Deps{})
	if string(status) != `{"error":"typing statistics status applies to load, set_enabled, set_retention and reset","ok":false}` {
		t.Fatalf("voice status response = %s", status)
	}
}

func TestTypingStatisticsRecordsGraphemesAndFlushesPendingCommits(t *testing.T) {
	directory := t.TempDir()
	typingStatisticsCall(t, directory, map[string]any{"operation": "set_enabled", "enabled": true}, false)
	recorded := typingStatisticsCall(t, directory, map[string]any{
		"operation": "record",
		"text":      "合成🌲abc",
		"source":    "handwriting",
		"day":       "2026-11-19",
		"hour":      9,
	}, false)
	if recorded["recorded"] != float64(6) || recorded["milestone"] != nil {
		t.Fatalf("record result = %#v", recorded)
	}
	loaded := typingStatisticsCall(t, directory, map[string]any{"operation": "load"}, false)
	if loaded["total"] != float64(6) {
		t.Fatalf("load did not flush pending commit = %#v", loaded)
	}
	detail := loaded["detail"].(map[string]any)["characters"].(map[string]any)
	if detail["han"] != float64(2) || detail["emoji"] != float64(1) || detail["latin"] != float64(3) {
		t.Fatalf("character categories = %#v", detail)
	}
	sources := loaded["detail"].(map[string]any)["sources"].(map[string]any)
	if sources["handwriting"] != float64(6) {
		t.Fatalf("source categories = %#v", sources)
	}
	hours := loaded["dailyHours"].(map[string]any)["2026-11-19"].([]any)
	if hours[9] != float64(6) {
		t.Fatalf("hour buckets = %#v", hours)
	}
}

func TestTypingStatisticsFlushReturnsNullAndDoesNotFallback(t *testing.T) {
	directory := t.TempDir()
	typingStatisticsCall(t, directory, map[string]any{"operation": "set_enabled", "enabled": true}, false)
	typingStatisticsCall(t, directory, map[string]any{
		"operation": "record", "text": "合成", "source": "quanpin", "day": "2026-11-19",
	}, false)
	response := typingStatistics(&Request{Method: "typing_statistics", Params: typingStatisticsRequest(t, directory, map[string]any{"operation": "flush"}, false)}, &Deps{})
	if string(response) != `{"ok":true,"value":null}` {
		t.Fatalf("flush response = %s", response)
	}
	response = typingStatistics(&Request{Method: "typing_statistics", Params: typingStatisticsRequest(t, directory, map[string]any{"operation": "flush"}, false)}, &Deps{})
	if string(response) != `{"ok":true,"value":null}` {
		t.Fatalf("empty flush response = %s", response)
	}
}

func TestTypingStatisticsRecordRejectsInvalidInput(t *testing.T) {
	directory := t.TempDir()
	for _, action := range []map[string]any{
		{"operation": "record", "text": "合成", "source": "future", "day": "2026-11-19"},
		{"operation": "record", "text": "合成", "source": "quanpin", "day": "2026-11-19", "hour": -1},
		{"operation": "record", "text": "合成", "source": "quanpin", "day": "2026-02-30"},
		{"operation": "record", "text": strings.Repeat("a", typingStatisticsMaxCommitBytes+1), "source": "english", "day": "2026-11-19"},
	} {
		response := typingStatistics(&Request{Method: "typing_statistics", Params: typingStatisticsRequest(t, directory, action, false)}, &Deps{})
		if strings.Contains(string(response), `"ok":true`) {
			t.Errorf("invalid record %#v unexpectedly succeeded: %s", action, response)
		}
	}
}

func TestTypingStatisticsRejectsInvalidVoiceAndSkin(t *testing.T) {
	directory := t.TempDir()
	for _, action := range []map[string]any{
		{"operation": "record_voice", "day": "2026-02-30", "milliseconds": 1},
		{"operation": "record_voice", "day": "2026-11-19", "milliseconds": 0},
		{"operation": "record_voice", "day": "2026-11-19", "milliseconds": 600001},
		{"operation": "record_skin", "id": "../unsafe"},
	} {
		response := typingStatistics(&Request{Method: "typing_statistics", Params: typingStatisticsRequest(t, directory, action, false)}, &Deps{})
		if strings.Contains(string(response), `"ok":true`) {
			t.Errorf("action %#v unexpectedly succeeded: %s", action, response)
		}
	}
}

func TestTypingStatisticsRecordsKeyPresses(t *testing.T) {
	directory := t.TempDir()
	typingStatisticsCall(t, directory, map[string]any{"operation": "set_enabled", "enabled": true}, false)
	result := typingStatisticsCall(t, directory, map[string]any{"operation": "record_keys", "day": "2026-11-19", "keys": map[string]any{"KeyA": 3, "Space": 2, "Nine1": 1}}, false)
	if result["recorded"] != float64(6) {
		t.Fatalf("keys result = %#v", result)
	}
	loaded := typingStatisticsCall(t, directory, map[string]any{"operation": "load"}, false)
	dayKeys := loaded["dailyKeys"].(map[string]any)["2026-11-19"].(map[string]any)
	if dayKeys["KeyA"] != float64(3) || dayKeys["Space"] != float64(2) || dayKeys["Nine1"] != float64(1) {
		t.Fatalf("daily keys = %#v", dayKeys)
	}
	for _, keys := range []map[string]any{nil, {"KeyA": 0}, {"Unknown": 1}} {
		action := map[string]any{"operation": "record_keys", "day": "2026-11-19", "keys": keys}
		response := typingStatistics(&Request{Method: "typing_statistics", Params: typingStatisticsRequest(t, directory, action, false)}, &Deps{})
		if strings.Contains(string(response), `"ok":true`) {
			t.Errorf("invalid keys %#v unexpectedly succeeded: %s", keys, response)
		}
	}
}

func TestTypingStatisticsKnownKeysMatchTheRustContract(t *testing.T) {
	if len(typingStatisticsKnownKeys) != 159 {
		t.Fatalf("known key count = %d, want 159", len(typingStatisticsKnownKeys))
	}
	for _, key := range []string{"KeyA", "Digit9", "Backspace", "Nine1", "SoftVoice", "FourteenQW", "EighteenM"} {
		if _, ok := typingStatisticsKnownKeys[key]; !ok {
			t.Errorf("missing known key %s", key)
		}
	}
}

func TestTypingStatisticsSummaryUsesGoMetrics(t *testing.T) {
	directory := t.TempDir()
	document := `{"enabled":true,"total":12,"days":{"2026-11-18":5,"2026-11-19":7},"detail":{"characters":{"han":12},"sources":{"quanpin":12}},"dailyDetails":{"2026-11-18":{"characters":{"han":5},"sources":{"quanpin":5}},"2026-11-19":{"characters":{"han":7},"sources":{"quanpin":7}}},"selections":{"ranks":[6,1],"beyond":0},"dailyActiveMs":{"2026-11-19":60000},"dailyHours":{"2026-11-19":[7]},"dailyKeys":{"2026-11-19":{"KeyA":7,"Backspace":1}},"efficiency":{"commits":4,"prediction_commits":1},"longestRun":{"characters":7,"day":"2026-11-19"},"dailyVoiceMs":{},"skinsTried":[],"achievements":{}}`
	if err := os.WriteFile(filepath.Join(directory, "typing-statistics.json"), []byte(document), 0o600); err != nil {
		t.Fatal(err)
	}
	summary := typingStatisticsCall(t, directory, map[string]any{"operation": "summary", "day": "2026-11-19", "user_words": 3}, false)
	overview := summary["overview"].(map[string]any)
	if overview["week_total"] != float64(12) || overview["current_streak"] != float64(2) {
		t.Fatalf("overview = %#v", overview)
	}
	keys := summary["keys"].(map[string]any)
	if keys["backspace_rate"] != float64(1)/8 || keys["prediction_rate"] != float64(1)/4 {
		t.Fatalf("keys = %#v", keys)
	}
	if len(summary["achievements"].([]any)) != 16 {
		t.Fatalf("achievements = %#v", summary["achievements"])
	}
}

func TestTypingStatisticsRejectsKeyCountOverflowAsOneBatch(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "typing-statistics.json"), []byte(`{"enabled":true,"dailyKeys":{"2026-11-19":{"KeyA":9000000000000000}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	response := typingStatistics(&Request{Method: "typing_statistics", Params: typingStatisticsRequest(t, directory, map[string]any{"operation": "record_keys", "day": "2026-11-19", "keys": map[string]any{"KeyA": 1}}, false)}, &Deps{})
	if string(response) != `{"error":"typing statistics count exhausted","ok":false}` {
		t.Fatalf("overflow response = %s", response)
	}
	loaded := typingStatisticsCall(t, directory, map[string]any{"operation": "load"}, false)
	if loaded["dailyKeys"].(map[string]any)["2026-11-19"].(map[string]any)["KeyA"] != float64(9000000000000000) {
		t.Fatalf("overflow changed document = %#v", loaded["dailyKeys"])
	}
}

func TestTypingStatisticsRejectsMalformedStorageAndRequest(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "typing-statistics.json")
	for _, document := range []string{`null`, `[]`, `{"enabled":"yes"}`, strings.Repeat("x", typingStatisticsDocumentLimit+1)} {
		if err := os.WriteFile(path, []byte(document), 0o600); err != nil {
			t.Fatal(err)
		}
		got := typingStatistics(&Request{Method: "typing_statistics", Params: typingStatisticsRequest(t, directory, map[string]any{"operation": "load"}, false)}, &Deps{})
		if string(got) != `{"error":"storage","ok":false}` {
			t.Errorf("document %q response = %s", document[:min(len(document), 20)], got)
		}
	}
	for _, test := range []struct {
		request string
		want    string
	}{
		{`null`, `{"error":"invalid typing statistics request","ok":false}`},
		{`{}`, `{"error":"invalid typing statistics request","ok":false}`},
		{`{"directory":"relative","action":{"operation":"load"}}`, `{"error":"invalid typing statistics directory","ok":false}`},
		{`{"directory":"/state","action":{"operation":"load","extra":true}}`, `{"error":"invalid typing statistics request","ok":false}`},
	} {
		got := typingStatistics(&Request{Method: "typing_statistics", Params: []byte(test.request)}, &Deps{})
		if string(got) != test.want {
			t.Errorf("request %s response = %s", test.request, got)
		}
	}
}

func TestTypingStatisticsUnsupportedActionIsRejectedWithoutRust(t *testing.T) {
	fallback := &typingStatisticsRustRecorder{}
	c := wire.New(wire.Options{})
	defer c.Close()
	typingStatisticsRegister(c, &Deps{Rust: fallback})
	raw, err := c.Call(context.Background(), "typing_statistics", []byte(`{"directory":"/state","action":{"operation":"future"}}`))
	if err != nil || string(raw) != `{"error":"invalid typing statistics request","ok":false}` || fallback.called {
		t.Fatalf("response = %s, err=%v, rust=%v", raw, err, fallback.called)
	}
}

type typingStatisticsRustRecorder struct{ called bool }

func (r *typingStatisticsRustRecorder) Call(context.Context, string, []byte) ([]byte, error) {
	r.called = true
	return []byte(`{"ok":true,"value":{"from":"rust"}}`), nil
}

func TestTypingStatisticsUploadStatusAndToggleUseGoState(t *testing.T) {
	directory := t.TempDir()
	status := typingStatisticsCall(t, directory, map[string]any{"operation": "upload_status"}, false)
	if status["enabled"] != false || status["lastUploadMs"] != nil {
		t.Fatalf("fresh upload status = %#v", status)
	}
	if _, err := os.Stat(filepath.Join(directory, "typing-statistics-upload.json")); !os.IsNotExist(err) {
		t.Fatalf("fresh upload status wrote state: %v", err)
	}
	status = typingStatisticsCall(t, directory, map[string]any{"operation": "set_upload_enabled", "enabled": true}, false)
	if status["enabled"] != true || status["lastUploadMs"] != nil {
		t.Fatalf("enabled upload status = %#v", status)
	}
	state, err := os.ReadFile(filepath.Join(directory, "typing-statistics-upload.json"))
	if err != nil || !strings.Contains(string(state), `"device":"`) {
		t.Fatalf("upload state = %s err=%v", state, err)
	}
	status = typingStatisticsCall(t, directory, map[string]any{"operation": "upload_status"}, false)
	if status["enabled"] != true || status["lastUploadMs"] != nil {
		t.Fatalf("reloaded upload status = %#v", status)
	}
	status = typingStatisticsCall(t, directory, map[string]any{"operation": "set_upload_enabled", "enabled": false}, false)
	if status["enabled"] != false || status["lastUploadMs"] != nil {
		t.Fatalf("disabled upload status = %#v", status)
	}
}

func TestTypingStatisticsUploadStateRejectsStatusFlag(t *testing.T) {
	directory := t.TempDir()
	response := typingStatistics(&Request{Method: "typing_statistics", Params: typingStatisticsRequest(t, directory, map[string]any{"operation": "upload_status"}, true)}, &Deps{})
	if string(response) != `{"error":"typing statistics status applies to load, set_enabled, set_retention and reset","ok":false}` {
		t.Fatalf("upload status response = %s", response)
	}
}

func TestTypingStatisticsUploadRequestBuildsLocalPayloadAndRecordsSuccess(t *testing.T) {
	directory := t.TempDir()
	typingStatisticsCall(t, directory, map[string]any{"operation": "set_enabled", "enabled": true}, false)
	document := map[string]any{
		"enabled": true,
		"total":   uint64(7),
		"days": map[string]any{
			"2026-11-19": uint64(3),
			"2026-11-20": uint64(4),
		},
		"dailyActiveMs": map[string]any{"2026-11-19": uint64(2500)},
		"dailyHours":    map[string]any{"2026-11-19": make([]uint64, 24)},
		"dailyDetails": map[string]any{
			"2026-11-19": map[string]any{
				"characters": map[string]any{"han": uint64(3)},
				"sources":    map[string]any{"quanpin": uint64(3)},
			},
		},
		"selections": map[string]any{"ranks": []uint64{2, 1}, "beyond": uint64(0)},
	}
	data, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "typing-statistics.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(directory, "typing-statistics.json"), 0o600); err != nil {
		t.Fatal(err)
	}
	typingStatisticsCall(t, directory, map[string]any{"operation": "set_upload_enabled", "enabled": true}, false)
	stateData, err := os.ReadFile(filepath.Join(directory, "typing-statistics-upload.json"))
	if err != nil {
		t.Fatal(err)
	}
	var state struct {
		Device string `json:"device"`
	}
	if err := json.Unmarshal(stateData, &state); err != nil || state.Device == "" {
		t.Fatalf("upload state = %s err=%v", stateData, err)
	}
	request := typingStatisticsCall(t, directory, map[string]any{"operation": "upload_request", "day": "2026-11-21", "platform": "synthetic", "force": true}, false)
	if request["method"] != "PUT" || request["path"] != "/v1/users/me/typing-statistics" || request["device"] != state.Device {
		t.Fatalf("upload request = %#v", request)
	}
	body := request["body"].(map[string]any)
	if body["platform"] != "" || len(body["days"].([]any)) != 2 {
		t.Fatalf("upload body = %#v", body)
	}
	if body["selections"].(map[string]any)["beyond"] != float64(0) {
		t.Fatalf("upload selections = %#v", body["selections"])
	}
	result := typingStatisticsCall(t, directory, map[string]any{"operation": "upload_succeeded", "device": state.Device}, false)
	if result["enabled"] != true || result["lastUploadMs"] == nil {
		t.Fatalf("upload success status = %#v", result)
	}
	status := typingStatisticsCall(t, directory, map[string]any{"operation": "upload_status"}, false)
	if status["lastUploadMs"] == nil {
		t.Fatalf("reloaded upload status = %#v", status)
	}
}

func TestTypingStatisticsUploadRequestSkipsWhenNoData(t *testing.T) {
	directory := t.TempDir()
	typingStatisticsCall(t, directory, map[string]any{"operation": "set_upload_enabled", "enabled": true}, false)
	result := typingStatisticsCall(t, directory, map[string]any{"operation": "upload_request", "day": "2026-11-21", "platform": "windows", "force": true}, false)
	if result["skip"] != "nothing" {
		t.Fatalf("empty upload request = %#v", result)
	}
}
