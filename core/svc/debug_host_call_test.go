package svc

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"msime/core/wire"
)

func TestDebugHostCallMapsUnavailableHost(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	debugHostCallRegister(c, nil)
	raw, err := c.Call(context.Background(), "debug.host_call", []byte(`{"op":"synthetic.missing"}`))
	if err != nil || string(raw) != `{"error":"host_unavailable","ok":false,"op":"synthetic.missing"}` {
		t.Fatalf("host call = %s (%v)", raw, err)
	}
}

func TestDebugHostCallSendsEventAndReturnsReply(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	debugHostCallRegister(c, nil)
	if raw, err := c.Call(context.Background(), "host.serve", []byte(`{"ops":["synthetic.open"]}`)); err != nil || string(raw) != `{"ok":true,"value":null}` {
		t.Fatalf("host.serve = %s (%v)", raw, err)
	}

	result := make(chan []byte, 1)
	go func() {
		raw, _ := c.Call(context.Background(), "debug.host_call", []byte(`{"op":"synthetic.open","data":{"url":"https://example.invalid/"}}`))
		result <- raw
	}()

	raw, err := c.Call(context.Background(), "events.poll", []byte(`{"after":0,"max":8,"wait_ms":1000}`))
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		Value wire.Poll `json:"value"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil || len(envelope.Value.Events) != 1 {
		t.Fatalf("events.poll = %s (%v)", raw, err)
	}
	var event struct {
		Call uint64 `json:"call"`
		Op   string `json:"op"`
	}
	if err := json.Unmarshal(envelope.Value.Events[0].Data, &event); err != nil || event.Call == 0 || event.Op != "synthetic.open" {
		t.Fatalf("host.call event = %s (%v)", envelope.Value.Events[0].Data, err)
	}
	reply, _ := json.Marshal(map[string]any{"call": event.Call, "result": map[string]bool{"opened": true}})
	if raw, err := c.Call(context.Background(), "host.reply", reply); err != nil || string(raw) != `{"ok":true,"value":null}` {
		t.Fatalf("host.reply = %s (%v)", raw, err)
	}
	select {
	case raw := <-result:
		if string(raw) != `{"ok":true,"value":{"opened":true}}` {
			t.Fatalf("debug.host_call = %s", raw)
		}
	case <-time.After(time.Second):
		t.Fatal("debug.host_call did not receive host.reply")
	}
}

func TestDebugHostCallTimesOutWithOperation(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	debugHostCallRegister(c, nil)
	if raw, err := c.Call(context.Background(), "host.serve", []byte(`{"ops":["synthetic.slow"]}`)); err != nil || string(raw) != `{"ok":true,"value":null}` {
		t.Fatalf("host.serve = %s (%v)", raw, err)
	}
	raw, err := c.Call(context.Background(), "debug.host_call", []byte(`{"op":"synthetic.slow","timeout_ms":0}`))
	if err != nil || string(raw) != `{"error":"host_timeout","ok":false,"op":"synthetic.slow"}` {
		t.Fatalf("debug.host_call timeout = %s (%v)", raw, err)
	}
}
