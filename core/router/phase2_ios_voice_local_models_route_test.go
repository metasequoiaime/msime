//go:build ios

package router_test

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestIOSVoiceLocalModelRoutesUseGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})

	methods := []string{"voice_local_models", "voice_local_model_install", "voice_local_model_cancel", "voice_local_model_remove"}
	for _, name := range methods {
		method, ok := methodCore.Lookup(name)
		if !ok {
			t.Fatalf("%s is not registered", name)
		}

		t.Run(name, func(t *testing.T) {
			fallback := wire.New(wire.Options{Platform: "ios"})
			defer fallback.Close()
			if name == "voice_local_model_install" {
				fallback.HandleJob(method, func(*wire.Job, json.RawMessage) (any, error) {
					return map[string]string{"phase2_owner": "rust"}, nil
				})
			} else {
				fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
					return map[string]string{"phase2_owner": "rust"}, nil
				})
			}
			t.Setenv(router.EnvRoute, "")
			selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
			if err != nil {
				t.Fatal(err)
			}
			defer selected.Close()
			if selected.State(name) != router.Go {
				t.Fatalf("default route = %s", selected.State(name))
			}
			var raw []byte
			switch name {
			case "voice_local_models":
				raw, err = selected.Call(context.Background(), name, []byte(`{"root":"relative"}`))
				if err != nil || string(raw) != `{"error":"invalid local model root","ok":false}` {
					t.Fatalf("Go response = %s, err=%v", raw, err)
				}
			case "voice_local_model_remove":
				raw, err = selected.Call(context.Background(), name, []byte(`{"root":"relative","id":"x-asr-zh-en-streaming"}`))
				if err != nil || string(raw) != `{"error":"invalid local model root","ok":false}` {
					t.Fatalf("Go response = %s, err=%v", raw, err)
				}
			case "voice_local_model_install":
				raw, err = selected.Call(context.Background(), "job.start", []byte(`{"method":"voice_local_model_install","params":{"root":"relative","id":"x-asr-zh-en-streaming","files":[]}}`))
				if err != nil || !json.Valid(raw) || string(raw) == `{"ok":true,"value":{"phase2_owner":"rust"}}` {
					t.Fatalf("Go job start = %s, err=%v", raw, err)
				}
			case "voice_local_model_cancel":
				raw, err = selected.Call(context.Background(), name, []byte(`null`))
				if err != nil || string(raw) != `{"ok":true,"value":false}` {
					t.Fatalf("Go response = %s, err=%v", raw, err)
				}
			}

			t.Setenv(router.EnvRoute, name+"=rust")
			rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
			if err != nil {
				t.Fatal(err)
			}
			defer rolled.Close()
			if rolled.State(name) != router.Rust {
				t.Fatalf("rollback route = %s", rolled.State(name))
			}
			if name == "voice_local_model_install" {
				raw, err = rolled.Call(context.Background(), "job.start", []byte(`{"method":"voice_local_model_install","params":{"root":"relative","id":"x-asr-zh-en-streaming","files":[]}}`))
				if err != nil || len(raw) == 0 {
					t.Fatalf("Rust rollback = %s, err=%v", raw, err)
				}
				return
			}
			raw, err = rolled.Call(context.Background(), name, []byte(`null`))
			if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
				t.Fatalf("Rust rollback = %s, err=%v", raw, err)
			}
		})
	}
}
