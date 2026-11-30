package prefs

import (
	"bytes"
	"errors"
	"io"
	"strings"

	"github.com/go-json-experiment/json/jsontext"

	"msime/core/base/sjson"
	"msime/core/base/text"
	"msime/core/base/weburl"
)

// The cloud candidate provider section and its validation, from crates/engine-runtime/src/codec/cloud_candidates/provider.rs (client-core re-exports it as cloud::candidates). The request builder, response parsing, cache, identity and recipient stay with the codec in the engine.

// sectionsServiceCloudRequestTimeoutMS is cloud_candidates::REQUEST_TIMEOUT_MS (crates/engine-runtime/src/codec/cloud_candidates.rs:23), the default timeout_ms.
const sectionsServiceCloudRequestTimeoutMS = 2000

// ---- enums ----

// CloudCandidateSource is the cloud candidate service (provider.rs:14-20).
type CloudCandidateSource uint8

const (
	CloudCandidateSourceGoogle CloudCandidateSource = iota
	CloudCandidateSourceCustom
)

var sectionsServiceCloudSourceCodec = enumsCodec{rust: "CloudCandidateSource", names: []string{"google", "custom"}}

func (s CloudCandidateSource) String() string { return sectionsServiceCloudSourceCodec.name(uint8(s)) }

func (s CloudCandidateSource) MarshalText() ([]byte, error) {
	return sectionsServiceCloudSourceCodec.marshalText(uint8(s))
}

func (s *CloudCandidateSource) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&sectionsServiceCloudSourceCodec, data, s)
}

// CloudHTTPMethod is the custom service's HTTP method (provider.rs:22-28), written in upper case.
type CloudHTTPMethod uint8

const (
	CloudHTTPMethodGet CloudHTTPMethod = iota
	CloudHTTPMethodPost
)

var sectionsServiceCloudMethodCodec = enumsCodec{rust: "CloudHttpMethod", names: []string{"GET", "POST"}}

func (m CloudHTTPMethod) String() string { return sectionsServiceCloudMethodCodec.name(uint8(m)) }

func (m CloudHTTPMethod) MarshalText() ([]byte, error) {
	return sectionsServiceCloudMethodCodec.marshalText(uint8(m))
}

func (m *CloudHTTPMethod) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&sectionsServiceCloudMethodCodec, data, m)
}

// CloudResponseFormat is how the custom service's reply is read (provider.rs:30-37).
type CloudResponseFormat uint8

const (
	CloudResponseFormatCandidates CloudResponseFormat = iota
	CloudResponseFormatGoogle
	CloudResponseFormatJSONPath
)

var sectionsServiceCloudFormatCodec = enumsCodec{rust: "CloudResponseFormat", names: []string{"candidates", "google", "json_path"}}

func (f CloudResponseFormat) String() string { return sectionsServiceCloudFormatCodec.name(uint8(f)) }

func (f CloudResponseFormat) MarshalText() ([]byte, error) {
	return sectionsServiceCloudFormatCodec.marshalText(uint8(f))
}

func (f *CloudResponseFormat) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&sectionsServiceCloudFormatCodec, data, f)
}

// ---- CloudCandidatePreferences ----

// CloudCandidatePreferences is cloud_candidate_provider (provider.rs:39-67), #[serde(default)]: the device's cloud candidate source and the custom service's HTTP configuration. Not exported with the settings document or synced to the account.
type CloudCandidatePreferences struct {
	Source CloudCandidateSource `json:"source"`
	// Endpoint is the custom service's URL; {query} stands for the composition.
	Endpoint string          `json:"endpoint"`
	Method   CloudHTTPMethod `json:"method"`
	// HeadersJSON is a JSON object of header names to string values.
	HeadersJSON string `json:"headers_json"`
	// BodyTemplate is the JSON object a POST sends, with {query} in a string value.
	BodyTemplate   string              `json:"body_template"`
	ResponseFormat CloudResponseFormat `json:"response_format"`
	// ResponsePath is the dotted path of the candidates in a json_path reply.
	ResponsePath string `json:"response_path"`
	TimeoutMS    uint64 `json:"timeout_ms"`
	CacheEnabled bool   `json:"cache_enabled"`
}

// DefaultCloudCandidatePreferences is CloudCandidatePreferences::default: Google, GET, no headers, a {"query":"{query}"} body, the candidates format at data.0, a two second timeout and the cache on.
func DefaultCloudCandidatePreferences() CloudCandidatePreferences {
	return CloudCandidatePreferences{
		HeadersJSON:  "{}",
		BodyTemplate: `{"query":"{query}"}`,
		ResponsePath: "data.0",
		TimeoutMS:    sectionsServiceCloudRequestTimeoutMS,
		CacheEnabled: true,
	}
}

// UnmarshalJSON starts from the default, as #[serde(default)] does.
func (p *CloudCandidatePreferences) UnmarshalJSON(data []byte) error {
	type plain CloudCandidatePreferences
	v := plain(DefaultCloudCandidatePreferences())
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = CloudCandidatePreferences(v)
	return nil
}

// Validate is CloudCandidatePreferences::validate (provider.rs:70-115): a timeout of 100 to 10000 ms, at most 4096 bytes of headers JSON holding at most 16 valid headers of at most 4096 bytes together, a valid response path, a body template and an endpoint within 4096 and 2048 bytes; for Google nothing else. A custom service has no {query} in its host, a valid endpoint once {query} is filled in, a JSON object body for POST, and {query} in the endpoint or in a string of the body.
func (p CloudCandidatePreferences) Validate() bool {
	if p.TimeoutMS < 100 || p.TimeoutMS > 10_000 || len(p.HeadersJSON) > 4096 {
		return false
	}
	var headers map[string]string
	if err := sectionsServiceCloudDecode(p.HeadersJSON, &headers); err != nil {
		return false
	}
	if len(headers) > 16 || sectionsServiceCloudHeaderBytes(headers) > 4096 || !sectionsServiceCloudValidHeaders(headers) {
		return false
	}
	if !sectionsServiceCloudValidPath(p.ResponsePath) || len(p.BodyTemplate) > 4096 || len(p.Endpoint) > 2048 {
		return false
	}
	if p.Source == CloudCandidateSourceGoogle {
		return true
	}
	if _, rest, ok := strings.Cut(p.Endpoint, "://"); ok {
		host := rest
		if end := strings.IndexAny(rest, "/?"); end >= 0 {
			host = rest[:end]
		}
		if strings.Contains(host, "{query}") {
			return false
		}
	}
	if !CloudCandidateValidEndpoint(strings.ReplaceAll(p.Endpoint, "{query}", "query")) {
		return false
	}
	bodyHasQuery := false
	if p.Method == CloudHTTPMethodPost {
		var body any
		if err := sectionsServiceCloudDecode(p.BodyTemplate, &body); err != nil {
			return false
		}
		if _, ok := body.(map[string]any); !ok {
			return false
		}
		bodyHasQuery = sectionsServiceCloudContainsQuery(body)
	}
	return strings.Contains(p.Endpoint, "{query}") || bodyHasQuery
}

// sectionsServiceCloudContainsQuery is contains_query (provider.rs:117-124): {query} in a string anywhere in the value.
func sectionsServiceCloudContainsQuery(value any) bool {
	switch value := value.(type) {
	case string:
		return strings.Contains(value, "{query}")
	case []any:
		for _, element := range value {
			if sectionsServiceCloudContainsQuery(element) {
				return true
			}
		}
	case map[string]any:
		for _, member := range value {
			if sectionsServiceCloudContainsQuery(member) {
				return true
			}
		}
	}
	return false
}

// CloudCandidateValidEndpoint is cloud_candidates::provider::valid_endpoint (provider.rs:158-190): public services only over https, local http (localhost, 127.0.0.1, [::1], written so in the authority) for the user's own service, and nothing URL parsers may read differently (backslashes, spaces). At most 2048 bytes without control characters, with ValidEndpointShape.
func CloudCandidateValidEndpoint(endpoint string) bool {
	if endpoint == "" || !text.IsBoundedText(endpoint, 2048) || strings.ContainsAny(endpoint, `\ `) {
		return false
	}
	url, err := weburl.Parse(endpoint)
	if err != nil || !ValidEndpointShape(endpoint, url, url.Scheme()) {
		return false
	}
	switch url.Scheme() {
	case "https":
		return strings.HasPrefix(endpoint, "https://")
	case "http":
		host, ok := url.Host()
		if !ok || (host != "localhost" && host != "127.0.0.1" && host != "[::1]") {
			return false
		}
		rest, ok := strings.CutPrefix(endpoint, "http://")
		if !ok {
			return false
		}
		authority := rest
		if end := strings.IndexAny(rest, "/?"); end >= 0 {
			authority = rest[:end]
		}
		for _, local := range []string{"localhost", "127.0.0.1", "[::1]"} {
			if after, ok := strings.CutPrefix(authority, local); ok && (after == "" || after[0] == ':') {
				return true
			}
		}
	}
	return false
}

func sectionsServiceCloudHeaderBytes(headers map[string]string) int {
	total := 0
	for name, value := range headers {
		total += len(name) + len(value)
	}
	return total
}

// sectionsServiceCloudForbiddenHeaders are the header names valid_headers refuses (provider.rs:202-212), compared ASCII case-insensitively.
var sectionsServiceCloudForbiddenHeaders = []string{"host", "cookie", "cookie2", "content-length", "connection", "transfer-encoding", "proxy-authorization", "proxy-connection", "accept-encoding"}

// sectionsServiceCloudValidHeaders is valid_headers (provider.rs:192-222): at most 18 headers of at most 4352 bytes together, each name 1 to 128 HTTP token bytes, not a forbidden header and unique ASCII case-insensitively, each value ASCII of at most 4096 bytes without control characters.
func sectionsServiceCloudValidHeaders(headers map[string]string) bool {
	if len(headers) > 18 || sectionsServiceCloudHeaderBytes(headers) > 4352 {
		return false
	}
	for name, value := range headers {
		if name == "" || len(name) > 128 {
			return false
		}
		for i := 0; i < len(name); i++ {
			if !sectionsServiceCloudTokenByte(name[i]) {
				return false
			}
		}
		lower := sectionsInputASCIILower(name)
		if sectionsInputContains(sectionsServiceCloudForbiddenHeaders, lower) {
			return false
		}
		if !sectionsServiceIsASCII(value) || !text.IsBoundedText(value, 4096) {
			return false
		}
		same := 0
		for other := range headers {
			if sectionsInputASCIILower(other) == lower {
				same++
			}
		}
		if same != 1 {
			return false
		}
	}
	return true
}

// sectionsServiceCloudTokenByte is byte.is_ascii_alphanumeric() || b"!#$%&'*+-.^_`|~".contains(&byte), the HTTP token characters.
func sectionsServiceCloudTokenByte(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || strings.IndexByte("!#$%&'*+-.^_`|~", b) >= 0
}

func sectionsServiceIsASCII(value string) bool {
	for i := 0; i < len(value); i++ {
		if value[i] >= 0x80 {
			return false
		}
	}
	return true
}

// sectionsServiceCloudValidPath is valid_path (provider.rs:224-235): 1 to 128 bytes, at most 16 dot-separated segments, each a non-empty run of ASCII letters, digits, _ and -.
func sectionsServiceCloudValidPath(path string) bool {
	if path == "" || len(path) > 128 {
		return false
	}
	segments := strings.Split(path, ".")
	if len(segments) > 16 {
		return false
	}
	for _, segment := range segments {
		if segment == "" || !text.IsASCIIIdentifier(segment) {
			return false
		}
	}
	return true
}

// ---- reading the headers and body JSON ----

var errSectionsServiceCloudTrailing = errors.New("trailing characters")

// sectionsServiceCloudDecode reads data into v as serde_json::from_str does for the BTreeMap<String, String> of the headers and the Value of the body. serde_json keeps the last of duplicate keys there while sjson rejects every duplicate, so a first pass with jsontext (duplicates allowed, invalid UTF-8 refused, nothing after the value) keeps the last member of each name, and sjson then reads the result with serde_json's rules for types, numbers and depth. Nothing read here is written, digested or compared.
func sectionsServiceCloudDecode(data string, v any) error {
	decoder := jsontext.NewDecoder(strings.NewReader(data), jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(false))
	tree, err := sectionsServiceCloudLastWins(decoder)
	if err != nil {
		return err
	}
	if _, err := decoder.ReadToken(); err != io.EOF {
		return errSectionsServiceCloudTrailing
	}
	var out bytes.Buffer
	encoder := jsontext.NewEncoder(&out)
	if err := sectionsServiceCloudWrite(encoder, tree); err != nil {
		return err
	}
	return sjson.Unmarshal(out.Bytes(), v)
}

type sectionsServiceCloudMember struct {
	name  string
	value any
}

// sectionsServiceCloudLastWins reads one value: an object as its members in first-appearance order with the last value of each name, an array as its elements, anything else as its raw text.
func sectionsServiceCloudLastWins(decoder *jsontext.Decoder) (any, error) {
	switch decoder.PeekKind() {
	case '{':
		if _, err := decoder.ReadToken(); err != nil {
			return nil, err
		}
		var members []sectionsServiceCloudMember
		index := make(map[string]int)
		for decoder.PeekKind() != '}' {
			token, err := decoder.ReadToken()
			if err != nil {
				return nil, err
			}
			// The token is valid only until the next decoder call.
			name := token.String()
			value, err := sectionsServiceCloudLastWins(decoder)
			if err != nil {
				return nil, err
			}
			if at, seen := index[name]; seen {
				members[at].value = value
				continue
			}
			index[name] = len(members)
			members = append(members, sectionsServiceCloudMember{name, value})
		}
		if _, err := decoder.ReadToken(); err != nil {
			return nil, err
		}
		return members, nil
	case '[':
		if _, err := decoder.ReadToken(); err != nil {
			return nil, err
		}
		elements := []any{}
		for decoder.PeekKind() != ']' {
			element, err := sectionsServiceCloudLastWins(decoder)
			if err != nil {
				return nil, err
			}
			elements = append(elements, element)
		}
		if _, err := decoder.ReadToken(); err != nil {
			return nil, err
		}
		return elements, nil
	default:
		raw, err := decoder.ReadValue()
		if err != nil {
			return nil, err
		}
		return raw.Clone(), nil
	}
}

func sectionsServiceCloudWrite(encoder *jsontext.Encoder, tree any) error {
	switch tree := tree.(type) {
	case []sectionsServiceCloudMember:
		if err := encoder.WriteToken(jsontext.BeginObject); err != nil {
			return err
		}
		for _, member := range tree {
			if err := encoder.WriteToken(jsontext.String(member.name)); err != nil {
				return err
			}
			if err := sectionsServiceCloudWrite(encoder, member.value); err != nil {
				return err
			}
		}
		return encoder.WriteToken(jsontext.EndObject)
	case []any:
		if err := encoder.WriteToken(jsontext.BeginArray); err != nil {
			return err
		}
		for _, element := range tree {
			if err := sectionsServiceCloudWrite(encoder, element); err != nil {
				return err
			}
		}
		return encoder.WriteToken(jsontext.EndArray)
	default:
		return encoder.WriteValue(tree.(jsontext.Value))
	}
}
