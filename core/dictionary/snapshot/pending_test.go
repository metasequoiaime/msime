package snapshot

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// snapshotLines 把记录行拼成一份快照，footer 的条数和校验和按实际内容算。
func snapshotLines(revision int, records ...string) string {
	header := `{"type":"header","format":"msime-dictionary-snapshot","version":1,"revision":` + strconv.Itoa(revision) + `}`
	body := header + "\n"
	for _, record := range records {
		body += record + "\n"
	}
	digest := sha256.Sum256([]byte(body))
	return body + `{"type":"footer","records":` + strconv.Itoa(1+len(records)) + `,"sha256":"` + hex.EncodeToString(digest[:]) + `"}` + "\n"
}

// userWord 是一条用户自己的词：entry 和与它配对的 overlay，两条都不算输入记录。
func userWord() []string {
	const data = `{"id":"11111111-1111-4111-8111-111111111111","kind":"quick","code":"test","word":"合成","weight":10,"revision":3,"updated_at":"2026-11-23T00:00:00Z"}`
	overlay := strings.Replace(data, `"11111111-1111-4111-8111-111111111111"`, `"11111111-1111-4111-8111-111111111112"`, 1)
	overlay = strings.TrimSuffix(overlay, "}") + `,"user_inserted":true}`
	return []string{
		`{"type":"entry","data":` + data + `}`,
		`{"type":"overlay","deleted":false,"data":` + overlay + `}`,
	}
}

// learningRecords 是两条学习调权、一条删除、一条固定位置和一条选词计数。
func learningRecords() []string {
	learned := `{"id":"22222222-2222-4222-8222-222222222221","kind":"quick","code":"hao","word":"好","weight":5,"revision":3,"updated_at":"2026-11-23T00:00:00Z","user_inserted":false}`
	deleted := `{"id":"22222222-2222-4222-8222-222222222222","kind":"quick","code":"shi","word":"是","weight":0,"revision":3,"updated_at":"2026-11-23T00:00:00Z"}`
	position := `{"type":"position","data":{"context":"ab","code":"ni","word":"你","position":2}}`
	selection := `{"type":"selection","data":{"context":"ab","code":"ni","word":"你","count":3}}`
	return []string{
		`{"type":"overlay","deleted":false,"data":` + learned + `}`,
		`{"type":"overlay","deleted":true,"data":` + deleted + `}`,
		position,
		selection,
	}
}

func writeSnapshot(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "snapshot.ndjson")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestQueueLearningMergeWritesOnlyTheLearningRecords(t *testing.T) {
	records := append(userWord(), learningRecords()...)
	path := writeSnapshot(t, snapshotLines(42, records...))
	preferences := t.TempDir()
	pending := filepath.Join(preferences, pendingLearningName)
	if err := os.WriteFile(pending, []byte("stale\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := QueueLearningMerge(preferences, path)
	if err != nil {
		t.Fatal(err)
	}
	if result["queued"] != true || result["learning"] != len(learningRecords()) {
		t.Fatalf("result = %v", result)
	}
	metadata, err := Inspect(pending)
	if err != nil {
		t.Fatalf("the queued file must validate: %v", err)
	}
	if metadata.CloudRevision != 42 || metadata.Records != 1+len(learningRecords()) || metadata.EngineRecords != len(learningRecords()) {
		t.Fatalf("queued metadata = %+v", metadata)
	}
	data, err := os.ReadFile(pending)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "11111111-1111-4111-8111-111111111111") {
		t.Fatalf("the user's own entry was queued: %s", data)
	}
	for _, record := range learningRecords() {
		if !strings.Contains(string(data), record) {
			t.Fatalf("record %s is missing from %s", record, data)
		}
	}
}

func TestQueueLearningMergeWritesNothingWithoutLearningRecords(t *testing.T) {
	path := writeSnapshot(t, snapshotLines(11, userWord()...))
	preferences := t.TempDir()
	pending := filepath.Join(preferences, pendingLearningName)
	if err := os.WriteFile(pending, []byte("stale\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := QueueLearningMerge(preferences, path)
	if err != nil {
		t.Fatal(err)
	}
	if result["queued"] != false || result["learning"] != 0 {
		t.Fatalf("result = %v", result)
	}
	data, err := os.ReadFile(pending)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "stale\n" {
		t.Fatalf("pending was replaced: %q", data)
	}
}

func TestQueueLearningMergeRejectsRelativePaths(t *testing.T) {
	path := writeSnapshot(t, snapshotLines(7, learningRecords()...))
	for name, call := range map[string]func() (map[string]any, error){
		"relative preferences": func() (map[string]any, error) { return QueueLearningMerge("relative", path) },
		"relative source":      func() (map[string]any, error) { return QueueLearningMerge(t.TempDir(), "relative.ndjson") },
	} {
		if _, err := call(); err == nil || !strings.Contains(err.Error(), "invalid snapshot path") {
			t.Fatalf("%s: err = %v", name, err)
		}
	}
}

func TestQueueLearningMergeReportsWhatInspectRejects(t *testing.T) {
	path := writeSnapshot(t, `not a snapshot`+"\n")
	if _, err := QueueLearningMerge(t.TempDir(), path); !strings.Contains(err.Error(), "invalid snapshot document") {
		t.Fatalf("broken snapshot: err = %v", err)
	}
	if _, err := QueueLearningMerge(t.TempDir(), filepath.Join(t.TempDir(), "missing.ndjson")); !strings.Contains(err.Error(), "snapshot file unavailable") {
		t.Fatalf("missing snapshot: err = %v", err)
	}
}
