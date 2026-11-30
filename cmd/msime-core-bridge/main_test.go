package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"
)

// The cases of the Rust bridge's own parse test (crates/host-bridge/src/main.rs lines_parse_into_calls_or_answers).
func TestLinesParseAsTheRustBridgeParsesThem(t *testing.T) {
	c, _, env := parse([]byte(`{"id":7,"method":"events.poll","params":{"after":0}}`))
	if env != nil || string(c.id) != "7" || c.method != "events.poll" || string(c.params) != `{"after":0}` {
		t.Fatalf("call = %+v, %s", c, env)
	}
	bare, _, env := parse([]byte(`{"id":"a","method":"dispatch.describe"}`))
	if env != nil || string(bare.params) != "null" || string(bare.id) != `"a"` {
		t.Fatalf("bare = %+v, %s", bare, env)
	}
	for _, tc := range []struct {
		line, id, method, detail string
	}{
		{"not json", "null", "", "request is not JSON: "},
		{"[1]", "null", "", "request must be an object"},
		{`{"id":3}`, "3", "", "method must be a string"},
		{`{"id":4,"method":"x","extra":1,"another":2}`, "4", "x", "unknown key another"},
	} {
		_, id, env := parse([]byte(tc.line))
		var e struct {
			OK     bool   `json:"ok"`
			Error  string `json:"error"`
			Method string `json:"method"`
			Detail string `json:"detail"`
		}
		if err := json.Unmarshal(env, &e); err != nil {
			t.Fatalf("%s: envelope %s: %v", tc.line, env, err)
		}
		if string(id) != tc.id || e.OK || e.Error != "dispatch_invalid_params" || e.Method != tc.method || !strings.HasPrefix(e.Detail, tc.detail) {
			t.Errorf("%s: id %s, envelope %s", tc.line, id, env)
		}
	}
}

// fakeBackend answers events.poll only when its context ends and every other call at once with the method's name.
type fakeBackend struct {
	mu    sync.Mutex
	calls []string
}

func (f *fakeBackend) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	f.mu.Lock()
	f.calls = append(f.calls, method)
	f.mu.Unlock()
	if method == "events.poll" {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if method == "slow" {
		time.Sleep(100 * time.Millisecond)
	}
	b, _ := json.Marshal(map[string]any{"ok": true, "value": method})
	return b, nil
}

func TestServeAnswersEveryCallAndAbandonsAWaitingPollAtEndOfInput(t *testing.T) {
	in := strings.Join([]string{
		`{"id":1,"method":"events.poll","params":{"after":0,"wait_ms":25000}}`,
		`{"id":2,"method":"slow","params":null}`,
		``,
		`{"id":"three","method":"fast"}`,
		`not json`,
	}, "\n") + "\n"
	var out bytes.Buffer
	ended := int64(-1)
	start := time.Now()
	serve(strings.NewReader(in), &out, &fakeBackend{}, func(held int64) { ended = held })
	if took := time.Since(start); took > exitGrace {
		t.Errorf("serve took %v, want the slow call's time and no wait for the poll", took)
	}
	if ended != 2 {
		t.Errorf("end of input passed on with %d calls holding exit, want 2 (slow and fast)", ended)
	}
	answers := map[string]string{}
	sc := bufio.NewScanner(&out)
	for sc.Scan() {
		var line struct {
			ID       json.RawMessage `json:"id"`
			Envelope json.RawMessage `json:"envelope"`
		}
		if err := json.Unmarshal(sc.Bytes(), &line); err != nil {
			t.Fatalf("answer line %q: %v", sc.Bytes(), err)
		}
		answers[string(line.ID)] = string(line.Envelope)
	}
	if answers["2"] != `{"ok":true,"value":"slow"}` || answers[`"three"`] != `{"ok":true,"value":"fast"}` || !strings.Contains(answers["null"], "dispatch_invalid_params") {
		t.Errorf("answers %v", answers)
	}
	if _, ok := answers["1"]; ok {
		t.Errorf("the waiting poll was answered before exit: %v", answers)
	}
}
