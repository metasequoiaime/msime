//go:build windows

package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/hostenv"
)

// The surfaces this app opens on Windows are the programs the Server opens from the tray (src/system/ShellSurfaces.h, shell_executable_names): the WinUI settings window for a settings route, which is the legacy settings while this app is a prototype, and the panel host for a panel. They are installed together in the Server's directory, which also holds the Engine resources in resources; this app is installed in a folder of its own (packaging/windows), as the installer deletes the Server's directory on every upgrade.
const (
	legacySettingsExecutable = "msime-client-settings.exe"
	sharedPanelExecutable    = "MSIME.exe"
	nativePanelExecutable    = "msime-client-panels.exe"
	// EnvPanelHost selects the panel host, as for the Server and the WinUI window (panel_host_variable): native, in any case, is msime-client-panels.exe; anything else is MSIME.exe.
	EnvPanelHost = "MSIME_WINDOWS_PANEL_HOST"
)

// settings-host's windows_shell.rs methods.
const (
	// methodShellContext answers {state_root, host_options, resources} from the state resolution behind settings.host_paths.
	methodShellContext = "windows.shell_context"
	// methodWindowsOpenDirectory creates the directory through real directories only and shows it in Explorer, as the Tauri skin folder command did (shared/skin_directory.rs), and fails with storage.
	methodWindowsOpenDirectory = "windows.open_directory"
)

// Launch limits: a surface's route head and section are short lowercase identifiers (shell_environment_block's validate), and the HostOptions document is read as the Tauri shell reads it.
const (
	maxSurfaceBytes = 64
	maxOptionsBytes = 2 << 20
)

// surfaceRequest is what a launch asks for, as ShellSurfaceRequest: a panel head, or a settings page ("" for the default page) when panel is empty.
type surfaceRequest struct {
	panel string
	page  string
}

// route is the surface route the launched program reads (shell_surface_route).
func (r surfaceRequest) route() string {
	switch {
	case r.page != "":
		return hostenv.SurfaceSettings + ":" + r.page
	case r.panel == "":
		return hostenv.SurfaceSettings
	default:
		return r.panel
	}
}

// validSurfaceName reports whether s fits the launch contract's identifiers: at most 64 bytes of lowercase ASCII letters and '-'. The Server refuses anything else (shell_environment_block throws), digits included, so this app does not hand it to the programs it starts either.
func validSurfaceName(s string) bool {
	if len(s) > maxSurfaceBytes {
		return false
	}
	for i := 0; i < len(s); i++ {
		if b := s[i]; !(b >= 'a' && b <= 'z' || b == '-') {
			return false
		}
	}
	return true
}

// panelRequest is the request opening panel surface.
func panelRequest(surface string) (surfaceRequest, error) {
	if surface == "" || surface == hostenv.SurfaceSettings || !validSurfaceName(surface) {
		return surfaceRequest{}, fmt.Errorf("platform: %q is not a panel surface", surface)
	}
	return surfaceRequest{panel: surface}, nil
}

// legacyRequest is the request opening route in the legacy programs: "settings" and "settings:<page>" in the WinUI settings window, any other route in the panel host, as the Server routes them.
func legacyRequest(route string) (surfaceRequest, error) {
	head, page, sub := strings.Cut(route, ":")
	if head != hostenv.SurfaceSettings {
		return panelRequest(route)
	}
	if sub && (page == "" || !validSurfaceName(page) || len(route) > maxSurfaceBytes) {
		return surfaceRequest{}, fmt.Errorf("platform: %q is not a settings route", route)
	}
	return surfaceRequest{page: page}, nil
}

// executableName is the program that shows request, given the panel host setting (shell_executable_names of the modern package).
func executableName(request surfaceRequest, panelHost string) string {
	if request.panel == "" {
		return legacySettingsExecutable
	}
	if nativePanelHost(panelHost) {
		return nativePanelExecutable
	}
	return sharedPanelExecutable
}

// nativePanelHost reports whether value selects the native panel host: "native" in ASCII letters of any case and nothing else (panel_host_from_setting), so a misspelling keeps the shared panels.
func nativePanelHost(value string) bool {
	const native = "native"
	if len(value) != len(native) {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != native[i] {
			return false
		}
	}
	return true
}

// launchContext is what a launched program needs to work on the state this app works on, as ShellLaunchContext, plus the resources, beside which the programs are installed.
type launchContext struct {
	StateRoot   string `json:"state_root"`
	HostOptions string `json:"host_options"`
	Resources   string `json:"resources"`
}

// complete reports whether both context entries can be handed on: the Server and the WinUI window pass the context only when both paths are absolute, and a launch without it lets the program resolve the state itself.
func (c launchContext) complete() bool {
	return filepath.IsAbs(c.StateRoot) && filepath.IsAbs(c.HostOptions)
}

// shellEnvironment is the launched program's environment: this process's entries without any MSIME_CLIENT_ROUTE, MSIME_CLIENT_STATE_DIR or MSIME_CLIENT_HOST_OPTIONS of its own, whatever their case, so a value this process was started with cannot outvote the request; then the route, and the context when it is complete (shell_environment_block). Entries starting with '=', a drive's current directory, are kept.
func shellEnvironment(existing []string, route string, c launchContext) []string {
	owned := []string{hostenv.EnvRoute + "=", hostenv.EnvStateDir + "=", hostenv.EnvHostOptions + "="}
	env := make([]string, 0, len(existing)+3)
	for _, entry := range existing {
		drop := false
		for _, name := range owned {
			if len(entry) >= len(name) && strings.EqualFold(entry[:len(name)], name) {
				drop = true
				break
			}
		}
		if !drop {
			env = append(env, entry)
		}
	}
	env = append(env, hostenv.EnvRoute+"="+route)
	if c.complete() {
		env = append(env, hostenv.EnvStateDir+"="+c.StateRoot, hostenv.EnvHostOptions+"="+c.HostOptions)
	}
	return env
}

// commandLine is the launched program's command line, as the Server and the WinUI window build it (launch_shell_surface_impl): the quoted program and the route argument, which the Tauri shell reads when it hands a second launch to its running instance. A Windows path cannot contain '"'.
func commandLine(executable, route string) string {
	return `"` + executable + `" --route=` + route
}

// serverDirectories are the directories the surface programs may be installed in, in the order they are tried: this app's own directory, for a development layout that puts it beside them, then the directory holding the resources, which is the Server's (the installer stages them in server\resources).
func serverDirectories(exeDir string, c launchContext) []string {
	var dirs []string
	if filepath.IsAbs(exeDir) {
		dirs = append(dirs, exeDir)
	}
	if filepath.IsAbs(c.Resources) {
		if dir := filepath.Dir(c.Resources); dir != c.Resources && (len(dirs) == 0 || !strings.EqualFold(dirs[0], dir)) {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

// findExecutable returns the first regular file called name in dirs, as shell_executable looks beside the Server.
func findExecutable(dirs []string, name string) (string, bool) {
	for _, dir := range dirs {
		path := filepath.Join(dir, name)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return path, true
		}
	}
	return "", false
}

// documentResources returns the absolute resources member of the HostOptions document at path, "" when it cannot be read or names none. It is only used to look for the surface programs, which are then checked to exist, so the document is not trusted with anything else.
func documentResources(path string) string {
	if !filepath.IsAbs(path) {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxOptionsBytes+1))
	if err != nil || len(data) > maxOptionsBytes {
		return ""
	}
	var document struct {
		Resources string `json:"resources"`
	}
	if json.Unmarshal(data, &document) != nil || !filepath.IsAbs(document.Resources) {
		return ""
	}
	return document.Resources
}

// ErrNotInstalled is what a launch returns when the program that shows a surface is not installed beside the Server.
var ErrNotInstalled = errors.New("platform: not installed beside the input method")

// windowsShell is the Windows shell: it starts the WinUI settings window and the panel host the way the Server does, opens URLs through NSGo and folders through the core.
type windowsShell struct {
	root   *core.Scope
	env    hostenv.Env
	exeDir string
	getenv func(string) string
	// start starts a program and returns its process id; tests replace it.
	start func(executable, cmdline string, env []string) (int, error)
	// front brings the first window of a process the app just started to the foreground; tests replace it.
	front func(pid int)

	mu sync.Mutex
	// core is the connected core, nil before the connection.
	core Core
}

func newShell(root *core.Scope, env hostenv.Env) Shell {
	exeDir := ""
	if exe, err := os.Executable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		exeDir = filepath.Dir(exe)
	}
	return &windowsShell{root: root, env: env, exeDir: exeDir, getenv: os.Getenv, start: startProcess, front: bringToFront}
}

func (s *windowsShell) bindCore(c Core) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.core = c
}

func (s *windowsShell) boundCore() Core {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.core
}

func (s *windowsShell) Can(c Capability) bool {
	switch c {
	case CanOpenPanel, CanOpenLegacy, CanOpenURL:
		return true
	case CanOpenDirectory:
		bound := s.boundCore()
		return bound != nil && bound.Has(methodWindowsOpenDirectory)
	}
	return false
}

// launchContext is the connected core's windows.shell_context, which resolves the state as settings.host_paths does; before the connection, or when the core cannot resolve it, what the Server passed this process: the state root, the HostOptions document and the resources the document names.
func (s *windowsShell) launchContext(ctx context.Context) launchContext {
	if c := s.boundCore(); c != nil && c.Has(methodShellContext) {
		var v launchContext
		if err := c.Call(ctx, methodShellContext, nil, &v); err == nil {
			return v
		}
	}
	return launchContext{StateRoot: s.env.StateDir, HostOptions: s.env.HostOptions, Resources: documentResources(s.env.HostOptions)}
}

// launch starts the program that shows request on the same state as this app, and gives its window the foreground, as the WinUI window's open_shell does through launch_shell_surface.
func (s *windowsShell) launch(ctx context.Context, request surfaceRequest) error {
	c := s.launchContext(ctx)
	name := executableName(request, s.getenv(EnvPanelHost))
	exe, ok := findExecutable(serverDirectories(s.exeDir, c), name)
	if !ok {
		return fmt.Errorf("%w: %s", ErrNotInstalled, name)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	route := request.route()
	pid, err := s.start(exe, commandLine(exe, route), shellEnvironment(os.Environ(), route, c))
	if err != nil {
		return fmt.Errorf("platform: start %s on %s: %w", name, route, err)
	}
	s.front(pid)
	return nil
}

func (s *windowsShell) OpenPanel(ctx context.Context, surface string) error {
	request, err := panelRequest(surface)
	if err != nil {
		return err
	}
	return s.launch(ctx, request)
}

func (s *windowsShell) OpenLegacy(ctx context.Context, route string) error {
	request, err := legacyRequest(route)
	if err != nil {
		return err
	}
	return s.launch(ctx, request)
}

func (s *windowsShell) OpenURL(ctx context.Context, url string) error {
	return openURL(ctx, s.root, url)
}

// OpenDirectory creates path when it is missing and shows it in Explorer through the core's windows.open_directory, which refuses a path through a symbolic link, a junction or a file, as the Tauri settings did.
func (s *windowsShell) OpenDirectory(ctx context.Context, path string) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("platform: %q is not absolute", path)
	}
	c := s.boundCore()
	if c == nil || !c.Has(methodWindowsOpenDirectory) {
		return ErrUnavailable
	}
	if err := c.Call(ctx, methodWindowsOpenDirectory, map[string]string{"path": path}, nil); err != nil {
		return fmt.Errorf("platform: %s %s: %w", methodWindowsOpenDirectory, path, err)
	}
	return nil
}

func (s *windowsShell) CallNative(context.Context, string, any) (any, error) {
	return nil, ErrUnavailable
}

// createNoWindow is CREATE_NO_WINDOW, which the Server and the WinUI window start the surfaces with.
const createNoWindow = 0x08000000

// startProcess starts executable with cmdline and env in its own directory, without waiting for it: the program owns its lifetime.
func startProcess(executable, cmdline string, env []string) (int, error) {
	cmd := exec.Command(executable)
	cmd.Dir = filepath.Dir(executable)
	cmd.Env = env
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: cmdline, CreationFlags: createNoWindow}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := cmd.Process.Pid
	_ = cmd.Process.Release()
	return pid, nil
}

var (
	user32                       = syscall.NewLazyDLL("user32.dll")
	procWaitForInputIdle         = user32.NewProc("WaitForInputIdle")
	procEnumWindows              = user32.NewProc("EnumWindows")
	procGetWindowThreadProcessID = user32.NewProc("GetWindowThreadProcessId")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procGetWindow                = user32.NewProc("GetWindow")
	procShowWindow               = user32.NewProc("ShowWindow")
	procSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
)

// Win32 values bringToFront uses.
const (
	inputIdleTimeoutMS = 1500
	gwOwner            = 4
	swRestore          = 9
)

// windowSearch is the one EnumWindows search under way: EnumWindows calls its callback on the calling thread before it returns, so the mutex, held around the call, covers the callback too. syscall.NewCallback is made once, as callbacks are never released.
var windowSearch struct {
	mu     sync.Mutex
	pid    uint32
	window uintptr
}

var enumWindowsCallback = syscall.NewCallback(func(window, _ uintptr) uintptr {
	var pid uint32
	_, _, _ = procGetWindowThreadProcessID.Call(window, uintptr(unsafe.Pointer(&pid)))
	if pid != windowSearch.pid {
		return 1
	}
	if visible, _, _ := procIsWindowVisible.Call(window); visible == 0 {
		return 1
	}
	if owner, _, _ := procGetWindow.Call(window, gwOwner); owner != 0 {
		return 1
	}
	windowSearch.window = window
	return 0
})

// bringToFront gives the program just started a chance to show its window and puts that window in front (launch_shell_surface_impl): it waits up to 1.5 s for the process to become idle, then restores and activates its first visible top-level window. A program that hands the request to an instance already running has no window of its own, and that instance brings itself forward. This app may do it because it has the foreground: the user just pressed one of its buttons.
func bringToFront(pid int) {
	if pid <= 0 {
		return
	}
	const access = syscall.SYNCHRONIZE | syscall.PROCESS_QUERY_INFORMATION
	if process, err := syscall.OpenProcess(access, false, uint32(pid)); err == nil {
		_, _, _ = procWaitForInputIdle.Call(uintptr(process), inputIdleTimeoutMS)
		_ = syscall.CloseHandle(process)
	}
	windowSearch.mu.Lock()
	windowSearch.pid, windowSearch.window = uint32(pid), 0
	_, _, _ = procEnumWindows.Call(enumWindowsCallback, 0)
	window := windowSearch.window
	windowSearch.mu.Unlock()
	if window != 0 {
		_, _, _ = procShowWindow.Call(window, swRestore)
		_, _, _ = procSetForegroundWindow.Call(window)
	}
}
