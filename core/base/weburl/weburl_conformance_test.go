package weburl

import (
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"msime/core/base/sjson"
)

const (
	weburlFileDriveLetter   = "file URL whose path starts with a Windows drive letter: rust-url 2.5.8 drops the host (file://host/C:/ becomes file:///C:/), the URL Standard keeps it (4.4 file state, file slash state and file host state; the host-dropping step left the spec before this urltestdata.json revision)"
	weburlFileEmptySegments = "file URL path with leading empty segments: rust-url 2.5.8 collapses them (file:////foo becomes file:///foo, path /foo), the URL Standard keeps them (4.4 file host state and path state; 4.1 shorten a URL's path)"
)

var weburlKnownDifferences = map[string]string{
	`</> against <file://h/C:/a/b>`:                weburlFileDriveLetter,
	`<file:\\\\//>`:                                weburlFileEmptySegments,
	`<file:\\\\\\\\>`:                              weburlFileEmptySegments,
	`<file:\\\\\\\\?fox>`:                          weburlFileEmptySegments,
	`<file:\\\\\\\\#guppy>`:                        weburlFileEmptySegments,
	`<file://spider///>`:                           weburlFileEmptySegments,
	`<file:\\\\localhost//>`:                       weburlFileEmptySegments,
	`<file://\\/localhost//cat>`:                   weburlFileEmptySegments,
	`<file://localhost//a//../..//>`:               weburlFileEmptySegments,
	`</////mouse> against <file:///elephant>`:      weburlFileEmptySegments,
	`<\\/localhost//pig> against <file://lion/>`:   weburlFileEmptySegments,
	`<//localhost//pig> against <file://lion/>`:    weburlFileEmptySegments,
	`</..//localhost//pig> against <file://lion/>`: weburlFileEmptySegments,
	`<C|> against <file://host/dir/file>`:          weburlFileDriveLetter,
	`<C|> against <file://host/D:/dir1/dir2/file>`: weburlFileDriveLetter,
	`<C|#> against <file://host/dir/file>`:         weburlFileDriveLetter,
	`<C|?> against <file://host/dir/file>`:         weburlFileDriveLetter,
	`<C|/> against <file://host/dir/file>`:         weburlFileDriveLetter,
	`<C|\n/> against <file://host/dir/file>`:       weburlFileDriveLetter,
	`<C|\\> against <file://host/dir/file>`:        weburlFileDriveLetter,
	`</c:/foo/bar> against <file://host/path>`:     weburlFileDriveLetter,
	`<file://example.net/C:/>`:                     weburlFileDriveLetter,
	`<file://1.2.3.4/C:/>`:                         weburlFileDriveLetter,
	`<file://[1::8]/C:/>`:                          weburlFileDriveLetter,
	`<C|/> against <file://host/>`:                 weburlFileDriveLetter,
	`</C:/> against <file://host/>`:                weburlFileDriveLetter,
	`<file:C:/> against <file://host/>`:            weburlFileDriveLetter,
	`<file:/C:/> against <file://host/>`:           weburlFileDriveLetter,
	`<file://localhost//a//../..//foo>`:            weburlFileEmptySegments,
	`<file://localhost////foo>`:                    weburlFileEmptySegments,
	`<file:////foo>`:                               weburlFileEmptySegments,
	`<file:////one/two> against <file:///>`:        weburlFileEmptySegments,
	`<////one/two> against <file:///>`:             weburlFileEmptySegments,
	`<file:///.//> against <file:////>`:            weburlFileEmptySegments,
	`<file:.//p>`:                                  weburlFileEmptySegments,
	`<file:/.//p>`:                                 weburlFileEmptySegments,
}

// weburlRustEscapeDefault is Rust's str::escape_default, which wpt.rs uses to name cases.
func weburlRustEscapeDefault(value string) string {
	var out strings.Builder
	for _, r := range value {
		switch {
		case r == '\t':
			out.WriteString(`\t`)
		case r == '\r':
			out.WriteString(`\r`)
		case r == '\n':
			out.WriteString(`\n`)
		case r == '\\' || r == '\'' || r == '"':
			out.WriteByte('\\')
			out.WriteRune(r)
		case r >= 0x20 && r <= 0x7e:
			out.WriteRune(r)
		default:
			fmt.Fprintf(&out, `\u{%x}`, r)
		}
	}
	return out.String()
}

func weburlReadTestdata(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// weburlRustExpectedFailures reads the case names rust-url 2.5.8 expects to fail.
func weburlRustExpectedFailures(t *testing.T) map[string]bool {
	t.Helper()
	failures := map[string]bool{}
	for line := range strings.SplitSeq(string(weburlReadTestdata(t, "expected_failures.txt")), "\n") {
		if line != "" {
			failures[line] = true
		}
	}
	return failures
}

// weburlGetters are the URL API getters urltestdata.json and setters_tests.json check, computed from this package's rust-url shaped accessors the way rust-url's quirks module computes them.
func weburlGetters(u *URL) map[string]string {
	hostname, _ := u.Host()
	port := ""
	if value, ok := u.Port(); ok {
		port = strconv.FormatUint(uint64(value), 10)
	}
	host := hostname
	if port != "" {
		host += ":" + port
	}
	password, _ := u.Password()
	search := ""
	if query, ok := u.Query(); ok && query != "" {
		search = "?" + query
	}
	hash := ""
	if fragment, ok := u.Fragment(); ok && fragment != "" {
		hash = "#" + fragment
	}
	return map[string]string{
		"href":     u.String(),
		"protocol": u.Scheme() + ":",
		"username": u.Username(),
		"password": password,
		"host":     host,
		"hostname": hostname,
		"port":     port,
		"pathname": u.Path(),
		"search":   search,
		"hash":     hash,
	}
}

func weburlCompareGetters(u *URL, expected map[string]any) error {
	got := weburlGetters(u)
	keys := make([]string, 0, len(got))
	for key := range got {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		want, ok := expected[key].(string)
		if !ok {
			continue
		}
		if got[key] != want {
			return fmt.Errorf("%s: got %q, want %q", key, got[key], want)
		}
	}
	return nil
}

// weburlParseWithBase parses input against base as wpt.rs does with Url::options().base_url(base).parse(input).
func weburlParseWithBase(input string, base *string) (*URL, error) {
	if base == nil {
		return Parse(input)
	}
	parsedBase, err := Parse(*base)
	if err != nil {
		return nil, fmt.Errorf("errored while parsing base: %w", err)
	}
	parsed, err := parsedBase.u.Parse(input)
	if err != nil {
		return nil, err
	}
	return wrap(parsed)
}

func weburlRunURLTest(entry map[string]any) error {
	input, _ := entry["input"].(string)
	var base *string
	if value, ok := entry["base"].(string); ok {
		base = &value
	}
	parsed, err := weburlParseWithBase(input, base)
	if failure, _ := entry["failure"].(bool); failure {
		if err == nil {
			return fmt.Errorf("expected failure, but parsed successfully as %q", parsed.String())
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("errored while parsing input: %v", err)
	}
	return weburlCompareGetters(parsed, entry)
}

// weburlApplySetter mirrors rust-url's quirks setters for the four components the msime callers set.
func weburlApplySetter(u *URL, kind, value string) {
	switch kind {
	case "username":
		u.SetUsername(value)
	case "password":
		u.SetPassword(value)
	case "search":
		if value == "" {
			u.SetQuery("", false)
		} else {
			u.SetQuery(strings.TrimPrefix(value, "?"), true)
		}
	case "hash":
		if value == "" {
			u.SetFragment("", false)
		} else {
			u.SetFragment(strings.TrimPrefix(value, "#"), true)
		}
	}
}

type weburlOutcome struct {
	name string
	err  error
}

func weburlCollectOutcomes(t *testing.T) []weburlOutcome {
	t.Helper()
	var outcomes []weburlOutcome

	var urlTests []any
	if err := sjson.Unmarshal(weburlReadTestdata(t, "urltestdata.json"), &urlTests); err != nil {
		t.Fatal(err)
	}
	for _, value := range urlTests {
		entry, ok := value.(map[string]any)
		if !ok {
			continue
		}
		input, _ := entry["input"].(string)
		name := "<" + weburlRustEscapeDefault(input) + ">"
		if base, ok := entry["base"].(string); ok {
			name += " against <" + weburlRustEscapeDefault(base) + ">"
		}
		outcomes = append(outcomes, weburlOutcome{name: name, err: weburlRunURLTest(entry)})
	}

	var setterTests map[string]any
	if err := sjson.Unmarshal(weburlReadTestdata(t, "setters_tests.json"), &setterTests); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"username", "password", "search", "hash"} {
		cases, ok := setterTests[kind].([]any)
		if !ok {
			t.Fatalf("setters_tests.json has no %s cases", kind)
		}
		for _, value := range cases {
			entry := value.(map[string]any)
			href, _ := entry["href"].(string)
			newValue, _ := entry["new_value"].(string)
			expected, _ := entry["expected"].(map[string]any)
			name := fmt.Sprintf("<%s> set %s to <%s>", weburlRustEscapeDefault(href), kind, weburlRustEscapeDefault(newValue))
			parsed, err := Parse(href)
			if err == nil {
				weburlApplySetter(parsed, kind, newValue)
				err = weburlCompareGetters(parsed, expected)
			}
			outcomes = append(outcomes, weburlOutcome{name: name, err: err})
		}
	}
	return outcomes
}

func TestWeburlConformance(t *testing.T) {
	rustFailures := weburlRustExpectedFailures(t)
	outcomes := weburlCollectOutcomes(t)
	if len(outcomes) < 800 {
		t.Fatalf("only %d cases read from testdata", len(outcomes))
	}
	seen := map[string]bool{}
	for _, outcome := range outcomes {
		seen[outcome.name] = true
		_, listed := weburlKnownDifferences[outcome.name]
		switch {
		case rustFailures[outcome.name] && !listed:
			t.Errorf("%s: rust-url fails this case; record how it behaves here (error: %v) in weburlKnownDifferences", outcome.name, outcome.err)
		case !rustFailures[outcome.name] && outcome.err != nil && !listed:
			t.Errorf("%s: rust-url passes, this package does not: %v", outcome.name, outcome.err)
		case !rustFailures[outcome.name] && outcome.err == nil && listed:
			t.Errorf("%s: listed as a difference but now agrees with rust-url; remove it", outcome.name)
		case rustFailures[outcome.name] && listed && outcome.err != nil:
			t.Errorf("%s: recorded as following the spec where rust-url does not, but fails here: %v", outcome.name, outcome.err)
		}
	}
	for name := range weburlKnownDifferences {
		if !seen[name] && !rustFailures[name] {
			t.Errorf("%s: listed in weburlKnownDifferences but no such case ran", name)
		}
	}
}

func weburlHex(value string) string {
	return hex.EncodeToString([]byte(value))
}

func weburlHexOption(value string, present bool) string {
	if !present {
		return "-"
	}
	return "+" + weburlHex(value)
}

func weburlPortOption(value uint16, present bool) string {
	if !present {
		return "None"
	}
	return fmt.Sprintf("Some(%d)", value)
}

// weburlProbeResult formats this package's view of input (against base when it is not nil) as testdata/rust-url-probe/main.rs.txt formats rust-url's.
func weburlProbeResult(input string, base *string) string {
	u, err := weburlParseWithBase(input, base)
	if err != nil {
		return "ERR"
	}
	redacted, err := weburlParseWithBase(input, base)
	if err != nil {
		return "ERR"
	}
	redacted.SetUsername("")
	redacted.SetPassword("")
	redacted.SetQuery("", false)
	redacted.SetFragment("", false)
	host, hasHost := u.Host()
	port, hasPort := u.Port()
	known, hasKnown := u.PortOrKnownDefault()
	password, hasPassword := u.Password()
	query, hasQuery := u.Query()
	fragment, hasFragment := u.Fragment()
	return strings.Join([]string{
		weburlHex(u.String()),
		u.Scheme(),
		weburlHexOption(host, hasHost),
		weburlPortOption(port, hasPort),
		weburlPortOption(known, hasKnown),
		weburlHex(u.Username()),
		weburlHexOption(password, hasPassword),
		weburlHex(u.Path()),
		weburlHexOption(query, hasQuery),
		weburlHexOption(fragment, hasFragment),
		strconv.FormatBool(u.CannotBeABase()),
		weburlHex(redacted.String()),
	}, "|")
}

// TestWeburlRustURLOutputs compares every accessor and the diagnostic redaction with what rust-url 2.5.8 printed for the same inputs (testdata/rust-url-2.5.8-outputs.tsv, made by testdata/rust-url-probe): they must agree except on weburlKnownDifferences.
func TestWeburlRustURLOutputs(t *testing.T) {
	lines := strings.Split(strings.TrimSuffix(string(weburlReadTestdata(t, "rust-url-2.5.8-outputs.tsv")), "\n"), "\n")
	if len(lines) < 1000 {
		t.Fatalf("only %d lines of rust-url output", len(lines))
	}
	differing := 0
	for _, line := range lines {
		columns := strings.Split(line, "\t")
		if len(columns) != 3 {
			t.Fatalf("malformed line %q", line)
		}
		inputBytes, err := hex.DecodeString(columns[0])
		if err != nil {
			t.Fatal(err)
		}
		input := string(inputBytes)
		var base *string
		name := "<" + weburlRustEscapeDefault(input) + ">"
		if columns[1] != "-" {
			baseBytes, err := hex.DecodeString(columns[1])
			if err != nil {
				t.Fatal(err)
			}
			value := string(baseBytes)
			base = &value
			name += " against <" + weburlRustEscapeDefault(value) + ">"
		}
		got := weburlProbeResult(input, base)
		_, listed := weburlKnownDifferences[name]
		switch {
		case got != columns[2] && !listed:
			t.Errorf("%s:\n go   %s\n rust %s", name, got, columns[2])
		case got != columns[2]:
			differing++
		case listed:
			t.Errorf("%s: listed as a difference but agrees with rust-url", name)
		}
	}
	if differing != len(weburlKnownDifferences) {
		t.Errorf("%d inputs differ as listed, %d listed", differing, len(weburlKnownDifferences))
	}
}
