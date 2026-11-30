package difftest

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func replayOrderSession(marker string, delayMS int) *Session {
	seed := "before"
	params, _ := json.Marshal(map[string]any{"path": "{{tmp:0}}/state.txt", "delay_ms": delayMS})
	write, _ := json.Marshal(map[string]any{"path": marker, "text": "next step ran"})
	envelope, _ := json.Marshal(map[string]any{"ok": true, "value": map[string]any{"path": marker}})
	return &Session{Name: "ordering", Seeds: []Seed{{Path: "{{tmp:0}}/state.txt", Mode: "0600", Text: &seed}}, Steps: []Step{
		{Step: 1, Method: "slow.read", Params: params, Envelope: json.RawMessage(`{"ok":true,"value":"before"}`)},
		{Step: 2, Method: "write", Params: json.RawMessage(`{"path":"{{tmp:0}}/state.txt","text":"after"}`), Envelope: json.RawMessage(`{"ok":true,"value":{"path":"{{tmp:0}}/state.txt"}}`)},
		{Step: 3, Method: "write", Params: write, Envelope: envelope},
	}}
}

func TestReplaySlowOrdinaryStepCompletesBeforeFollowingWrites(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "next.txt")
	backend := fakeBackendOf(t, "ordered")
	res, err := Replay(context.Background(), replayOrderSession(marker, 60), Options{A: backend, B: backend, stepSettle: time.Millisecond})
	if err != nil || res.AsRecorded != 3 || len(res.Diffs) != 0 {
		t.Fatalf("%+v %v", res, err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal(err)
	}
}

func TestReplayWaitDeadlineAbortsInsteadOfAdvancing(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "next.txt")
	backend := fakeBackendOf(t, "ordered")
	_, err := Replay(context.Background(), replayOrderSession(marker, 200), Options{A: backend, B: backend, stepSettle: time.Millisecond, stepWaitMax: 20 * time.Millisecond})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("%v", err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("later step ran: %v", err)
	}
}

func TestReplayRequestDeadlineAbortsInsteadOfAdvancing(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "next.txt")
	backend := fakeBackendOf(t, "ordered")
	_, err := Replay(context.Background(), replayOrderSession(marker, 200), Options{A: backend, B: backend, StepTimeout: 20 * time.Millisecond, stepSettle: time.Millisecond, stepWaitMax: time.Second})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("%v", err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("later step ran: %v", err)
	}
}

func TestReplayContextCancellationStopsPendingSteps(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "next.txt")
	backend := fakeBackendOf(t, "ordered")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	session := replayOrderSession(marker, 20000)
	started := filepath.Join(t.TempDir(), "started.txt")
	var params map[string]any
	if err := json.Unmarshal(session.Steps[0].Params, &params); err != nil {
		t.Fatal(err)
	}
	params["started"] = started
	session.Steps[0].Params, _ = json.Marshal(params)
	ready := make(chan bool, 1)
	go func() {
		tick := time.NewTicker(5 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				ready <- false
				return
			case <-tick.C:
				if _, err := os.Stat(started); err == nil {
					ready <- true
					cancel()
					return
				}
			}
		}
	}()
	_, err := Replay(ctx, session, Options{A: backend, B: backend, stepSettle: time.Millisecond})
	cancel()
	if !<-ready || !errors.Is(err, context.Canceled) {
		t.Fatalf("pending request was not canceled: %v", err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("later step ran: %v", err)
	}
}

func TestReplayPendingHostCallCanReceiveLaterReply(t *testing.T) {
	backend := fakeBackendOf(t, "ordered")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	s := &Session{Name: "hostreply", Steps: []Step{
		{Step: 1, Method: "needs_reply", Params: json.RawMessage("null"), Envelope: json.RawMessage(`{"ok":true,"value":null}`)},
		{Step: 2, Method: "host.reply", Params: json.RawMessage(`{"call":"{{call#1}}","result":null,"error":null}`), Envelope: json.RawMessage(`{"ok":true,"value":null}`)},
	}}
	res, err := Replay(ctx, s, Options{A: backend, B: backend, stepSettle: time.Millisecond})
	if err != nil || res.AsRecorded != 2 || len(res.Diffs) != 0 {
		t.Fatalf("%+v %v", res, err)
	}
}
