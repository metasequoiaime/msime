package svc

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"

	"msime/core/router"
	"msime/core/wire"
)

func TestStandaloneOwnsIdentityAndRunsHooksAtExecution(t *testing.T) {
	svcTestInit(t, `{"platform":"`+svcTestPlatform(t)+`"}`)
	var calls atomic.Int32
	svcTestArea(t, "standalone_test", func(c *wire.Core, _ *Deps) {
		c.Handle(wire.Method{Name: "synthetic"}, func(context.Context, json.RawMessage) (any, error) { return true, nil })
	}, func(*Deps) []router.Hook {
		return []router.Hook{
			{Method: "synthetic", Fn: func(context.Context, string, []byte, []byte) []byte { panic("synthetic") }},
			{Method: "synthetic", Fn: func(_ context.Context, _ string, _ []byte, raw []byte) []byte { calls.Add(1); return raw }},
		}
	})
	core, err := NewStandalone(&Deps{HostParams: func() (HostParams, bool) { return HostParams{}, false }})
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	if core.Describe().SettingsHost != nil {
		t.Fatal("global identity escaped explicit dependencies")
	}
	raw, err := core.Call(context.Background(), "synthetic", nil)
	env, parse := wire.ParseEnvelope(raw)
	if err != nil || parse != nil || env.OK || env.Err.Code != wire.CodeInternal || calls.Load() != 1 {
		t.Fatal(string(raw), err, parse, calls.Load())
	}
	initialized, err := NewStandalone(&Deps{})
	if err != nil {
		t.Fatal(err)
	}
	defer initialized.Close()
	identity := initialized.Describe()
	if identity.SettingsHost == nil || *identity.SettingsHost != SettingsHostABI || identity.Platform != svcTestPlatform(t) {
		t.Fatal(identity)
	}
	if _, err := NewStandalone(nil); err == nil {
		t.Fatal("nil dependencies accepted")
	}
	if _, err := NewStandalone(&Deps{Rust: initialized}); err == nil {
		t.Fatal("Rust fallback accepted")
	}
}
