//go:build ios || ohos

package router_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestMobileTypingStatisticsRoutesUseGoAndCanRollBack(t *testing.T) {
	cases := []struct {
		name    string
		request []byte
		wantGo  string
	}{
		{
			name:    "typing_statistics",
			request: []byte(`{"directory":"` + filepath.Join(t.TempDir(), "statistics") + `","action":{"operation":"load"}}`),
			wantGo:  "json",
		},
		{
			name:    "typing_statistics_enabled",
			request: []byte(`"` + filepath.Join(t.TempDir(), "statistics") + `"`),
			wantGo:  `{"ok":true,"value":0}`,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			methodCore := wire.New(wire.Options{})
			defer methodCore.Close()
			svc.Register(methodCore, &svc.Deps{})
			method, ok := methodCore.Lookup(test.name)
			if !ok {
				t.Fatal(test.name, " is not registered")
			}
			fallback := wire.New(wire.Options{Platform: "mobile"})
			defer fallback.Close()
			fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
				return "rust", nil
			})
			t.Setenv(router.EnvRoute, "")
			selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
			if err != nil {
				t.Fatal(err)
			}
			defer selected.Close()
			if selected.State(test.name) != router.Go {
				t.Fatalf("default route = %s", selected.State(test.name))
			}
			raw, err := selected.Call(context.Background(), test.name, test.request)
			if err != nil || (test.wantGo == "json" && !json.Valid(raw)) || (test.wantGo != "json" && string(raw) != test.wantGo) {
				t.Fatalf("Go response = %s, err=%v", raw, err)
			}
			t.Setenv(router.EnvRoute, test.name+"=rust")
			rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
			if err != nil {
				t.Fatal(err)
			}
			defer rolled.Close()
			raw, err = rolled.Call(context.Background(), test.name, test.request)
			if err != nil || string(raw) != `{"ok":true,"value":"rust"}` {
				t.Fatalf("Rust rollback = %s, err=%v", raw, err)
			}
		})
	}
}
