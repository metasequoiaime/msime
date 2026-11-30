package credentials

import (
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"msime/core/base/text"
	"msime/core/base/weburl"
	"msime/core/prefs"
)

// The request bounds of the C ABI exports these checks answer (with_bounded_bytes, crates/host-api/src/ffi.rs:19-30: a longer request is refused before it is read).
const (
	// translationEndpointLimit is msime_client_translation_endpoint_issue's bound (ffi/credentials.rs:102).
	translationEndpointLimit = 64 * 1024
	// voiceEndpointLimit is msime_client_voice_endpoint_issue's bound (ffi/voice.rs:22).
	voiceEndpointLimit = 65_536
	// voiceCredentialProviderLimit and voiceCredentialValueLimit are msime_client_voice_credential_issue's bounds (ffi/voice.rs:51 and :58).
	voiceCredentialProviderLimit = 256
	voiceCredentialValueLimit    = 16 * 1024
	// maxEndpointBytes is MAX_ENDPOINT_BYTES (crates/client-providers/src/ai/endpoint.rs:12) and the bound of valid_mobile_voice_endpoint (voice/provider.rs:198).
	maxEndpointBytes = 2048
	// maxVoiceCredentialBytes is valid_voice_credential's bound (voice/provider.rs:114).
	maxVoiceCredentialBytes = 16 * 1024
)

var (
	// ErrEndpointRequest is the error text of msime_client_translation_endpoint_issue for a request it refuses (ffi/credentials.rs:102-106).
	ErrEndpointRequest = errors.New("invalid endpoint")
	// ErrVoiceEndpointRequest is the error text of msime_client_voice_endpoint_issue (ffi/voice.rs:23-26).
	ErrVoiceEndpointRequest = errors.New("invalid voice endpoint")
	// ErrVoiceCredentialRequest is the error text of msime_client_voice_credential_issue (ffi/voice.rs:52-61).
	ErrVoiceCredentialRequest = errors.New("invalid voice credential")
)

// TranslationEndpointResult is the value of msime_client_translation_endpoint_issue: the hint the settings page shows under the custom translation endpoint (empty when there is none) and whether the preferences store accepts the endpoint. Fields are in the order serde_json writes the json! map (sorted keys).
type TranslationEndpointResult struct {
	Accepted bool   `json:"accepted"`
	Issue    string `json:"issue"`
}

// AIEndpointResult 是 AI 设置页的端点校验结果。
type AIEndpointResult struct {
	Hint    string  `json:"hint"`
	Origin  *string `json:"origin"`
	Problem *string `json:"problem"`
}

// AIEndpointCheck 对应 ai_endpoint_check，不访问网络或凭据。
func AIEndpointCheck(endpoint string) (AIEndpointResult, error) {
	if len(endpoint) > translationEndpointLimit || !utf8.ValidString(endpoint) {
		return AIEndpointResult{}, errors.New("invalid endpoint")
	}
	problem := validateAIEndpoint(endpoint)
	result := AIEndpointResult{}
	switch problem {
	case aiEndpointAllowed:
		origin, ok := aiEndpointOrigin(endpoint)
		if ok {
			result.Origin = &origin
		}
	case aiEndpointInvalid:
		value := "invalid"
		result.Problem = &value
		result.Hint = "请填写完整的接口地址：https://，或本机、局域网的 http://，且不能包含用户名、密码或 # 片段。"
	case aiEndpointCleartextPublic:
		value := "cleartext_public"
		result.Problem = &value
		result.Hint = "http:// 只能用于本机或局域网地址（如 localhost、127.0.0.1、192.168.x.x、10.x.x.x、*.local）；公网服务请使用 https://，以免 API Token 明文经过互联网。"
	}
	return result, nil
}

func aiEndpointOrigin(endpoint string) (string, bool) {
	u, err := weburl.Parse(endpoint)
	if err != nil {
		return "", false
	}
	host, ok := u.Host()
	if !ok {
		return "", false
	}
	port, ok := u.PortOrKnownDefault()
	if !ok {
		return "", false
	}
	return u.Scheme() + "://" + strings.ToLower(host) + ":" + strconv.Itoa(int(port)), true
}

// TranslationEndpointIssue is msime_client_translation_endpoint_issue (ffi/credentials.rs:89-111) after the bytes are taken: prefs.EndpointIssue for the hint, and accepted when the endpoint is empty or prefs.IsSupportedEndpoint. An endpoint longer than 64 KiB or not UTF-8 is ErrEndpointRequest. No I/O.
func TranslationEndpointIssue(endpoint string) (TranslationEndpointResult, error) {
	if len(endpoint) > translationEndpointLimit || !utf8.ValidString(endpoint) {
		return TranslationEndpointResult{}, ErrEndpointRequest
	}
	return TranslationEndpointResult{
		Accepted: endpoint == "" || prefs.IsSupportedEndpoint(endpoint),
		Issue:    prefs.EndpointIssue(endpoint),
	}, nil
}

// VoiceEndpointResult is the value of msime_client_voice_endpoint_issue: accepted when there is no issue, and the issue, null (nil) when there is none.
type VoiceEndpointResult struct {
	Accepted bool    `json:"accepted"`
	Issue    *string `json:"issue"`
}

// VoiceWebSocketEndpoint 是原生语音传输使用的规范化 WebSocket 地址。
type VoiceWebSocketEndpoint struct {
	SocketHost    string `json:"socket_host"`
	Port          uint16 `json:"port"`
	HostHeader    string `json:"host_header"`
	RequestTarget string `json:"request_target"`
}

// VoiceWebSocketEndpointDescriptor 对应 voice_websocket_endpoint，不返回原始地址或凭据。
func VoiceWebSocketEndpointDescriptor(endpoint string) (VoiceWebSocketEndpoint, error) {
	if len(endpoint) > 65_536 || !utf8.ValidString(endpoint) || !validMobileVoiceEndpoint(endpoint, true) {
		return VoiceWebSocketEndpoint{}, errors.New("invalid voice websocket endpoint")
	}
	u, err := weburl.Parse(endpoint)
	if err != nil {
		return VoiceWebSocketEndpoint{}, errors.New("invalid voice websocket endpoint")
	}
	host, ok := u.Host()
	if !ok || host == "" {
		return VoiceWebSocketEndpoint{}, errors.New("invalid voice websocket endpoint")
	}
	socketHost := strings.TrimPrefix(strings.TrimSuffix(host, "]"), "[")
	port, ok := u.PortOrKnownDefault()
	if !ok || socketHost == "" {
		return VoiceWebSocketEndpoint{}, errors.New("invalid voice websocket endpoint")
	}
	hostHeader := socketHost
	if strings.Contains(socketHost, ":") {
		hostHeader = "[" + socketHost + "]"
	}
	if port != 443 {
		hostHeader += ":" + strconv.Itoa(int(port))
	}
	target := u.Path()
	if query, present := u.Query(); present {
		target += "?" + query
	}
	return VoiceWebSocketEndpoint{SocketHost: socketHost, Port: port, HostHeader: hostHeader, RequestTarget: target}, nil
}

// VoiceEndpointIssue is msime_client_voice_endpoint_issue (ffi/voice.rs:7-33) over voice::provider_settings::endpoint_issue (crates/client-providers/src/voice/provider_settings.rs:8-23). websocket selects the Doubao streaming rule (wss://) instead of https://. An endpoint longer than 65536 bytes or not UTF-8 is ErrVoiceEndpointRequest. No I/O.
func VoiceEndpointIssue(endpoint string, websocket bool) (VoiceEndpointResult, error) {
	if len(endpoint) > voiceEndpointLimit || !utf8.ValidString(endpoint) {
		return VoiceEndpointResult{}, ErrVoiceEndpointRequest
	}
	issue, ok := voiceEndpointIssue(endpoint, websocket)
	if !ok {
		return VoiceEndpointResult{Accepted: true}, nil
	}
	return VoiceEndpointResult{Accepted: false, Issue: &issue}, nil
}

// ValidMobileVoiceEndpoint reports the untrimmed transport URL shape used by the runtime resolver.
func ValidMobileVoiceEndpoint(endpoint string, websocket bool) bool {
	return utf8.ValidString(endpoint) && validMobileVoiceEndpoint(endpoint, websocket)
}

// voiceEndpointIssue is provider_settings::endpoint_issue: the settings page may leave the endpoint empty for the default; otherwise it must start with the transport's scheme as written (lowercase), carry no @ anywhere, and pass valid_mobile_voice_endpoint. ok is false when there is no issue.
func voiceEndpointIssue(endpoint string, websocket bool) (string, bool) {
	endpoint = strings.TrimSpace(endpoint)
	prefix := "https://"
	if websocket {
		prefix = "wss://"
	}
	if endpoint == "" || (strings.HasPrefix(endpoint, prefix) && !strings.Contains(endpoint, "@") && validMobileVoiceEndpoint(endpoint, websocket)) {
		return "", false
	}
	if websocket {
		return "豆包的接口地址要以 wss:// 开头", true
	}
	return "接口地址要以 https:// 开头，且不能带用户名或密码", true
}

// validMobileVoiceEndpoint is valid_mobile_voice_endpoint (crates/client-providers/src/voice/provider.rs:197-205): at most 2048 bytes without control characters, and a URL of the transport's scheme with prefs.ValidEndpointShape.
func validMobileVoiceEndpoint(endpoint string, websocket bool) bool {
	if !text.IsBoundedText(endpoint, maxEndpointBytes) {
		return false
	}
	scheme := "https"
	if websocket {
		scheme = "wss"
	}
	url, err := weburl.Parse(endpoint)
	return err == nil && prefs.ValidEndpointShape(endpoint, url, scheme)
}

// VoiceCredentialResult is the value of msime_client_voice_credential_issue.
type VoiceCredentialResult struct {
	Accepted bool `json:"accepted"`
}

// VoiceCredentialIssue is msime_client_voice_credential_issue (ffi/voice.rs:35-73) over voice::provider::valid_voice_credential (voice/provider.rs:111-116): after trimming, an empty value (keep the stored one) or one of at most 16 KiB without control characters, ASCII only for Doubao. A provider longer than 256 bytes, a value longer than 16 KiB, or either not UTF-8 is ErrVoiceCredentialRequest. The value is never echoed.
func VoiceCredentialIssue(provider, value string) (VoiceCredentialResult, error) {
	if len(provider) > voiceCredentialProviderLimit || !utf8.ValidString(provider) || len(value) > voiceCredentialValueLimit || !utf8.ValidString(value) {
		return VoiceCredentialResult{}, ErrVoiceCredentialRequest
	}
	return VoiceCredentialResult{Accepted: validVoiceCredential(provider, value)}, nil
}

// validVoiceCredential is valid_voice_credential (voice/provider.rs:111-116).
func validVoiceCredential(provider, value string) bool {
	value = strings.TrimSpace(value)
	return value == "" || (text.IsBoundedText(value, maxVoiceCredentialBytes) && (provider != "doubao" || isASCII(value)))
}

func isASCII(value string) bool {
	for i := 0; i < len(value); i++ {
		if value[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// aiEndpointProblem is AiEndpointError (crates/client-providers/src/ai/endpoint.rs:15-21), with aiEndpointAllowed for Ok.
type aiEndpointProblem uint8

const (
	aiEndpointAllowed aiEndpointProblem = iota
	// aiEndpointInvalid: not a complete http(s):// address with a host, or one with user information, a fragment, a control character or a backslash, or an http:// host not written the way it parses.
	aiEndpointInvalid
	// aiEndpointCleartextPublic: an http:// address whose host is not on the local machine or network.
	aiEndpointCleartextPublic
)

// validateAIEndpoint is ai::endpoint::validate (ai/endpoint.rs:24-49), the rule for the endpoints that receive an AI token: https:// to any host, http:// only to the local machine or network (prefs.IsLocalHost), with no DNS resolution. The caller trims surrounding whitespace. No Go port of client-providers' ai module exists yet; this is the part the credential files need, checked against shared/contracts/ai-endpoint/cases.json.
func validateAIEndpoint(endpoint string) aiEndpointProblem {
	// WHATWG parsing takes \ for /, while curl and other hosts read it as part of the host or user name, so an address with one is refused outright (ai/endpoint.rs:25).
	if endpoint == "" || !text.IsBoundedText(endpoint, maxEndpointBytes) || strings.Contains(endpoint, `\`) {
		return aiEndpointInvalid
	}
	url, err := weburl.Parse(endpoint)
	if err != nil {
		return aiEndpointInvalid
	}
	scheme := url.Scheme()
	if (scheme != "https" && scheme != "http") || !prefs.ValidEndpointShape(endpoint, url, scheme) {
		return aiEndpointInvalid
	}
	if scheme == "http" {
		// A cleartext host must be written the way it parses (case aside): 10.1, 0x7f000001, 127.0.0.1. and percent-encoding are normalised by WHATWG but refused by hosts with a hand-written parser (ai/endpoint.rs:37-38).
		host, _ := url.Host()
		written, ok := aiEndpointWrittenHost(endpoint)
		if !ok || !asciiEqualFold(written, host) {
			return aiEndpointInvalid
		}
		if !prefs.IsLocalHost(host) {
			return aiEndpointCleartextPublic
		}
	}
	return aiEndpointAllowed
}

// asciiEqualFold is str::eq_ignore_ascii_case: equal after folding ASCII letters only (strings.EqualFold would also fold non-ASCII letters).
func asciiEqualFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		x, y := a[i], b[i]
		if 'A' <= x && x <= 'Z' {
			x += 'a' - 'A'
		}
		if 'A' <= y && y <= 'Z' {
			y += 'a' - 'A'
		}
		if x != y {
			return false
		}
	}
	return true
}

// aiEndpointWrittenHost is written_host (ai/endpoint.rs:52-60): the host as written after "://" and before the port, with its brackets for IPv6; surrounding spaces are dropped first as Url::parse drops them.
func aiEndpointWrittenHost(endpoint string) (string, bool) {
	_, rest, ok := strings.Cut(strings.Trim(endpoint, " "), "://")
	if !ok {
		return "", false
	}
	authority := rest
	if index := strings.IndexAny(authority, "/?"); index >= 0 {
		authority = authority[:index]
	}
	if strings.HasPrefix(authority, "[") {
		end := strings.IndexByte(authority, ']')
		if end < 0 {
			return "", false
		}
		return authority[:end+1], true
	}
	host, _, _ := strings.Cut(authority, ":")
	return host, true
}

// isAllowedAIEndpoint is ai::endpoint::is_allowed (ai/endpoint.rs:63-65).
func isAllowedAIEndpoint(endpoint string) bool {
	return validateAIEndpoint(endpoint) == aiEndpointAllowed
}
