//go:build linux && !android

package linux

import (
	"errors"
	"io/fs"

	"msime/core/base/boundedio"
	"msime/core/base/pathtrust"
	"msime/core/base/storage"
	"msime/core/edition"
)

// This file is the Linux answer to settings.host_paths, crates/settings-host/src/linux_shell.rs:3 and :60-199. It follows the Tauri shell's Linux state directory (LinuxStateDirectory in its lib.rs): MSIME_CLIENT_STATE_DIR when set, else the preferences_directory the runtime options name (the HostOptions document init was given, else MSIME_IBUS_OPTIONS), else, before the first-run page has prepared that file, the Tauri shell's application data directory ($XDG_DATA_HOME/<tauri identifier>). The account session, the settings app's own state and the skins live in that same shared state directory, and resources comes from the runtime options document the Tauri shell reads (the one named, else the application data directory's, else the fixed per-user locator). The runtime options are read as client-services linux_runtime_options::read reads them (inventory entry runtime-options-linux): through the opened parent directory, without following a symbolic link, at most 2 MiB, a JSON object. Nothing is created.

const (
	// hostPathsOptionsFile is the runtime options file name of the Tauri shell's application data directory and of the per-user locator (linux_shell.rs:34-35).
	hostPathsOptionsFile = "runtime-options.json"
	// hostPathsMaxOptionsBytes is the largest runtime options document read, client-services RUNTIME_OPTIONS_READ_LIMIT (crates/client-services/src/linux_runtime_options.rs:15).
	hostPathsMaxOptionsBytes = 2 << 20
)

// The resolver's failures, the &'static str texts the host_paths_unavailable envelope carries (linux_shell.rs:60-199). They name no path and quote no content.
var (
	errHostPathsStateDirRelative = errors.New("MSIME_CLIENT_STATE_DIR must be absolute")
	errHostPathsHomeNotAbsolute  = errors.New("HOME is not an absolute directory")
	errHostPathsNoLinuxIdentity  = errors.New("the edition has no Linux identifiers")
	errHostPathsCannotParse      = errors.New("Cannot parse runtime options for shared state")
	errHostPathsCannotRead       = errors.New("Cannot read runtime options for shared state")
	errHostPathsPrefsRelative    = errors.New("Runtime preferences directory must be absolute")
	errHostPathsNotAnObject      = errors.New("runtime options must be an object")
	errHostPathsNoName           = errors.New("runtime options path has no parent or file name")
	errHostPathsRelativeOptions  = errors.New("runtime options path must be absolute")
)

// HostPathsRequest is what HostPathsResolve resolves from: the params settings_host.init recorded, the process environment and serde_json's Value parser.
type HostPathsRequest struct {
	// Edition is the edition init named; nil when it named none.
	Edition *edition.Edition
	// HostOptionsPath is the HostOptions document init named, absolute; empty when it named none.
	HostOptionsPath string
	// Getenv reads the environment; an empty value is an unset one, as the Rust treats an empty value (linux_shell.rs:64-76).
	Getenv func(string) string
	// ParseJSON reads a document as serde_json::from_slice::<Value> does (svc.ParseValue).
	ParseJSON func([]byte) (any, error)
}

// HostPaths is settings.host_paths' value on Linux, the members of core/svc's HostPaths (linux_shell.rs:191-198).
type HostPaths struct {
	PreferencesDirectory string
	AccountDirectory     string
	// Resources is the Engine resources the document names; nil when it names none.
	Resources      *string
	StateDirectory string
}

// HostPathsEdition is the edition whose directories this process uses: the one init named, else the one the package declares beside the executable, else full (linux_shell.rs:78-84).
func HostPathsEdition(named *edition.Edition) *edition.Edition {
	if named != nil {
		return named
	}
	if ed, err := edition.OfLinuxPackage(); err == nil && ed != nil {
		return ed
	}
	return edition.Full()
}

// hostPathsAbsoluteEnv is an absolute path from the environment: "" when unset or empty, relative as the error when set to a relative path (linux_shell.rs:64-76).
func hostPathsAbsoluteEnv(getenv func(string) string, key string, relative error) (string, error) {
	value := getenv(key)
	switch {
	case value == "":
		return "", nil
	case pathtrust.IsAbs(value):
		return value, nil
	}
	return "", relative
}

// hostPathsApplicationDirectory is the Tauri shell's application data directory (app_data_dir): $XDG_DATA_HOME/<tauri identifier>, or ~/.local/share/<tauri identifier> when XDG_DATA_HOME is unset or relative (linux_shell.rs:86-104).
func hostPathsApplicationDirectory(ed *edition.Edition, getenv func(string) string) (string, error) {
	identity := ed.Linux()
	if identity == nil {
		return "", errHostPathsNoLinuxIdentity
	}
	dataHome := getenv("XDG_DATA_HOME")
	if !pathtrust.IsAbs(dataHome) {
		home, err := hostPathsAbsoluteEnv(getenv, "HOME", errHostPathsHomeNotAbsolute)
		if err != nil {
			return "", err
		}
		if home == "" {
			return "", errHostPathsHomeNotAbsolute
		}
		dataHome = pathtrust.Join(home, ".local/share")
	}
	return pathtrust.Join(dataHome, identity.TauriIdentifier), nil
}

// hostPathsNamedOptions is the runtime options the state directory is read from, as the Tauri LinuxStateDirectory reads it: the HostOptions document init was given (MSIME_CLIENT_HOST_OPTIONS in the settings app), else an absolute MSIME_IBUS_OPTIONS (linux_shell.rs:106-113). "" when neither names one.
func hostPathsNamedOptions(r HostPathsRequest) string {
	if r.HostOptionsPath != "" {
		return r.HostOptionsPath
	}
	if path := r.Getenv("MSIME_IBUS_OPTIONS"); pathtrust.IsAbs(path) {
		return path
	}
	return ""
}

// HostPathsUserLocator is the per-user locator every Linux frontend reads, $XDG_CONFIG_HOME/<client directory>/runtime-options.json of ed (user_locator, linux_shell.rs:115-130); false when ed has no Linux identity or neither XDG_CONFIG_HOME nor HOME is absolute.
func HostPathsUserLocator(ed *edition.Edition, getenv func(string) string) (string, bool) {
	identity := ed.Linux()
	if identity == nil {
		return "", false
	}
	directory, ok := SetupConfigHome(getenv("XDG_CONFIG_HOME"), getenv("HOME"))
	if !ok {
		return "", false
	}
	return pathtrust.Join(pathtrust.Join(directory, identity.ClientDirectory), hostPathsOptionsFile), true
}

// hostPathsReadRuntimeOptions is client-services linux_runtime_options::read (linux_runtime_options.rs:48-82): the JSON object at the absolute path, read through its opened parent directory without following a symbolic link, at most 2 MiB. invalid reports a failure Rust gives io::ErrorKind::InvalidData (too large, not JSON, not an object); a missing file or directory is an error fs.ErrNotExist matches.
func hostPathsReadRuntimeOptions(path string, parse func([]byte) (any, error)) (document map[string]any, invalid bool, err error) {
	if !pathtrust.IsAbs(path) {
		return nil, false, errHostPathsRelativeOptions
	}
	parent, okParent := pathtrust.Parent(path)
	name, okName := pathtrust.FileName(path)
	if !okParent || !okName {
		return nil, false, errHostPathsNoName
	}
	directory, err := storage.OpenPrivateDirectory(parent)
	if err != nil {
		return nil, false, err
	}
	defer directory.Close()
	file, err := directory.OpenFile(name)
	if err != nil {
		return nil, false, err
	}
	defer file.Close()
	data, err := boundedio.ReadBounded(file, hostPathsMaxOptionsBytes)
	if errors.Is(err, boundedio.ErrExceededLimit) {
		return nil, true, err
	}
	if err != nil {
		return nil, false, err
	}
	value, err := parse(data)
	if err != nil {
		return nil, true, err
	}
	object, ok := value.(map[string]any)
	if !ok {
		return nil, true, errHostPathsNotAnObject
	}
	return object, false, nil
}

// hostPathsReadOptions is read_options (linux_shell.rs:132-142): the runtime options document at path, nil when the file is missing (the first-run page has not prepared it yet).
func hostPathsReadOptions(path string, parse func([]byte) (any, error)) (map[string]any, error) {
	document, invalid, err := hostPathsReadRuntimeOptions(path, parse)
	switch {
	case err == nil:
		return document, nil
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil
	case invalid:
		return nil, errHostPathsCannotParse
	}
	return nil, errHostPathsCannotRead
}

// hostPathsAbsoluteMember is an absolute path member of the runtime options document, at most ShellMaxPathBytes (linux_shell.rs:144-148).
func hostPathsAbsoluteMember(document map[string]any, key string) (string, bool) {
	value, ok := document[key].(string)
	if !ok || len(value) > ShellMaxPathBytes || !pathtrust.IsAbs(value) {
		return "", false
	}
	return value, true
}

// HostPathsResolve is the Linux settings.host_paths (host_paths, linux_shell.rs:150-199). The error text is the host_paths_unavailable detail.
func HostPathsResolve(r HostPathsRequest) (HostPaths, error) {
	stateOverride, err := hostPathsAbsoluteEnv(r.Getenv, "MSIME_CLIENT_STATE_DIR", errHostPathsStateDirRelative)
	if err != nil {
		return HostPaths{}, err
	}
	ed := HostPathsEdition(r.Edition)
	fallback, err := hostPathsApplicationDirectory(ed, r.Getenv)
	if err != nil {
		return HostPaths{}, err
	}
	named := hostPathsNamedOptions(r)
	// The state directory only follows a document that was named; the document the resources come from may also be one the Tauri shell finds by itself.
	var namedDocument map[string]any
	if named != "" {
		if namedDocument, err = hostPathsReadOptions(named, r.ParseJSON); err != nil {
			return HostPaths{}, err
		}
	}
	preferences := stateOverride
	if preferences == "" {
		preferences = fallback
		if namedDocument != nil {
			switch value := namedDocument["preferences_directory"].(type) {
			case nil:
			case string:
				switch {
				case value == "":
				case len(value) <= ShellMaxPathBytes && pathtrust.IsAbs(value):
					preferences = value
				default:
					return HostPaths{}, errHostPathsPrefsRelative
				}
			default:
				return HostPaths{}, errHostPathsPrefsRelative
			}
		}
	}
	document := namedDocument
	if named == "" {
		candidates := []string{pathtrust.Join(fallback, hostPathsOptionsFile)}
		if locator, ok := HostPathsUserLocator(ed, r.Getenv); ok {
			candidates = append(candidates, locator)
		}
		for _, path := range candidates {
			if found, err := hostPathsReadOptions(path, r.ParseJSON); err == nil && found != nil {
				document = found
				break
			}
		}
	}
	paths := HostPaths{PreferencesDirectory: preferences, AccountDirectory: preferences, StateDirectory: preferences}
	if resources, ok := hostPathsAbsoluteMember(document, "resources"); ok {
		paths.Resources = &resources
	}
	return paths, nil
}
