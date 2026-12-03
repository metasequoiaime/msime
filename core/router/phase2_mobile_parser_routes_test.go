//go:build ios || ohos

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

func TestIOSAndHarmonyMobileParserRoutesUseGoAndCanRollBack(t *testing.T) {
	cases := []struct {
		name   string
		params any
		want   string
	}{
		{name: "format_translation_gloss", params: "test\nfoo ", want: `{"ok":true,"value":"test foo"}`},
		{name: "parse_ai_response", params: map[string]any{"body": `{"choices":[{"message":{"content":"{\"candidates\":[{\"text\":\"first\"},{\"text\":\"second\"}]}"}}]}`, "limit": 2}, want: `{"ok":true,"value":["first","second"]}`},
		{name: "parse_ai_translation_response", params: `{"choices":[{"message":{"content":"{\"translation\":\"synthetic\"}"}}]}`, want: `{"ok":true,"value":"synthetic"}`},
		{name: "parse_custom_translation_response", params: `{"data":{"text":"","translation":"synthetic"}}`, want: `{"ok":true,"value":"synthetic"}`},
		{name: "parse_niutrans_translation_response", params: `{"tgtText":" synthetic\ngloss "}`, want: `{"ok":true,"value":"synthetic gloss"}`},
		{name: "parse_tencent_translation_response", params: map[string]any{"body": `{"Response":{"TargetTextList":[" hello ",""]}}`, "expected": 2}, want: `{"ok":true,"value":["hello",null]}`},
	}
	for _, goos := range []string{"ios", "ohos"} {
		for _, test := range cases {
			route, ok := router.Generated()[test.name]
			if !ok {
				t.Fatal(test.name, " is not in the generated route table")
			}
			if route.On(goos) != router.Go {
				t.Fatalf("%s on %s = %s", test.name, goos, route.On(goos))
			}
		}
	}

	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	newFallback := func() *wire.Core {
		fallback := wire.New(wire.Options{Platform: "mobile"})
		for _, test := range cases {
			method, ok := methodCore.Lookup(test.name)
			if !ok {
				t.Fatal(test.name, " is not registered")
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
	for _, test := range cases {
		if selected.State(test.name) != router.Go {
			t.Fatalf("%s default route = %s", test.name, selected.State(test.name))
		}
		params, err := json.Marshal(test.params)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := selected.Call(context.Background(), test.name, params)
		if err != nil || !bytes.Equal(raw, []byte(test.want)) {
			t.Fatalf("%s Go response = %s, want %s, err=%v", test.name, raw, test.want, err)
		}
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv(router.EnvRoute, test.name+"=rust")
			rolled, err := router.New(newFallback(), svc.RouterOptions(&svc.Deps{}))
			if err != nil {
				t.Fatal(err)
			}
			defer rolled.Close()
			for _, other := range cases {
				want := router.Go
				if other.name == test.name {
					want = router.Rust
				}
				if rolled.State(other.name) != want {
					t.Fatalf("%s rollback changed %s to %s", test.name, other.name, rolled.State(other.name))
				}
			}
			params, err := json.Marshal(test.params)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := rolled.Call(context.Background(), test.name, params)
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
