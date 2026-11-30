//go:build linux && !android

package svc

import (
	"msime/core/base/pathtrust"
	"msime/core/platform/linux"
	"msime/core/wire"
)

// This file is the linux_shell area: the linux.* methods of crates/settings-host/src/linux_shell.rs and linux_dictionary.rs, over core/platform/linux, and the Linux settings.host_paths resolver linux_shell.rs installs. settings-host registers them on Linux only (registry.rs:68-76), so this area builds on linux && !android only.
//
//   - linux.open_directory {path} -> null: creates the absolute directory through real directories only and opens it with xdg-open; storage otherwise.
//   - linux.open_url {url} -> null: hands an https URL without user information to xdg-open; invalid_url for anything else, unavailable when nothing opened it.
//   - linux.read_aloud {text} -> null: speaks the English part of text through spd-say; read_aloud_not_english, read_aloud_unavailable, read_aloud_failed.

func init() {
	addArea("linux_shell", linuxShellRegister)
}

// The registrations of linux_shell.rs:37-58 and linux_dictionary.rs:83-94, each with one text argument.
var (
	linuxShellOpenDirectorySpec = Spec{Name: "linux.open_directory", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "path", Enc: wire.EncText}}}
	linuxShellOpenURLSpec       = Spec{Name: "linux.open_url", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "url", Enc: wire.EncText}}}
	linuxShellReadAloudSpec     = Spec{Name: "linux.read_aloud", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "text", Enc: wire.EncText}}}
)

// linuxShellSystem is what the area reaches outside the process; linuxShellRegister gives the real one, the tests their own, so no test runs xdg-open or spd-say.
type linuxShellSystem struct {
	// openDirectory opens a created directory in the file manager (linux.ShellOpenDirectory).
	openDirectory func(string) bool
	// openURL opens a checked URL in the browser (linux.ShellOpenURL).
	openURL func(string) bool
	// startSpeech starts spd-say with its arguments (linux.ReadAloudStart).
	startSpeech func(program string, arguments []string) bool
}

// linuxShellArea is the area's handlers over its Deps and system.
type linuxShellArea struct {
	d   *Deps
	sys linuxShellSystem
}

// linuxShellRegister installs the Linux settings.host_paths resolver and adds the three methods (linux_shell.rs:37-58, linux_dictionary.rs:83-94).
func linuxShellRegister(c *wire.Core, d *Deps) {
	a := &linuxShellArea{d: d, sys: linuxShellSystem{openDirectory: linux.ShellOpenDirectory, openURL: linux.ShellOpenURL, startSpeech: linux.ReadAloudStart}}
	SetHostPathsResolver(a.hostPaths)
	a.handle(c)
}

func (a *linuxShellArea) handle(c *wire.Core) {
	Handle(c, linuxShellOpenDirectorySpec, a.openDirectory)
	Handle(c, linuxShellOpenURLSpec, a.openURL)
	Handle(c, linuxShellReadAloudSpec, a.readAloud)
}

// hostPaths is the Linux settings.host_paths resolver (resolve_host_paths, linux_shell.rs:60-62), over the process environment.
func (a *linuxShellArea) hostPaths(p HostParams) (HostPaths, error) {
	paths, err := linux.HostPathsResolve(linux.HostPathsRequest{Edition: p.Edition, HostOptionsPath: p.HostOptionsPath, Getenv: a.d.Getenv, ParseJSON: ParseValue})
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

// linuxShellOpenDirectoryParams is OpenDirectoryParams (linux_shell.rs:320-324).
type linuxShellOpenDirectoryParams struct {
	_    Serde  `serde:"OpenDirectoryParams,deny_unknown_fields"`
	Path string `serde:"path"`
}

// linuxShellOpenDirectoryWith creates the directory at path and opens it with opener (open_directory_with, linux_shell.rs:326-336): null, or storage.
func linuxShellOpenDirectoryWith(path string, opener func(string) bool) []byte {
	if linux.ShellOpenDirectoryWith(path, opener) != nil {
		return Err("storage", nil)
	}
	return OK(nil)
}

// openDirectory is linux.open_directory {path}: create the absolute directory path when it is missing and open it in the file manager (linux_shell.rs:338-352). The path is not canonicalized: the file manager shows the path the page named.
func (a *linuxShellArea) openDirectory(r *Request) []byte {
	var params linuxShellOpenDirectoryParams
	if env := r.Parse(&params); env != nil {
		return env
	}
	if len(params.Path) > linux.ShellMaxPathBytes || !pathtrust.IsAbs(params.Path) {
		return InvalidParams(r.Method, "path must be absolute")
	}
	return linuxShellOpenDirectoryWith(params.Path, a.sys.openDirectory)
}

// linuxShellOpenURLParams is OpenUrlParams (linux_shell.rs:372-376).
type linuxShellOpenURLParams struct {
	_   Serde  `serde:"OpenUrlParams,deny_unknown_fields"`
	URL string `serde:"url"`
}

// linuxShellOpenURLWith opens url with opener when it passes the safety rules (open_url_with, linux_shell.rs:378-388): null, invalid_url, or unavailable.
func linuxShellOpenURLWith(url string, opener func(string) bool) []byte {
	if !linux.ShellExternalURLIsSafe(url) {
		return Err("invalid_url", nil)
	}
	if !opener(url) {
		return Err("unavailable", nil)
	}
	return OK(nil)
}

// openURL is linux.open_url {url}: open an https web page in the user's browser (linux_shell.rs:390-397).
func (a *linuxShellArea) openURL(r *Request) []byte {
	var params linuxShellOpenURLParams
	if env := r.Parse(&params); env != nil {
		return env
	}
	return linuxShellOpenURLWith(params.URL, a.sys.openURL)
}

// linuxShellReadAloudParams is ReadAloudParams (linux_dictionary.rs:36-40).
type linuxShellReadAloudParams struct {
	_    Serde  `serde:"ReadAloudParams,deny_unknown_fields"`
	Text string `serde:"text"`
}

// readAloud is linux.read_aloud {text} (read_aloud, linux_dictionary.rs:50-81): text longer than 64 KiB is refused as params, then the English part is spoken through the spd-say the process PATH holds.
func (a *linuxShellArea) readAloud(r *Request) []byte {
	var params linuxShellReadAloudParams
	if env := r.Parse(&params); env != nil {
		return env
	}
	if len(params.Text) > linux.ReadAloudMaxTextBytes {
		return InvalidParams(r.Method, "text is too long")
	}
	program, found := linux.ReadAloudProgramOnPath(a.d.Getenv("PATH"))
	arguments, code := linux.ReadAloudSpeech(params.Text, found)
	if code != "" {
		return Err(code, nil)
	}
	if !a.sys.startSpeech(program, arguments) {
		return Err(linux.ReadAloudFailed, nil)
	}
	return OK(nil)
}
