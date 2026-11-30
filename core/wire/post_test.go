package wire

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"
	"time"
)

func TestExecutionPostHookRunsBeforeJobStorageAndDoesNotReplayOnResult(t *testing.T) {
	var calls atomic.Int32
	version := 1
	c := New(Options{SettingsHost: &version, AfterCall: func(_ context.Context, name string, _ []byte, raw []byte) []byte {
		if name != "synthetic" {
			t.Errorf("adapter reached hook: %s", name)
		}
		calls.Add(1)
		return EncodeErr(Fail("synthetic_final_failure", nil))
	}})
	defer c.Close()
	version = 9
	description := c.Describe()
	if *description.SettingsHost != 1 {
		t.Fatal(description)
	}
	*description.SettingsHost = 8
	if *c.Describe().SettingsHost != 1 {
		t.Fatal("mutable identity escaped")
	}
	c.Handle(Method{Name: "synthetic", Job: JobAllowed}, func(context.Context, json.RawMessage) (any, error) { return true, nil })
	raw, err := c.Call(context.Background(), "job.start", []byte(`{"method":"synthetic","params":null}`))
	if err != nil {
		t.Fatal(err)
	}
	var started struct {
		Value struct {
			Job uint64 `json:"job"`
		} `json:"value"`
	}
	if json.Unmarshal(raw, &started) != nil || started.Value.Job == 0 {
		t.Fatal(string(raw))
	}
	deadline := time.Now().Add(time.Second)
	for {
		params, _ := json.Marshal(map[string]uint64{"job": started.Value.Job})
		raw, err = c.Call(context.Background(), "job.result", params)
		if err != nil {
			t.Fatal(err)
		}
		outer, _ := ParseEnvelope(raw)
		if outer.OK {
			inner, e := ParseEnvelope(outer.Value)
			if e != nil || inner.OK || inner.Err.Code != "synthetic_final_failure" {
				t.Fatalf("job envelope: %s %v", raw, e)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(string(raw))
		}
		time.Sleep(time.Millisecond)
	}
	if calls.Load() != 1 {
		t.Fatal(calls.Load())
	}
	var after uint64
	for time.Now().Before(deadline) {
		batch := poll(t, c, after, 100, 100)
		after = batch.Next
		for _, event := range batch.Events {
			if event.Type == EventJobDone {
				var data struct {
					OK bool `json:"ok"`
				}
				if json.Unmarshal(event.Data, &data) != nil || data.OK {
					t.Fatal(string(event.Data))
				}
				return
			}
		}
	}
	t.Fatal("job.done was not emitted")
}

func TestExecutionPostHookContainsPanicAndInvalidEnvelope(t *testing.T) {
	for _, panicHook := range []bool{false, true} {
		c := New(Options{AfterCall: func(context.Context, string, []byte, []byte) []byte {
			if panicHook {
				panic("synthetic private")
			}
			return []byte(`[]`)
		}})
		c.Handle(Method{Name: "synthetic"}, func(context.Context, json.RawMessage) (any, error) { return 1, nil })
		raw, err := c.Call(context.Background(), "synthetic", nil)
		if err != nil {
			t.Fatal(err)
		}
		env, e := ParseEnvelope(raw)
		if e != nil || env.OK || env.Err.Code != CodeInternal {
			t.Fatal(string(raw), e)
		}
		_ = c.Close()
	}
}
