package svc

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/wire"
)

type candidateGlossProcessorFake struct {
	request   []byte
	resources string
}

func (f *candidateGlossProcessorFake) ProcessCandidateGloss(request []byte, resources string) ([]byte, error) {
	f.request = append([]byte(nil), request...)
	f.resources = resources
	return []byte(`{"ok":true,"value":{"generation":7}}`), nil
}

type candidateGlossRustFake struct{ called bool }

func (f *candidateGlossRustFake) Call(context.Context, string, []byte) ([]byte, error) {
	f.called = true
	return []byte(`{"ok":true,"value":{"from":"rust"}}`), nil
}

func TestCandidateGlossRequestUsesInjectedProcessor(t *testing.T) {
	processor := &candidateGlossProcessorFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	candidateGlossRequestRegister(c, &Deps{CandidateGlossProcessor: processor})
	request := `{"generation":7,"candidates":[]}`
	raw, err := c.Call(context.Background(), "candidate_gloss_request", []byte(`{"request":`+request+`,"resources":"/synthetic/resources"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"generation":7}}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
	if string(processor.request) != `{"candidates":[],"generation":7}` || processor.resources != "/synthetic/resources" {
		t.Fatalf("processor received request=%s resources=%q", processor.request, processor.resources)
	}
}

func TestCandidateGlossRequestDoesNotFallBackToRustWithoutProcessor(t *testing.T) {
	runner := &candidateGlossRustFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	candidateGlossRequestRegister(c, &Deps{Rust: runner})
	raw, err := c.Call(context.Background(), "candidate_gloss_request", []byte(`{"request":{},"resources":"/synthetic/resources"}`))
	if err != nil || string(raw) != `{"error":"engine_unavailable","ok":false}` || runner.called {
		t.Fatalf("response = %s, err=%v, called=%v", raw, err, runner.called)
	}
}

func TestCandidateGlossRequestRejectsOversizedResourcesBeforeProcessor(t *testing.T) {
	processor := &candidateGlossProcessorFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	candidateGlossRequestRegister(c, &Deps{CandidateGlossProcessor: processor})
	params, err := json.Marshal(map[string]any{
		"request":   json.RawMessage(`{"generation":7,"candidates":[]}`),
		"resources": string(make([]byte, candidateGlossResourcesLimit+1)),
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := c.Call(context.Background(), "candidate_gloss_request", params)
	if err != nil || string(raw) != `{"error":"invalid candidate gloss buffer","ok":false}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
	if processor.request != nil {
		t.Fatal("oversized resources reached processor")
	}
}
