package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestCustomTranslationPlanRouteReturnsProviderItems(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	customTranslationPlanRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "custom_translation_plan", []byte(`{"target_language":"ja","candidates":[{"text":"Hello","source":0},{"text":"你好","source":8},{"text":"😀","source":0}]}`))
	if err != nil || string(raw) != `{"ok":true,"value":[{"text":"Hello","key":"hello","source_language":"en","target_language":"zh"},{"text":"你好","key":"你好","source_language":"zh","target_language":"ja"}]}` {
		t.Fatalf("got %s, err=%v", raw, err)
	}
}
