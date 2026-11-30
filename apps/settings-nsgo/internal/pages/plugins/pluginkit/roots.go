package pluginkit

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"msime/settings-nsgo/internal/hostenv"
)

// hostOptionsLimit bounds the HostOptions document read for the plugin roots; the launcher's document is a few kilobytes.
const hostOptionsLimit = 1 << 20

// Roots are the directories a plugins request names: the state root holding plugins/ (the preferences directory), the bundle's built-in sound packs and official plugin packs, the input method's user_data directory, whose script-health.json the grant answers carry, and whether this host has the script grant page.
type Roots struct {
	StateRoot   string
	SoundPacks  string
	PluginPacks string
	UserData    string
	ScriptPage  bool
}

// Request is msime_client_plugins' request for action. Empty optional directories are left out, so the host library derives them (plugin-packs beside the sound packs).
func (r Roots) Request(action map[string]any) map[string]any {
	req := map[string]any{"state_root": r.StateRoot, "action": action}
	if r.SoundPacks != "" {
		req["sound_packs"] = r.SoundPacks
	}
	if r.PluginPacks != "" {
		req["plugin_packs"] = r.PluginPacks
	}
	if r.UserData != "" {
		req["user_data"] = r.UserData
	}
	if r.ScriptPage {
		req["script_page"] = true
	}
	return req
}

// hostOptionDirs are the members of a HostOptions document the plugin roots come from.
type hostOptionDirs struct {
	SoundPacks  string `json:"sound_packs"`
	PluginPacks string `json:"plugin_packs"`
	UserData    string `json:"user_data"`
	Resources   string `json:"resources"`
}

func readHostOptions(path string) hostOptionDirs {
	var d hostOptionDirs
	if path == "" || !filepath.IsAbs(path) {
		return d
	}
	f, err := os.Open(path)
	if err != nil {
		return d
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, hostOptionsLimit))
	if err != nil {
		return d
	}
	_ = json.Unmarshal(raw, &d)
	return d
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func absolute(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return ""
}

// ResolveRoots finds the plugin roots the way each settings host does (desktop_plugins.rs, the phones' plugin clients). The settings host library has no method that names the bundled pack directories (WP0-R's settings.host_paths stops at resources), so they come from the HostOptions document the launcher names (sound_packs, plugin_packs, user_data: the Windows Server and Linux write them), then from where this app is installed beside them: on macOS the input method bundle inside the enclosing app (Contents/Resources/<input method>.app/Contents/Resources/sound-packs), on Linux <prefix>/share/msime-client*/sound-packs of the prefix this executable is installed in and else sound-packs beside the resources, and on Windows plugin-packs beside this executable. scripts is the host capability script_plugins: only a host that runs scripts has the grant page. It reads files: call it off the graph goroutine.
func ResolveRoots(env hostenv.Env, paths hostenv.Paths, scripts bool) Roots {
	r := Roots{StateRoot: paths.PreferencesDirectory, ScriptPage: scripts && !env.Mobile}
	doc := readHostOptions(env.HostOptions)
	r.SoundPacks = absolute(doc.SoundPacks)
	r.PluginPacks = absolute(doc.PluginPacks)
	r.UserData = absolute(doc.UserData)
	if env.Mobile {
		return r
	}
	exe, _ := os.Executable()
	if r.SoundPacks == "" {
		r.SoundPacks = installedSoundPacks(env.Platform, exe, firstNonEmpty(paths.Resources, absolute(doc.Resources)))
	}
	if r.PluginPacks == "" && env.Platform == hostenv.PlatformWindows && exe != "" {
		if dir := filepath.Join(filepath.Dir(exe), "plugin-packs"); isDir(dir) {
			r.PluginPacks = dir
		}
	}
	return r
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// installedSoundPacks is the bundled sound pack directory beside where this app is installed, "" when there is none (a development run lists the installed packs only).
func installedSoundPacks(platform, exe, resources string) string {
	switch platform {
	case hostenv.PlatformMacOS:
		return macSoundPacks(exe)
	case hostenv.PlatformLinux:
		if exe != "" {
			prefix := filepath.Dir(filepath.Dir(exe))
			matches, _ := filepath.Glob(filepath.Join(prefix, "share", "msime-client*", "sound-packs"))
			for _, m := range matches {
				if isDir(m) {
					return m
				}
			}
		}
		if filepath.IsAbs(resources) {
			if dir := filepath.Join(filepath.Dir(resources), "sound-packs"); isDir(dir) {
				return dir
			}
		}
	}
	return ""
}

// macSoundPacks finds the input method bundle's sound packs for an app packaged as <Host>.app/Contents/Helpers/<App>.app/Contents/MacOS/<exe>, the Tauri settings app that carries the input method bundle among its resources.
func macSoundPacks(exe string) string {
	if runtime.GOOS != "darwin" || exe == "" {
		return ""
	}
	contents := filepath.Dir(filepath.Dir(exe))
	app := filepath.Dir(contents)
	helpers := filepath.Dir(app)
	outer := filepath.Dir(helpers)
	if filepath.Base(helpers) != "Helpers" || filepath.Base(outer) != "Contents" || !strings.HasSuffix(app, ".app") {
		return ""
	}
	matches, _ := filepath.Glob(filepath.Join(outer, "Resources", "*.app", "Contents", "Resources", "sound-packs"))
	for _, m := range matches {
		if isDir(m) {
			return m
		}
	}
	return ""
}
