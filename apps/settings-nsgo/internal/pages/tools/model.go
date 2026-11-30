package tools

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf16"

	"msime/settings-nsgo/internal/pages/tools/locales"
	"msime/settings-nsgo/internal/rust"
)

// Rust methods the page calls (msime_client.h).
const (
	MethodDesktopHistory = "desktop_clipboard_history"
	MethodMobileHistory  = "mobile_clipboard_history"
	MethodCapture        = "capture_clipboard_history"
	MethodCloudSource    = "cloud_clipboard_source"
	MethodAccountCloud   = "account_cloud_clipboard"
	MethodRelayCloud     = "relay_cloud_clipboard"
	MethodWebDavProbe    = "cloud_clipboard_webdav_probe"
)

// Preference keys of the page.
const (
	KeyHistory = "clipboard_history"
	KeyLimit   = "clipboard_history_limit"
	KeyRelay   = "cloud_clipboard_relay"
	KeyWebDav  = "cloud_clipboard_webdav"
)

// Limits are the history sizes the select offers, the same as client-core's CLIPBOARD_HISTORY_LIMITS.
var Limits = []int64{50, 100, 200, 500, 1000}

// DefaultLimit is the size a document without a valid one has.
const DefaultLimit int64 = 50

// Limit is limit when it is one of Limits, else DefaultLimit.
func Limit(limit int64) int64 {
	for _, l := range Limits {
		if l == limit {
			return limit
		}
	}
	return DefaultLimit
}

// PageSize is how many entries one page of the history shows.
const PageSize = 20

// maxTextBytes is client-core's MAX_TEXT_BYTES, the longest text desktop history and copying accept.
const maxTextBytes = 12000

// CopyableText reports whether text can be copied back: not empty, not too long and without NUL, as the desktop copy command accepts.
func CopyableText(text string) bool {
	return text != "" && len(text) <= maxTextBytes && !strings.ContainsRune(text, 0)
}

// CloudMaxUTF16 is the longest text the cloud clipboard stores, counted in UTF-16 code units as the server counts them.
const CloudMaxUTF16 = 4000

// utf16Length is len(text) in UTF-16 code units.
func utf16Length(text string) int { return len(utf16.Encode([]rune(text))) }

const (
	maxURLBytes        = 2048
	minTokenChars      = 16
	maxTokenChars      = 256
	maxCredentialBytes = 256
)

// hasControl reports a control character: C0 and DEL, and C1 too when upper is 0x9f.
func hasControl(s string, upper rune) bool {
	for _, r := range s {
		if r < 0x20 || (r >= 0x7f && r <= upper) {
			return true
		}
	}
	return false
}

// endpointWords are the words an address's problems use: the relay's address, or the WebDAV folder's.
type endpointWords struct{ name, server, credentials string }

// endpointIssue is what is wrong with an address, "" when nothing: https (http only for a loopback host), a host name, optionally a path prefix, no query, fragment or user information, as client-core's valid_relay_url. A bare ? or # counts as a query or fragment, as Rust counts it.
func endpointIssue(m locales.Messages, raw string, w endpointWords) string {
	if raw == "" {
		return m.UrlMissing(w.name)
	}
	if len(raw) > maxURLBytes {
		return m.UrlTooLong(w.name)
	}
	if hasControl(raw, 0x7f) {
		return m.UrlControl(w.name)
	}
	full := m.UrlIncomplete(w.name)
	parsed, err := url.Parse(raw)
	i := strings.Index(raw, "://")
	if err != nil || i < 0 || strings.HasPrefix(raw[i+3:], "/") || parsed.Hostname() == "" {
		return full
	}
	if parsed.User != nil {
		return m.UrlCredentials(w.name, w.credentials)
	}
	if strings.ContainsAny(raw, "?#") {
		return m.UrlQuery(w.name)
	}
	switch strings.ToLower(parsed.Scheme) {
	case "https":
		return ""
	case "http":
		switch parsed.Hostname() {
		case "localhost", "127.0.0.1", "::1":
			return ""
		}
		return m.UrlInsecure(w.server)
	}
	return full
}

// RelayURLIssue is what is wrong with a relay address.
func RelayURLIssue(m locales.Messages, raw string) string {
	return endpointIssue(m, raw, endpointWords{m.RelayName(), m.RelayServer(), m.RelayCredentials()})
}

// WebDavURLIssue is what is wrong with a WebDAV folder address, by the relay's rule.
func WebDavURLIssue(m locales.Messages, raw string) string {
	return endpointIssue(m, raw, endpointWords{m.WebdavName(), m.WebdavServer(), m.WebdavCredentials()})
}

// WebDavUsernameIssue is what is wrong with a drive account: 1 to 256 bytes, no control character, no colon, which HTTP Basic separates with (valid_webdav_username).
func WebDavUsernameIssue(m locales.Messages, s string) string {
	switch {
	case s == "":
		return m.UsernameMissing()
	case len(s) > maxCredentialBytes:
		return m.UsernameTooLong()
	case hasControl(s, 0x9f):
		return m.UsernameControl()
	case strings.Contains(s, ":"):
		return m.UsernameColon()
	}
	return ""
}

// WebDavPasswordIssue is what is wrong with an application password: 1 to 256 bytes, no control character (valid_webdav_password).
func WebDavPasswordIssue(m locales.Messages, s string) string {
	switch {
	case s == "":
		return m.PasswordMissing()
	case len(s) > maxCredentialBytes:
		return m.PasswordTooLong()
	case hasControl(s, 0x9f):
		return m.PasswordControl()
	}
	return ""
}

// RelayTokenIssue is what is wrong with a relay token: 16 to 256 printable ASCII characters, no space.
func RelayTokenIssue(m locales.Messages, token string) string {
	if token == "" {
		return m.TokenMissing()
	}
	for _, r := range token {
		if r < 0x21 || r > 0x7e {
			return m.TokenAscii()
		}
	}
	if len(token) < minTokenChars || len(token) > maxTokenChars {
		return m.TokenLength(strconv.Itoa(minTokenChars), strconv.Itoa(maxTokenChars))
	}
	return ""
}

// ProbeMessage is what the page says when 测试连接 failed, by the codes of msime_client_cloud_clipboard_webdav_probe.
func ProbeMessage(m locales.Messages, err error) string {
	switch code(err) {
	case "relay_not_configured":
		return m.ProbeIncomplete()
	case "webdav_unsupported":
		return m.ProbeUnsupported()
	case "relay_unauthorized":
		return m.ProbeUnauthorized()
	case "relay_unavailable":
		return m.ProbeUnreachable()
	case "webdav_rate_limited":
		return m.ProbeRateLimited()
	}
	return m.ProbeFailed()
}

func code(err error) string {
	var e *rust.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// Availability is whether this window can send to the cloud clipboard.
type Availability string

// Availabilities: only ready sends; pending waits for another device's approval; relay_unauthorized is a relay refusing its token; relay_unsupported a relay this host cannot reach.
const (
	Checking          Availability = "checking"
	Ready             Availability = "ready"
	SignedOut         Availability = "signed_out"
	RelayUnauthorized Availability = "relay_unauthorized"
	RelayUnsupported  Availability = "relay_unsupported"
	Disabled          Availability = "disabled"
	Pending           Availability = "pending"
	Unavailable       Availability = "unavailable"
)

// Failure reads a failed request: the account refusing is signed out (or an expired session), a relay refusing its token is its own case since signing in does not help, the end-to-end codes are a pending device and a disabled clipboard, and everything else is a service out of reach.
func Failure(err error) Availability {
	switch c := code(err); {
	case c == "relay_unauthorized":
		return RelayUnauthorized
	case c == "relay_unsupported":
		return RelayUnsupported
	case c == "unauthorized" || strings.HasSuffix(c, "_unauthorized"):
		return SignedOut
	case c == "clipboard_device_pending":
		return Pending
	case c == "clipboard_sync_disabled":
		return Disabled
	}
	return Unavailable
}

// CloudErrorMessage is what the page says for a failed cloud request: the driver's codes have their own words, everything else is fallback.
func CloudErrorMessage(m locales.Messages, err error, fallback string) string {
	switch code(err) {
	case "clipboard_device_pending":
		return m.CloudPending()
	case "clipboard_sync_disabled":
		return m.CloudDisabled()
	case "clipboard_key_conflict":
		return m.CloudKeyConflict()
	case "clipboard_device_limit":
		return m.CloudDeviceLimit()
	case "not_found":
		return m.CloudNotFound()
	case "account_unauthorized", "unauthorized":
		return m.CloudSignedOut()
	case "relay_unauthorized":
		return m.CloudRelayUnauthorized()
	case "relay_unsupported":
		return m.CloudRelayUnsupported()
	case "relay_not_configured":
		return m.CloudRelayNotConfigured()
	case "relay_unavailable":
		return m.CloudRelayUnreachable()
	case "webdav_rate_limited":
		return m.CloudWebdavRateLimited()
	case "webdav_rollback":
		return m.CloudWebdavRollback()
	case "webdav_unsupported":
		return m.CloudWebdavUnsupported()
	case "clipboard_full":
		return m.CloudFull()
	case "relay_storage":
		return m.CloudRelayStorage()
	}
	return fallback
}

// AvailabilityNote is the note an availability that blocks sending shows, "" when there is nothing to explain.
func AvailabilityNote(m locales.Messages, a Availability) string {
	switch a {
	case SignedOut:
		return m.CloudSignedOut()
	case RelayUnauthorized:
		return m.CloudRelayUnauthorized()
	case RelayUnsupported:
		return m.CloudRelayUnsupported()
	case Disabled:
		return m.CloudDisabled()
	case Pending:
		return m.CloudPending()
	case Unavailable:
		return m.CloudUnavailable()
	}
	return ""
}

// listAvailability reads a list answer: off on the server or in end-to-end, waiting for approval, or ready.
func listAvailability(enabled *bool, e2eStatus string) Availability {
	switch {
	case (enabled != nil && !*enabled) || e2eStatus == "disabled":
		return Disabled
	case e2eStatus == "pending":
		return Pending
	}
	return Ready
}

// Specs are the page's Rust methods as dispatch.describe must report them; the phone's and the desktop's history are each checked where they exist.
func Specs() []rust.Spec {
	request := []rust.Arg{{Name: "request", Enc: rust.EncJSON}}
	return []rust.Spec{
		{Name: MethodDesktopHistory, Args: request, Job: rust.JobNever},
		{Name: MethodMobileHistory, Args: request, Job: rust.JobNever},
		{Name: MethodCapture, Args: request, Job: rust.JobNever},
		{Name: MethodCloudSource, Args: []rust.Arg{{Name: "directory", Enc: rust.EncText}}, Job: rust.JobNever},
		{Name: MethodAccountCloud, Args: request, Job: rust.JobNever},
		{Name: MethodRelayCloud, Args: request, Job: rust.JobNever},
		{Name: MethodWebDavProbe, Args: request, Job: rust.JobNever},
	}
}
