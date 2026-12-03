package svc

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type dictionaryLearningCountEngineFake struct {
	count  uint64
	habits *uint64
	err    error
}

func (f dictionaryLearningCountEngineFake) DictionaryLearningCount(string, string, string, string) (uint64, *uint64, error) {
	return f.count, f.habits, f.err
}

type dictionaryLearningCountRustFake struct{ called bool }

func (f *dictionaryLearningCountRustFake) Call(context.Context, string, []byte) ([]byte, error) {
	f.called = true
	return []byte(`{"ok":true,"value":{"count":99}}`), nil
}

func TestDictionaryLearningCountIsGoRouted(t *testing.T) {
	habits := uint64(3)
	options := dictionaryTestOptions(t)
	params := dictionaryTestJSON(t, map[string]any{
		"options": options,
		"action":  map[string]any{"operation": "learning_count"},
	})
	trust := &dictionaryLearningCountRustFake{}
	raw := dictionaryAction(context.Background(), &Deps{
		DictionaryLearningCountEngine: dictionaryLearningCountEngineFake{count: 7, habits: &habits},
		Rust:                          trust,
	}, params)
	if trust.called {
		t.Fatal("learning_count reached Rust")
	}
	if got := string(raw); !strings.Contains(got, `"count":7`) || !strings.Contains(got, `"habits":3`) {
		t.Fatalf("response = %s", raw)
	}
}

func TestDictionaryLearningCountPreservesUnknownHabits(t *testing.T) {
	options := dictionaryTestOptions(t)
	params := dictionaryTestJSON(t, map[string]any{
		"options": options,
		"action":  map[string]any{"operation": "learning_count"},
	})
	raw := dictionaryAction(context.Background(), &Deps{
		DictionaryLearningCountEngine: dictionaryLearningCountEngineFake{count: 2},
	}, params)
	var envelope struct {
		OK    bool `json:"ok"`
		Value struct {
			Count  uint64  `json:"count"`
			Habits *uint64 `json:"habits"`
		} `json:"value"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil || !envelope.OK || envelope.Value.Count != 2 || envelope.Value.Habits != nil {
		t.Fatalf("response = %s err=%v", raw, err)
	}
}

func TestDictionaryLearningCountEngineFailureIsClosed(t *testing.T) {
	options := dictionaryTestOptions(t)
	params := dictionaryTestJSON(t, map[string]any{
		"options": options,
		"action":  map[string]any{"operation": "learning_count"},
	})
	raw := dictionaryAction(context.Background(), &Deps{
		DictionaryLearningCountEngine: dictionaryLearningCountEngineFake{err: errors.New("synthetic read failure")},
	}, params)
	if got := string(raw); got != `{"error":"dictionary read rejected","ok":false}` {
		t.Fatalf("response = %s", raw)
	}
}
