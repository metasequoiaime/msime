// Package appinfo is what the support pages (about, feedback, help, download, developer) share about the app and the host: the app's version from support.app_info, the host's platform, system and edition from settings.host_capabilities, the names the pages print for them, and the project's fixed links (packages/ui/src/settings/app-resources.ts, label-helpers.ts, support-diagnostics.ts).
package appinfo

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"sync"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/rust"
)

// Fixed links of the project, as app-resources.ts has them.
const (
	ReleasesPageURL      = "https://github.com/metasequoiaime/msime/releases"
	LicenseURL           = "https://github.com/metasequoiaime/msime/blob/develop/LICENSE"
	PrivacyURL           = "https://msime.app/privacy/"
	IssuesURL            = "https://github.com/metasequoiaime/msime/issues"
	DownloadURL          = "https://msime.app/download/"
	DownloadMirrorPrefix = "https://dl.msime.app/gh/"
	DocumentationURL     = "https://msime.app/docs/"
	TelegramURL          = "https://t.me/msimegroup"
	// QQGroup is the QQ group the feedback channels copy.
	QQGroup = "829919142"
)

// MethodAppInfo answers {version, release_date} (host-api's dispatch/ext/support.rs).
const MethodAppInfo = "support.app_info"

// FallbackVersion is the version shown when the core cannot say, app-resources.ts's fallbackAppVersion.
const FallbackVersion = "0.1.0"

// App is the running app's version and, when the build knew it, its release date (YYYY-MM-DD).
type App struct {
	Version     string `json:"version"`
	ReleaseDate string `json:"release_date"`
}

var releaseDateShape = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])-(0[1-9]|[12]\d|3[01])$`)

// LoadApp asks the core for the app's version. It blocks: call it off the graph goroutine.
func LoadApp(ctx context.Context, c *rust.Client) (App, error) {
	var raw struct {
		Version     string  `json:"version"`
		ReleaseDate *string `json:"release_date"`
	}
	if err := c.Call(ctx, MethodAppInfo, nil, &raw); err != nil {
		return App{}, err
	}
	app := App{Version: strings.TrimSpace(raw.Version)}
	if app.Version == "" {
		app.Version = FallbackVersion
	}
	if raw.ReleaseDate != nil && releaseDateShape.MatchString(strings.TrimSpace(*raw.ReleaseDate)) {
		app.ReleaseDate = strings.TrimSpace(*raw.ReleaseDate)
	}
	return app, nil
}

var cache struct {
	sync.Mutex
	client *rust.Client
	app    App
}

// UseApp returns the app's version on cx, read once per connection: FallbackVersion until the answer comes, and when the core cannot answer.
func UseApp(cx *core.Scope) func() App {
	app, _ := UseAppState(cx)
	return app
}

// UseAppState is UseApp with whether the answer is in, so a request that sends the version can wait for the real one.
func UseAppState(cx *core.Scope) (app func() App, known func() bool) {
	c := rust.Use(cx)
	cache.Lock()
	cached := cache.client == c && c != nil
	value := cache.app
	cache.Unlock()
	if cached {
		return func() App { return value }, func() bool { return true }
	}
	res := core.NewResource(cx, func() (*rust.Client, bool) { return c, c != nil }, func(ctx context.Context, c *rust.Client, _ core.ResourceInfo) (App, error) {
		app, err := LoadApp(ctx, c)
		if err != nil {
			return App{}, err
		}
		cache.Lock()
		cache.client, cache.app = c, app
		cache.Unlock()
		return app, nil
	})
	app = func() App {
		if app, ok := res.Get(); ok && app.Version != "" {
			return app
		}
		return App{Version: FallbackVersion}
	}
	known = func() bool {
		if c == nil {
			return true
		}
		_, ok := res.Get()
		return ok || res.Err() != nil
	}
	return app, known
}

// FormatVersion is the about page's version: v0.53.0（2026-10-19 发布） with a release date, v0.53.0 without (use-app-release-date.ts).
func FormatVersion(app App, released func(date string) string) string {
	if app.ReleaseDate != "" {
		return "v" + app.Version + "（" + released(app.ReleaseDate) + "）"
	}
	return "v" + app.Version
}

// Edition is the edition the host reports (HostCapabilities.edition), zero for full and when it reports none.
type Edition struct {
	ID           string   `json:"id"`
	DisplayName  string   `json:"display_name"`
	InputSchemes []string `json:"input_schemes"`
	// DefaultScheme is the scheme the edition falls back to.
	DefaultScheme string `json:"default_scheme"`
}

// EditionOf reads the host's edition.
func EditionOf(c caps.Caps) Edition {
	var e Edition
	if raw, ok := c.Host["edition"]; ok {
		_ = json.Unmarshal(raw, &e)
	}
	return e
}

// OSName is how the pages name a platform (label-helpers.ts platformOsName).
func OSName(platform string) string {
	switch platform {
	case hostenv.PlatformMacOS:
		return "macOS"
	case hostenv.PlatformWindows:
		return "Windows"
	case "harmony":
		return "HarmonyOS"
	case hostenv.PlatformIOS:
		return "iOS"
	case hostenv.PlatformAndroid:
		return "Android"
	}
	return "Linux"
}

// SchemeTitle is a scheme's display name (label-helpers.ts schemeTitle); an unknown id is shown as it is.
func SchemeTitle(scheme string) string {
	switch scheme {
	case "quanpin":
		return "全拼"
	case "shuangpin":
		return "双拼"
	case "wubi":
		return "五笔"
	case "japanese":
		return "日语"
	case "korean":
		return "韩语"
	case "cantonese":
		return "粤拼"
	case "zhuyin":
		return "注音"
	case "vietnamese":
		return "越南语"
	case "tibetan":
		return "藏文"
	case "stroke":
		return "笔画"
	}
	return scheme
}

// chineseSchemes are the schemes that type Chinese (input-scheme-options.ts isChineseScheme).
var chineseSchemes = map[string]bool{"quanpin": true, "shuangpin": true, "wubi": true, "cantonese": true, "zhuyin": true, "stroke": true}

// IsChineseScheme reports whether scheme types Chinese.
func IsChineseScheme(scheme string) bool { return chineseSchemes[scheme] }

// SupportDiagnostics is the compact text attached to a problem report (support-diagnostics.ts): the version, the system with its version or the platform, and the scheme.
func SupportDiagnostics(version string, c caps.Caps, scheme string) string {
	lines := []string{"水杉 IME " + version}
	if os := c.String("os_version"); os != "" {
		lines = append(lines, OSName(c.Platform)+" "+os)
	} else {
		lines = append(lines, "平台："+c.Platform)
	}
	if scheme != "" {
		lines = append(lines, "输入方案："+scheme)
	}
	return strings.Join(lines, "\n")
}

// LinuxNames are what the pages call the input method on Linux and the setup command, for this edition (account/linux-edition-names.ts).
type LinuxNames struct {
	Name, Fcitx5Label, IBusLabel, SetupCommand string
}

// LinuxNamesOf derives the Linux names of edition.
func LinuxNamesOf(e Edition) LinuxNames {
	if e.ID == "" || e.ID == "full" {
		return LinuxNames{Name: "水杉输入法", Fcitx5Label: "「水杉输入法」（英文界面显示为「MSIME」）",
			IBusLabel: "「Metasequoia 水杉输入法」", SetupCommand: "msime-linux-setup"}
	}
	command := "msime-linux-" + e.ID + "-setup"
	if e.DisplayName == "" {
		return LinuxNames{Name: "本输入法", Fcitx5Label: "本版本的输入法条目", IBusLabel: "本版本的输入源（名字以 Metasequoia 开头）", SetupCommand: command}
	}
	return LinuxNames{Name: e.DisplayName, Fcitx5Label: "「" + e.DisplayName + "」", IBusLabel: "「Metasequoia " + e.DisplayName + "」", SetupCommand: command}
}
