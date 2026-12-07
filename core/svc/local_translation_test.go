package svc

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"msime/core/prefs"
	"msime/core/wire"
)

type localTranslationBoundaryRust struct{}

func (localTranslationBoundaryRust) LocalTranslation(_ context.Context, method string, params []byte) ([]byte, error) {
	return []byte(`{"ok":true,"value":{"owner":"rust","method":"` + method + `","size":` + strconv.Itoa(len(params)) + `}}`), nil
}

func TestLocalTranslationBoundaryKeepsRustInferenceBehindGoRoute(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	localTranslationRegister(c, &Deps{LocalTranslationEngine: localTranslationBoundaryRust{}})
	for _, method := range []string{"local_translation", "local_translation_batch", "local_translation_query"} {
		params := []byte(`{"state_root":"/state","request_id":"synthetic","text":"合成文本","target_language":"en"}`)
		if method == "local_translation_batch" {
			params = []byte(`{"state_root":"/state","request_id":"synthetic","candidates":["合成文本"],"target_language":"en"}`)
		}
		if method == "local_translation_query" {
			params = []byte(`{"provider":"local","state_root":"/state","request_id":"synthetic","candidates":[{"text":"合成文本"}],"target_language":"en"}`)
		}
		started, err := c.Call(context.Background(), "job.start", []byte(`{"method":"`+method+`","params":`+string(params)+`}`))
		if err != nil {
			t.Fatalf("%s start: %v", method, err)
		}
		var start struct {
			Job uint64 `json:"job"`
		}
		if envelope, parseErr := wire.ParseEnvelope(started); parseErr != nil || !envelope.OK || json.Unmarshal(envelope.Value, &start) != nil {
			t.Fatalf("%s start = %s", method, started)
		}
		got, err := localTranslationJobResult(c, start.Job)
		if err != nil || string(got) == "" || !json.Valid(got) || !containsJSON(got, `"owner":"rust"`) {
			t.Fatalf("%s result = %s, err=%v", method, got, err)
		}
	}
	tooLarge := []byte(`{"x":"` + strings.Repeat("a", localTranslationRequestLimit) + `"}`)
	started, err := c.Call(context.Background(), "job.start", []byte(`{"method":"local_translation","params":`+string(tooLarge)+`}`))
	if err != nil {
		t.Fatalf("oversized request = %s, err=%v", started, err)
	}
	var oversized struct {
		Job uint64 `json:"job"`
	}
	envelope, parseErr := wire.ParseEnvelope(started)
	if parseErr != nil || !envelope.OK || json.Unmarshal(envelope.Value, &oversized) != nil {
		t.Fatalf("oversized start = %s", started)
	}
	got, err := localTranslationJobResult(c, oversized.Job)
	if err != nil || string(got) != `{"ok":true,"value":{"error":"local_translation_invalid_input","ok":false}}` {
		t.Fatalf("oversized result = %s, err=%v", got, err)
	}
}

func TestLocalTranslationBoundaryReportsUnavailableWithoutRust(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	localTranslationRegister(c, &Deps{})
	started, err := c.Call(context.Background(), "job.start", []byte(`{"method":"local_translation","params":{"state_root":"/state","request_id":"synthetic","text":"合成文本","target_language":"en"}}`))
	if err != nil {
		t.Fatalf("missing Rust fallback start = %s, err=%v", started, err)
	}
	var start struct {
		Job uint64 `json:"job"`
	}
	envelope, parseErr := wire.ParseEnvelope(started)
	if parseErr != nil || !envelope.OK || json.Unmarshal(envelope.Value, &start) != nil {
		t.Fatalf("missing Rust fallback start = %s", started)
	}
	got, err := localTranslationJobResult(c, start.Job)
	if err != nil || string(got) != `{"ok":true,"value":{"error":"host_unavailable","ok":false}}` {
		t.Fatalf("missing Rust fallback = %s, err=%v", got, err)
	}
}

func TestLocalTranslationCancelRejectsEmptyRequestIDBeforeRust(t *testing.T) {
	rust := localTranslationBoundaryRust{}
	c := wire.New(wire.Options{})
	defer c.Close()
	localTranslationRegister(c, &Deps{LocalTranslationEngine: rust})
	got, err := c.Call(context.Background(), "local_translation_cancel", []byte(`""`))
	if err != nil || string(got) != `{"error":"local_translation_invalid_input","ok":false}` {
		t.Fatalf("empty cancel = %s, err=%v", got, err)
	}
}

func TestLocalTranslationInvalidRequestsDoNotReachRust(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	localTranslationRegister(c, &Deps{LocalTranslationEngine: localTranslationBoundaryRust{}})
	cases := []struct {
		method string
		params string
	}{
		{method: "local_translation", params: `{"state_root":"relative","request_id":"synthetic","text":"合成文本","target_language":"en"}`},
		{method: "local_translation", params: `{"state_root":"/state","request_id":"synthetic","text":"<|plamo:tag|>","target_language":"en"}`},
		{method: "local_translation", params: `{"state_root":"/state","request_id":"synthetic","text":"合成文本","target_language":"xx"}`},
		{method: "local_translation_batch", params: `{"state_root":"/state","request_id":"synthetic","candidates":[],"target_language":"en"}`},
		{method: "local_translation_query", params: `{"provider":"remote","state_root":"/state","request_id":"synthetic","candidates":[{"text":"合成文本"}],"target_language":"en"}`},
	}
	for _, test := range cases {
		started, err := c.Call(context.Background(), "job.start", []byte(`{"method":"`+test.method+`","params":`+test.params+`}`))
		if err != nil {
			t.Fatalf("%s start: %v", test.method, err)
		}
		var start struct {
			Job uint64 `json:"job"`
		}
		envelope, parseErr := wire.ParseEnvelope(started)
		if parseErr != nil || !envelope.OK || json.Unmarshal(envelope.Value, &start) != nil {
			t.Fatalf("%s start = %s", test.method, started)
		}
		got, err := localTranslationJobResult(c, start.Job)
		if err != nil || string(got) != `{"ok":true,"value":{"error":"local_translation_invalid_input","ok":false}}` {
			t.Fatalf("%s invalid result = %s, err=%v", test.method, got, err)
		}
	}
}

func localTranslationJobResult(c *wire.Core, job uint64) ([]byte, error) {
	params := []byte(`{"job":` + strconv.FormatUint(job, 10) + `}`)
	for range 100 {
		got, err := c.Call(context.Background(), "job.result", params)
		if err != nil || !containsJSON(got, `"error":"dispatch_job_pending"`) {
			return got, err
		}
		time.Sleep(time.Millisecond)
	}
	return c.Call(context.Background(), "job.result", params)
}

func TestLocalTranslationCatalogMatchesDesktopModelContract(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	localTranslationRegister(c, &Deps{})
	got, err := c.Call(context.Background(), "local_translation_catalog", nil)
	if err != nil {
		t.Fatal(err)
	}
	var envelope wire.Envelope
	envelope, err = wire.ParseEnvelope(got)
	if err != nil || !envelope.OK {
		t.Fatalf("catalog envelope = %s, err=%v", got, err)
	}
	var value map[string]any
	if err := json.Unmarshal(envelope.Value, &value); err != nil {
		t.Fatal(err)
	}
	if value["available"] != true || value["source"] != localTranslationSource || value["pack"] != localTranslationPack || value["model"] != localTranslationModel || value["size"] != float64(localTranslationSize) {
		t.Fatalf("catalog metadata = %#v", value)
	}
	languages, ok := value["languages"].([]any)
	if !ok || len(languages) != len(prefs.LocalTranslationLanguages) {
		t.Fatalf("languages = %#v", value["languages"])
	}
}
