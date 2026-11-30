//go:build darwin || (linux && !android)

package router_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"msime/core/base/hostplatform"
	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestSettingsHostPathsUsesGoRoute(t *testing.T) {
	platform := hostplatform.Linux
	root := t.TempDir()
	env := map[string]string{"HOME": filepath.Join(root, "home")}
	if runtime.GOOS == "darwin" {
		platform = hostplatform.MacOS
	} else {
		env["XDG_DATA_HOME"] = filepath.Join(root, "data")
	}
	preferences := filepath.Join(root, "preferences")
	resources := filepath.Join(root, "resources")
	hostOptions := filepath.Join(root, "host-options.json")
	if err := writeJSONFile(hostOptions, map[string]any{
		"edition":               "full",
		"preferences_directory": preferences,
		"resources":             resources,
	}); err != nil {
		t.Fatal(err)
	}
	deps := &svc.Deps{
		HostParams: func() (svc.HostParams, bool) {
			return svc.HostParams{Platform: platform, HostOptionsPath: hostOptions}, true
		},
		Getenv: func(key string) string { return env[key] },
	}
	fallback := wire.New(wire.Options{Platform: "synthetic"})
	defer fallback.Close()
	selected, err := router.New(fallback, svc.RouterOptions(deps))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("settings.host_paths") != router.Go {
		t.Fatalf("settings.host_paths route = %s", selected.State("settings.host_paths"))
	}
	raw, err := selected.Call(context.Background(), "settings.host_paths", []byte("null"))
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		OK    bool `json:"ok"`
		Value struct {
			Preferences string `json:"preferences_directory"`
			Resources   string `json:"resources"`
		} `json:"value"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatal(err)
	}
	if !envelope.OK || envelope.Value.Preferences != preferences || envelope.Value.Resources != resources {
		t.Fatalf("settings.host_paths = %s", raw)
	}
}

func writeJSONFile(path string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}
