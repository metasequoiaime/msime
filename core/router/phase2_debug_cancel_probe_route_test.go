package router_test

import (
	"context"
	"encoding/json"
	"runtime"
	"testing"
	"time"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestDebugCancelProbeRouteUsesGoAndCanRollBack(t *testing.T) {
	t.Setenv(router.EnvRoute, "")
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("debug.cancel_probe")
	if !ok {
		t.Fatal("debug.cancel_probe is not registered")
	}
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	fallback.HandleJob(method, func(*wire.Job, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})

	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("debug.cancel_probe") != router.Go {
		t.Fatalf("default route = %s", selected.State("debug.cancel_probe"))
	}
	started, err := selected.Call(context.Background(), "job.start", []byte(`{"method":"debug.cancel_probe","params":{"timeout_ms":0}}`))
	if err != nil || string(started) == "" {
		t.Fatalf("Go job.start = %s (%v)", started, err)
	}
	var start struct {
		Value struct {
			Job         uint64 `json:"job"`
			Cancellable bool   `json:"cancellable"`
		} `json:"value"`
	}
	if err := json.Unmarshal(started, &start); err != nil || !start.Value.Cancellable {
		t.Fatalf("Go job.start = %s", started)
	}
	if result := waitRouteJobResult(t, selected, start.Value.Job); result != `{"ok":true,"value":{"ok":true,"value":{"cancelled":false}}}` {
		t.Fatalf("Go job.result = %s", result)
	}

	t.Setenv(router.EnvRoute, "debug.cancel_probe=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("debug.cancel_probe") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("debug.cancel_probe"))
	}
	raw, err := rolled.Call(context.Background(), "job.start", []byte(`{"method":"debug.cancel_probe","params":null}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"cancellable":true,"job":1}}` {
		t.Fatalf("Rust route raw = %s (%v)", raw, err)
	}
}

func waitRouteJobResult(t *testing.T, c *router.Router, id uint64) string {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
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
	t.Fatalf("job %d did not finish", id)
	return ""
}

func jsonNumber(v uint64) string {
	b, _ := json.Marshal(v)
	return string(b)
}
