package svc

import (
	"context"
	"encoding/json"
	"testing"
)

func TestDictionaryStaticRustErrorsStayInGo(t *testing.T) {
	for _, operation := range []struct {
		name   string
		action map[string]any
		want   string
	}{
		{"queue edit", map[string]any{"operation": "queue_edit", "previous": nil, "replacement": nil, "request_id": "synthetic-queue"}, `{"error":"personal dictionary operation requires the mobile queue","ok":false}`},
		{"import personal", map[string]any{"operation": "import_personal", "text": "synthetic", "request_id": "synthetic-import"}, `{"error":"personal dictionary operation requires the mobile queue","ok":false}`},
		{"retry", map[string]any{"operation": "retry", "request_id": "synthetic-retry"}, `{"error":"dictionary failure actions require the Android personal dictionary API","ok":false}`},
		{"dismiss failure", map[string]any{"operation": "dismiss_failure", "request_id": "synthetic-dismiss"}, `{"error":"dictionary failure actions require the Android personal dictionary API","ok":false}`},
	} {
		t.Run(operation.name, func(t *testing.T) {
			fallback := &dictionaryStaticErrorRustFake{}
			raw := dictionaryAction(context.Background(), &Deps{Rust: fallback}, dictionaryTestJSON(t, map[string]any{
				"options": dictionaryTestOptions(t),
				"action":  operation.action,
			}))
			if string(raw) != operation.want || fallback.called {
				t.Fatalf("response=%s rust=%v", raw, fallback.called)
			}
		})
	}
}

func TestDictionaryStaticRustErrorsRejectMalformedActionsInGo(t *testing.T) {
	for _, action := range []string{
		`{"operation":"queue_edit","previous":null,"replacement":null,"request_id":"synthetic","extra":true}`,
		`{"operation":"import_personal","text":"synthetic"}`,
		`{"operation":"retry","request_id":"synthetic","extra":true}`,
	} {
		raw := dictionaryAction(context.Background(), &Deps{Rust: &dictionaryStaticErrorRustFake{}}, dictionaryTestJSON(t, map[string]any{
			"options": dictionaryTestOptions(t),
			"action":  json.RawMessage(action),
		}))
		if string(raw) != `{"error":"invalid dictionary request","ok":false}` {
			t.Fatalf("action=%s response=%s", action, raw)
		}
	}
}

type dictionaryStaticErrorRustFake struct{ called bool }

func (f *dictionaryStaticErrorRustFake) Call(context.Context, string, []byte) ([]byte, error) {
	f.called = true
	return []byte(`{"ok":true,"value":{"from":"rust"}}`), nil
}

func TestDictionaryStaticRustErrorsKeepHostValidation(t *testing.T) {
	options := dictionaryTestOptions(t)
	options["api_version"] = 2
	raw := dictionaryAction(context.Background(), &Deps{}, dictionaryTestJSON(t, map[string]any{
		"options": options,
		"action":  map[string]any{"operation": "retry", "request_id": "synthetic"},
	}))
	if string(raw) != `{"error":"unsupported host API version","ok":false}` {
		t.Fatalf("response=%s", raw)
	}
}
