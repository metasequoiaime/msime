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

func TestAndroidPurePolicyRoutesUseGoAndCanRollBackIndividually(t *testing.T) {
	methods := []struct {
		name   string
		params string
	}{
		{name: "candidate_color_update", params: `{"current":"native","value":"#7b3fbf"}`},
		{name: "cloud_request_url", params: `{"scheme":2,"generation":1,"identity":"synthetic","query_text":"nihao","cache_key":"synthetic","pinyin_segments":[],"cloud_eligible":true,"ai_eligible":false,"cloud_candidates":true,"session_id":1}`},
		{name: "cross_commit_spacing", params: `{"config":{"enabled":true,"excluded_apps":[]},"application":"com.example.Writer","context":{"scheme":3,"local_mode":"none"},"text":"写","preceding":116}`},
		{name: "custom_translation_plan", params: `{"target_language":"zh","candidates":[]}`},
		{name: "language_cycle", params: `{"enabled":true,"mode":3,"scheme":0,"last_chinese_scheme":-1,"has_composition":false}`},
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
		if err != nil || bytesContainOwner(envelope.Value) {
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
