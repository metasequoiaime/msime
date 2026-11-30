package svc

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"msime/core/wire"
)

func TestDebugProgressReportsStepsAndStopsOnCancel(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	debugProgressRegister(c, nil)

	started, err := c.Call(context.Background(), "job.start", []byte(`{"method":"debug.progress","params":{"steps":100,"delay_ms":2,"delta":true}}`))
	if err != nil {
		t.Fatal(err)
	}
	start, err := wire.ParseEnvelope(started)
	if err != nil || !start.OK {
		t.Fatalf("start = %s (%v)", started, err)
	}
	var job struct {
		Job uint64 `json:"job"`
	}
	if err := json.Unmarshal(start.Value, &job); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	cancel, err := c.Call(context.Background(), "job.cancel", []byte(`{"job":1}`))
	if err != nil || string(cancel) != `{"ok":true,"value":{"cancelled":true,"detached":false}}` {
		t.Fatalf("cancel = %s (%v)", cancel, err)
	}
	result, err := c.Call(context.Background(), "job.result", []byte(`{"job":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(result) == 0 || string(result) == `{"error":"job_pending","job":1,"ok":false}` {
		t.Fatalf("result = %s", result)
	}
}
