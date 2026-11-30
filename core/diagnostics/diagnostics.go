// Package diagnostics 负责构造本机诊断快照，不读取输入文本或凭据。
package diagnostics

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/prefs"
)

const (
	MaxSourceBytes        int64 = 8 * 1024 * 1024
	MaxInputEvents              = 5000
	MaxPerformanceRecords       = 5000
	MaxCrashLogs                = 50
	MaxCrashMessageBytes        = 2 * 1024
	MaxCrashStackBytes          = 16 * 1024
	maxLineBytes                = 32 * 1024
	maxCrashFileBytes     int64 = 1 << 20
)

var eventKinds = map[string]struct{}{
	"key_down": {}, "key_up": {}, "candidate_shown": {}, "candidate_selected": {}, "commit": {}, "backspace": {}, "panel_open": {}, "panel_close": {}, "ime_start": {}, "ime_finish": {},
	"input_failure_runtime_rejected": {}, "input_failure_invalid_response": {}, "input_failure_editor_rejected": {}, "input_failure_jni_link": {},
	"voice_engine_local": {}, "voice_engine_streaming": {}, "voice_engine_platform": {}, "voice_engine_http": {}, "voice_activity_launch": {}, "voice_local_model_check": {}, "voice_local_runtime_check": {}, "voice_local_recorder_open": {}, "voice_local_native_start": {}, "voice_local_capture_start": {}, "voice_local_capture_read_failure": {}, "voice_local_capture_start_failure": {}, "voice_local_capture_exception": {}, "voice_failure_permission": {}, "voice_failure_audio": {}, "voice_failure_model": {}, "voice_failure_runtime_missing": {}, "voice_failure_runtime": {}, "voice_cancelled": {}, "voice_empty": {}, "voice_success": {}, "voice_failure_security": {}, "voice_failure_link": {}, "voice_failure_null_pointer": {}, "voice_failure_unexpected": {}, "voice_failure_network": {}, "voice_platform_server": {}, "voice_platform_client": {}, "voice_platform_busy": {}, "voice_platform_unavailable": {}, "voice_platform_other": {}, "voice_failure_response": {}, "voice_failure_timeout": {},
	"engine_session_create": {}, "engine_session_ready": {}, "ime_service_create": {}, "input_view_create": {}, "keyboard_first_draw": {}, "engine_startup_preferences": {}, "engine_startup_dictionary_sync": {}, "engine_session_main": {}, "engine_session_destroy": {}, "engine_session_live_preferences": {}, "engine_session_factory_preferences": {}, "engine_session_hinted_preferences": {},
	"touch_layout_first_drawn_twenty_six_key": {}, "touch_layout_first_drawn_nine_key": {}, "touch_layout_first_drawn_japanese_nine_key": {}, "touch_layout_first_drawn_handwriting": {}, "touch_layout_first_drawn_korean": {}, "touch_layout_first_drawn_zhuyin": {}, "touch_layout_first_drawn_stroke": {}, "touch_layout_first_drawn_zhuyin_nine_key": {}, "touch_layout_first_drawn_fourteen_key": {}, "touch_layout_first_drawn_eighteen_key": {},
	"touch_layout_created_twenty_six_key": {}, "touch_layout_created_nine_key": {}, "touch_layout_created_japanese_nine_key": {}, "touch_layout_created_handwriting": {}, "touch_layout_created_korean": {}, "touch_layout_created_zhuyin": {}, "touch_layout_created_stroke": {}, "touch_layout_created_zhuyin_nine_key": {}, "touch_layout_created_fourteen_key": {}, "touch_layout_created_eighteen_key": {},
	"touch_layout_live_twenty_six_key": {}, "touch_layout_live_nine_key": {}, "touch_layout_live_japanese_nine_key": {}, "touch_layout_live_handwriting": {}, "touch_layout_live_korean": {}, "touch_layout_live_zhuyin": {}, "touch_layout_live_stroke": {}, "touch_layout_live_zhuyin_nine_key": {}, "touch_layout_live_fourteen_key": {}, "touch_layout_live_eighteen_key": {},
	"engine_call": {}, "candidate_rendered": {},
}

type Include struct {
	sjson.DenyUnknownFields
	CrashLogs       bool `json:"crash_logs"`
	PerformanceLogs bool `json:"performance_logs"`
	InputEvents     bool `json:"input_events"`
	ConfigSnapshot  bool `json:"config_snapshot"`
}

type Sources struct {
	sjson.DenyUnknownFields
	CrashLogs       *string `json:"crash_logs"`
	PerformanceLogs *string `json:"performance_logs"`
	InputEvents     *string `json:"input_events"`
}

type Request struct {
	StateRoot   string  `json:"state_root"`
	Include     Include `json:"include"`
	Sources     Sources `json:"sources"`
	Destination *string `json:"destination"`
}

type sectionCount struct {
	Kept      int
	Dropped   int
	Truncated int
}

type section struct {
	records []map[string]any
	count   sectionCount
}

var errInvalid = errors.New("diagnostics_invalid")
var errSource = errors.New("diagnostics_source")
var errPreferences = errors.New("diagnostics_preferences")
var errWrite = errors.New("diagnostics_write")

// Build 根据请求读取、清洗并组装诊断快照。
func Build(request Request) (map[string]any, error) {
	if !filepath.IsAbs(request.StateRoot) {
		return nil, errInvalid
	}
	for _, source := range []*string{request.Sources.CrashLogs, request.Sources.PerformanceLogs, request.Sources.InputEvents} {
		if source != nil && !filepath.IsAbs(*source) {
			return nil, errInvalid
		}
	}
	var destination string
	if request.Destination != nil {
		if !filepath.IsAbs(*request.Destination) || filepath.Base(*request.Destination) == "." {
			return nil, errInvalid
		}
		if info, err := os.Stat(*request.Destination); err == nil && info.IsDir() {
			return nil, errInvalid
		}
		destination = *request.Destination
	}

	var crash, performance, input *section
	if request.Include.CrashLogs {
		value, readErr := readCrashLogs(request.Sources.CrashLogs)
		if readErr != nil {
			return nil, readErr
		}
		crash = &value
	}
	if request.Include.PerformanceLogs {
		value, readErr := readSection(request.Sources.PerformanceLogs, MaxPerformanceRecords, performanceRecord)
		if readErr != nil {
			return nil, readErr
		}
		performance = &value
	}
	if request.Include.InputEvents {
		value, readErr := readSection(request.Sources.InputEvents, MaxInputEvents, inputEventRecord)
		if readErr != nil {
			return nil, readErr
		}
		input = &value
	}
	var config any
	if request.Include.ConfigSnapshot {
		snapshot, loadErr := prefs.NewPreferencesStore(request.StateRoot).Load()
		if loadErr != nil {
			return nil, errPreferences
		}
		config = snapshot.Preferences.RedactedForDiagnostics()
	}

	counts := map[string]any{"config_snapshot": config != nil}
	if crash != nil {
		counts["crash_logs"] = countValue(crash.count)
	}
	if performance != nil {
		counts["performance_logs"] = countValue(performance.count)
	}
	if input != nil {
		counts["input_events"] = countValue(input.count)
	}
	if destination != "" {
		bytes, writeErr := writeZip(destination, counts, crash, performance, input, config)
		if writeErr != nil {
			return nil, writeErr
		}
		return map[string]any{"path": destination, "bytes": bytes, "counts": counts}, nil
	}
	sections := map[string]any{}
	if crash != nil {
		sections["crash_logs"] = crash.records
	}
	if performance != nil {
		sections["perf_trace"] = performance.records
	}
	if input != nil {
		sections["input_events"] = input.records
	}
	if config != nil {
		sections["config_snapshot"] = config
	}
	return map[string]any{"counts": counts, "sections": sections}, nil
}

func countValue(value sectionCount) map[string]any {
	return map[string]any{"kept": value.Kept, "dropped": value.Dropped, "truncated": value.Truncated}
}

func readCrashLogs(source *string) (section, error) {
	if source != nil {
		info, err := os.Lstat(*source)
		if err == nil && info.IsDir() {
			return readCrashDirectory(*source)
		}
	}
	return readSection(source, MaxCrashLogs, crashRecord)
}

func readCrashDirectory(path string) (section, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return section{}, errSource
	}
	type crashFile struct {
		path string
		when time.Time
	}
	files := make([]crashFile, 0, len(entries))
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".crash") {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			continue
		}
		files = append(files, crashFile{path: filepath.Join(path, entry.Name()), when: info.ModTime()})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].when.Before(files[j].when) })
	result := section{}
	if len(files) > MaxCrashLogs {
		result.count.Truncated = len(files) - MaxCrashLogs
		files = files[len(files)-MaxCrashLogs:]
	}
	for _, file := range files {
		handle, openErr := storage.OpenPrivateFile(file.path)
		if openErr != nil {
			result.count.Dropped++
			continue
		}
		data, readErr := io.ReadAll(io.LimitReader(handle, maxCrashFileBytes))
		_ = handle.Close()
		if readErr != nil {
			result.count.Dropped++
			continue
		}
		message, stack := splitCrashText(string(data))
		at := file.when.UTC().Format("2006-01-02T15:04:05Z")
		record, ok := sanitizedCrash(at, message, stack)
		if !ok {
			result.count.Dropped++
			continue
		}
		result.records = append(result.records, record)
	}
	result.count.Kept = len(result.records)
	return result, nil
}

func readSection(source *string, limit int, accept func([]byte) (map[string]any, bool)) (section, error) {
	result := section{}
	if source == nil {
		return result, nil
	}
	info, err := os.Lstat(*source)
	if errors.Is(err, os.ErrNotExist) {
		return result, nil
	}
	if err != nil {
		return result, errSource
	}
	if !info.Mode().IsRegular() {
		return result, errInvalid
	}
	file, err := storage.OpenPrivateFile(*source)
	if err != nil {
		return result, errSource
	}
	defer file.Close()
	if info.Size() > MaxSourceBytes {
		if _, err := file.Seek(info.Size()-MaxSourceBytes, io.SeekStart); err != nil {
			return result, errSource
		}
	}
	data, err := io.ReadAll(io.LimitReader(file, MaxSourceBytes))
	if err != nil {
		return result, errSource
	}
	if info.Size() > MaxSourceBytes {
		if newline := bytes.IndexByte(data, '\n'); newline >= 0 {
			data = data[newline+1:]
		} else {
			data = nil
		}
	}
	kept := make([]map[string]any, 0, limit)
	for _, line := range bytes.Split(data, []byte{'\n'}) {
		line = bytes.TrimSuffix(line, []byte{'\r'})
		if len(line) == 0 || len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		if len(line) > maxLineBytes {
			result.count.Dropped++
			continue
		}
		record, ok := accept(line)
		if !ok {
			result.count.Dropped++
			continue
		}
		if len(kept) == limit {
			kept = kept[1:]
			result.count.Truncated++
		}
		kept = append(kept, record)
	}
	result.records = kept
	result.count.Kept = len(kept)
	return result, nil
}

func parseObject(line []byte) (map[string]any, bool) {
	var value map[string]any
	if sjson.Unmarshal(line, &value) != nil || value == nil {
		return nil, false
	}
	return value, true
}

func inputEventRecord(line []byte) (map[string]any, bool) {
	object, ok := parseObject(line)
	if !ok {
		return nil, false
	}
	for key := range object {
		if key != "t_ms" && key != "kind" && key != "duration_ms" {
			return nil, false
		}
	}
	timestamp, ok := object["t_ms"].(uint64)
	if !ok {
		return nil, false
	}
	kind, ok := object["kind"].(string)
	if !ok {
		return nil, false
	}
	if _, known := eventKinds[kind]; !known {
		return nil, false
	}
	record := map[string]any{"t_ms": timestamp, "kind": kind}
	if duration, present := object["duration_ms"]; present {
		value, ok := duration.(uint64)
		if !ok {
			return nil, false
		}
		record["duration_ms"] = value
	}
	return record, true
}

func performanceRecord(line []byte) (map[string]any, bool) {
	object, ok := parseObject(line)
	if !ok || len(object) != 3 {
		return nil, false
	}
	if _, ok := object["duration_ms"]; !ok {
		return nil, false
	}
	return inputEventRecord(line)
}

func crashRecord(line []byte) (map[string]any, bool) {
	object, ok := parseObject(line)
	if !ok || len(object) != 3 {
		return nil, false
	}
	at, atOK := object["at"].(string)
	message, messageOK := object["message"].(string)
	stack, stackOK := object["stack"].(string)
	if !atOK || !messageOK || !stackOK || at == "" || len(at) > 64 || len(message) > MaxCrashMessageBytes || len(stack) > MaxCrashStackBytes {
		return nil, false
	}
	return sanitizedCrash(at, message, stack)
}

func splitCrashText(value string) (string, string) {
	parts := strings.SplitN(value, "\n", 2)
	if len(parts) == 1 {
		return parts[0], ""
	}
	return parts[0], parts[1]
}

func sanitizedCrash(at, message, stack string) (map[string]any, bool) {
	if strings.HasPrefix(message, "MSIME-CRASH/") {
		summary, frames := splitCrashText(stack)
		if strings.TrimSpace(summary) == "" {
			return nil, false
		}
		message, stack = summary, frames
	}
	first := strings.SplitN(message, "\n", 2)[0]
	message = exceptionType(first)
	if message == "" || !utf8.ValidString(message) {
		return nil, false
	}
	frames := make([]string, 0)
	for _, line := range strings.Split(stack, "\n") {
		trimmed := strings.TrimLeft(line, " \t")
		switch {
		case strings.HasPrefix(trimmed, "at "), strings.HasPrefix(trimmed, "... "), strings.HasPrefix(trimmed, "#"):
			frames = append(frames, line)
		case strings.HasPrefix(trimmed, "Caused by: "):
			frames = append(frames, "Caused by: "+exceptionType(strings.TrimPrefix(trimmed, "Caused by: ")))
		default:
			frames = append(frames, exceptionType(trimmed))
		}
	}
	cleaned := strings.Join(frames, "\n")
	if len(cleaned) > MaxCrashStackBytes {
		cleaned = cleaned[:MaxCrashStackBytes]
	}
	return map[string]any{"at": at, "message": message, "stack": cleaned}, true
}

func exceptionType(value string) string {
	if index := strings.IndexByte(value, ':'); index >= 0 {
		value = value[:index]
	}
	return strings.TrimSpace(value)
}

func writeZip(path string, counts map[string]any, crash, performance, input *section, config any) (uint64, error) {
	parent := filepath.Dir(path)
	directory, err := storage.OpenPrivateDirectory(parent)
	if err != nil {
		return 0, errWrite
	}
	defer directory.Close()
	var bytesOut bytes.Buffer
	writer := zip.NewWriter(&bytesOut)
	writeEntry := func(name string, data []byte) error {
		entry, err := writer.Create(name)
		if err != nil {
			return err
		}
		_, err = entry.Write(data)
		return err
	}
	manifest, err := sjson.Marshal(map[string]any{"format": "msime-diagnostics", "version": uint64(1), "counts": counts})
	if err != nil {
		return 0, errWrite
	}
	if err := writeEntry("manifest.json", manifest); err != nil {
		return 0, errWrite
	}
	if crash != nil {
		if err := writeEntry("crash_logs.ndjson", ndjson(crash.records)); err != nil {
			return 0, errWrite
		}
	}
	if performance != nil {
		if err := writeEntry("performance_logs.ndjson", ndjson(performance.records)); err != nil {
			return 0, errWrite
		}
	}
	if input != nil {
		if err := writeEntry("input_events.ndjson", ndjson(input.records)); err != nil {
			return 0, errWrite
		}
	}
	if config != nil {
		configBytes, err := sjson.Marshal(config)
		if err != nil {
			return 0, errWrite
		}
		if err := writeEntry("config_snapshot.json", configBytes); err != nil {
			return 0, errWrite
		}
	}
	if err := writer.Close(); err != nil {
		return 0, errWrite
	}
	if err := storage.ReplacePrivateFile(path, bytesOut.Bytes()); err != nil {
		return 0, errWrite
	}
	return uint64(bytesOut.Len()), nil
}

func ndjson(records []map[string]any) []byte {
	var out bytes.Buffer
	for _, record := range records {
		data, _ := sjson.Marshal(record)
		out.Write(data)
		out.WriteByte('\n')
	}
	return out.Bytes()
}

// ErrorCode exposes stable diagnostics error codes to the host adapter.
func ErrorCode(err error) string {
	switch {
	case errors.Is(err, errInvalid):
		return "diagnostics_invalid"
	case errors.Is(err, errSource):
		return "diagnostics_source"
	case errors.Is(err, errPreferences):
		return "diagnostics_preferences"
	case errors.Is(err, errWrite):
		return "diagnostics_write"
	default:
		return "diagnostics_source"
	}
}
