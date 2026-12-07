package main

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestInputSymbolQueryUsesGoPolicy(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	registerSymbolMethods(core)
	got, err := core.Call(context.Background(), "input_symbol_query", []byte(`{"code":"sum"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !containsBytes(got, []byte("∑")) {
		t.Fatalf("response = %s", got)
	}
}

