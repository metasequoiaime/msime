//go:build darwin

package macos

import (
	"errors"
	"io"
	"io/fs"
	"os"

	"msime/core/base/pathtrust"
	"msime/core/edition"
)

// LocatorFile is the standard locator's file name in the settings bundle's Application Support directory (macos_shell.rs:26-27).
const LocatorFile = "runtime-options.json"

// MaxOptionsBytes is the largest HostOptions document read, as the Tauri shell reads it (macos_shell.rs:28-29).
const MaxOptionsBytes = 1024 * 1024

// MaxPathBytes is the longest path accepted in a request or a document, as the exports accept (macos_shell.rs:30-31, macos_apps.rs:14-15).
const MaxPathBytes = 16_384

// HostPathsRequest is what ResolveHostPaths resolves from: the params settings_host.init recorded, the process environment and serde_json's Value parser.
type HostPathsRequest struct {
	// HostOptionsPath is the HostOptions document the launcher passed; empty when init named none.
	HostOptionsPath string
	// Edition is the edition init named; nil when it named none.
	Edition *edition.Edition
	// Getenv reads the environment (HOME, MSIME_CLIENT_STATE_DIR); an empty value is an unset one, as std::env::var_os with the empty check is.
	Getenv func(string) string
	// ParseJSON reads the document as serde_json::from_slice::<Value> does (svc.ParseValue).
	ParseJSON func([]byte) (any, error)
}

// HostPaths is what the macOS settings.host_paths answers (crates/settings-host/src/settings.rs:339-350).
type HostPaths struct {
	PreferencesDirectory string
	AccountDirectory     string
	// Resources is nil when the document names none.
	Resources      *string
	StateDirectory string
}

// The resolver's failures, whose texts are the host_paths_unavailable details settings-host answers (macos_shell.rs:58-142). None names a path or quotes the document.
var (
	errHomeNotAbsolute    = errors.New("HOME is not an absolute directory")
	errStateNotAbsolute   = errors.New("Runtime preferences directory must be an absolute path")
	errNoMacosIdentity    = errors.New("the edition has no macOS identifiers")
	errUnknownEdition     = errors.New("the HostOptions document names an unknown edition")
	errOptionsNotAbsolute = errors.New("HostOptions path must be absolute")
	errOptionsUnreadable  = errors.New("Cannot read prepared HostOptions JSON")
	errNoLocatorYet       = errors.New("no HostOptions document yet: open the settings from the input method once")
	errOptionsTooLarge    = errors.New("Prepared HostOptions JSON exceeds size limit")
	errOptionsUnparsable  = errors.New("Cannot parse prepared HostOptions JSON")
	errOptionsNotAnObject = errors.New("Prepared HostOptions JSON must be an object")
)

// hostPathsAbsoluteEnv is an absolute directory from the environment: "" when unset or empty, an error when it is set but relative (macos_shell.rs:62-74).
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

// ApplicationDirectory is ~/Library/Application Support/<settings bundle id> of ed: the Tauri shell's application data directory, which holds the standard locator and the account session (macos_shell.rs:76-84).
func ApplicationDirectory(home string, ed *edition.Edition) (string, error) {
	identity := ed.Macos()
	if identity == nil {
		return "", errNoMacosIdentity
	}
	return pathtrust.Join(pathtrust.Join(home, "Library/Application Support"), identity.SettingsBundleID), nil
}

// ResolveHostPaths is the macOS settings.host_paths (macos_shell.rs:86-142): the HostOptions document the launcher passed, else the standard locator in the Application Support directory of init's edition (full without one); MSIME_CLIENT_STATE_DIR replaces the preferences directory, a document without one means that Application Support directory of the document's edition, and the account session and the settings' own state live there too. Nothing is created.
func ResolveHostPaths(r HostPathsRequest) (HostPaths, error) {
	home, err := hostPathsAbsoluteEnv(r.Getenv, "HOME", errHomeNotAbsolute)
	if err != nil {
		return HostPaths{}, err
	}
	if home == "" {
		return HostPaths{}, errHomeNotAbsolute
	}
	stateOverride, err := hostPathsAbsoluteEnv(r.Getenv, "MSIME_CLIENT_STATE_DIR", errStateNotAbsolute)
	if err != nil {
		return HostPaths{}, err
	}
	// Before the document is read only init can name the edition; the full edition's locator otherwise, as an app without an edition declaration is full.
	optionsPath := r.HostOptionsPath
	if optionsPath == "" {
		ed := r.Edition
		if ed == nil {
			ed = edition.Full()
		}
		directory, err := ApplicationDirectory(home, ed)
		if err != nil {
			return HostPaths{}, err
		}
		optionsPath = pathtrust.Join(directory, LocatorFile)
	}
	document, err := ReadOptions(optionsPath, r.HostOptionsPath == "", r.ParseJSON)
	if err != nil {
		return HostPaths{}, err
	}
	ed := r.Edition
	if ed == nil {
		if ed = edition.OfHostOptions(document); ed == nil {
			return HostPaths{}, errUnknownEdition
		}
	}
	applicationDirectory, err := ApplicationDirectory(home, ed)
	if err != nil {
		return HostPaths{}, err
	}
	preferences := stateOverride
	if preferences == "" {
		switch value := document["preferences_directory"].(type) {
		case nil:
			preferences = applicationDirectory
		case string:
			switch {
			case value == "":
				preferences = applicationDirectory
			case len(value) <= MaxPathBytes && pathtrust.IsAbs(value):
				preferences = value
			default:
				return HostPaths{}, errStateNotAbsolute
			}
		default:
			return HostPaths{}, errStateNotAbsolute
		}
	}
	var resources *string
	if value, ok := document["resources"].(string); ok && len(value) <= MaxPathBytes && pathtrust.IsAbs(value) {
		resources = &value
	}
	return HostPaths{
		PreferencesDirectory: preferences,
		// The Tauri shell's app_data_dir, where macos_account::setup keeps account-session.json beside the locator, in the layout the input method's Swift backend shares.
		AccountDirectory: applicationDirectory,
		Resources:        resources,
		// The Tauri shell's own state (app_local_data_dir, the same directory on macOS).
		StateDirectory: applicationDirectory,
	}, nil
}

// ReadOptions reads the HostOptions document at path as a JSON object, the way the Tauri shell reads it (macos_shell.rs:144-174): no symbolic link in its directory or at the file itself, at most MaxOptionsBytes. locator says the path is the standard locator, which is missing until the input method or the Tauri settings have prepared it. The errors name no path and quote no content.
func ReadOptions(path string, locator bool, parse func([]byte) (any, error)) (map[string]any, error) {
	if !pathtrust.IsAbs(path) {
		return nil, errOptionsNotAbsolute
	}
	parent, ok := pathtrust.Parent(path)
	if !ok {
		return nil, errOptionsUnreadable
	}
	if CheckDirectoryAncestors(parent) != nil {
		return nil, errOptionsUnreadable
	}
	info, err := os.Lstat(path)
	switch {
	case err == nil && (info.Mode()&fs.ModeSymlink != 0 || !info.Mode().IsRegular()):
		return nil, errOptionsUnreadable
	case err == nil:
	case errors.Is(err, fs.ErrNotExist) && locator:
		return nil, errNoLocatorYet
	default:
		return nil, errOptionsUnreadable
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, errOptionsUnreadable
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, MaxOptionsBytes+1))
	if err != nil {
		return nil, errOptionsUnreadable
	}
	if len(data) > MaxOptionsBytes {
		return nil, errOptionsTooLarge
	}
	value, err := parse(data)
	if err != nil {
		return nil, errOptionsUnparsable
	}
	document, ok := value.(map[string]any)
	if !ok {
		return nil, errOptionsNotAnObject
	}
	return document, nil
}
