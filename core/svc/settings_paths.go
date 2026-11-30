package svc

import (
	"encoding/json"
	"errors"

	"msime/core/base/hostplatform"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/edition"
	"msime/core/wire"
)

// This file is the settings_paths area: settings.host_paths -> {preferences_directory, account_directory, resources, state_directory}, the directories the settings app reads and writes (crates/settings-host/src/settings.rs:336-445). The platform areas install their resolvers with SetHostPathsResolver (macos_settings on darwin, linux_shell on Linux, windows on Windows); this area answers with the installed one and falls back to the desktop default derived from the HostOptions document when none is installed, as settings-host's host_paths does. settings-host registers the method on the desktop only (register_desktop), so the area registers it where Init accepts a platform.

func init() {
	addArea("settings_paths", settingsPathsRegister)
}

// settingsPathsMaxPathBytes is MAX_PATH_BYTES (settings.rs:22-23), the longest path accepted from the HostOptions document.
const settingsPathsMaxPathBytes = 16_384

func settingsPathsRegister(c *wire.Core, d *Deps) {
	if _, ok := compiledPlatform(); !ok {
		return
	}
	// settings.rs:578: no flags, without params.
	Handle(c, Spec{Name: "settings.host_paths", Shape: wire.ShapeVoid}, func(r *Request) []byte {
		return settingsPathsAnswer(r, d.HostParams, d.Getenv)
	})
}

// settingsPathsAnswer is host_paths (settings.rs:424-445): params other than null or {} are refused with "host_paths takes no params"; before Init, or when neither the installed resolver nor the desktop default can tell, it fails with host_paths_unavailable {detail}. The value is written as serde_json::to_value writes HostPaths, keys sorted.
func settingsPathsAnswer(r *Request, hostParams func() (HostParams, bool), getenv func(string) string) []byte {
	if !TakesNoParams(r.Params) {
		return InvalidParams(r.Method, "host_paths takes no params")
	}
	params, ok := hostParams()
	if !ok {
		return Err("host_paths_unavailable", map[string]string{"detail": "the settings host is not initialized"})
	}
	resolve, ok := InstalledHostPathsResolver()
	if !ok {
		resolve = func(p HostParams) (HostPaths, error) { return settingsPathsDefault(p, getenv) }
	}
	paths, err := resolve(params)
	if err != nil {
		return Err("host_paths_unavailable", map[string]string{"detail": err.Error()})
	}
	raw, err := sjson.Marshal(paths)
	if err != nil {
		return internalFailure()
	}
	sorted, err := CanonicalJSON(raw)
	if err != nil {
		return internalFailure()
	}
	return OK(json.RawMessage(sorted))
}

// settingsPathsDefault is default_host_paths (settings.rs:408-422): the desktop default for the params Init recorded, from the HostOptions document it named.
func settingsPathsDefault(p HostParams, getenv func(string) string) (HostPaths, error) {
	if p.HostOptionsPath == "" {
		return HostPaths{}, errors.New("init named no HostOptions document")
	}
	document, ok := ReadHostOptions(p.HostOptionsPath)
	if !ok {
		return HostPaths{}, errors.New("the HostOptions document cannot be read")
	}
	return settingsPathsDesktop(p.Platform, p.Edition, document, getenv)
}

// settingsPathsAbsoluteMember is absolute_member (settings.rs:353-357): a string member of the document no longer than MAX_PATH_BYTES that is an absolute path.
func settingsPathsAbsoluteMember(document any, key string) (string, bool) {
	object, ok := document.(map[string]any)
	if !ok {
		return "", false
	}
	value, ok := object[key].(string)
	if !ok || len(value) > settingsPathsMaxPathBytes || !pathtrust.IsAbs(value) {
		return "", false
	}
	return value, true
}

// settingsPathsAbsoluteEnv is absolute_env (settings.rs:359-364): the variable when it is an absolute path; unset and empty are not.
func settingsPathsAbsoluteEnv(getenv func(string) string, key string) (string, bool) {
	value := getenv(key)
	return value, value != "" && pathtrust.IsAbs(value)
}

// settingsPathsDesktop is desktop_host_paths (settings.rs:366-406): the document's preferences_directory is the state root the input method and the Tauri settings share and the settings app's own state, its resources the Engine resources; the account session lives in the settings bundle's Application Support directory on macOS, in %LOCALAPPDATA%\<user_data_directory>\account on Windows and in the shared state directory on Linux. The edition is the one Init named, else the document's (full without one); an unknown one fails. The error texts are the host_paths_unavailable details.
func settingsPathsDesktop(platform hostplatform.Platform, ed *edition.Edition, document any, getenv func(string) string) (HostPaths, error) {
	preferences, ok := settingsPathsAbsoluteMember(document, "preferences_directory")
	if !ok {
		return HostPaths{}, errors.New("the HostOptions document names no absolute preferences_directory")
	}
	if ed == nil {
		if ed = edition.OfHostOptions(document); ed == nil {
			return HostPaths{}, errors.New("the HostOptions document names an unknown edition")
		}
	}
	var account string
	switch platform {
	case hostplatform.MacOS:
		home, ok := settingsPathsAbsoluteEnv(getenv, "HOME")
		if !ok {
			return HostPaths{}, errors.New("HOME is not an absolute directory")
		}
		identity := ed.Macos()
		if identity == nil {
			return HostPaths{}, errors.New("the edition has no macOS identifiers")
		}
		account = pathtrust.Join(pathtrust.Join(home, "Library/Application Support"), identity.SettingsBundleID)
	case hostplatform.Windows:
		local, ok := settingsPathsAbsoluteEnv(getenv, "LOCALAPPDATA")
		if !ok {
			return HostPaths{}, errors.New("LOCALAPPDATA is not an absolute directory")
		}
		identity := ed.Windows()
		if identity == nil {
			return HostPaths{}, errors.New("the edition has no Windows identifiers")
		}
		account = pathtrust.Join(pathtrust.Join(local, identity.UserDataDirectory), "account")
	case hostplatform.Linux:
		account = preferences
	default:
		return HostPaths{}, errors.New("not a desktop platform")
	}
	var resources *string
	if value, ok := settingsPathsAbsoluteMember(document, "resources"); ok {
		resources = &value
	}
	return HostPaths{
		PreferencesDirectory: preferences,
		AccountDirectory:     account,
		Resources:            resources,
		StateDirectory:       preferences,
	}, nil
}
