package main

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestInputQuickPhraseExpandUsesGoPolicy(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	registerQuickPhraseMethods(core)
	got, err := core.Call(context.Background(), "input_quickphrase_expand", []byte(`{"text":"前${cursor}后"}`))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"ok":true,"value":{"text":"前后","cursor_byte":3}}`
	if string(got) != want {
		t.Fatalf("response = %s, want %s", got, want)
	}
}
