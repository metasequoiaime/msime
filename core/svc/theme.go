package svc

import (
	"runtime"

	"msime/core/base/hostplatform"
	"msime/core/theme"
	"msime/core/wire"
)

func init() { addArea("theme", themeRegister) }

// themeRegister 注册不访问文件的主题目录查询。
func themeRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "theme_catalog", Shape: wire.ShapeVoid}, themeCatalog)
	Handle(c, Spec{Name: "app_theme_catalog", Shape: wire.ShapeVoid}, appThemeCatalog)
	Handle(c, Spec{Name: "resolve_app_theme", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, resolveAppTheme)
}

type appThemeCatalogValue struct {
	Themes  []theme.AppThemeCatalogEntry `json:"app_themes"`
	Default theme.AppTheme               `json:"default"`
}

func appThemeCatalog(*Request) []byte {
	return OK(appThemeCatalogValue{Themes: theme.AppThemeCatalog(), Default: theme.AppThemeSiji})
}

func resolveAppTheme(r *Request) []byte {
	value, err := theme.ResolveAppThemeJSON(r.Params)
	if err != nil {
		return Err(err.Error(), nil)
	}
	return OK(value)
}

type themeCatalogValue struct {
	Themes  []theme.CatalogEntry `json:"themes"`
	Default theme.GlobalTheme    `json:"default"`
}

func themeCatalog(*Request) []byte {
	platform, ok := themeCompiledPlatform()
	if !ok {
		return Err("unsupported platform", nil)
	}
	return OK(themeCatalogValue{Themes: theme.CatalogFor(platform), Default: theme.System})
}

func themeCompiledPlatform() (hostplatform.Platform, bool) {
	switch runtime.GOOS {
	case "darwin":
		return hostplatform.MacOS, true
	case "linux":
		return hostplatform.Linux, true
	case "windows":
		return hostplatform.Windows, true
	case "android":
		return hostplatform.Android, true
	case "ios":
		return hostplatform.IOS, true
	case "ohos":
		return hostplatform.Harmony, true
	default:
		return 0, false
	}
}
