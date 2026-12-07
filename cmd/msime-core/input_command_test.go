package main

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestInputCommandMethodsExposeGoPolicy(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	registerCommandMethods(core)
	cases := []struct {
		method string
		params string
		want   string
	}{
		{"input_command_translation_source", `{"code":"fyhello'world","table":[]}`, `{"ok":true,"text":"hello world","trigger":"fy"}`},
		{"input_command_takes_word_separator", `{"code":"fyhello"}`, `true`},
		{"input_command_plugin_source", `{"code":"weather12+","table":[],"plugins":[{"trigger":"weather","title":"天气","extended":true}]}`, `{"argument":"12+","ok":true,"trigger":"weather"}`},
		{"input_command_usable_plugins", `{"table":[],"plugins":[{"trigger":"weather","title":"天气","extended":true},{"trigger":"x","title":"短","extended":false}]}`, `[{"trigger":"weather","title":"天气","extended":true}]`},
	}
	for _, test := range cases {
		t.Run(test.method, func(t *testing.T) {
			got, err := core.Call(context.Background(), test.method, []byte(test.params))
			if err != nil {
				t.Fatal(err)
			}
			want := `{"ok":true,"value":` + test.want + `}`
			if string(got) != want {
				t.Fatalf("response = %s, want %s", got, want)
			}
		})
	}
}
