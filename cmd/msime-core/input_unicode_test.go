package main

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestInputUnicodeQueryUsesGoPolicy(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	registerUnicodeMethods(core)
	got, err := core.Call(context.Background(), "input_unicode_query", []byte(`{"code":"+41"}`))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"ok":true,"value":[{"text":"A","pinyin":"U+0041","weight":2,"source":8}]}`
	if string(got) != want {
		t.Fatalf("response = %s, want %s", got, want)
	}
	got, err = core.Call(context.Background(), "input_unicode_query", []byte(`{"code":"d800"}`))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"ok":true,"value":[]}` {
		t.Fatalf("invalid response = %s", got)
	}
}
