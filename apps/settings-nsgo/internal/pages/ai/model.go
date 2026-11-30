package ai

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Preset is one entry of ai_provider_catalog: a provider's default endpoint and model, its known models and its API key documentation, and whether it authenticates with a token (Ollama does not).
type Preset struct {
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	Endpoint      string   `json:"endpoint"`
	Model         string   `json:"model"`
	Models        []string `json:"models"`
	Documentation string   `json:"documentation"`
	UsesToken     bool     `json:"uses_token"`
}

// Catalog is the provider catalog in its order.
type Catalog []Preset

// Lookup is provider's preset.
func (c Catalog) Lookup(provider string) (Preset, bool) {
	for _, p := range c {
		if p.ID == provider {
			return p, true
		}
	}
	return Preset{}, false
}

// desktopOnlyProviders are offered only by the desktop hosts: the phones' keyboards decide about tokens themselves and support no service that does not authenticate yet (ai-provider-options.ts).
var desktopOnlyProviders = map[string]bool{"ollama": true}

// Offered are the presets the provider select lists: all on desktop; on phones those the phone keyboards support, plus the one chosen, so the select can show it.
func (c Catalog) Offered(desktop bool, selected string) Catalog {
	if desktop {
		return c
	}
	var out Catalog
	for _, p := range c {
		if !desktopOnlyProviders[p.ID] || p.ID == selected {
			out = append(out, p)
		}
	}
	return out
}

// UsesToken reports whether provider authenticates with a token: a provider the catalog does not know is taken to, as ai::provider_uses_token answers for every provider but Ollama.
func (c Catalog) UsesToken(provider string) bool {
	if p, ok := c.Lookup(provider); ok {
		return p.UsesToken
	}
	return provider != "ollama"
}

// Assistant is the ai_assistant preferences the page reads, with the React page's defaults for what the document lacks (ai-assistant-defaults.ts).
type Assistant struct {
	Enabled        bool
	Provider       string
	Model          string
	Endpoint       string
	CandidateLimit int
	Token          string
	Tokens         map[string]string
	Endpoints      map[string]string
	Models         map[string]string
	Thinking       string
	PromptID       string
	Prompts        [3]string
}

// DeepSeekEndpoint is the default provider's endpoint (provider-resources.ts).
const DeepSeekEndpoint = "https://api.deepseek.com/chat/completions"

// AssistantOf reads the ai_assistant object m.
func AssistantOf(m map[string]any) Assistant {
	a := Assistant{Provider: "deepseek", Model: "deepseek-v4-flash", Endpoint: DeepSeekEndpoint, CandidateLimit: 3, Thinking: "disabled", PromptID: "custom_1"}
	str := func(key string, def string) string {
		if s, ok := m[key].(string); ok {
			return s
		}
		return def
	}
	if b, ok := m["enabled"].(bool); ok {
		a.Enabled = b
	}
	a.Provider = str("provider", a.Provider)
	a.Model = str("model", a.Model)
	a.Endpoint = str("endpoint", a.Endpoint)
	a.Token = str("token", "")
	a.Thinking = str("thinking", a.Thinking)
	a.PromptID = str("prompt_id", a.PromptID)
	for i := range a.Prompts {
		a.Prompts[i] = str("prompt_custom_"+strconv.Itoa(i+1), "")
	}
	if n, ok := wholeNumber(m["candidate_limit"]); ok {
		a.CandidateLimit = n
	}
	a.Tokens = stringMap(m["tokens"])
	a.Endpoints = stringMap(m["endpoints"])
	a.Models = stringMap(m["models"])
	return a
}

// wholeNumber is v as an integer when it is one, as the store decodes numbers (json.Number) or a test writes them.
func wholeNumber(v any) (int, bool) {
	switch n := v.(type) {
	case interface{ Int64() (int64, error) }:
		i, err := n.Int64()
		return int(i), err == nil
	case float64:
		if n == float64(int(n)) {
			return int(n), true
		}
	case int:
		return n, true
	}
	return 0, false
}

// stringMap is the string members of an object.
func stringMap(v any) map[string]string {
	out := map[string]string{}
	if m, ok := v.(map[string]any); ok {
		for k, x := range m {
			if s, ok := x.(string); ok {
				out[k] = s
			}
		}
	}
	return out
}

// anyMap is m as a JSON object the store keeps.
func anyMap(m map[string]string) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// TokenFor is the token the page uses for the endpoint's origin: the one stored under that origin, none for a service that does not authenticate or an endpoint with no usable origin (use-ai-assistant.ts).
func (a Assistant) TokenFor(origin string, usesToken bool) string {
	if origin == "" || !usesToken {
		return ""
	}
	return a.Tokens[origin]
}

// Prompt is the slot the page edits (prompt_id, custom_1 when it names none) and its index.
func (a Assistant) Prompt() (slot string, index int) {
	switch a.PromptID {
	case "custom_2":
		return a.PromptID, 1
	case "custom_3":
		return a.PromptID, 2
	}
	return "custom_1", 0
}

// SlotUpdate is what editing field ("endpoint" or "model") to value writes: the value, and the provider's remembered slot, which keeps only a value that differs from the catalog default so a new default reaches an untouched slot (ai-provider-update.ts slotUpdate).
func SlotUpdate(c Catalog, a Assistant, field, value string) map[string]any {
	slots := a.Endpoints
	key := "endpoints"
	if field == "model" {
		slots, key = a.Models, "models"
	}
	next := make(map[string]string, len(slots)+1)
	for k, v := range slots {
		next[k] = v
	}
	fallback := ""
	if p, ok := c.Lookup(a.Provider); ok {
		fallback = p.Endpoint
		if field == "model" {
			fallback = p.Model
		}
	}
	trimmed := strings.TrimSpace(value)
	if a.Provider != "" && trimmed != "" && trimmed != fallback {
		next[a.Provider] = trimmed
	} else {
		delete(next, a.Provider)
	}
	return map[string]any{field: value, key: anyMap(next)}
}

// ProviderFields is ai_provider_update's current: the fields a provider switch reads and rewrites, never a credential or prompt.
func (a Assistant) ProviderFields() map[string]any {
	return map[string]any{"enabled": a.Enabled, "provider": a.Provider, "endpoint": a.Endpoint, "model": a.Model,
		"endpoints": anyMap(a.Endpoints), "models": anyMap(a.Models)}
}

// actionSuffix is the request path the service address leaves out.
var actionSuffix = regexp.MustCompile(`/(?:chat/completions|responses|messages)/?$`)

// ServiceAddress is the endpoint as the page names the service: its origin without a default port and its path without the request action, keeping a prefix such as /v1 and dropping the query (aiEndpointServiceAddress). "" when it does not parse.
func ServiceAddress(endpoint string) string {
	u, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port := u.Port(); port != "" && !(u.Scheme == "https" && port == "443") && !(u.Scheme == "http" && port == "80") {
		host += ":" + port
	}
	path := strings.TrimSuffix(actionSuffix.ReplaceAllString(u.EscapedPath(), ""), "/")
	return u.Scheme + "://" + host + path
}

// KnownModels are the models the picker lists: the preset's and the fetched ones, each once, empty names dropped (model-picker-model.ts).
func KnownModels(lists ...[]string) []string {
	seen := map[string]bool{}
	var out []string
	for _, list := range lists {
		for _, m := range list {
			if m != "" && !seen[m] {
				seen[m] = true
				out = append(out, m)
			}
		}
	}
	return out
}

// Proxy issues, as networkProxyServerIssue names them.
const (
	ProxyOK = iota
	ProxyTooLong
	ProxyCharacters
	ProxyShape
	ProxyScheme
	ProxyCredentials
	ProxyPort
	ProxyPath
	ProxyQuery
)

// ProxyIssue checks a custom proxy address as the Rust valid_proxy_server does: host:port, optionally behind http:// or https://, without credentials, path, query or fragment. Empty is no custom proxy.
func ProxyIssue(value string) int {
	server := strings.TrimSpace(value)
	if server == "" {
		return ProxyOK
	}
	if len(server) > 512 {
		return ProxyTooLong
	}
	for _, r := range server {
		if r < 0x20 || r == 0x7f || r == '\\' || r == '#' {
			return ProxyCharacters
		}
	}
	if !utf8.ValidString(server) {
		return ProxyCharacters
	}
	candidate := server
	if !strings.Contains(server, "://") {
		candidate = "http://" + server
	}
	scheme, rest, _ := strings.Cut(candidate, "://")
	scheme = strings.ToLower(scheme)
	u, err := url.Parse(candidate)
	if err != nil || u.Hostname() == "" {
		if scheme != "http" && scheme != "https" {
			return ProxyScheme
		}
		return ProxyShape
	}
	if scheme != "http" && scheme != "https" {
		return ProxyScheme
	}
	authority := rest
	if i := strings.IndexAny(authority, "/?#"); i >= 0 {
		authority = authority[:i]
	}
	if u.User != nil || strings.Contains(authority, "@") {
		return ProxyCredentials
	}
	port := authority[strings.LastIndex(authority, ":")+1:]
	if n, err := strconv.Atoi(port); err != nil || n <= 0 || n > 65535 || strings.Trim(port, "0123456789") != "" {
		return ProxyPort
	}
	if u.Path != "" && u.Path != "/" {
		return ProxyPath
	}
	if strings.Contains(candidate, "?") {
		return ProxyQuery
	}
	return ProxyOK
}

// PolishTestPrompt is the instruction of the polish test, separate from the candidate prompt (ai-assistant-defaults.ts).
const PolishTestPrompt = "请润色以下文字，保持原意，只返回修改后的文字。"
