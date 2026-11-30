//go:build darwin || (linux && !android)

package router_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"runtime"
	"testing"

	"msime/core/base/hostplatform"
	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestDesktopVoiceModelRootUsesGoRoute(t *testing.T) {
	platform := hostplatform.Linux
	env := map[string]string{"HOME": t.TempDir()}
	if runtime.GOOS == "darwin" {
		platform = hostplatform.MacOS
	} else {
		env["XDG_DATA_HOME"] = filepath.Join(t.TempDir(), "data")
	}
	deps := &svc.Deps{
		HostParams: func() (svc.HostParams, bool) {
			return svc.HostParams{Platform: platform}, true
		},
		Getenv: func(key string) string { return env[key] },
	}
	fallback := wire.New(wire.Options{Platform: "synthetic"})
	defer fallback.Close()
	selected, err := router.New(fallback, svc.RouterOptions(deps))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("desktop.voice_model_root") != router.Go {
		t.Fatalf("desktop.voice_model_root route = %s", selected.State("desktop.voice_model_root"))
	}
	raw, err := selected.Call(context.Background(), "desktop.voice_model_root", []byte("null"))
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		OK    bool `json:"ok"`
		Value struct {
			Root string `json:"root"`
		} `json:"value"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatal(err)
	}
	if !envelope.OK || filepath.Base(envelope.Value.Root) != "voice-models" {
		t.Fatalf("desktop.voice_model_root = %s", raw)
	}
}
