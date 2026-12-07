package main

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestInputUnitsQueryUsesGoPolicy(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	registerUnitsMethods(core)
	got, err := core.Call(context.Background(), "input_units_query", []byte(`{"code":"3jin'g"}`))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"ok":true,"value":[{"text":"1500克","weight":3,"source":8},{"text":"1500","weight":2,"source":8},{"text":"3斤=1500克","weight":1,"source":8}]}`
	if string(got) != want {
		t.Fatalf("response = %s, want %s", got, want)
	}
}
