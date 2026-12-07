package main

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestInputChaiziQueryUsesGoPolicy(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	registerChaiziMethods(core)
	got, err := core.Call(context.Background(), "input_chaizi_query", []byte(`{"code":"huohuohuo"}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 || string(got[:1]) != "{" || !containsBytes(got, []byte("焱")) {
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
