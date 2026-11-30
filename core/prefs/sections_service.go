package prefs

import (
	"strings"
	"unicode"

	"msime/core/base/sjson"
	"msime/core/base/text"
	"msime/core/base/weburl"
)

// The service-side preference sections: voice input and the AI assistant, the translation services (custom, Tencent TMT, NiuTrans, Aliyun, local), the network proxy, the cloud clipboard relay and WebDAV folders, dictionary sync, the cloud candidate provider and diagnostic logging, with the URL and credential validators they share. They follow the encoding conventions of doc.go. URLs are parsed only through msime/core/base/weburl, which answers what the url crate answers.

// ValidEndpointShape is valid_endpoint_shape (crates/engine-runtime/src/endpoint.rs:5-17), the URL shape every endpoint that receives credentials needs: url (parsed from endpoint) has the expected scheme, endpoint has an explicit authority after "://" (not starting with /), the host is present and not empty, and there is no username, no password and no fragment. Callers keep their own length and field checks.
func ValidEndpointShape(endpoint string, url *weburl.URL, expectedScheme string) bool {
	if url.Scheme() != expectedScheme {
		return false
	}
	_, authority, ok := strings.Cut(endpoint, "://")
	if !ok || authority == "" || authority[0] == '/' {
		return false
	}
	if host, ok := url.Host(); !ok || host == "" {
		return false
	}
	_, password := url.Password()
	_, fragment := url.Fragment()
	return url.Username() == "" && !password && !fragment
}

// sectionsServiceHasControlOrSpace is chars().any(|c| c.is_control() || c.is_whitespace()); Go's unicode.IsSpace is Rust's White_Space set.
func sectionsServiceHasControlOrSpace(value string) bool {
	return strings.ContainsFunc(value, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) })
}

// sectionsServiceHasControl is chars().any(char::is_control).
func sectionsServiceHasControl(value string) bool {
	return strings.ContainsFunc(value, unicode.IsControl)
}

// ---- cloud clipboard relay and WebDAV ----

const (
	sectionsServiceMaxRelayURLBytes        = 2048
	sectionsServiceMinRelayTokenChars      = 16
	sectionsServiceMaxRelayTokenChars      = 256
	sectionsServiceMaxWebDavCredentialSize = 256
)

// ValidRelayURL is valid_relay_url (preferences.rs:2528-2531): https (http only for localhost, 127.0.0.1 and [::1]), a host, an optional path prefix, no query, fragment or user information, at most 2048 bytes. The WebDAV folder addresses follow the same rule.
func ValidRelayURL(url string) bool {
	_, ok := ParseRelayURL(url)
	return ok
}

// ValidRelayToken is valid_relay_token (preferences.rs:2533-2536): 16 to 256 bytes of printable ASCII without spaces.
func ValidRelayToken(token string) bool {
	return len(token) >= sectionsServiceMinRelayTokenChars && len(token) <= sectionsServiceMaxRelayTokenChars && text.IsASCIIGraphic(token)
}

// ValidWebDavUsername is valid_webdav_username (preferences.rs:2540-2546): 1 to 256 bytes, no control character and no colon (HTTP Basic separates the account and the password with one).
func ValidWebDavUsername(username string) bool {
	return username != "" && len(username) <= sectionsServiceMaxWebDavCredentialSize && !strings.Contains(username, ":") && !sectionsServiceHasControl(username)
}

// ValidWebDavPassword is valid_webdav_password (preferences.rs:2548-2553): 1 to 256 bytes without control characters.
func ValidWebDavPassword(password string) bool {
	return password != "" && len(password) <= sectionsServiceMaxWebDavCredentialSize && !sectionsServiceHasControl(password)
}

// ParseRelayURL is parse_relay_url (preferences.rs:2555-2570): the parsed relay or WebDAV address when ValidRelayURL accepts it.
func ParseRelayURL(url string) (*weburl.URL, bool) {
	if url == "" || !text.IsBoundedText(url, sectionsServiceMaxRelayURLBytes) {
		return nil, false
	}
	parsed, err := weburl.Parse(url)
	if err != nil {
		return nil, false
	}
	var shape bool
	switch parsed.Scheme() {
	case "https":
		shape = ValidEndpointShape(url, parsed, "https")
	case "http":
		host, ok := parsed.Host()
		shape = ValidEndpointShape(url, parsed, "http") && ok && (host == "localhost" || host == "127.0.0.1" || host == "[::1]")
	}
	if _, query := parsed.Query(); !shape || parsed.CannotBeABase() || query {
		return nil, false
	}
	return parsed, true
}

// CloudClipboardRelayPreferences is cloud_clipboard_relay (preferences.rs:2572-2596), #[serde(default)]: a self-hosted cloud clipboard relay's base address and the token its administrator issued, both empty (no relay) or both valid. The zero value is the default; left out of the document while it is (IsZero).
type CloudClipboardRelayPreferences struct {
	// URL is the relay's base address, for example https://relay.example.com/msime; see ValidRelayURL.
	URL string `json:"url"`
	// Token selects one separate clipboard space on the relay; see ValidRelayToken.
	Token string `json:"token"`
}

// IsZero is CloudClipboardRelayPreferences::is_default.
func (p CloudClipboardRelayPreferences) IsZero() bool { return p.URL == "" && p.Token == "" }

// IsConfigured reports whether a relay is set; then the relay is the only transport.
func (p CloudClipboardRelayPreferences) IsConfigured() bool { return p.URL != "" }

// Validate is CloudClipboardRelayPreferences::validate: the default, or a valid address and a valid token.
func (p CloudClipboardRelayPreferences) Validate() bool {
	return p.IsZero() || (ValidRelayURL(p.URL) && ValidRelayToken(p.Token))
}

func (p *CloudClipboardRelayPreferences) UnmarshalJSON(data []byte) error {
	type plain CloudClipboardRelayPreferences
	var v plain
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = CloudClipboardRelayPreferences(v)
	return nil
}

// CloudClipboardWebDavPreferences is cloud_clipboard_webdav (preferences.rs:2598-2626), #[serde(default)]: the WebDAV folder holding the cloud clipboard, its account and app password, all empty (unused) or all valid. The zero value is the default; left out of the document while it is (IsZero).
type CloudClipboardWebDavPreferences struct {
	// URL is the folder address, for example Jianguoyun's root https://dav.jianguoyun.com/dav/ (the client creates msime-clipboard/ below it); same rule as the relay address.
	URL string `json:"url"`
	// Username is the account; see ValidWebDavUsername.
	Username string `json:"username"`
	// Password is the app password Jianguoyun and Nextcloud require for third-party applications; see ValidWebDavPassword.
	Password string `json:"password"`
}

// IsZero is CloudClipboardWebDavPreferences::is_default.
func (p CloudClipboardWebDavPreferences) IsZero() bool {
	return p.URL == "" && p.Username == "" && p.Password == ""
}

// IsConfigured reports whether a WebDAV folder is set; then it is the only transport.
func (p CloudClipboardWebDavPreferences) IsConfigured() bool { return p.URL != "" }

// Validate is CloudClipboardWebDavPreferences::validate: the default, or a valid address, account and password. That the relay and WebDAV are not both configured is checked by the whole document.
func (p CloudClipboardWebDavPreferences) Validate() bool {
	return p.IsZero() || (ValidRelayURL(p.URL) && ValidWebDavUsername(p.Username) && ValidWebDavPassword(p.Password))
}

func (p *CloudClipboardWebDavPreferences) UnmarshalJSON(data []byte) error {
	type plain CloudClipboardWebDavPreferences
	var v plain
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = CloudClipboardWebDavPreferences(v)
	return nil
}

// DictionarySyncWebDavPreferences is dictionary_sync_webdav (preferences.rs:2628-2655), #[serde(default)]: the WebDAV folder that syncs the user's own words (the client creates msime-dictionary/ below it), with the same all-or-nothing rule as CloudClipboardWebDavPreferences. The zero value is the default; left out of the document while it is (IsZero).
type DictionarySyncWebDavPreferences struct {
	URL      string `json:"url"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// IsZero is DictionarySyncWebDavPreferences::is_default.
func (p DictionarySyncWebDavPreferences) IsZero() bool {
	return p.URL == "" && p.Username == "" && p.Password == ""
}

// IsConfigured reports whether dictionary sync is set up.
func (p DictionarySyncWebDavPreferences) IsConfigured() bool { return p.URL != "" }

// Validate is DictionarySyncWebDavPreferences::validate.
func (p DictionarySyncWebDavPreferences) Validate() bool {
	return p.IsZero() || (ValidRelayURL(p.URL) && ValidWebDavUsername(p.Username) && ValidWebDavPassword(p.Password))
}

func (p *DictionarySyncWebDavPreferences) UnmarshalJSON(data []byte) error {
	type plain DictionarySyncWebDavPreferences
	var v plain
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = DictionarySyncWebDavPreferences(v)
	return nil
}

// ---- DiagnosticLogPreferences ----

// DiagnosticLogPreferences is diagnostic_log (preferences.rs:1969-1983), #[serde(default)]: diagnostic logging, off unless a user turns it on while reproducing a problem. Neither log records keystrokes, input text or candidates. The zero value is the default.
type DiagnosticLogPreferences struct {
	// Server is the server-side timing and window state: slow request stages, candidate window, floating toolbar, menus, focus sessions and transport status.
	Server bool `json:"server"`
	// TSF is the in-process TSF preedit and input latency, buffered and batched out.
	TSF bool `json:"tsf"`
	// CommandLineCandidates lets msime-mcp candidates print the candidates of a key sequence from the user's own dictionary (#9663); off by default, local to the device and not offered to the MCP preference tools.
	CommandLineCandidates bool `json:"command_line_candidates"`
}

func (p *DiagnosticLogPreferences) UnmarshalJSON(data []byte) error {
	type plain DiagnosticLogPreferences
	var v plain
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = DiagnosticLogPreferences(v)
	return nil
}
