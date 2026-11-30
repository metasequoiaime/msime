package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestAiSkinPlanOperationsKeepRustErrorBoundaries(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	aiSkinPlanRegister(c, &Deps{})
	compose, err := c.Call(context.Background(), "ai_skin_plan", []byte(`{"operation":"compose","prompt":"晨雾里的竹林","model":"fast"}`))
	if err != nil || string(compose) == "" {
		t.Fatalf("compose = %s, err=%v", compose, err)
	}
	invalid, err := c.Call(context.Background(), "ai_skin_plan", []byte(`{"operation":"compose","prompt":"","model":"fast"}`))
	if err != nil || string(invalid) != `{"error":"ai_skin_invalid","ok":false}` {
		t.Fatalf("invalid compose = %s, err=%v", invalid, err)
	}
	unknown, err := c.Call(context.Background(), "ai_skin_plan", []byte(`{"operation":"unknown"}`))
	if err != nil || string(unknown) != `{"error":"ai_skin_invalid","ok":false}` {
		t.Fatalf("unknown operation = %s, err=%v", unknown, err)
	}
}
