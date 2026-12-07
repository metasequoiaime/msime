package main

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestInputExpressionQueryUsesGoPolicy(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	registerExpressionMethods(core)
	got, err := core.Call(context.Background(), "input_expression_query", []byte(`{"code":"1+2"}`))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"ok":true,"value":[{"text":"3","weight":3,"source":8},{"text":"1+2=3","weight":2,"source":8},{"text":"叁元整","weight":1,"source":8}]}`
	if string(got) != want {
		t.Fatalf("response = %s, want %s", got, want)
	}
}
