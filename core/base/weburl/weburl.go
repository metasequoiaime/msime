// Package weburl parses URLs by the WHATWG URL Standard and answers the questions the Rust url crate (rust-url 2.5.8, the version Cargo.lock pins) answers for the preference validators, endpoint checks, proxy decisions, credential files and linux.open_url. It wraps github.com/nationallibraryofnorway/whatwg-url v0.9.0 (package url) and adapts only where rust-url's observable results differ from that module's WHATWG API: Host reports an empty host as absent like Url::host_str, Port and PortOrKnownDefault are numbers, Password, Query and Fragment say whether the component is present like Rust's Option, CannotBeABase follows Url::cannot_be_a_base, and the setters follow Url::set_username, set_password, set_query and set_fragment. It does not port a parser.
//
// Three behaviours of the module are changed to rust-url's: '^' in a path is not percent-encoded, a domain with a Punycode label that does not decode is rejected, and a space ending an opaque path before '?' or '#' stays a space. What remains different is listed in weburl_conformance_test.go (weburlKnownDifferences) with the spec section concerned: only file URLs whose path starts with a drive letter or with empty segments, where rust-url 2.5.8 does not follow the URL Standard. The msime callers' validators reject all of them; diagnostic redaction of one gives a different string. testdata/rust-url-2.5.8-outputs.tsv holds rust-url's own output for every urltestdata.json case and every caller test literal, and the tests require agreement on all of it apart from that list.
package weburl

import (
	"errors"
	"strings"

	whatwg "github.com/nationallibraryofnorway/whatwg-url/url"
	"golang.org/x/net/idna"
)

// parser is the module's WHATWG parser with one setting changed to match rust-url 2.5.8: U+005E (^) is not in the path percent-encode set. The URL Standard added it in a revision later than the web-platform-tests snapshot rust-url ships (its urltestdata.json expects "^" in a path to stay as is), and the module follows the later revision.
var parser = whatwg.NewParser(whatwg.WithPathPercentEncodeSet(whatwg.PathPercentEncodeSet.Clear('^')))

// punycodeProfile is the non-strict domain-to-ASCII profile of URL Standard 3.3 with the module's own options (hostparser.go domainParserToASCIIProfile(false)). rust-url runs it on every domain; the module skips it for an ASCII domain and so accepts Punycode labels that do not decode, which rust-url rejects.
var punycodeProfile = idna.New(
	idna.MapForLookup(),
	idna.VerifyDNSLength(false),
	idna.StrictDomainName(false),
	idna.CheckHyphens(false),
	idna.CheckJoiners(true),
	idna.BidiRule(),
	idna.Transitional(false),
)

var errInvalidPunycode = errors.New("weburl: domain has a Punycode label that does not decode (URL Standard 3.3, domain to ASCII)")

// knownDefaultPort is rust-url's parser::default_port: the special schemes with a port, which excludes file.
func knownDefaultPort(scheme string) (uint16, bool) {
	switch scheme {
	case "http", "ws":
		return 80, true
	case "https", "wss":
		return 443, true
	case "ftp":
		return 21, true
	default:
		return 0, false
	}
}

// URL is a parsed absolute URL. The zero value is not usable; get one from Parse.
type URL struct {
	u *whatwg.Url
	// opaquePath, when spaceBeforeQuery is set, is the opaque path as rust-url keeps it. The URL Standard now writes a space that ends an opaque path before '?' or '#' as "%20" (4.4, opaque path state) and the module does so; rust-url 2.5.8 follows the earlier revision, keeps the space, and strips trailing spaces when the query and fragment are both removed (4.2, potentially strip trailing spaces from an opaque path).
	opaquePath       string
	spaceBeforeQuery bool
}

// Parse parses input as an absolute URL without a base, like url::Url::parse.
func Parse(input string) (*URL, error) {
	parsed, err := parser.Parse(input)
	if err != nil {
		return nil, err
	}
	u, err := wrap(parsed)
	if err != nil {
		return nil, err
	}
	u.keepOpaquePathSpace(input)
	return u, nil
}

// wrap checks what rust-url rejects and the module accepts.
func wrap(parsed *whatwg.Url) (*URL, error) {
	u := &URL{u: parsed}
	if err := u.checkPunycode(); err != nil {
		return nil, err
	}
	return u, nil
}

// checkPunycode fails for a domain of a special URL with a label starting "xn--" that domain to ASCII rejects, as rust-url does through the idna crate. An "xn--" label with nothing after the prefix is rejected outright: UTS #46 treats it as an error and x/net/idna turns it into an empty label instead.
func (u *URL) checkPunycode() error {
	if !u.u.IsSpecialScheme() || u.u.IsIPv4() || u.u.IsIPv6() {
		return nil
	}
	host := u.u.Hostname()
	if !strings.Contains(host, "xn--") {
		return nil
	}
	for label := range strings.SplitSeq(host, ".") {
		if label == "xn--" {
			return errInvalidPunycode
		}
	}
	if _, err := punycodeProfile.ToASCII(host); err != nil {
		return errInvalidPunycode
	}
	return nil
}

// keepOpaquePathSpace restores the space rust-url keeps where the module wrote "%20" at the end of an opaque path. Only the last path code point can be such a space, since the opaque path ends at the first '?' or '#' and nothing before it (the scheme) can contain either; input is cleaned as the basic URL parser cleans it first (leading and trailing C0 controls and spaces, then ASCII tabs and newlines).
func (u *URL) keepOpaquePathSpace(input string) {
	if !u.CannotBeABase() {
		return
	}
	cleaned := strings.TrimFunc(input, func(r rune) bool { return r <= ' ' })
	cleaned = strings.NewReplacer("\t", "", "\n", "", "\r", "").Replace(cleaned)
	end := strings.IndexAny(cleaned, "?#")
	path := u.u.Pathname()
	if end <= 0 || cleaned[end-1] != ' ' || !strings.HasSuffix(path, "%20") {
		return
	}
	u.opaquePath = strings.TrimSuffix(path, "%20") + " "
	u.spaceBeforeQuery = true
}

// stripOpaquePathSpaces is rust-url's strip_trailing_spaces_from_opaque_path for the restored space; the module's own path never ends with a space.
func (u *URL) stripOpaquePathSpaces() {
	if !u.spaceBeforeQuery {
		return
	}
	if _, ok := u.Query(); ok {
		return
	}
	if _, ok := u.Fragment(); ok {
		return
	}
	u.opaquePath = strings.TrimRight(u.opaquePath, " ")
}

// Scheme is the lower-case scheme without the trailing colon, like Url::scheme.
func (u *URL) Scheme() string {
	return u.u.Scheme()
}

// Host is the serialized host like Url::host_str: a domain in its ASCII (punycode) form, an IPv4 address in dotted decimal, an IPv6 address with its brackets ("[::1]"), or an opaque host as written. rust-url keeps no empty host (file:///p, foo:///p and foo:// have none), so an empty WHATWG host is reported as absent.
func (u *URL) Host() (string, bool) {
	host := u.u.Hostname()
	return host, host != ""
}

// Port is the explicit port when it is not the scheme's default, like Url::port; a default port written out ("https://h:443/") is dropped by the parser.
func (u *URL) Port() (uint16, bool) {
	if u.u.Port() == "" {
		return 0, false
	}
	return u.u.DecodedPort(), true
}

// PortOrKnownDefault is the explicit port, else the default port of http, https, ws, wss and ftp, like Url::port_or_known_default.
func (u *URL) PortOrKnownDefault() (uint16, bool) {
	if port, ok := u.Port(); ok {
		return port, true
	}
	return knownDefaultPort(u.Scheme())
}

// Username is the percent-encoded username, empty when there is none, like Url::username.
func (u *URL) Username() string {
	return u.u.Username()
}

// Password is the percent-encoded password, like Url::password. The WHATWG serializer drops an empty password together with its colon, so rust-url never reports Some(""); present is false exactly when the password is empty.
func (u *URL) Password() (string, bool) {
	password := u.u.Password()
	return password, password != ""
}

// Path is the serialized path, like Url::path: "/" for a special URL with an empty path, the opaque path itself when CannotBeABase.
func (u *URL) Path() string {
	if u.spaceBeforeQuery {
		return u.opaquePath
	}
	return u.u.Pathname()
}

// Query is the serialized query without the "?", like Url::query; present is true for "https://h/?" with an empty query.
func (u *URL) Query() (string, bool) {
	// No component before the query can hold a literal '?': the userinfo and path percent-encode sets encode it, hosts forbid it and an opaque path ends at it (URL Standard 4.4, 4.3), so the first '?' outside the fragment starts the query.
	withoutFragment := u.u.Href(true)
	index := strings.IndexByte(withoutFragment, '?')
	if index < 0 {
		return "", false
	}
	return withoutFragment[index+1:], true
}

// QueryValues 使用现有 WHATWG 表单解码器返回指定键的全部值，保留重复项和顺序，非法 UTF-8 按原 url::query_pairs 有损解码。
func (u *URL) QueryValues(name string) []string {
	// SearchParams 在首次访问时初始化关联对象；在克隆上读取，不能让查询操作改动共享 URL。
	return u.u.Clone().SearchParams().GetAll(name)
}

// Fragment is the serialized fragment without the "#", like Url::fragment; present is true for "https://h/#" with an empty fragment.
func (u *URL) Fragment() (string, bool) {
	// Href(true) differs from Href(false) exactly when the fragment is non-null: the serializer appends '#' and the fragment only then (URL Standard 4.5, URL serializer step 6).
	if u.u.Href(false) == u.u.Href(true) {
		return "", false
	}
	return u.u.Fragment(), true
}

// CannotBeABase reports an opaque path (mailto:x, data:..., foo:bar), like Url::cannot_be_a_base, which is true exactly when the serialization after "scheme:" does not start with '/'.
func (u *URL) CannotBeABase() bool {
	return u.u.OpaquePath()
}

// String is the URL serializer's output, like Url's Display and Url::as_str.
func (u *URL) String() string {
	href := u.u.String()
	if !u.spaceBeforeQuery {
		return href
	}
	// An opaque-path URL serializes as scheme ":" path, then the query and fragment (URL Standard 4.5); only the path differs.
	prefix := u.Scheme() + ":"
	return prefix + u.opaquePath + href[len(prefix)+len(u.u.Pathname()):]
}

// canHaveCredentials is the "cannot have a username/password/port" test of URL Standard 4.2, as rust-url's set_username and set_password apply it: no host, an empty host, or the file scheme.
func (u *URL) canHaveCredentials() bool {
	_, hasHost := u.Host()
	return hasHost && u.Scheme() != "file"
}

// SetUsername replaces the username, percent-encoding it with the userinfo set, like Url::set_username; an empty username removes it. It returns false and changes nothing when the URL cannot carry credentials, where Rust returns Err(()).
func (u *URL) SetUsername(username string) bool {
	if !u.canHaveCredentials() {
		return false
	}
	u.u.SetUsername(username)
	return true
}

// SetPassword replaces the password like Url::set_password; the empty string removes it, as both None and Some("") do in Rust. It returns false and changes nothing when the URL cannot carry credentials, where Rust returns Err(()).
func (u *URL) SetPassword(password string) bool {
	if !u.canHaveCredentials() {
		return false
	}
	u.u.SetPassword(password)
	return true
}

// SetQuery sets the query like Url::set_query: present false removes it (None), present true parses value as the query (Some(value)), so a leading '?' in value is kept as part of the query. Removing the query of a URL with an opaque path and no fragment strips the path's trailing spaces, as both rust-url and the URL Standard do.
func (u *URL) SetQuery(value string, present bool) {
	if !present {
		u.u.SetSearch("")
		u.stripOpaquePathSpaces()
		return
	}
	// The WHATWG search setter drops one leading '?' and treats "" as removal; prefixing '?' turns it into "parse value in the query state", which is what set_query(Some(value)) does.
	u.u.SetSearch("?" + value)
}

// SetFragment sets the fragment like Url::set_fragment: present false removes it (None), present true parses value as the fragment (Some(value)), so a leading '#' in value is kept. Removing the fragment of a URL with an opaque path and no query strips the path's trailing spaces.
func (u *URL) SetFragment(value string, present bool) {
	if !present {
		u.u.SetHash("")
		u.stripOpaquePathSpaces()
		return
	}
	u.u.SetHash("#" + value)
}
