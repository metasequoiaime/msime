package main

import (
	"strings"
	"testing"
)

func TestEngineStartupRequiresExplicitUsablePath(t *testing.T) {
	selected, err := engineOpen(func(string) (string, bool) { return "", false })
	if selected.voiceHotwords != nil || selected.maintenance != nil || err != nil {
		t.Fatalf("unset engine: %v, %v", selected, err)
	}
	for _, path := range []string{"", "relative"} {
		selected, err := engineOpen(func(key string) (string, bool) {
			if key != engineEnvLibrary {
				t.Fatalf("unexpected environment lookup %s", key)
			}
			return path, true
		})
		if selected.voiceHotwords != nil || selected.maintenance != nil || err == nil {
			t.Fatalf("explicit invalid engine path %q: %v, %v", path, selected, err)
		}
	}
	lookup := func(key string) (string, bool) {
		switch key {
		case EnvRust:
			return "/synthetic-missing-rust-bridge", true
		case engineEnvLibrary:
			return "relative", true
		}
		return "", false
	}
	var output strings.Builder
	if exit := run(strings.NewReader(""), &output, lookup); exit != 1 || output.Len() != 0 {
		t.Fatalf("invalid engine startup: exit %d, stdout %q", exit, output.String())
	}
}
