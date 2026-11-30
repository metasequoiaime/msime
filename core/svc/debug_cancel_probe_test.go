package svc

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"msime/core/wire"
)

func TestDebugCancelProbeHonorsEachCancelPolicy(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	debugCancelProbeRegister(c, nil)

	t.Run("action", func(t *testing.T) {
		id, cancellable := startDebugCancelProbe(t, c, `{"mode":"action","timeout_ms":10000}`)
		if !cancellable {
			t.Fatal("action probe is not cancellable")
		}
		waitDebugCancelProbeRunning(t, c, id)
		cancelDebugProbe(t, c, id, `{"cancelled":true,"detached":false}`)
		if got := waitDebugCancelProbeResult(t, c, id); got != `{"ok":true,"value":{"ok":true,"value":{"cancelled":true}}}` {
			t.Fatalf("action result = %s", got)
		}
	})

	t.Run("detached", func(t *testing.T) {
		id, cancellable := startDebugCancelProbe(t, c, `{"mode":"detached","timeout_ms":10000}`)
		if cancellable {
			t.Fatal("detached probe is cancellable")
		}
		waitDebugCancelProbeRunning(t, c, id)
		cancelDebugProbe(t, c, id, `{"cancelled":false,"detached":true}`)
		if got := waitDebugCancelProbeResult(t, c, id); got != `{"ok":true,"value":{"ok":true,"value":{"cancelled":true}}}` {
			t.Fatalf("detached result = %s", got)
		}
	})

	t.Run("unconfirmed", func(t *testing.T) {
		id, cancellable := startDebugCancelProbe(t, c, `{"mode":"unconfirmed","timeout_ms":10000}`)
		if !cancellable {
			t.Fatal("unconfirmed probe is not cancellable")
		}
		waitDebugCancelProbeRunning(t, c, id)
		cancelDebugProbe(t, c, id, `{"cancelled":true,"detached":false}`)
		if got := waitDebugCancelProbeResult(t, c, id); got != `{"ok":true,"value":{"ok":true,"value":{"cancelled":true}}}` {
			t.Fatalf("unconfirmed result = %s", got)
		}
	})

	t.Run("stubborn", func(t *testing.T) {
		id, cancellable := startDebugCancelProbe(t, c, `{"mode":"stubborn","timeout_ms":1200}`)
		if !cancellable {
			t.Fatal("stubborn probe is not cancellable")
		}
		waitDebugCancelProbeRunning(t, c, id)
		started := time.Now()
		cancelDebugProbe(t, c, id, `{"cancelled":false,"detached":false}`)
		if elapsed := time.Since(started); elapsed < 900*time.Millisecond || elapsed > 2*time.Second {
			t.Fatalf("stubborn cancel took %s", elapsed)
		}
		if got := waitDebugCancelProbeResult(t, c, id); got != `{"ok":true,"value":{"ok":true,"value":{"cancelled":true}}}` {
			t.Fatalf("stubborn result = %s", got)
		}
	})
}

func startDebugCancelProbe(t *testing.T, c *wire.Core, params string) (uint64, bool) {
	t.Helper()
	raw, err := c.Call(context.Background(), "job.start", []byte(`{"method":"debug.cancel_probe","params":`+params+`}`))
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		OK    bool `json:"ok"`
		Value struct {
			Job         uint64 `json:"job"`
			Cancellable bool   `json:"cancellable"`
		} `json:"value"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil || !envelope.OK {
		t.Fatalf("job.start = %s", raw)
	}
	return envelope.Value.Job, envelope.Value.Cancellable
}

func waitDebugCancelProbeRunning(t *testing.T, c *wire.Core, id uint64) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	var after uint64
	for time.Now().Before(deadline) {
		raw, err := c.Call(context.Background(), "events.poll", []byte(`{"after":`+jsonNumber(after)+`,"max":64,"wait_ms":100}`))
		if err != nil {
			t.Fatal(err)
		}
		var poll struct {
			Events []wire.Event `json:"events"`
			Next   uint64       `json:"next"`
		}
		var envelope struct {
			OK    bool            `json:"ok"`
			Value json.RawMessage `json:"value"`
		}
		if json.Unmarshal(raw, &envelope) != nil || !envelope.OK || json.Unmarshal(envelope.Value, &poll) != nil {
			t.Fatalf("events.poll = %s", raw)
		}
		after = poll.Next
		for _, event := range poll.Events {
			if event.Job == id && event.Type == wire.EventJobProgress && string(event.Data) == `{"running":true}` {
				return
			}
		}
	}
	t.Fatalf("probe %d did not report running", id)
}

func cancelDebugProbe(t *testing.T, c *wire.Core, id uint64, want string) {
	t.Helper()
	params, _ := json.Marshal(map[string]uint64{"job": id})
	raw, err := c.Call(context.Background(), "job.cancel", params)
	if err != nil || string(raw) != `{"ok":true,"value":`+want+`}` {
		t.Fatalf("job.cancel = %s (%v), want %s", raw, err, want)
	}
}

func waitDebugCancelProbeResult(t *testing.T, c *wire.Core, id uint64) string {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	params, _ := json.Marshal(map[string]uint64{"job": id})
	for time.Now().Before(deadline) {
		raw, err := c.Call(context.Background(), "job.result", params)
		if err != nil {
			t.Fatal(err)
		}
		if string(raw) != `{"error":"dispatch_job_pending","job":`+jsonNumber(id)+`,"ok":false}` {
			return string(raw)
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("probe %d did not finish", id)
	return ""
}
