//go:build android

package router_test

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestAndroidCredentialTestRoutesUseGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	deps := &svc.Deps{}
	svc.Register(methodCore, deps)
	fallback := wire.New(wire.Options{Platform: "android"})
	defer fallback.Close()
	for _, method := range []string{"test_api_credential", "test_voice_credential"} {
		handler, ok := methodCore.Lookup(method)
		if !ok {
			t.Fatalf("%s is not registered", method)
		}
		fallback.Handle(handler, func(context.Context, json.RawMessage) (any, error) {
			return map[string]string{"phase2_owner": "rust"}, nil
		})
	}
	for _, test := range []struct {
		method string
		params []byte
		want   string
	}{
		{method: "test_api_credential", params: []byte(`{"service":"unknown","config":{}}`), want: `{"error":"invalid credential test request","ok":false}`},
		{method: "test_voice_credential", params: []byte(`{"service":"unknown","preferences_directory":"/synthetic/preferences"}`), want: `{"detail":"invalid credential test request","error":"dispatch_invalid_params","method":"test_voice_credential","ok":false}`},
	} {
		t.Run(test.method, func(t *testing.T) {
			t.Setenv(router.EnvRoute, "")
			selected, err := router.New(fallback, svc.RouterOptions(deps))
			if err != nil {
				t.Fatal(err)
			}
			defer selected.Close()
			if selected.State(test.method) != router.Go {
				t.Fatalf("default route = %s", selected.State(test.method))
			}
			raw, err := selected.Call(context.Background(), test.method, test.params)
			if err != nil || string(raw) != test.want {
				t.Fatalf("Go response = %s, err=%v", raw, err)
			}
			t.Setenv(router.EnvRoute, test.method+"=rust")
			rolled, err := router.New(fallback, svc.RouterOptions(deps))
			if err != nil {
				t.Fatal(err)
			}
			defer rolled.Close()
			if rolled.State(test.method) != router.Rust {
				t.Fatalf("rollback route = %s", rolled.State(test.method))
			}
			raw, err = rolled.Call(context.Background(), test.method, test.params)
			if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
				t.Fatalf("Rust rollback = %s, err=%v", raw, err)
			}
		})
	}
}
