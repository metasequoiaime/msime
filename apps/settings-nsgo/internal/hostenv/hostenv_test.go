package hostenv

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseRoute(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want Route
		err  error
	}{
		{"settings", Route{Surface: "settings"}, nil},
		{"settings:handwriting", Route{Surface: "settings", Page: "handwriting"}, nil},
		{"settings:typing-statistics", Route{Surface: "settings", Page: "typing-statistics"}, nil},
		{"emoji", Route{Surface: "emoji"}, nil},
		{"try-keyboard", Route{Surface: "try-keyboard"}, nil},
		{"", Route{}, ErrRouteEmpty},
		{"Settings", Route{}, ErrRouteChar},
		{"settings:a b", Route{}, ErrRouteChar},
		{"settings:", Route{}, ErrRouteShape},
		{"settings:a:b", Route{}, ErrRouteShape},
		{"emoji:x", Route{}, ErrRouteShape},
		{"settings:" + strings.Repeat("a", 56), Route{}, ErrRouteTooLong},
	} {
		got, err := ParseRoute(tc.raw)
		if !errors.Is(err, tc.err) || got != tc.want {
			t.Errorf("ParseRoute(%q) = %+v, %v; want %+v, %v", tc.raw, got, err, tc.want, tc.err)
		}
	}
	if r, err := ParseRoute("settings:" + strings.Repeat("a", 55)); err != nil || len(r.String()) != MaxRouteBytes {
		t.Errorf("a 64-byte route = %+v, %v", r, err)
	}
}

func TestRouteFromProcess(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	for _, tc := range []struct {
		name string
		args []string
		env  map[string]string
		want string
	}{
		{"argument", []string{"app", "--route=settings:voice"}, nil, "settings:voice"},
		{"argument wins over the environment", []string{"app", "--route=settings:voice"}, map[string]string{EnvRoute: "settings:about"}, "settings:voice"},
		{"Windows environment", []string{"app"}, map[string]string{EnvRoute: " settings:about\n"}, "settings:about"},
		{"program name is not an argument", []string{"--route=settings:voice"}, nil, ""},
		{"malformed is the default", []string{"app", "--route=settings:Voice"}, nil, ""},
		{"none", []string{"app", "-psn_0_123"}, nil, ""},
	} {
		if got := RouteFromProcess(tc.args, env(tc.env)).String(); got != tc.want {
			t.Errorf("%s: route %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestFromHostParams(t *testing.T) {
	getenv := func(string) string { return "" }
	env, err := FromHostParams(map[string]any{
		"route": "settings:phrases", "platform": "android", "preferences_directory": "/data/prefs",
		"resources": "/data/res", "session_store": float64(1<<53 - 1), "edition": "full",
	}, getenv)
	if err != nil {
		t.Fatal(err)
	}
	if env.Route.Page != "phrases" || env.Platform != PlatformAndroid || !env.Mobile || env.SessionStore != 1<<53-1 ||
		env.PreferencesDirectory != "/data/prefs" || env.Resources != "/data/res" || env.Edition != "full" {
		t.Errorf("env = %+v", env)
	}
	if env, err := FromHostParams(map[string]any{"session_store": "42"}, getenv); err != nil || env.SessionStore != 42 {
		t.Errorf("a store sent as text = %d, %v", env.SessionStore, err)
	}
	for _, bad := range []any{float64(1 << 53), float64(-1), 1.5, true} {
		if _, err := FromHostParams(map[string]any{"session_store": bad}, getenv); err == nil {
			t.Errorf("session_store %v accepted", bad)
		}
	}
	if env, _ := FromHostParams(map[string]any{"route": "Settings"}, getenv); env.Route != (Route{}) {
		t.Errorf("a malformed route = %+v, want the default", env.Route)
	}
}

func TestLibraryPath(t *testing.T) {
	abs := filepath.Join(t.TempDir(), "libmsime_host_api.dylib")
	if got, err := (Env{Library: abs}).LibraryPath(); err != nil || got != abs {
		t.Errorf("MSIME_HOST_LIBRARY = %q, %v", got, err)
	}
	if _, err := (Env{Library: "relative.dylib"}).LibraryPath(); err == nil {
		t.Error("a relative MSIME_HOST_LIBRARY was accepted")
	}
	exe := filepath.FromSlash("/Applications/Settings.app/Contents/MacOS/settings")
	if got, _ := packagedLibrary(PlatformMacOS, exe); got != filepath.FromSlash("/Applications/Settings.app/Contents/Frameworks/libmsime_host_api.dylib") {
		t.Errorf("macOS packaged library = %q", got)
	}
	if got, _ := packagedLibrary(PlatformWindows, filepath.FromSlash("/p/msime-settings-nsgo.exe")); got != filepath.FromSlash("/p/msime_host_api.dll") {
		t.Errorf("Windows packaged library = %q", got)
	}
	if _, err := packagedLibrary(PlatformLinux, "/usr/bin/x"); !errors.Is(err, ErrNoLibrary) {
		t.Errorf("Linux without MSIME_HOST_LIBRARY = %v", err)
	}
}

func TestInstanceDirectory(t *testing.T) {
	if d, err := InstanceDirectory(Env{StateDir: "/state"}); err != nil || d != "/state" {
		t.Errorf("override = %q, %v", d, err)
	}
	if d, err := InstanceDirectory(Env{}); err != nil || !strings.HasSuffix(d, "app.msime.settings-nsgo") {
		t.Errorf("default = %q, %v", d, err)
	}
}
