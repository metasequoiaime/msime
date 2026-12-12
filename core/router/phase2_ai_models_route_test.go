package router_test

import (
	"runtime"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestAIModelsUsesGoOnDesktopAndRustOnOtherHostPlatforms(t *testing.T) {
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	svc.Register(fallback, &svc.Deps{})
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	want := router.Rust
	if runtime.GOOS == "darwin" {
		want = router.Go
	}
	if selected.State("ai_models") != want {
		t.Fatalf("ai_models on %s = %s, want %s", runtime.GOOS, selected.State("ai_models"), want)
	}
	if selected.State("ai_test") != want {
		t.Fatalf("ai_test on %s = %s, want %s", runtime.GOOS, selected.State("ai_test"), want)
	}
	if selected.State("providers.ai_models") != want {
		t.Fatalf("providers.ai_models on %s = %s, want %s", runtime.GOOS, selected.State("providers.ai_models"), want)
	}
	if selected.State("providers.ai_test") != want {
		t.Fatalf("providers.ai_test on %s = %s, want %s", runtime.GOOS, selected.State("providers.ai_test"), want)
	}
	if selected.State("providers.test_api_credential") != want {
		t.Fatalf("providers.test_api_credential on %s = %s, want %s", runtime.GOOS, selected.State("providers.test_api_credential"), want)
	}
	if selected.State("test_voice_credential") != want {
		t.Fatalf("test_voice_credential on %s = %s, want %s", runtime.GOOS, selected.State("test_voice_credential"), want)
	}
	if selected.State("test_api_credential") != want {
		t.Fatalf("test_api_credential on %s = %s, want %s", runtime.GOOS, selected.State("test_api_credential"), want)
	}
	if selected.State("account_chat_stream") != want {
		t.Fatalf("account_chat_stream on %s = %s, want %s", runtime.GOOS, selected.State("account_chat_stream"), want)
	}
	if selected.State("account_chat_cancel") != want {
		t.Fatalf("account_chat_cancel on %s = %s, want %s", runtime.GOOS, selected.State("account_chat_cancel"), want)
	}
}
