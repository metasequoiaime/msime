package svc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// dictionarySnapshotDocument 造一份能通过校验的快照：header、一条固定位置记录、footer。
func dictionarySnapshotDocument(revision int) string {
	header := `{"type":"header","format":"msime-dictionary-snapshot","version":1,"revision":` + strconv.Itoa(revision) + `}`
	record := `{"type":"position","data":{"context":"ab","code":"ni","word":"你","position":2}}`
	body := header + "\n" + record + "\n"
	digest := sha256.Sum256([]byte(body))
	return body + `{"type":"footer","records":2,"sha256":"` + hex.EncodeToString(digest[:]) + `"}` + "\n"
}

// dictionaryHabitsDocument 造一份能通过校验的输入习惯文件：header、一条置顶、footer。
func dictionaryHabitsDocument() string {
	header := `{"type":"header","format":"msime-learning-habits","version":1}`
	record := `{"type":"pin","context":"abc","word":"你好","updated_at":1700000000}`
	body := header + "\n" + record + "\n"
	digest := sha256.Sum256([]byte(body))
	return body + `{"type":"footer","records":1,"sha256":"` + hex.EncodeToString(digest[:]) + `"}` + "\n"
}

func writeDictionarySnapshotFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "snapshot.ndjson")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDictionarySnapshotInspectsAndQueues(t *testing.T) {
	snapshotPath := writeDictionarySnapshotFile(t, dictionarySnapshotDocument(7))
	habitsPath := writeDictionarySnapshotFile(t, dictionaryHabitsDocument())
	preferences := t.TempDir()
	options := dictionaryTestOptions(t)
	options["preferences_directory"] = preferences
	for _, tc := range []struct {
		action string
		want   string
	}{
		{`{"operation":"inspect_snapshot","source":` + quoteJSON(snapshotPath) + `}`, `"cloudRevision":7`},
		{`{"operation":"inspect_habits","source":` + quoteJSON(habitsPath) + `}`, `"habits":1`},
		{`{"operation":"queue_learning_merge","source":` + quoteJSON(snapshotPath) + `}`, `"learning":1`},
		{`{"operation":"queue_habits_merge","source":` + quoteJSON(habitsPath) + `}`, `"habits":1`},
	} {
		raw, rust := dictionaryTestCall(t, &dictionaryRequestEngineFake{}, dictionaryTestJSON(t, map[string]any{"options": options, "action": json.RawMessage(tc.action)}))
		if rust {
			t.Fatalf("%s reached Rust: %s", tc.action, raw)
		}
		if !strings.HasPrefix(string(raw), `{"ok":true,"value":{`) || !strings.Contains(string(raw), tc.want) {
			t.Fatalf("%s: response = %s", tc.action, raw)
		}
	}
	for _, name := range []string{"pending-learning-merge.ndjson", "pending-habits-merge.ndjson"} {
		if _, err := os.Stat(filepath.Join(preferences, name)); err != nil {
			t.Fatalf("%s was not queued: %v", name, err)
		}
	}
}

func TestDictionarySnapshotInspectionNeedsNoPreferencesDirectory(t *testing.T) {
	snapshotPath := writeDictionarySnapshotFile(t, dictionarySnapshotDocument(7))
	habitsPath := writeDictionarySnapshotFile(t, dictionaryHabitsDocument())
	options := dictionaryTestOptions(t)
	for _, action := range []string{
		`{"operation":"inspect_snapshot","source":` + quoteJSON(snapshotPath) + `}`,
		`{"operation":"inspect_habits","source":` + quoteJSON(habitsPath) + `}`,
	} {
		raw, rust := dictionaryTestCall(t, &dictionaryRequestEngineFake{}, dictionaryTestJSON(t, map[string]any{"options": options, "action": json.RawMessage(action)}))
		if rust || !strings.HasPrefix(string(raw), `{"ok":true`) {
			t.Fatalf("%s without a preferences directory: %s rust=%v", action, raw, rust)
		}
	}
	// 排队的位置来自 preferences_directory：缺失或不是绝对路径都是同一条答复，类型不对则连请求都解析不了。
	for name, tc := range map[string]struct {
		directory any
		want      string
	}{
		"missing":  {directory: nil, want: `{"error":"personal dictionary shared directory unavailable","ok":false}`},
		"relative": {directory: "state", want: `{"error":"personal dictionary shared directory unavailable","ok":false}`},
		"number":   {directory: 12, want: `{"error":"invalid dictionary request","ok":false}`},
	} {
		options := dictionaryTestOptions(t)
		if tc.directory != nil {
			options["preferences_directory"] = tc.directory
		}
		for _, action := range []string{
			`{"operation":"queue_learning_merge","source":` + quoteJSON(snapshotPath) + `}`,
			`{"operation":"queue_habits_merge","source":` + quoteJSON(habitsPath) + `}`,
		} {
			raw, rust := dictionaryTestCall(t, &dictionaryRequestEngineFake{}, dictionaryTestJSON(t, map[string]any{"options": options, "action": json.RawMessage(action)}))
			if rust || string(raw) != tc.want {
				t.Fatalf("%s with %s directory: %s rust=%v want %s", action, name, raw, rust, tc.want)
			}
		}
	}
}

func TestDictionarySnapshotErrorOrder(t *testing.T) {
	snapshotPath := writeDictionarySnapshotFile(t, dictionarySnapshotDocument(7))
	options := dictionaryTestOptions(t)
	options["preferences_directory"] = t.TempDir()
	action := `{"operation":"inspect_snapshot","source":` + quoteJSON(snapshotPath) + `}`
	// 默认偏好原样序列化后只改一个越界值：其余字段保持本身类型，校验才会走到 invalid dictionary options，而不是解析失败。
	invalidPreferences := json.RawMessage(strings.Replace(string(dictionaryTestJSON(t, dictionaryTestOptions(t)["preferences"])), `"clipboard_history_limit":50`, `"clipboard_history_limit":7`, 1))
	for name, tc := range map[string]struct {
		options any
		action  string
		want    string
		rust    bool
	}{
		"version after parse": {
			options: func() map[string]any {
				o := dictionaryTestOptions(t)
				o["api_version"] = 2
				return o
			}(),
			action: action,
			want:   `unsupported host API version`,
		},
		"invalid preferences": {
			options: func() map[string]any {
				o := dictionaryTestOptions(t)
				o["preferences"] = invalidPreferences
				return o
			}(),
			action: action,
			want:   `invalid dictionary options`,
		},
		"unknown option member": {
			options: func() map[string]any {
				o := dictionaryTestOptions(t)
				o["future"] = true
				return o
			}(),
			action: action,
			want:   `invalid dictionary request`,
		},
		"unknown action member": {
			options: options,
			action:  `{"operation":"inspect_snapshot","source":` + quoteJSON(snapshotPath) + `,"future":1}`,
			want:    `invalid dictionary request`,
		},
		"missing source": {
			options: options,
			action:  `{"operation":"inspect_snapshot"}`,
			want:    `invalid dictionary request`,
		},
		"relative snapshot source": {
			options: options,
			action:  `{"operation":"inspect_snapshot","source":"snapshot.ndjson"}`,
			want:    `invalid snapshot path`,
		},
		"relative habits source": {
			options: options,
			action:  `{"operation":"inspect_habits","source":"habits.ndjson"}`,
			want:    `invalid habits path`,
		},
		"missing snapshot file": {
			options: options,
			action:  `{"operation":"inspect_snapshot","source":` + quoteJSON(filepath.Join(t.TempDir(), "missing.ndjson")) + `}`,
			want:    `snapshot file unavailable`,
		},
	} {
		raw, rust := dictionaryTestCall(t, &dictionaryRequestEngineFake{}, dictionaryTestJSON(t, map[string]any{"options": tc.options, "action": json.RawMessage(tc.action)}))
		if rust {
			t.Fatalf("%s reached Rust: %s", name, raw)
		}
		if !strings.Contains(string(raw), tc.want) {
			t.Fatalf("%s: response = %s, want %s", name, raw, tc.want)
		}
	}
	// export_habits 由 Go 编排，Engine 只提供输入习惯行。
	raw := dictionaryAction(context.Background(), &Deps{DictionaryLearningHabitsEngine: dictionaryLearningHabitsEngineFake{}}, dictionaryTestJSON(t, map[string]any{"options": options, "action": map[string]any{"operation": "export_habits", "destination": snapshotPath}}))
	if !strings.Contains(string(raw), `"habits":1`) {
		t.Fatalf("export_habits response = %s", raw)
	}
}
