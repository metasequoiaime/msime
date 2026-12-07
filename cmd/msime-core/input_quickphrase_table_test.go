package main

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestInputQuickPhraseTableMergeUsesGoPolicy(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	registerQuickPhraseTableMethods(core)
	got, err := core.Call(context.Background(), "input_quickphrase_table_merge", []byte(`{"prefix":"a","existing":[{"text":"已有"}],"table":[{"key":"a","text":"已有"},{"key":"ab","text":"新增"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"ok":true,"value":[{"key":"","text":"已有","weight":0,"source":0},{"key":"ab","text":"新增","weight":0,"source":5}]}`
	if string(got) != want {
		t.Fatalf("response = %s, want %s", got, want)
	}
}
