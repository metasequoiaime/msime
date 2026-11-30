package svc

import "context"

type accountRustRecorder struct{ called bool }

func (f *accountRustRecorder) Call(context.Context, string, []byte) ([]byte, error) {
	f.called = true
	return []byte(`{"ok":true,"value":{"from":"rust"}}`), nil
}
