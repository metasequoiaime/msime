package svc

import (
	"path/filepath"
	"runtime"
	"sync"

	"msime/core/base/hostplatform"
	"msime/core/edition"
	"msime/core/router"
)

// SettingsHostABI is the version of msime-settings-host's four entry points, SETTINGS_HOST_ABI (crates/settings-host/src/lib.rs:53-54), which Init answers and dispatch.describe reports as settings_host.
const SettingsHostABI = 1

// initMethod is the name Init's failures carry, as msime_settings_host_init's do.
const initMethod = "settings_host.init"

// HostParams is what the settings app told Init about the process it runs in (lib.rs:56-65).
type HostParams struct {
	Platform hostplatform.Platform
	// Edition is the edition the app was packaged for; nil when Init named none.
	Edition *edition.Edition
	// HostOptionsPath is the HostOptions document the launcher passed (MSIME_CLIENT_HOST_OPTIONS), absolute; empty when Init named none.
	HostOptionsPath string
}

var (
	paramsMu sync.RWMutex
	params   *HostParams
)

// Params returns the params of the last successful Init; false before one.
func Params() (HostParams, bool) {
	paramsMu.RLock()
	defer paramsMu.RUnlock()
	if params == nil {
		return HostParams{}, false
	}
	return *params, true
}

// initRequest is msime_settings_host_init's request (lib.rs:79-87).
type initRequest struct {
	_               Serde   `serde:"InitRequest,deny_unknown_fields"`
	Platform        string  `serde:"platform" json:"platform"`
	Edition         *string `serde:"edition,default" json:"edition"`
	HostOptionsPath *string `serde:"host_options_path,default" json:"host_options_path"`
}

// initAnswer is Init's value, as json! writes it: members in key order.
type initAnswer struct {
	Platform     string `json:"platform"`
	SettingsHost int    `json:"settings_host"`
}

// compiledPlatform is the platform this program was built for; Init refuses any other (lib.rs:89-100).
func compiledPlatform() (hostplatform.Platform, bool) {
	switch runtime.GOOS {
	case "darwin":
		return hostplatform.MacOS, true
	case "windows":
		return hostplatform.Windows, true
	case "linux":
		return hostplatform.Linux, true
	case "android":
		return hostplatform.Android, true
	}
	return 0, false
}

// Init is msime_settings_host_init (lib.rs:102-157): it reads {platform, edition?, host_options_path?}, checks the platform is the one this program was built for, the edition a table id and the path absolute, records the params and answers {settings_host: 1, platform}; on any failure it answers dispatch_invalid_params for settings_host.init and keeps the params it had. It may be called again, and replaces the params. The desktop methods Rust registers at init (registry::register_all) register here through the areas, at router construction, and the release date Rust records at init belongs to the area that answers support.app_info.
func Init(request []byte) []byte {
	var req initRequest
	if err := Parse(request, &req); err != nil {
		return InvalidParams(initMethod, err.Error())
	}
	platform, err := hostplatform.Parse(req.Platform)
	if err != nil {
		return InvalidParams(initMethod, "unknown platform")
	}
	if compiled, ok := compiledPlatform(); !ok || platform != compiled {
		return InvalidParams(initMethod, "platform is not the one this library was built for")
	}
	var ed *edition.Edition
	if req.Edition != nil {
		if ed = edition.ByID(*req.Edition); ed == nil {
			return InvalidParams(initMethod, "unknown edition")
		}
	}
	var path string
	if req.HostOptionsPath != nil {
		if !filepath.IsAbs(*req.HostOptionsPath) {
			return InvalidParams(initMethod, "host_options_path must be absolute")
		}
		path = *req.HostOptionsPath
	}
	paramsMu.Lock()
	params = &HostParams{Platform: platform, Edition: ed, HostOptionsPath: path}
	paramsMu.Unlock()
	return OK(initAnswer{Platform: req.Platform, SettingsHost: SettingsHostABI})
}

// Identity is what dispatch.describe reports once Init succeeded, as dispatch::set_settings_host makes the Rust describe report it (crates/host-api/src/dispatch/mod.rs:487-492): settings_host 1 and the platform Init was given. Nil before a successful Init.
func Identity() *router.Identity {
	p, ok := Params()
	if !ok {
		return nil
	}
	v := SettingsHostABI
	return &router.Identity{SettingsHost: &v, Platform: p.Platform.AsStr()}
}

// SystemInputStatus is what the platform knows about the input method in the system's input source list: whether it is enabled and whether it is the current one, nil where the platform cannot tell (crates/settings-host/src/registry.rs:13-18).
type SystemInputStatus struct {
	Enabled *bool
	Current *bool
}

// HostPaths is settings.host_paths' value (crates/settings-host/src/settings.rs:339-350), members in the Rust declaration order.
type HostPaths struct {
	// PreferencesDirectory is the shared preferences, and the state root of everything else the input method keeps.
	PreferencesDirectory string `json:"preferences_directory"`
	// AccountDirectory is where the account session file the input method also reads lives.
	AccountDirectory string `json:"account_directory"`
	// Resources is the Engine resources; nil when the HostOptions document names none.
	Resources *string `json:"resources"`
	// StateDirectory is the settings app's own state.
	StateDirectory string `json:"state_directory"`
}

// HostPathsResolver answers settings.host_paths for the params Init recorded, or says why it cannot with an error whose text is the host_paths_unavailable detail (registry.rs:35-37).
type HostPathsResolver func(HostParams) (HostPaths, error)

var (
	probeMu  sync.Mutex
	probe    func() SystemInputStatus
	resolver HostPathsResolver
)

// SetSystemInputProbe installs the platform's reader of the system input source list, which settings.oobe_status reports; the first installation wins (registry.rs:20-26). The platform area that can read the list calls it from its registration.
func SetSystemInputProbe(p func() SystemInputStatus) {
	probeMu.Lock()
	defer probeMu.Unlock()
	if probe == nil {
		probe = p
	}
}

// SystemInputStatusNow is what the installed probe answers, or unknown when no platform area installed one (registry.rs:28-33).
func SystemInputStatusNow() SystemInputStatus {
	probeMu.Lock()
	p := probe
	probeMu.Unlock()
	if p == nil {
		return SystemInputStatus{}
	}
	return p()
}

// SetHostPathsResolver installs a platform's settings.host_paths resolver, which then answers in place of the desktop default derived from the HostOptions document; the first installation wins (registry.rs:39-45).
func SetHostPathsResolver(r HostPathsResolver) {
	probeMu.Lock()
	defer probeMu.Unlock()
	if resolver == nil {
		resolver = r
	}
}

// InstalledHostPathsResolver returns the platform's settings.host_paths resolver; false when no platform area installed one (registry.rs:47-50).
func InstalledHostPathsResolver() (HostPathsResolver, bool) {
	probeMu.Lock()
	defer probeMu.Unlock()
	return resolver, resolver != nil
}
