package svc

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"msime/core/base/hostplatform"
	"msime/core/wire"
)

func TestInputResourcePacksFiltersByEditionAndInstallation(t *testing.T) {
	state := t.TempDir()
	resourcesDirectory := filepath.Join(state, "resources")
	if err := os.MkdirAll(resourcesDirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	options := filepath.Join(state, "host-options.json")
	if err := os.WriteFile(options, []byte(`{"preferences_directory":"`+state+`","resources":"`+resourcesDirectory+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	core := wire.New(wire.Options{})
	defer core.Close()
	deps := &Deps{
		HostParams: func() (HostParams, bool) {
			return HostParams{Platform: hostplatform.MacOS, HostOptionsPath: options}, true
		},
	}
	inputResourcePacksRegister(core, deps)
	raw, err := core.Call(context.Background(), "input.resource_packs", []byte(`{"state_root":"`+state+`","host_options_path":"`+options+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !containsJSON(raw, `"id":"japanese"`) || !containsJSON(raw, `"id":"wubi"`) || !containsJSON(raw, `"id":"grammar-model-wanxiang"`) {
		t.Fatalf("offered packs = %s", raw)
	}
	for _, never := range []string{"offline-glosses", "voice-runtime", "rerank-model-small", "local-translation"} {
		if containsJSON(raw, `"id":"`+never+`"`) {
			t.Fatalf("%s was offered: %s", never, raw)
		}
	}
}

func TestInputResourcePacksRejectsInvalidEditionAndPaths(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	inputResourcePacksRegister(core, &Deps{})
	for _, test := range []struct {
		params string
		want   string
	}{
		{`{"state_root":"relative"}`, `{"detail":"state_root must be an absolute directory","error":"dispatch_invalid_params","method":"input.resource_packs","ok":false}`},
		{`{"state_root":"/state","edition":"no-such"}`, `{"detail":"unknown edition","error":"dispatch_invalid_params","method":"input.resource_packs","ok":false}`},
		{`{"state_root":"/state","pack":"wubi"}`, `{"detail":"invalid resource pack request","error":"dispatch_invalid_params","method":"input.resource_packs","ok":false}`},
	} {
		raw, err := core.Call(context.Background(), "input.resource_packs", []byte(test.params))
		if err != nil || string(raw) != test.want {
			t.Fatalf("params %s = %s err=%v", test.params, raw, err)
		}
	}
}
