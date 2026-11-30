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

func TestAndroidPureParserRoutesUseGoAndCanRollBackIndividually(t *testing.T) {
	methods := []struct {
		name   string
		params string
	}{
		{name: "doubao_auth_headers", params: `{"auth_mode":"legacy","app_id":"synthetic-app","token":"synthetic-token","resource_id":"fixture-resource"}`},
		{name: "format_translation_gloss", params: `"test\\nfoo "`},
		{name: "parse_ai_response", params: `{"body":"{\"choices\":[{\"message\":{\"content\":\"{\\\"candidates\\\":[{\\\"text\\\":\\\"first\\\"},{\\\"text\\\":\\\"second\\\"}]}\"}}]}","limit":2}`},
		{name: "parse_ai_translation_response", params: `"{\\\"choices\\\":[{\\\"message\\\":{\\\"content\\\":\"{\\\\\"translation\\\\\":\\\\\"synthetic\\\\\"}\"}}]}"`},
		{name: "parse_custom_translation_response", params: `"{\\\"data\\\":{\\\"text\\\":\\\"\\\",\\\"translation\\\":\\\"synthetic\\\"}}"`},
		{name: "parse_niutrans_translation_response", params: `"{\\\"tgtText\\\":\\\" synthetic\\\\ngloss \\\"}"`},
		{name: "parse_tencent_translation_response", params: `{"body":"{\"Response\":{\"TargetTextList\":[\" hello \",\"\"]}}","expected":2}`},
		{name: "voice_model_setting_check", params: `{"asr_model_mirror":"https://mirror.example.test/","asr_model_path":"/Users/synthetic/model"}`},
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
	selected, err := router.New(newFallback(), svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	for _, test := range methods {
		if selected.State(test.name) != router.Go {
			t.Fatalf("%s default route = %s", test.name, selected.State(test.name))
		}
		raw, err := selected.Call(context.Background(), test.name, []byte(test.params))
		if err != nil {
			t.Fatalf("%s Go call: %v", test.name, err)
		}
		envelope, err := wire.ParseEnvelope(raw)
		if err != nil || !envelope.OK || bytesContainOwner(envelope.Value) {
			t.Fatalf("%s Go response = %s, err=%v", test.name, raw, err)
		}
	}

	for _, test := range methods {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv(router.EnvRoute, test.name+"=rust")
			rolled, err := router.New(newFallback(), svc.RouterOptions(&svc.Deps{}))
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
			envelope, parseErr := wire.ParseEnvelope(raw)
			var value struct {
				Owner  string `json:"phase2_owner"`
				Method string `json:"method"`
			}
			if parseErr == nil && envelope.OK {
				parseErr = json.Unmarshal(envelope.Value, &value)
			}
			if err != nil || parseErr != nil || !envelope.OK || value.Owner != "rust" || value.Method != test.name {
				t.Fatalf("%s Rust fallback = %s, err=%v parse=%v", test.name, raw, err, parseErr)
			}
		})
	}
}
