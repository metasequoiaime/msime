package svc

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"msime/core/wire"
)

func TestNoticeDismissUsesPrivateLockedCache(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	noticeDismissRegister(c, &Deps{})
	invalid, err := c.Call(context.Background(), "notice_dismiss", []byte(`{"directory":"relative","id":"synthetic"}`))
	if err != nil || string(invalid) != `{"error":"notice storage is unavailable","ok":false}` {
		t.Fatalf("invalid directory = %s, err=%v", invalid, err)
	}
	directory := t.TempDir()
	request := []byte(`{"directory":"` + directory + `","id":"synthetic-notice"}`)
	first, err := c.Call(context.Background(), "notice_dismiss", request)
	if err != nil || string(first) != `{"ok":true,"value":true}` {
		t.Fatalf("first dismiss = %s, err=%v", first, err)
	}
	second, err := c.Call(context.Background(), "notice_dismiss", request)
	if err != nil || string(second) != `{"ok":true,"value":true}` {
		t.Fatalf("idempotent dismiss = %s, err=%v", second, err)
	}
	data, err := os.ReadFile(filepath.Join(directory, "notices.json"))
	if err != nil || len(data) == 0 {
		t.Fatalf("notice cache = %q, err=%v", data, err)
	}
}
