// SPDX-License-Identifier: MPL-2.0

//go:build msime_engine_lib

package msimeengine

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func groupJSON(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func groupFixture(t *testing.T) (*fixture, map[string]any) {
	t.Helper()
	f, doc := inputFixture(t)
	preferences := doc["preferences"].(map[string]any)["doc"].(map[string]any)["preferences"].(map[string]json.RawMessage)
	for _, marker := range []string{"smart_punctuation_migrated", "translation_ai_migrated", "keyboard_reranker_migrated"} {
		preferences[marker] = json.RawMessage(`true`)
	}
	return f, doc
}

func TestGroupTablesInitialGenerationAndAtomicReplacement(t *testing.T) {
	f, doc := groupFixture(t)
	preferences := doc["preferences"].(map[string]any)["doc"].(map[string]any)["preferences"].(map[string]json.RawMessage)
	var modes map[string]any
	if err := json.Unmarshal(preferences["local_modes"], &modes); err != nil {
		t.Fatal(err)
	}
	modes["command"] = true
	preferences["local_modes"] = groupJSON(t, modes)
	s, err := f.lib.NewInputSessionWithTables(groupJSON(t, doc), []byte(`{"command_table":[{"trigger":"sig","title":"签名","template":"合成签名"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	if v := inputView(t, s); v.Generation != 0 {
		t.Fatalf("initial generation = %d", v.Generation)
	}
	if _, err := s.Focus(Field{Op: FocusIn}); err != nil {
		t.Fatal(err)
	}
	inputType(t, s, "/sig")
	rows, err := s.CandidatesJSON(0, 0)
	if err != nil || !bytes.Contains(rows, []byte("合成签名")) {
		t.Fatalf("initial table = %s, %v", rows, err)
	}
	before := inputView(t, s)
	if err := s.SetTables([]byte(`{"command_table":[],"unknown":true}`)); !errors.Is(err, StatusInvalidArgument) {
		t.Fatalf("invalid table = %v", err)
	}
	if after := inputView(t, s); after.Generation != before.Generation {
		t.Fatal("invalid table advanced generation")
	}
	if err := s.SetTables([]byte(`{"command_table":[{"trigger":"sig","title":"新签名","template":"合成更新"}]}`)); err != nil {
		t.Fatal(err)
	}
	rows, err = s.CandidatesJSON(0, 0)
	if err != nil || !bytes.Contains(rows, []byte("合成更新")) || bytes.Contains(rows, []byte("合成签名")) {
		t.Fatalf("replacement = %s, %v", rows, err)
	}
	if inputView(t, s).Generation <= before.Generation {
		t.Fatal("replacement did not advance generation")
	}
	if _, err := f.lib.NewInputSessionWithTables(groupJSON(t, doc), []byte(`[]`)); !errors.Is(err, StatusInvalidArgument) {
		t.Fatalf("invalid constructor = %v", err)
	}
}

func TestGroupOnlineQueryIdentityAndSecretFreeRoundTrip(t *testing.T) {
	f, doc := groupFixture(t)
	preferences := doc["preferences"].(map[string]any)["doc"].(map[string]any)["preferences"].(map[string]json.RawMessage)
	preferences["cloud_candidates"] = json.RawMessage(`true`)
	var provider map[string]any
	if err := json.Unmarshal(preferences["cloud_candidate_provider"], &provider); err != nil {
		t.Fatal(err)
	}
	provider["cache_enabled"] = false
	preferences["cloud_candidate_provider"] = groupJSON(t, provider)
	preferences["ai_assistant"] = json.RawMessage(`{"enabled":true,"endpoint":"https://fixture.invalid/synthetic","model":"synthetic-model"}`)
	s := openInput(t, f, doc)
	if err := s.SetAICredential([]byte("synthetic-credential")); err != nil {
		t.Fatal(err)
	}
	inputType(t, s, "nihao")
	query, err := s.PendingQuery(OnlineCloud)
	if err != nil {
		t.Fatal(err)
	}
	var pending struct {
		Generation uint64
		QueryText  string `json:"query_text"`
	}
	if err := json.Unmarshal(query, &pending); err != nil {
		t.Fatal(err)
	}
	if pending.Generation == 0 || pending.QueryText == "" || bytes.Contains(query, []byte("synthetic-credential")) || bytes.Contains(query, []byte("fixture.invalid")) {
		t.Fatalf("query = %s", query)
	}
	answer := groupJSON(t, map[string]any{"op": "candidate", "query": json.RawMessage(query), "source": 0, "candidate": "合成云候选"})
	result, err := s.ApplyOnline(pending.Generation, OnlineCloud, answer)
	if err != nil || result.Answer != 1 {
		t.Fatalf("apply = %+v, %v", result, err)
	}
	rows, err := s.CandidatesJSON(0, 0)
	if err != nil || !bytes.Contains(rows, []byte("合成云候选")) {
		t.Fatalf("online rows = %s, %v", rows, err)
	}
	if _, err := s.ClearOnline(OnlineCloud); err != nil {
		t.Fatal(err)
	}
	rows, err = s.CandidatesJSON(0, 0)
	if err != nil || bytes.Contains(rows, []byte("合成云候选")) {
		t.Fatalf("clear = %s, %v", rows, err)
	}
	if _, err := s.ApplyOnline(pending.Generation+1, OnlineCloud, answer); !errors.Is(err, StatusStale) {
		t.Fatalf("wrong query generation = %v", err)
	}
	if _, err := s.PendingQuery(OnlineKind(99)); !errors.Is(err, StatusUnsupported) {
		t.Fatalf("unknown kind = %v", err)
	}
	if err := s.SetAICredential(nil); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAICredential(bytes.Repeat([]byte("s"), 4097)); !errors.Is(err, StatusInvalidArgument) {
		t.Fatalf("oversized credential = %v", err)
	}
}

func TestGroupSettledWithoutModels(t *testing.T) {
	f, doc := groupFixture(t)
	if err := f.lib.MountRerank([]byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := f.lib.UnmountRerank(); err != nil {
			t.Error(err)
		}
	})
	if err := f.lib.MountRerank([]byte(`{"settled_model":"relative"}`)); !errors.Is(err, StatusInvalidArgument) {
		t.Fatalf("relative mount = %v", err)
	}
	s := openInput(t, f, doc)
	inputType(t, s, "nihao")
	for _, call := range []func() (SettledResult, error){s.StartSettled, func() (SettledResult, error) { return s.PollSettled(0, false) }, s.RerankSettled} {
		result, err := call()
		if err != nil || result.Status != SettledDone || result.Token != 0 || result.Moved {
			t.Fatalf("no-model settled = %+v, %v", result, err)
		}
	}
}

func TestGroupPreferencesCASQuiesceAndCompiledFields(t *testing.T) {
	f, doc := groupFixture(t)
	directory := t.TempDir()
	document := doc["preferences"].(map[string]any)["doc"].(map[string]any)
	document["revision"] = 3
	path := filepath.Join(directory, "preferences.json")
	if err := os.WriteFile(path, groupJSON(t, document), 0600); err != nil {
		t.Fatal(err)
	}
	read, err := f.lib.ReadPreferences(directory)
	if err != nil {
		t.Fatal(err)
	}
	var snapshot struct {
		Revision uint64
		Typing   map[string]any
	}
	if err := json.Unmarshal(read, &snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot.Revision != 3 || len(snapshot.Typing) == 0 {
		t.Fatalf("read = %s", read)
	}
	// 取反盘上实际值，避免把平台默认值当作跨平台契约。
	preferences := document["preferences"].(map[string]json.RawMessage)
	var paired bool
	if err := json.Unmarshal(preferences["paired_punctuation"], &paired); err != nil {
		t.Fatal(err)
	}
	revision, err := f.lib.PatchPreferences(directory, groupJSON(t, map[string]any{"paired_punctuation": !paired}), 3)
	if err != nil || revision != 4 {
		t.Fatalf("patch = %d, %v", revision, err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.lib.PatchPreferences(directory, []byte(`{"paired_punctuation":true}`), 3); !errors.Is(err, StatusStale) {
		t.Fatalf("stale patch = %v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("conflict changed document: %v", err)
	}
	lease := filepath.Join(directory, ".msime-dictionary-quiesce")
	for _, trial := range []struct {
		text   string
		active bool
	}{{"invalid", false}, {fmt.Sprintf("%d\nsynthetic-lease\n", time.Now().Add(20*time.Second).UnixMilli()), true}, {"1\nexpired\n", false}} {
		if err := os.WriteFile(lease, []byte(trial.text), 0600); err != nil {
			t.Fatal(err)
		}
		if active, err := f.lib.QuiesceState(directory); err != nil || active != trial.active {
			t.Fatalf("quiesce = %v, %v", active, err)
		}
	}
	fields, err := f.lib.TypingFields()
	if err != nil {
		t.Fatal(err)
	}
	expected, err := os.ReadFile(filepath.Join("..", "..", "..", "shared", "contracts", "preferences", "typing-fields.json"))
	if err != nil {
		t.Fatal(err)
	}
	var left, right any
	if err := json.Unmarshal(fields, &left); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(expected, &right); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(groupJSON(t, left), groupJSON(t, right)) {
		t.Fatal("compiled typing fields differ from contract")
	}
}

func TestGroupSpoolWritesBoundedStatisticsAndSuppressesUnconsentedTelemetry(t *testing.T) {
	lib := testLibrary(t)
	directory := t.TempDir()
	if err := lib.OpenSpool(groupJSON(t, map[string]any{"dir": directory, "statistics": true})); err != nil {
		t.Fatal(err)
	}
	if err := lib.RecordSpool(SpoolTypingSelections, []byte(`{"ranks":[1,0,0,0,0,0,0,0,0,0]}`)); err != nil {
		t.Fatal(err)
	}
	if err := lib.RecordSpool(SpoolTelemetryActive, []byte(`{"platform":"linux","version":"synthetic"}`)); err != nil {
		t.Fatal(err)
	}
	if err := lib.RecordSpool(SpoolKind(99), []byte(`{}`)); !errors.Is(err, StatusUnsupported) {
		t.Fatalf("unknown kind = %v", err)
	}
	if err := lib.FlushSpool(); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(directory, "v1", "ready", "*"))
	if err != nil || len(files) == 0 {
		t.Fatalf("segments = %v, %v", files, err)
	}
	var lines []string
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		lines = append(lines, strings.Split(strings.TrimSpace(string(data)), "\n")...)
	}
	if len(lines) != 1 {
		t.Fatalf("spool lines = %v", lines)
	}
	var line struct {
		Kind    string
		Payload struct{ Ranks []uint64 }
	}
	if err := json.Unmarshal([]byte(lines[0]), &line); err != nil {
		t.Fatal(err)
	}
	if line.Kind != "typing_selections" || len(line.Payload.Ranks) != 10 || line.Payload.Ranks[0] != 1 {
		t.Fatalf("segment line = %s", lines[0])
	}
}
