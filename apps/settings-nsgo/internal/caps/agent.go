package caps

import (
	"context"
	"encoding/json"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/rust"
)

// MethodClientAgent assembles a User-Agent from what the host reports (msime_client_client_agent).
const MethodClientAgent = "client_agent"

// AgentFields are what the device's User-Agent says: the platform, this app's version, the device model, the system and the edition, as the Tauri shell's desktop_client_agent reads them.
func (c Caps) AgentFields() (platform, version, device, system, edition string) {
	platform = c.Platform
	version = core.App().Version
	device = c.String("device_model")
	system = c.String("os_version")
	if system != "" && platform == hostenv.PlatformMacOS {
		system = "macOS " + system
	}
	var e struct {
		ID string `json:"id"`
	}
	if raw, ok := c.Host["edition"]; ok {
		_ = json.Unmarshal(raw, &e)
	}
	return platform, version, device, system, e.ID
}

// ClientAgent is the User-Agent a desktop request of msime_client_account sends with its account directory (client_agent), as the Tauri shell's desktop account requests did; without one Rust sends the default MSIME/Android and keeps a second session object for the directory beside the account page's. It is "" on phones, where the injected session store carries the agent it was registered with, and when the core cannot assemble one, in which case the request goes without it. It blocks: call it off the graph goroutine.
func ClientAgent(ctx context.Context, client *rust.Client, c Caps) string {
	if c.Mobile || client == nil || !client.Has(MethodClientAgent) {
		return ""
	}
	platform, version, device, system, edition := c.AgentFields()
	req := map[string]any{"platform": platform, "version": version, "edition": edition}
	if device != "" {
		req["device"] = device
	}
	if system != "" {
		req["system"] = system
	}
	var agent string
	if err := client.Call(ctx, MethodClientAgent, req, &agent); err != nil {
		return ""
	}
	return agent
}

// AccountRequest is msime_client_account's request for action by the account directory on desktop, with the device's User-Agent when there is one; with directory "" it names neither, which a phone's core answers through the session store it injects.
func AccountRequest(action any, directory, agent string) map[string]any {
	req := map[string]any{"action": action}
	if directory != "" {
		req["directory"] = directory
		if agent != "" {
			req["client_agent"] = agent
		}
	}
	return req
}
