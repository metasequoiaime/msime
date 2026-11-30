package hostenv

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
)

// Platform names, as client-core's HostPlatform::parse spells them and settings.host_capabilities and msime_settings_host_init take them.
const (
	PlatformMacOS   = "macos"
	PlatformWindows = "windows"
	PlatformLinux   = "linux"
	PlatformIOS     = "ios"
	PlatformAndroid = "android"
)

// Environment variables the desktop launchers set.
const (
	EnvRoute       = "MSIME_CLIENT_ROUTE"
	EnvHostOptions = "MSIME_CLIENT_HOST_OPTIONS"
	EnvHostLibrary = "MSIME_HOST_LIBRARY"
	EnvBridge      = "MSIME_HOST_BRIDGE"
	EnvCoreSocket  = "MSIME_CORE_SOCKET"
	EnvStateDir    = "MSIME_CLIENT_STATE_DIR"
)

// Env is what the host handed the app at launch.
type Env struct {
	// CoreSocket 选择独立 Go 服务的本机端点，宿主参数和服务生命周期由守护进程持有。
	CoreSocket string
	// Route is the surface to open; zero opens the default settings page.
	Route Route
	// Platform is this target's platform name.
	Platform string
	// Mobile is true when the app runs embedded in the iOS or Android app.
	Mobile bool
	// HostOptions is the absolute path of the host options file (MSIME_CLIENT_HOST_OPTIONS, or the host_options param).
	HostOptions string
	// Library overrides the desktop host library's path (MSIME_HOST_LIBRARY).
	Library string
	// Bridge is the msime-host-bridge binary to talk to instead of the platform transport (MSIME_HOST_BRIDGE), for development and tests.
	Bridge string
	// StateDir overrides settings.host_paths' state directory (MSIME_CLIENT_STATE_DIR).
	StateDir string
	// Edition is the edition the mobile host reports; desktop libraries resolve their own.
	Edition string
	// SessionStore is the account session store the mobile host registered (at most 2^53-1), 0 when none.
	SessionStore uint64
	// PreferencesDirectory and Resources are the mobile host's directories; desktop asks settings.host_paths.
	PreferencesDirectory string
	Resources            string
	// ClipboardDirectory is the phone's clipboard history root, whose MSIME directory holds clipboard_history.json (the App Group root on iOS, the files directory of the current clipboard mode on Android); "" where the host names none, which leaves the 剪贴板 page without the history list. Desktop history lives in the preferences directory.
	ClipboardDirectory string
}

// CurrentPlatform returns the platform name of the target this binary was built for.
func CurrentPlatform() string {
	switch runtime.GOOS {
	case "darwin":
		return PlatformMacOS
	case "ios":
		return PlatformIOS
	case "android":
		return PlatformAndroid
	case "windows":
		return PlatformWindows
	default:
		return PlatformLinux
	}
}

// IsMobile reports whether platform is a phone or tablet host, which embeds the app.
func IsMobile(platform string) bool { return platform == PlatformIOS || platform == PlatformAndroid }

// FromProcess reads a desktop launch: argv and the launcher's environment.
func FromProcess(args []string, getenv func(string) string) Env {
	return Env{
		Route:       RouteFromProcess(args, getenv),
		Platform:    CurrentPlatform(),
		HostOptions: getenv(EnvHostOptions),
		Library:     getenv(EnvHostLibrary),
		Bridge:      getenv(EnvBridge),
		CoreSocket:  getenv(EnvCoreSocket),
		StateDir:    getenv(EnvStateDir),
	}
}

// Host parameter names the iOS and Android hosts set (design section 2.5 and the P-ios and P-and packages).
const (
	ParamRoute                = "route"
	ParamHostOptions          = "host_options"
	ParamPreferencesDirectory = "preferences_directory"
	ParamResources            = "resources"
	ParamSessionStore         = "session_store"
	ParamPlatform             = "platform"
	ParamEdition              = "edition"
	ParamClipboardDirectory   = "clipboard_directory"
)

// maxSafeInteger is the largest integer a JSON number carries exactly, which the host channel's float64 numbers can hold.
const maxSafeInteger = 1<<53 - 1

// FromHostParams reads an embedded launch from the host's parameters (core.Scope.HostParams), whose numbers arrive as float64 or, from hosts that send them as text, as decimal strings. MSIME_HOST_BRIDGE still applies, for tests.
func FromHostParams(params map[string]any, getenv func(string) string) (Env, error) {
	env := Env{Platform: CurrentPlatform(), Mobile: true, Bridge: getenv(EnvBridge)}
	str := func(key string) string {
		s, _ := params[key].(string)
		return s
	}
	if p := str(ParamPlatform); p != "" {
		env.Platform = p
	}
	if raw := str(ParamRoute); raw != "" {
		if r, err := ParseRoute(raw); err == nil {
			env.Route = r
		}
	}
	env.HostOptions = str(ParamHostOptions)
	env.PreferencesDirectory = str(ParamPreferencesDirectory)
	env.Resources = str(ParamResources)
	env.Edition = str(ParamEdition)
	env.ClipboardDirectory = str(ParamClipboardDirectory)
	store, err := uint53(params[ParamSessionStore])
	if err != nil {
		return env, fmt.Errorf("hostenv: %s: %w", ParamSessionStore, err)
	}
	env.SessionStore = store
	return env, nil
}

// uint53 reads a host channel number: absent or null is 0.
func uint53(v any) (uint64, error) {
	switch n := v.(type) {
	case nil:
		return 0, nil
	case float64:
		if n < 0 || n > maxSafeInteger || n != math.Trunc(n) {
			return 0, fmt.Errorf("%v is not an integer in [0, 2^53)", n)
		}
		return uint64(n), nil
	case json.Number:
		return parseUint53(string(n))
	case string:
		if n == "" {
			return 0, nil
		}
		return parseUint53(n)
	default:
		return 0, fmt.Errorf("unexpected %T", v)
	}
}

func parseUint53(s string) (uint64, error) {
	n, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return 0, err
	}
	if n > maxSafeInteger {
		return 0, fmt.Errorf("%d exceeds 2^53-1", n)
	}
	return n, nil
}

// ErrNoLibrary is LibraryPath's error where neither MSIME_HOST_LIBRARY nor a packaged library names one.
var ErrNoLibrary = errors.New("hostenv: no host library: set MSIME_HOST_LIBRARY")

// LibraryPath 返回桌面宿主库：设置 MSIME_HOST_LIBRARY 时使用它，否则使用 macOS 包内 Contents/Frameworks/libmsime_host_api.dylib 或 Windows 可执行文件旁的 msime_host_api.dll。Linux 启动器始终导出 MSIME_HOST_LIBRARY。
func (e Env) LibraryPath() (string, error) {
	if e.Library != "" {
		if !filepath.IsAbs(e.Library) {
			return "", fmt.Errorf("hostenv: %s=%q is not absolute", EnvHostLibrary, e.Library)
		}
		return e.Library, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return packagedLibrary(e.Platform, exe)
}

// packagedLibrary is where a packaged build keeps the host library, given the executable's path.
func packagedLibrary(platform, exe string) (string, error) {
	dir := filepath.Dir(exe)
	switch platform {
	case PlatformMacOS:
		// <App>.app/Contents/MacOS/<exe> -> <App>.app/Contents/Frameworks/
		return filepath.Join(filepath.Dir(dir), "Frameworks", "libmsime_host_api.dylib"), nil
	case PlatformWindows:
		return filepath.Join(dir, "msime_host_api.dll"), nil
	default:
		return "", ErrNoLibrary
	}
}

var envKey = core.NewKey("msime.hostenv", Env{})

// Provide makes env the launch environment of cx's subtree.
func Provide(cx *core.Scope, env Env) { envKey.Provide(cx, env) }

// Use returns the launch environment the nearest owner provides.
func Use(cx *core.Scope) Env { return envKey.Use(cx) }
