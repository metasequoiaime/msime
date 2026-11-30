package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestSnapshotVersionUsesInjectedProcessor(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	snapshotVersionRegister(c, &Deps{SnapshotProcessor: snapshotQueueProcessorFake{}})
	raw, err := c.Call(context.Background(), "snapshot_version", []byte(`{"resources":"/synthetic/resources","user_data":"/synthetic/user","cache":"/synthetic/cache","dictionaries":"/synthetic/dictionaries"}`))
	want := `{"ok":true,"value":{"generation":"legacy","version":"local-v1:legacy:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}}`
	if err != nil || string(raw) != want {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}

func TestSnapshotVersionReportsUnavailableWithoutProcessor(t *testing.T) {
	runner := &snapshotQueueRustTestCaller{}
	c := wire.New(wire.Options{})
	defer c.Close()
	snapshotVersionRegister(c, &Deps{Rust: runner})
	raw, err := c.Call(context.Background(), "snapshot_version", []byte(`{"resources":"/synthetic"}`))
	if err != nil || string(raw) != `{"error":"snapshot version unavailable","ok":false}` || runner.called {
		t.Fatalf("response = %s, err=%v, called=%v", raw, err, runner.called)
	}
}

func TestSnapshotVersionRejectsInvalidJSON(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	snapshotVersionRegister(c, &Deps{SnapshotProcessor: snapshotQueueProcessorFake{}})
	raw, err := c.Call(context.Background(), "snapshot_version", []byte(`{"resources":`))
	if err != nil || string(raw) != `{"error":"invalid snapshot buffer","ok":false}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}
