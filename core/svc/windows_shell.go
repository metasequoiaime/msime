package svc

import (
	"io"
	"time"

	"msime/core/base/pathtrust"
	"msime/core/edition"
	platformwindows "msime/core/platform/windows"
	"msime/core/wire"
)

// The windows area: the windows.* settings host methods and the Windows settings.host_paths resolver of crates/settings-host/src/windows_shell.rs, over core/platform/windows. Only Windows builds register it (windows_shell_windows.go, as registry.rs:66-67 registers the Rust module only on Windows); this file has no build tags so its tests run on every host with the system replaced.

// windowsShellSystem is what the area reaches outside the process. windows_shell_windows.go gives the real one; the tests give their own, so no test opens a pipe or the shell.
type windowsShellSystem struct {
	// serverStateDirectory is the Server's state directory (msime_host_windows::server_state_directory).
	serverStateDirectory func() (string, bool)
	// packageEdition is the edition the package beside this executable declares (Edition::of_windows_package).
	packageEdition func() (*edition.Edition, error)
	// openDirectory shows a directory in Explorer.
	openDirectory func(string) bool
	// openPipe opens a named pipe for writing.
	openPipe func(string) (io.WriteCloser, error)
	// sleep waits between two tries of the pipe.
	sleep func(time.Duration)
}

// The registrations of windows_shell.rs:38-68.
var (
	windowsShellContextSpec = Spec{Name: "windows.shell_context", Shape: wire.ShapeVoid}
	windowsShellOpenDirSpec = Spec{Name: "windows.open_directory", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "path", Enc: wire.EncText}}}
	windowsShellRestartSpec = Spec{Name: "windows.restart_input_method", Flags: FlagJobAllowed, Shape: wire.ShapeVoid}
)

// windowsShellRegister installs the Windows settings.host_paths resolver and adds the three methods (windows_shell.rs:38-68).
func windowsShellRegister(c *wire.Core, d *Deps, sys windowsShellSystem) {
	env := windowsShellEnvironment(d, sys)
	SetHostPathsResolver(func(p HostParams) (HostPaths, error) {
		return windowsShellHostPaths(p, env)
	})
	Handle(c, windowsShellContextSpec, func(r *Request) []byte {
		return windowsShellContext(r, d, env)
	})
	Handle(c, windowsShellOpenDirSpec, func(r *Request) []byte {
		return windowsShellOpenDirectory(r, sys.openDirectory)
	})
	Handle(c, windowsShellRestartSpec, func(r *Request) []byte {
		return windowsShellRestartInputMethod(r, d, env, sys)
	})
}

// windowsShellEnvironment is process_environment (windows_shell.rs:96-102) over d's environment and sys, with the HostOptions document read as a serde_json::Value.
func windowsShellEnvironment(d *Deps, sys windowsShellSystem) platformwindows.ShellEnvironment {
	return platformwindows.ShellEnvironment{
		Getenv:               d.Getenv,
		ServerStateDirectory: sys.serverStateDirectory,
		PackageEdition:       sys.packageEdition,
		ParseValue:           ParseValue,
	}
}

func windowsShellParams(p HostParams) platformwindows.ShellParams {
	return platformwindows.ShellParams{Edition: p.Edition, HostOptionsPath: p.HostOptionsPath}
}

// windowsShellHostPaths is the resolver (windows_shell.rs:204-220).
func windowsShellHostPaths(p HostParams, env platformwindows.ShellEnvironment) (HostPaths, error) {
	paths, err := platformwindows.ShellResolveHostPaths(windowsShellParams(p), env)
	if err != nil {
		return HostPaths{}, err
	}
	return HostPaths{
		PreferencesDirectory: paths.PreferencesDirectory,
		AccountDirectory:     paths.AccountDirectory,
		Resources:            paths.Resources,
		StateDirectory:       paths.StateDirectory,
	}, nil
}

// windowsShellContextValue is windows.shell_context's value (windows_shell.rs:294-303), members in the Rust declaration order.
type windowsShellContextValue struct {
	// StateRoot is MSIME_CLIENT_STATE_DIR for the surface.
	StateRoot string `json:"state_root"`
	// HostOptions is MSIME_CLIENT_HOST_OPTIONS for the surface.
	HostOptions string `json:"host_options"`
	// Resources is the Engine resources, which the Server keeps in resources beside itself; nil when the document names none.
	Resources *string `json:"resources"`
}

// windowsShellContextWith answers windows.shell_context for the params init recorded, ok false before init (windows_shell.rs:305-326).
func windowsShellContextWith(p HostParams, ok bool, env platformwindows.ShellEnvironment) []byte {
	if !ok {
		return Err("host_paths_unavailable", map[string]string{"detail": "the settings host is not initialized"})
	}
	resolution, err := platformwindows.ShellResolve(windowsShellParams(p), env)
	if err != nil {
		return Err("host_paths_unavailable", map[string]string{"detail": err.Error()})
	}
	value := windowsShellContextValue{StateRoot: resolution.PreferencesDirectory, HostOptions: resolution.OptionsPath}
	if resources, ok := platformwindows.ShellAbsoluteMember(resolution.Document, "resources"); ok {
		value.Resources = &resources
	}
	return OK(value)
}

// windowsShellContext is windows.shell_context -> {state_root, host_options, resources}: the launch context the WinUI settings window hands the panel host and itself, from the same resolution as settings.host_paths; host_paths_unavailable {detail} before init or when the state cannot be resolved (windows_shell.rs:328-334).
func windowsShellContext(r *Request, d *Deps, env platformwindows.ShellEnvironment) []byte {
	if !TakesNoParams(r.Params) {
		return InvalidParams(r.Method, "takes no params")
	}
	p, ok := d.HostParams()
	return windowsShellContextWith(p, ok, env)
}

// windowsShellOpenDirParams is OpenDirectoryParams (windows_shell.rs:365-369).
type windowsShellOpenDirParams struct {
	_    Serde  `serde:"OpenDirectoryParams,deny_unknown_fields"`
	Path string `serde:"path"`
}

// windowsShellOpenDirectoryWith creates the directory at path and shows it with opener (windows_shell.rs:371-385): null, or storage.
func windowsShellOpenDirectoryWith(path string, opener func(string) bool) []byte {
	if platformwindows.ShellOpenDirectoryWith(path, opener) != nil {
		return Err("storage", nil)
	}
	return OK(nil)
}

// windowsShellOpenDirectory is windows.open_directory {path}: create the absolute directory path when it is missing and show it in Explorer; storage when it cannot be created through real directories or Explorer does not open it (windows_shell.rs:387-398).
func windowsShellOpenDirectory(r *Request, opener func(string) bool) []byte {
	var params windowsShellOpenDirParams
	if envelope := r.Parse(&params); envelope != nil {
		return envelope
	}
	if len(params.Path) > platformwindows.ShellMaxPathBytes || !pathtrust.IsAbs(params.Path) {
		return InvalidParams(r.Method, "path must be absolute")
	}
	return windowsShellOpenDirectoryWith(params.Path, opener)
}

// windowsShellRestartEdition is restart_edition (windows_shell.rs:400-409) for the params init recorded, ok false before init.
func windowsShellRestartEdition(p HostParams, ok bool, env platformwindows.ShellEnvironment) *edition.Edition {
	if !ok {
		return platformwindows.ShellRestartEdition(nil, env)
	}
	params := windowsShellParams(p)
	return platformwindows.ShellRestartEdition(&params, env)
}

// windowsShellRestartWith writes RestartServer to ed's Aux pipe (windows_shell.rs:411-440): null, or unavailable.
func windowsShellRestartWith(ed *edition.Edition, open func(string) (io.WriteCloser, error), sleep func(time.Duration)) []byte {
	if platformwindows.ShellRestart(ed, open, sleep) != nil {
		return Err("unavailable", nil)
	}
	return OK(nil)
}

// windowsShellRestartInputMethod is windows.restart_input_method: ask this edition's Server to restart, which its watchdog does; unavailable when no Server is listening or the edition has no Windows identity (windows_shell.rs:442-452).
func windowsShellRestartInputMethod(r *Request, d *Deps, env platformwindows.ShellEnvironment, sys windowsShellSystem) []byte {
	if !TakesNoParams(r.Params) {
		return InvalidParams(r.Method, "takes no params")
	}
	p, ok := d.HostParams()
	return windowsShellRestartWith(windowsShellRestartEdition(p, ok, env), sys.openPipe, sys.sleep)
}
