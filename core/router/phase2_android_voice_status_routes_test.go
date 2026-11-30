//go:build android

package router_test

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestAndroidMobileVoiceStatusRoutesUseGoAndCanRollBackIndividually(t *testing.T) {
	methods := []struct {
		name   string
		params string
		want   string
	}{
		{
			name:   "mobile_voice_status",
			params: `{"provider":"local","resolved":false,"platform_available":true,"model_ready":true,"runtime_ready":true}`,
			want:   `{"ok":true,"value":{"status":null}}`,
		},
		{
			name:   "mobile_voice_polish_status",
			params: `{"enabled":true,"configured":false,"has_token":false}`,
			want:   `{"ok":true,"value":{"status":"未填写 API Key，识别结果不会润色"}}`,
		},
		{
			name:   "mobile_voice_policy",
			params: `{"provider":"openai","auth_mode":" legacy "}`,
			want:   `{"ok":true,"value":{"network":true,"legacy_auth":true}}`,
		},
	}
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	newFallback := func() *wire.Core {
		fallback := wire.New(wire.Options{Platform: "android"})
		for _, test := range methods {
			method, ok := methodCore.Lookup(test.name)
			if !ok {
				t.Fatal(test.name, "is not registered")
			}
			name := test.name
			fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
				return map[string]string{"phase2_owner": "rust", "method": name}, nil
			})
		}
		return fallback
	}

	t.Setenv(router.EnvRoute, "")
	fallback := newFallback()
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	for _, test := range methods {
		if selected.State(test.name) != router.Go {
			t.Fatalf("%s default route = %s", test.name, selected.State(test.name))
		}
		raw, err := selected.Call(context.Background(), test.name, []byte(test.params))
		if err != nil || !bytes.Equal(raw, []byte(test.want)) {
			t.Fatalf("%s Go response = %s, want %s, err=%v", test.name, raw, test.want, err)
		}
	}

	for _, test := range methods {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv(router.EnvRoute, test.name+"=rust")
			fallback := newFallback()
			rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
			if err != nil {
				t.Fatal(err)
			}
			defer rolled.Close()
			for _, other := range methods {
				want := router.Go
				if other.name == test.name {
					want = router.Rust
				}
				if rolled.State(other.name) != want {
					t.Fatalf("%s rollback changed %s to %s", test.name, other.name, rolled.State(other.name))
				}
			}
			raw, err := rolled.Call(context.Background(), test.name, []byte(test.params))
			var value struct {
				Owner  string `json:"phase2_owner"`
				Method string `json:"method"`
			}
			envelope, parseErr := wire.ParseEnvelope(raw)
			if err == nil && parseErr == nil && envelope.OK {
				parseErr = json.Unmarshal(envelope.Value, &value)
			}
			if err != nil || parseErr != nil || !envelope.OK || value.Owner != "rust" || value.Method != test.name {
				t.Fatalf("%s Rust fallback = %s, want owner/method, err=%v parse=%v", test.name, raw, err, parseErr)
			}
		})
	}
}
