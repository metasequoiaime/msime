package svc

import (
	"context"
	"errors"
	"testing"

	"msime/core/router"
	"msime/core/wire"
)

type engineQueryRustMustNotRun struct{}

func (engineQueryRustMustNotRun) Call(context.Context, string, []byte) ([]byte, error) {
	return nil, errors.New("Rust fallback called")
}

func TestEngineQueriesDoNotFallBackToRustWithoutEngine(t *testing.T) {
	const expected = `{"error":"engine_unavailable","ok":false}`
	tests := []struct {
		name     string
		register func(*wire.Core, *Deps)
		method   string
		params   string
	}{
		{
			name:     "pronunciation",
			register: pronunciationRegister,
			method:   "pronunciation_request",
			params:   `{"request":{"generation":3,"items":[]},"resources":"/synthetic/resources"}`,
		},
		{
			name:     "english completions",
			register: englishCompletionsRegister,
			method:   "english_completions_request",
			params:   `{"request":{"prefix":"hel","limit":3},"resources":"/synthetic/resources"}`,
		},
		{
			name:     "gloss breakdown",
			register: glossBreakdownRegister,
			method:   "gloss_breakdown_request",
			params:   `{"request":{"generation":3,"texts":["synthetic"]},"resources":"/synthetic/resources"}`,
		},
		{
			name:     "dictionary hans",
			register: dictionaryHansRegister,
			method:   "dictionary_hans_entries",
			params:   `{"text":"合成","resources":"/synthetic/resources"}`,
		},
		{
			name:     "handwriting",
			register: handwritingRegister,
			method:   "handwriting",
			params:   `{"model":"/synthetic/model","request":{"strokes":[{"points":[{"x":10,"y":10}]}]}}`,
		},
		{
			name:     "handwriting local",
			register: handwritingLocalRegister,
			method:   "handwriting_local_request",
			params:   `{"query":{"strokes":[{"points":[{"x":10,"y":10}]}]},"model_path":"/synthetic/model"}`,
		},
		{
			name:     "learned translation",
			register: learnedTranslationRegister,
			method:   "learned_translation_request",
			params:   `{"directory":"/synthetic/user","target_language":"en","generation":7,"action":"lookup","items":[]}`,
		},
		{
			name:     "candidate gloss",
			register: candidateGlossRequestRegister,
			method:   "candidate_gloss_request",
			params:   `{"request":{"generation":7,"candidates":[]},"resources":"/synthetic/resources"}`,
		},
		{
			name:     "translation gloss save",
			register: translationGlossSaveRegister,
			method:   "translation_gloss_save",
			params:   `{"request":{"target_language":"en","items":[]},"user_data":"/synthetic/user"}`,
		},
		{
			name:     "dictionary import",
			register: dictionaryImportRegister,
			method:   "dictionary_import_entries",
			params:   `{"request":{"kind":"pinyin","format":"standard","text":"合成\t he'cheng\n"},"resources":"/synthetic/resources"}`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c := wire.New(wire.Options{})
			defer c.Close()
			test.register(c, &Deps{Rust: engineQueryRustMustNotRun{}})
			raw, err := c.Call(context.Background(), test.method, []byte(test.params))
			if err != nil || string(raw) != expected {
				t.Fatalf("response=%s, err=%v", raw, err)
			}
		})
	}
}

var _ router.Caller = engineQueryRustMustNotRun{}
