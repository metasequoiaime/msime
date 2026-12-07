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

func containsBytes(value, wanted []byte) bool {
	for index := 0; index+len(wanted) <= len(value); index++ {
		match := true
		for offset := range wanted {
			if value[index+offset] != wanted[offset] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}
