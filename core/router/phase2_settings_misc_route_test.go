//go:build darwin || (linux && !android)

package router_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"

	"msime/core/base/hostplatform"
	"msime/core/edition"
	"msime/core/prefs"
	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestSettingsMiscUsesGoRoutesAndRollsBackIndividually(t *testing.T) {
	platform := hostplatform.Linux
	if runtime.GOOS == "darwin" {
		platform = hostplatform.MacOS
	}
	methods := []string{
		"settings.export_personal_vocabulary",
		"settings.oobe_status",
		"settings.read_skin_stylesheet",
		"settings.restored_draft",
	}
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{Getenv: func(string) string { return "" }})
	lookups := make(map[string]wire.Method, len(methods))
	for _, name := range methods {
		method, ok := methodCore.Lookup(name)
		if !ok {
			t.Fatal("method is not registered", name)
		}
		lookups[name] = method
	}
	packageMethod := wire.Method{Name: "skin_package", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "directory", Enc: wire.EncText}, {Name: "id", Enc: wire.EncText}}}

	directory := t.TempDir()
	store := prefs.NewPreferencesStore(directory)
	snapshot, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Save(snapshot.Revision, snapshot.Preferences); err != nil {
		t.Fatal(err)
	}
	skin := filepath.Join(directory, "skins", "sample")
	if err := os.MkdirAll(skin, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := "schema_version = 1\nid = 'sample'\nname = 'Sample'\nversion = '1'\nbase = 'system'\ntoolbar_stylesheet = 'a.css'\n[supports]\nlayouts = ['vertical']\nthemes = ['light']\n[candidate_window]\nmin_width_dip = 10\n"
	if err := os.WriteFile(filepath.Join(skin, "skin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skin, "a.css"), []byte("body {}"), 0o600); err != nil {
		t.Fatal(err)
	}

	var routedRustCalls atomic.Int64
	newFallback := func() *phase2SettingsMiscFallback {
		fallback := &phase2SettingsMiscFallback{Core: wire.New(wire.Options{Platform: "synthetic"})}
		for _, name := range methods {
			name := name
			fallback.Handle(lookups[name], func(context.Context, json.RawMessage) (any, error) {
				routedRustCalls.Add(1)
				return map[string]string{"phase2_owner": "rust", "method": name}, nil
			})
		}
		fallback.Handle(packageMethod, func(context.Context, json.RawMessage) (any, error) {
			return true, nil
		})
		return fallback
	}
	deps := func() *svc.Deps {
		return &svc.Deps{
			Getenv: func(string) string { return "" },
			HostParams: func() (svc.HostParams, bool) {
				return svc.HostParams{Platform: platform, Edition: edition.Full()}, true
			},
		}
	}
	callParams := map[string][]byte{
		"settings.export_personal_vocabulary": []byte(`{"directory":"` + directory + `"}`),
		"settings.oobe_status":                []byte(`{"directory":"` + directory + `"}`),
		"settings.read_skin_stylesheet":       []byte(`{"directory":"` + directory + `","id":"sample","relative":"a.css"}`),
		"settings.restored_draft":             []byte(`{"directory":"` + directory + `"}`),
	}

	t.Setenv(router.EnvRoute, "")
	fallback := newFallback()
	selected, err := router.New(fallback, svc.RouterOptions(deps()))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	for _, name := range methods {
		if selected.State(name) != router.Go {
			t.Fatalf("%s route = %s", name, selected.State(name))
		}
		raw, err := selected.Call(context.Background(), name, callParams[name])
		if err != nil {
			t.Fatal(name, err)
		}
		var envelope struct {
			OK    bool            `json:"ok"`
			Value json.RawMessage `json:"value"`
		}
		if err := json.Unmarshal(raw, &envelope); err != nil || !envelope.OK || len(envelope.Value) == 0 {
			t.Fatalf("%s = %s (%v)", name, raw, err)
		}
	}
	if routedRustCalls.Load() != 0 {
		t.Fatalf("Go routes called Rust %d times", routedRustCalls.Load())
	}

	t.Run("rollback", func(t *testing.T) {
		for _, name := range methods {
			t.Run(name, func(t *testing.T) {
				t.Setenv(router.EnvRoute, name+"=rust")
				fallback := newFallback()
				defer fallback.Close()
				selected, err := router.New(fallback, svc.RouterOptions(deps()))
				if err != nil {
					t.Fatal(err)
				}
				defer selected.Close()
				if selected.State(name) != router.Rust {
					t.Fatalf("%s rollback route = %s", name, selected.State(name))
				}
				raw, err := selected.Call(context.Background(), name, callParams[name])
				if err != nil {
					t.Fatal(err)
				}
				if !containsSettingsMiscRustMarker(raw, name) {
					t.Fatalf("%s rollback = %s", name, raw)
				}
			})
		}
	})
}

type phase2SettingsMiscFallback struct{ *wire.Core }

func containsSettingsMiscRustMarker(raw []byte, method string) bool {
	var envelope struct {
		OK    bool `json:"ok"`
		Value struct {
			Owner  string `json:"phase2_owner"`
			Method string `json:"method"`
		} `json:"value"`
	}
	if json.Unmarshal(raw, &envelope) != nil {
		return false
	}
	return envelope.OK && envelope.Value.Owner == "rust" && envelope.Value.Method == method
}
