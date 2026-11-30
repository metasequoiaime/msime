//go:build windows

package platform

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"msime/settings-nsgo/internal/hostenv"
)

func TestSurfaceRequestsFollowTheLaunchContract(t *testing.T) {
	for _, tc := range []struct {
		route string
		want  surfaceRequest
	}{
		{"settings", surfaceRequest{}},
		{"settings:skin", surfaceRequest{page: "skin"}},
		{"settings:floating-toolbar", surfaceRequest{page: "floating-toolbar"}},
		{"handwriting", surfaceRequest{panel: "handwriting"}},
		{"cloud-clipboard", surfaceRequest{panel: "cloud-clipboard"}},
	} {
		got, err := legacyRequest(tc.route)
		if err != nil || got != tc.want {
			t.Errorf("legacyRequest(%q) = %+v, %v; want %+v", tc.route, got, err, tc.want)
		}
		if got.route() != tc.route {
			t.Errorf("route() of %q = %q", tc.route, got.route())
		}
	}
	// The Server refuses digits, a second ':' and anything but lowercase letters and '-', so this app never starts a program with them.
	for _, route := range []string{"", "settings:", "settings:a:b", "settings:ai2", "settings:Skin", "emoji:x", "Emoji", "voice2", "settings:" + strings.Repeat("a", 60), "键盘"} {
		if got, err := legacyRequest(route); err == nil {
			t.Errorf("legacyRequest(%q) = %+v, want an error", route, got)
		}
	}
	for _, surface := range []string{"", "settings", "settings:skin", "Handwriting", "hand writing", strings.Repeat("a", 65)} {
		if got, err := panelRequest(surface); err == nil {
			t.Errorf("panelRequest(%q) = %+v, want an error", surface, got)
		}
	}
	if got, err := panelRequest("keyboard"); err != nil || got.route() != "keyboard" {
		t.Errorf("panelRequest(keyboard) = %+v, %v", got, err)
	}
}

func TestPanelHostSelectsTheProgram(t *testing.T) {
	settings := surfaceRequest{page: "skin"}
	panel := surfaceRequest{panel: "emoji"}
	if got := executableName(settings, "native"); got != legacySettingsExecutable {
		t.Errorf("settings with the native panel host = %q", got)
	}
	for _, value := range []string{"native", "NATIVE", "Native"} {
		if got := executableName(panel, value); got != nativePanelExecutable {
			t.Errorf("panel host %q = %q, want %s", value, got, nativePanelExecutable)
		}
	}
	// A misspelling, padding or a look-alike keeps the shared panels rather than making the panel disappear.
	for _, value := range []string{"", "shared", "natives", " native", "nativé", "ｎative"} {
		if got := executableName(panel, value); got != sharedPanelExecutable {
			t.Errorf("panel host %q = %q, want %s", value, got, sharedPanelExecutable)
		}
	}
}

func TestShellEnvironmentReplacesTheRouteAndContext(t *testing.T) {
	existing := []string{
		`=C:=C:\work`,
		`PATH=C:\Windows`,
		`msime_client_route=emoji`,
		`MSIME_CLIENT_STATE_DIR=C:\old`,
		`Msime_Client_Host_Options=C:\old\runtime-options.json`,
		`MSIME_CLIENT_ROUTER=kept`,
		`MSIME_CLIENT_SETTINGS_COMMAND=C:\nsgo\msime-settings-nsgo.exe`,
	}
	full := launchContext{StateRoot: `C:\Users\u\AppData\Local\MSIME-Client`, HostOptions: `C:\Users\u\AppData\Local\MSIME-Client\runtime-options.json`}
	got := shellEnvironment(existing, "settings:skin", full)
	want := []string{
		`=C:=C:\work`,
		`PATH=C:\Windows`,
		`MSIME_CLIENT_ROUTER=kept`,
		`MSIME_CLIENT_SETTINGS_COMMAND=C:\nsgo\msime-settings-nsgo.exe`,
		`MSIME_CLIENT_ROUTE=settings:skin`,
		`MSIME_CLIENT_STATE_DIR=` + full.StateRoot,
		`MSIME_CLIENT_HOST_OPTIONS=` + full.HostOptions,
	}
	if !slices.Equal(got, want) {
		t.Errorf("shellEnvironment =\n%q\nwant\n%q", got, want)
	}
	// Half a context, or a relative one, is not handed on: the program resolves its state itself.
	for _, c := range []launchContext{{StateRoot: full.StateRoot}, {HostOptions: full.HostOptions}, {StateRoot: `relative`, HostOptions: full.HostOptions}} {
		got := shellEnvironment(existing, "emoji", c)
		for _, entry := range got {
			if strings.HasPrefix(entry, hostenv.EnvStateDir+"=") || strings.HasPrefix(entry, hostenv.EnvHostOptions+"=") {
				t.Errorf("context %+v leaked %q", c, entry)
			}
		}
		if got[len(got)-1] != "MSIME_CLIENT_ROUTE=emoji" {
			t.Errorf("context %+v: last entry %q", c, got[len(got)-1])
		}
	}
}

func TestCommandLineQuotesTheProgram(t *testing.T) {
	got := commandLine(`C:\Program Files\metasequoiaime-full\server\MSIME.exe`, "handwriting")
	if want := `"C:\Program Files\metasequoiaime-full\server\MSIME.exe" --route=handwriting`; got != want {
		t.Errorf("commandLine = %s, want %s", got, want)
	}
}

// install lays out a Server directory with its resources and the given programs, and returns the directory and the resources.
func install(t *testing.T, programs ...string) (string, string) {
	t.Helper()
	server := filepath.Join(t.TempDir(), "metasequoiaime-full", "server")
	resources := filepath.Join(server, "resources")
	if err := os.MkdirAll(resources, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range programs {
		if err := os.WriteFile(filepath.Join(server, name), []byte("MZ"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return server, resources
}

func TestProgramsAreFoundBesideTheResources(t *testing.T) {
	server, resources := install(t, sharedPanelExecutable)
	own := t.TempDir()
	dirs := serverDirectories(own, launchContext{Resources: resources})
	if !slices.Equal(dirs, []string{own, server}) {
		t.Fatalf("serverDirectories = %q", dirs)
	}
	if got, ok := findExecutable(dirs, sharedPanelExecutable); !ok || got != filepath.Join(server, sharedPanelExecutable) {
		t.Errorf("findExecutable = %q, %v", got, ok)
	}
	if _, ok := findExecutable(dirs, legacySettingsExecutable); ok {
		t.Error("found a program that is not installed")
	}
	// A program beside this app wins, as the Server and the WinUI window look in their own directory.
	if err := os.WriteFile(filepath.Join(own, sharedPanelExecutable), []byte("MZ"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, _ := findExecutable(dirs, sharedPanelExecutable); got != filepath.Join(own, sharedPanelExecutable) {
		t.Errorf("findExecutable = %q, want the one beside the app", got)
	}
	// A directory with the program's name is not a program.
	if err := os.Mkdir(filepath.Join(own, legacySettingsExecutable), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, ok := findExecutable([]string{own}, legacySettingsExecutable); ok {
		t.Error("took a directory for a program")
	}
	// Relative directories are never searched.
	if dirs := serverDirectories("relative", launchContext{Resources: `relative\resources`}); len(dirs) != 0 {
		t.Errorf("serverDirectories with relative paths = %q", dirs)
	}
}

func TestDocumentResourcesReadsOnlyAnAbsoluteMember(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	resources := filepath.Join(dir, "server", "resources")
	good, _ := json.Marshal(map[string]any{"resources": resources, "preferences_directory": dir})
	if got := documentResources(write("good.json", good)); got != resources {
		t.Errorf("documentResources = %q, want %q", got, resources)
	}
	for name, data := range map[string][]byte{
		"relative.json": []byte(`{"resources":"server\\resources"}`),
		"none.json":     []byte(`{}`),
		"array.json":    []byte(`[]`),
		"broken.json":   []byte(`{`),
		"number.json":   []byte(`{"resources":3}`),
		"large.json":    append(good, make([]byte, maxOptionsBytes)...),
	} {
		if got := documentResources(write(name, data)); got != "" {
			t.Errorf("documentResources(%s) = %q", name, got)
		}
	}
	for _, path := range []string{"", "runtime-options.json", filepath.Join(dir, "missing.json")} {
		if got := documentResources(path); got != "" {
			t.Errorf("documentResources(%q) = %q", path, got)
		}
	}
}

// fakeCore answers windows.shell_context and windows.open_directory and records the calls.
type fakeCore struct {
	methods map[string]bool
	context launchContext
	err     error
	calls   []string
	params  []any
}

func (c *fakeCore) Has(method string) bool { return c.methods[method] }

func (c *fakeCore) Call(_ context.Context, method string, params, out any) error {
	c.calls = append(c.calls, method)
	c.params = append(c.params, params)
	if c.err != nil {
		return c.err
	}
	if method == methodShellContext && out != nil {
		data, err := json.Marshal(c.context)
		if err != nil {
			return err
		}
		return json.Unmarshal(data, out)
	}
	return nil
}

type started struct {
	exe, cmdline string
	env          []string
}

func testShell(env hostenv.Env, exeDir string, getenv map[string]string) (*windowsShell, *[]started, *[]int) {
	var starts []started
	var fronted []int
	s := &windowsShell{env: env, exeDir: exeDir, getenv: func(key string) string { return getenv[key] },
		start: func(exe, cmdline string, env []string) (int, error) {
			starts = append(starts, started{exe, cmdline, env})
			return 4242, nil
		},
		front: func(pid int) { fronted = append(fronted, pid) },
	}
	return s, &starts, &fronted
}

func lastEntry(env []string, name string) string {
	value := ""
	for _, entry := range env {
		if v, ok := strings.CutPrefix(entry, name+"="); ok {
			value = v
		}
	}
	return value
}

func TestLaunchUsesTheCoreContextAndFrontsTheProgram(t *testing.T) {
	server, resources := install(t, legacySettingsExecutable, sharedPanelExecutable, nativePanelExecutable)
	state := filepath.Join(t.TempDir(), "MSIME-Client")
	c := &fakeCore{methods: map[string]bool{methodShellContext: true}, context: launchContext{
		StateRoot: state, HostOptions: filepath.Join(state, "runtime-options.json"), Resources: resources}}
	s, starts, fronted := testShell(hostenv.Env{}, t.TempDir(), nil)
	s.bindCore(c)
	if err := s.OpenLegacy(context.Background(), "settings:skin"); err != nil {
		t.Fatal(err)
	}
	if len(*starts) != 1 {
		t.Fatalf("started %d programs", len(*starts))
	}
	got := (*starts)[0]
	exe := filepath.Join(server, legacySettingsExecutable)
	if got.exe != exe || got.cmdline != `"`+exe+`" --route=settings:skin` {
		t.Errorf("started %q with %s", got.exe, got.cmdline)
	}
	if lastEntry(got.env, hostenv.EnvRoute) != "settings:skin" || lastEntry(got.env, hostenv.EnvStateDir) != state ||
		lastEntry(got.env, hostenv.EnvHostOptions) != c.context.HostOptions {
		t.Errorf("environment of the launch: route %q, state %q, options %q", lastEntry(got.env, hostenv.EnvRoute),
			lastEntry(got.env, hostenv.EnvStateDir), lastEntry(got.env, hostenv.EnvHostOptions))
	}
	if !slices.Equal(*fronted, []int{4242}) {
		t.Errorf("fronted %v", *fronted)
	}
	// Panels go to the panel host the setting names.
	if err := s.OpenPanel(context.Background(), "handwriting"); err != nil {
		t.Fatal(err)
	}
	if got := (*starts)[1].exe; got != filepath.Join(server, sharedPanelExecutable) {
		t.Errorf("panel started %q", got)
	}
	s.getenv = func(key string) string {
		if key == EnvPanelHost {
			return "Native"
		}
		return ""
	}
	if err := s.OpenPanel(context.Background(), "handwriting"); err != nil {
		t.Fatal(err)
	}
	if got := (*starts)[2]; got.exe != filepath.Join(server, nativePanelExecutable) || lastEntry(got.env, hostenv.EnvRoute) != "handwriting" {
		t.Errorf("native panel started %q, route %q", got.exe, lastEntry(got.env, hostenv.EnvRoute))
	}
	// A malformed request starts nothing.
	if err := s.OpenPanel(context.Background(), "settings:skin"); err == nil {
		t.Error("OpenPanel accepted a settings route")
	}
	if err := s.OpenLegacy(context.Background(), "settings:Skin"); err == nil {
		t.Error("OpenLegacy accepted an uppercase page")
	}
	if len(*starts) != 3 {
		t.Errorf("started %d programs, want 3", len(*starts))
	}
}

func TestLaunchWithoutTheCoreUsesWhatTheServerPassed(t *testing.T) {
	server, resources := install(t, legacySettingsExecutable)
	state := filepath.Join(t.TempDir(), "state")
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	options := filepath.Join(state, "runtime-options.json")
	document, _ := json.Marshal(map[string]string{"resources": resources})
	if err := os.WriteFile(options, document, 0o644); err != nil {
		t.Fatal(err)
	}
	env := hostenv.Env{StateDir: state, HostOptions: options}
	for name, bound := range map[string]Core{
		"no core":               nil,
		"core without method":   &fakeCore{},
		"core that cannot tell": &fakeCore{methods: map[string]bool{methodShellContext: true}, err: errors.New("host_paths_unavailable")},
	} {
		s, starts, _ := testShell(env, t.TempDir(), nil)
		if bound != nil {
			s.bindCore(bound)
		}
		// The 无法连接 screen opens the legacy settings before any core is connected.
		if err := s.OpenLegacy(context.Background(), hostenv.SurfaceSettings); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := (*starts)[0]
		if got.exe != filepath.Join(server, legacySettingsExecutable) || lastEntry(got.env, hostenv.EnvStateDir) != state ||
			lastEntry(got.env, hostenv.EnvHostOptions) != options || lastEntry(got.env, hostenv.EnvRoute) != "settings" {
			t.Errorf("%s: started %q with %q", name, got.exe, got.env)
		}
	}
	// Nothing installed beside the resources: the launch says which program is missing and starts nothing.
	s, starts, fronted := testShell(env, t.TempDir(), nil)
	err := s.OpenPanel(context.Background(), "emoji")
	if !errors.Is(err, ErrNotInstalled) || !strings.Contains(err.Error(), sharedPanelExecutable) {
		t.Errorf("OpenPanel without MSIME.exe = %v", err)
	}
	if len(*starts) != 0 || len(*fronted) != 0 {
		t.Errorf("started %v, fronted %v", *starts, *fronted)
	}
	// A cancelled request starts nothing either.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := s.OpenLegacy(ctx, "settings"); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled OpenLegacy = %v", err)
	}
	if len(*starts) != 0 {
		t.Errorf("a cancelled launch started %v", *starts)
	}
}

func TestOpenDirectoryGoesThroughTheCore(t *testing.T) {
	s, _, _ := testShell(hostenv.Env{}, "", nil)
	dir := filepath.Join(t.TempDir(), "skins")
	if s.Can(CanOpenDirectory) {
		t.Error("CanOpenDirectory before the connection")
	}
	if err := s.OpenDirectory(context.Background(), dir); !errors.Is(err, ErrUnavailable) {
		t.Errorf("OpenDirectory without a core = %v", err)
	}
	c := &fakeCore{methods: map[string]bool{methodWindowsOpenDirectory: true}}
	s.bindCore(c)
	if !s.Can(CanOpenDirectory) || !s.Can(CanOpenPanel) || !s.Can(CanOpenLegacy) || !s.Can(CanOpenURL) || s.Can(CanCallNative) {
		t.Error("capabilities after the connection")
	}
	if err := s.OpenDirectory(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(c.calls, []string{methodWindowsOpenDirectory}) {
		t.Fatalf("calls %v", c.calls)
	}
	if params, _ := c.params[0].(map[string]string); params["path"] != dir {
		t.Errorf("params %v", c.params[0])
	}
	if err := s.OpenDirectory(context.Background(), `relative\skins`); err == nil {
		t.Error("OpenDirectory accepted a relative path")
	}
	c.err = errors.New("storage")
	if err := s.OpenDirectory(context.Background(), dir); err == nil || !strings.Contains(err.Error(), "storage") {
		t.Errorf("OpenDirectory when the core fails = %v", err)
	}
	if _, err := s.CallNative(context.Background(), NativeClose, nil); !errors.Is(err, ErrUnavailable) {
		t.Errorf("CallNative = %v", err)
	}
}
