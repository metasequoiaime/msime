// Package caps projects what the host can do onto what the settings app shows: settings.host_capabilities (client-core's HostCapabilities plus system_fonts, os_version, arch and candidate_panel_limit; the plain host_capabilities export on phones) and the platform shell's own abilities decide which pages exist and which controls appear.
package caps

import (
	"context"
	"encoding/json"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
)

// Caps is the host's capabilities on one platform.
type Caps struct {
	Platform string
	Mobile   bool
	// Host is settings.host_capabilities' value by member.
	Host map[string]json.RawMessage
	// Shell is the platform shell, whose Can answers for panels, the legacy settings, URLs and folders.
	Shell platform.Shell
}

// Load asks settings.host_capabilities for platform. msime-settings-host, which adds settings.*, is desktop only: a phone's core answers through the host_capabilities export itself, whose single text parameter is the platform, without the members only a desktop process can fill in (system_fonts, os_version, arch, candidate_panel_limit). It blocks: call it off the graph goroutine.
func Load(ctx context.Context, c *rust.Client, env hostenv.Env, shell platform.Shell) (Caps, error) {
	var host map[string]json.RawMessage
	var err error
	if c.Has("settings.host_capabilities") {
		err = c.Call(ctx, "settings.host_capabilities", map[string]string{"platform": env.Platform}, &host)
	} else {
		err = c.Call(ctx, "host_capabilities", env.Platform, &host)
	}
	if err != nil {
		return Caps{}, err
	}
	return Caps{Platform: env.Platform, Mobile: env.Mobile, Host: host, Shell: shell}, nil
}

// Bool is the host capability name, def when the host does not report it.
func (c Caps) Bool(name string, def bool) bool {
	raw, ok := c.Host[name]
	if !ok {
		return def
	}
	var b bool
	if json.Unmarshal(raw, &b) != nil {
		return def
	}
	return b
}

// String is the host capability name as a string, "" when absent or null.
func (c Caps) String(name string) string {
	var s string
	if raw, ok := c.Host[name]; ok {
		_ = json.Unmarshal(raw, &s)
	}
	return s
}

// Can reports whether the platform shell can do what.
func (c Caps) Can(what platform.Capability) bool { return c.Shell != nil && c.Shell.Can(what) }

// Page reports whether page id exists on this host, as the React shell's settingsPageProjections decides from the host's clients and capabilities. Pages that only one kind of host has are gated by platform.
func (c Caps) Page(id string) bool {
	switch id {
	case "privacy", "phrases", "devices", "download":
		return c.Mobile
	case "contacts", "backup", "key-layout-styles":
		return c.Platform == hostenv.PlatformAndroid
	case "app-icon", "tablet":
		return c.Platform == hostenv.PlatformIOS
	case "typing-statistics":
		return c.Bool("typing_statistics", true)
	case "vocabulary":
		return c.Bool("vocabulary_review", true)
	case "floating-toolbar":
		return c.Bool("floating_toolbar", !c.Mobile)
	case "ai", "chat":
		return c.Bool("ai_generation", true)
	case "mcp":
		// Desktop hosts carry MCP inside the AI page; phones list it only when the host reports MCP status.
		return !c.Mobile || c.Bool("mcp", false)
	case "plugins":
		return !c.Mobile || c.Bool("touch_plugin_packs", false)
	case "handwriting":
		return c.Bool("handwriting", true)
	}
	return true
}

var capsKey = core.NewKey("msime.caps", Caps{})

// Provide makes c the capabilities of cx's subtree.
func Provide(cx *core.Scope, c Caps) { capsKey.Provide(cx, c) }

// Use returns the capabilities the nearest owner provides.
func Use(cx *core.Scope) Caps { return capsKey.Use(cx) }
