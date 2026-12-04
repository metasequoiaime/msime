package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestPersonalDictionaryReadOperationsStayOnGoBoundary(t *testing.T) {
	for _, operation := range []string{"browse", "count", "export_snapshot", "learning_count", "queue_learning_merge", "merge_pending_learning", "inspect_snapshot", "export_habits", "inspect_habits", "queue_habits_merge"} {
		t.Run(operation, func(t *testing.T) {
			fallback := &personalDictionaryRustRecorder{}
			c := wire.New(wire.Options{})
			defer c.Close()
			personalDictionaryRegister(c, &Deps{Rust: fallback})
			action := map[string]any{"operation": operation}
			switch operation {
			case "browse":
				action["kind"], action["offset"], action["limit"] = "pinyin", 0, 10
			case "export_snapshot":
				action["destination"] = "/synthetic/snapshot.json"
			case "queue_learning_merge", "inspect_snapshot", "inspect_habits", "queue_habits_merge":
				action["source"] = "/synthetic/source.json"
			case "export_habits":
				action["destination"] = "/synthetic/habits.json"
			}
			options := dictionaryTestOptions(t)
			options["preferences_directory"] = t.TempDir()
			raw, err := c.Call(context.Background(), "personal_dictionary_request", dictionaryTestJSON(t, map[string]any{
				"options": options,
				"action":  action,
			}))
			want := `{"error":"dictionary read operations require msime_client_dictionary","ok":false}`
			if err != nil || fallback.called || string(raw) != want {
				t.Fatalf("response=%s err=%v rust=%v", raw, err, fallback.called)
			}
		})
	}
}

func TestPersonalDictionaryReadOperationsKeepSharedDirectoryValidation(t *testing.T) {
	options := dictionaryTestOptions(t)
	raw := personalDictionaryRequestCall(&Request{Ctx: context.Background(), Method: "personal_dictionary_request", Params: dictionaryTestJSON(t, map[string]any{
		"options": options,
		"action":  map[string]any{"operation": "count"},
	})}, &Deps{})
	if string(raw) != `{"error":"personal dictionary shared directory unavailable","ok":false}` {
		t.Fatalf("response=%s", raw)
	}
}
