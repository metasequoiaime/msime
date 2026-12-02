package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestSnapshotQueueUnknownOperationDoesNotUseRust(t *testing.T) {
	runner := &snapshotQueueRustTestCaller{}
	c := wire.New(wire.Options{})
	defer c.Close()
	snapshotQueueRegister(c, &Deps{Rust: runner})
	raw, err := c.Call(context.Background(), "snapshot_queue", []byte(`{"action":{"operation":"synthetic_unknown"}}`))
	if err != nil || string(raw) != `{"error":"snapshot_invalid","ok":false}` || runner.called {
		t.Fatalf("response=%s err=%v called=%v", raw, err, runner.called)
	}
}
