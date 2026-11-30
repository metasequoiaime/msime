package prefs

import (
	"net/netip"
	"strconv"
	"strings"

	"msime/core/base/sjson"
	"msime/core/base/text"
	"msime/core/base/weburl"
)

// The network proxy policy of user content requests, the Go port of crates/client-core/src/network.rs: system follows the system proxy, none connects directly, custom uses the user's HTTP proxy. Only https:// targets outside the local network can ever go through a proxy (ShouldUseProxy); the proxy then sees the target address (CONNECT) and TLS ciphertext, never tokens or input.

// MaxProxyServerBytes is MAX_PROXY_SERVER_BYTES (network.rs:12-13), the longest proxy_server the settings page takes.
const MaxProxyServerBytes = 512

// ---- ProxyMode ----

// ProxyMode is network.proxy_mode (network.rs:15-29). The first three are the user's choices, as in the Windows release; ProxyModeCustomRequired only marks a runtime downgrade that still needs the proxy.
type ProxyMode uint8

const (
	// ProxyModeSystem follows the system or environment proxy; the factory value.
	ProxyModeSystem ProxyMode = iota
	// ProxyModeNone always connects directly.
	ProxyModeNone
	// ProxyModeCustom uses NetworkPreferences.ProxyServer, and system when that is unusable.
	ProxyModeCustom
	// ProxyModeCustomRequired must use the proxy after a runtime downgrade; an unusable address is an error rather than the system mode.
	ProxyModeCustomRequired
)

var sectionsServiceProxyModeCodec = enumsCodec{rust: "ProxyMode", names: []string{"system", "none", "custom", "custom_required"}}

func (m ProxyMode) String() string { return sectionsServiceProxyModeCodec.name(uint8(m)) }

func ParseProxyMode(s string) (ProxyMode, bool) {
	v, ok := sectionsServiceProxyModeCodec.parse(s)
	return ProxyMode(v), ok
}

func (m ProxyMode) MarshalText() ([]byte, error) {
	return sectionsServiceProxyModeCodec.marshalText(uint8(m))
}

func (m *ProxyMode) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&sectionsServiceProxyModeCodec, data, m)
}

// ---- NetworkPreferences ----

// NetworkPreferences is network (network.rs:43-79), #[serde(default)]: which proxy user content requests (cloud candidates, translation, AI, voice, account, update checks, dictionary and model downloads) use. The default follows the system proxy with no server, as the Windows release; the zero value is the default, and the section is left out of the document while it is (IsZero).
type NetworkPreferences struct {
	ProxyMode ProxyMode `json:"proxy_mode"`
	// ProxyServer is the custom mode's HTTP proxy, like 127.0.0.1:7890, optionally with an http:// or https:// prefix. Empty reads as system.
	ProxyServer string `json:"proxy_server"`
}

// IsZero is NetworkPreferences::is_default.
func (p NetworkPreferences) IsZero() bool {
	return p.ProxyMode == ProxyModeSystem && p.ProxyServer == ""
}

// EffectiveMode is NetworkPreferences::effective_mode: custom with an empty or unusable server falls back to system, as the Windows release reads an empty server.
func (p NetworkPreferences) EffectiveMode() ProxyMode {
	if p.ProxyMode == ProxyModeCustom {
		if _, ok := NormalizedProxyURL(p.ProxyServer); !ok {
			return ProxyModeSystem
		}
	}
	return p.ProxyMode
}

// Validate is the network check of Preferences::validate (preferences.rs:3943-3947, PreferencesError::InvalidNetwork): the server is empty or ValidProxyServer accepts it.
func (p NetworkPreferences) Validate() bool {
	return p.ProxyServer == "" || ValidProxyServer(p.ProxyServer)
}

func (p *NetworkPreferences) UnmarshalJSON(data []byte) error {
	type plain NetworkPreferences
	var v plain
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = NetworkPreferences(v)
	return nil
}

// ShouldUseProxy is should_use_proxy (network.rs:81-87): a request goes through a proxy only when its target is https, isLocalHost (IsLocalHost of the target host) is false and mode is not none. Plain http may only go to the local machine or network, so handing it to a proxy would hand over cleartext. Under system the client sets no explicit proxy and the system's own exclusions still apply.
func ShouldUseProxy(url *weburl.URL, mode ProxyMode, isLocalHost bool) bool {
	if url.Scheme() != "https" || isLocalHost {
		return false
	}
	return mode != ProxyModeNone
}

// ValidProxyServer is valid_proxy_server (network.rs:89-93): an optional http:// or https:// prefix, a host, an explicit port, and no username, password, path, query or fragment. A bare 127.0.0.1:7890 is accepted, as in the Windows release.
func ValidProxyServer(value string) bool {
	_, ok := NormalizedProxyURL(value)
	return ok
}

// NormalizedProxyURL is normalized_proxy_url (network.rs:95-136): the user's proxy address as scheme://host:port, ok false when it is unusable (the empty string included). The port must be written in the input, because the URL parser drops an explicit default port.
func NormalizedProxyURL(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > MaxProxyServerBytes || !text.IsBoundedText(value, MaxProxyServerBytes) || strings.ContainsAny(value, `\#`) {
		return "", false
	}
	candidate := value
	if !strings.Contains(value, "://") {
		candidate = "http://" + value
	}
	_, rest, ok := strings.Cut(candidate, "://")
	if !ok {
		return "", false
	}
	authority := rest
	if end := strings.IndexAny(rest, "/?#"); end >= 0 {
		authority = rest[:end]
	}
	colon := strings.LastIndexByte(authority, ':')
	if colon < 0 {
		return "", false
	}
	if port := authority[colon+1:]; !text.IsASCIIDigits(port) {
		return "", false
	}
	url, err := weburl.Parse(candidate)
	if err != nil {
		return "", false
	}
	scheme := url.Scheme()
	if scheme != "http" && scheme != "https" || !ValidEndpointShape(candidate, url, scheme) {
		return "", false
	}
	port, ok := url.PortOrKnownDefault()
	if !ok || port == 0 {
		return "", false
	}
	if path := url.Path(); path != "" && path != "/" {
		return "", false
	}
	if _, query := url.Query(); query || url.CannotBeABase() {
		return "", false
	}
	host, ok := url.Host()
	if !ok {
		return "", false
	}
	return scheme + "://" + host + ":" + strconv.FormatUint(uint64(port), 10), true
}

// IsLocalHost is is_local_host (network.rs:138-160): whether host (as Url::host_str gives it, IPv6 in brackets) is the local machine or network: loopback, RFC 1918 private, link-local, CGNAT (Tailscale included) and IPv6 unique local addresses, and of the names only localhost and *.local. The http endpoint rule and the proxy decision share it, so an address never counts as public for one and local for the other.
func IsLocalHost(host string) bool {
	if inner, ok := strings.CutPrefix(host, "["); ok {
		if inner, ok := strings.CutSuffix(inner, "]"); ok {
			address, err := netip.ParseAddr(inner)
			return err == nil && address.Is6() && address.Zone() == "" && sectionsServiceLocalIPv6(address.As16())
		}
	}
	if address, err := netip.ParseAddr(host); err == nil && address.Is4() {
		return sectionsServiceLocalIPv4(address.As4())
	}
	domain := sectionsInputASCIILower(host)
	if domain == "localhost" {
		return true
	}
	label, ok := strings.CutSuffix(domain, ".local")
	return ok && label != "" && !strings.HasSuffix(label, ".")
}

// sectionsServiceLocalIPv4 is is_local_ipv4 (network.rs:162-169): Ipv4Addr::is_loopback (127/8), is_private (10/8, 172.16/12, 192.168/16), is_link_local (169.254/16) and 100.64/10.
func sectionsServiceLocalIPv4(octets [4]byte) bool {
	first, second := octets[0], octets[1]
	return first == 127 || first == 10 || (first == 172 && second&0xf0 == 16) || (first == 192 && second == 168) || (first == 169 && second == 254) || (first == 100 && second&0xc0 == 0x40)
}

// sectionsServiceLocalIPv6 is is_local_ipv6 (network.rs:171-173): Ipv6Addr::is_loopback (::1 only, not a mapped IPv4 address), is_unicast_link_local (fe80::/10) and is_unique_local (fc00::/7). Go's netip predicates unmap IPv4-mapped addresses, which Rust's do not, so the prefixes are tested here.
func sectionsServiceLocalIPv6(bytes [16]byte) bool {
	loopback := bytes == [16]byte{15: 1}
	return loopback || (bytes[0] == 0xfe && bytes[1]&0xc0 == 0x80) || bytes[0]&0xfe == 0xfc
}
