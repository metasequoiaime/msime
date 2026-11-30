package caps_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
)

// detached stands in for the graph: these tests make no graph-bound calls.
type detached struct{}

func (detached) Post(fn func()) { go fn() }

func client(t *testing.T, core *rusttest.Core) *rust.Client {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := rust.NewClient(ctx, core, rust.Options{Graph: detached{}, PollWait: 50 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestDesktopLoadsTheSettingsHostCapabilities(t *testing.T) {
	core := rusttest.New(rusttest.Options{Platform: hostenv.PlatformMacOS})
	core.Handle(rust.Method{Name: "settings.host_capabilities"}, func(params json.RawMessage) (any, error) {
		return map[string]any{"handwriting": false, "arch": "aarch64"}, nil
	})
	core.Handle(rust.Method{Name: "host_capabilities", Shape: "buf", Args: []rust.Arg{{Name: "platform", Enc: rust.EncText}}, Ret: "envelope"}, func(json.RawMessage) (any, error) {
		t.Error("desktop asked the plain export although settings.host_capabilities is offered")
		return map[string]any{}, nil
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cp, err := caps.Load(ctx, client(t, core), hostenv.Env{Platform: hostenv.PlatformMacOS}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if cp.Bool("handwriting", true) || cp.String("arch") != "aarch64" {
		t.Errorf("capabilities %v", cp.Host)
	}
	calls := core.CallsTo("settings.host_capabilities")
	if len(calls) != 1 || string(calls[0].Params) != `{"platform":"macos"}` {
		t.Errorf("settings.host_capabilities calls %v", calls)
	}
}

// A phone's core is host-api alone: msime-settings-host and its settings.* methods are desktop only, so the capabilities come from the host_capabilities export, whose params are the platform as a JSON string.
func TestAPhoneLoadsTheCapabilityExport(t *testing.T) {
	core := rusttest.New(rusttest.Options{Platform: hostenv.PlatformAndroid})
	core.Handle(rust.Method{Name: "host_capabilities", Shape: "buf", Args: []rust.Arg{{Name: "platform", Enc: rust.EncText}}, Ret: "envelope"}, func(params json.RawMessage) (any, error) {
		var platform string
		if err := json.Unmarshal(params, &platform); err != nil || platform != hostenv.PlatformAndroid {
			return nil, rusttest.Failf("dispatch_invalid_params", map[string]any{"method": "host_capabilities"})
		}
		return map[string]any{"floating_toolbar": false, "typing_statistics": true}, nil
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cp, err := caps.Load(ctx, client(t, core), hostenv.Env{Platform: hostenv.PlatformAndroid, Mobile: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if cp.Page("floating-toolbar") || !cp.Page("typing-statistics") || !cp.Mobile {
		t.Errorf("capabilities %v", cp.Host)
	}
	if n := len(core.CallsTo("host_capabilities")); n != 1 {
		t.Errorf("%d host_capabilities calls, want 1", n)
	}
}
