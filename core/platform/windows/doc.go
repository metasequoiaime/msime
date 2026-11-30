// Package windows is the Go port of the Windows host code the desktop settings process needs: the state resolution and shell helpers of crates/settings-host/src/windows_shell.rs and the msime_host_windows functions they reach (server_state_directory and open_directory, crates/host-windows/src/lib.rs:627-773). core/svc's windows area (core/svc/windows_shell*.go) turns them into the windows.* methods and the Windows settings.host_paths resolver.
//
// The resolution, the directory checks and the restart loop live in files without build tags and take their environment as arguments, so their tests run on every host, as the Rust module's do (crates/settings-host/src/lib.rs:24-26). Only the calls into the operating system (the registry, Explorer, the Server's Aux pipe and the reparse-point aware lstat) are in _windows.go files, through golang.org/x/sys/windows.
//
// This package cannot import core/svc, which imports it: the caller hands it the serde_json-compatible JSON parser (ShellEnvironment.ParseValue) and turns its errors into envelopes.
package windows
