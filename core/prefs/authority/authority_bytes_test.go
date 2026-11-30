package authority

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"msime/core/prefs"
)

// The documents in testdata/rust-*.json are what the Rust ReportingAuthority wrote (crates/client-core/src/preferences/reporting_authority.rs:213-214), dumped from a scratch test against msime-client-core at 406cb40a: publish_from(false, "policy") on a fresh authority (disabled-unseen), publish_from(true, "policy") (enabled; the source's consent was epoch 822b35ad-76a3-4eec-89ff-335958bfb8f1 since 1794869313139), publish_from(false, "policy") (disabled-seen), publish_from(true, "policy") after an off-on cycle and then again with preferences.json broken (suspended-kept), and publish_from(true, "other") still broken (suspended-other-policy).

const (
	authorityFixtureSource = "822b35ad-76a3-4eec-89ff-335958bfb8f1"
	authorityFixtureSince  = 1794869313139
)

func authorityFixture(t *testing.T, name string) []byte {
	t.Helper()
	return authorityReadFile(t, filepath.Join("testdata", "rust-"+name+".json"))
}

// authorityFixedSource is a Source whose preferences.json exists (unless absent) and whose consent is fixed; broken makes both entry points fail as a damaged document does.
type authorityFixedSource struct {
	directory string
	enabled   bool
	consent   *prefs.UsageReportingConsent
	broken    bool
}

func (s *authorityFixedSource) Directory() string { return s.directory }

func (s *authorityFixedSource) UsageReportingConsent() (*prefs.UsageReportingConsent, error) {
	if s.broken {
		return nil, ErrInvalid
	}
	if !s.enabled {
		return nil, nil
	}
	return s.consent, nil
}

func (s *authorityFixedSource) WithUsageReportingConsent(operation func(bool, *prefs.UsageReportingConsent)) error {
	if s.broken {
		return ErrInvalid
	}
	operation(s.enabled, s.consent)
	return nil
}

func authorityFixtureConsent(t *testing.T) *prefs.UsageReportingConsent {
	t.Helper()
	epoch, err := prefs.ParseUsageReportingEpoch(authorityFixtureSource)
	if err != nil {
		t.Fatal(err)
	}
	return &prefs.UsageReportingConsent{Epoch: epoch, SinceUnixMS: authorityFixtureSince}
}

func authorityNewFixedSource(t *testing.T, root string, present bool) *authorityFixedSource {
	t.Helper()
	directory := filepath.Join(root, "source")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	if present {
		authorityWriteFile(t, filepath.Join(directory, "preferences.json"), []byte("{}"))
	}
	return &authorityFixedSource{directory: directory, enabled: true, consent: authorityFixtureConsent(t)}
}

func TestAuthorityRustDocumentsReadAndEncodeToTheSameBytes(t *testing.T) {
	for name, kind := range map[string]AuthorizationKind{
		"disabled-unseen":        AuthorizationDisabled,
		"enabled":                AuthorizationEnabled,
		"disabled-seen":          AuthorizationDisabled,
		"suspended-kept":         AuthorizationSuspended,
		"suspended-other-policy": AuthorizationSuspended,
	} {
		data := authorityFixture(t, name)
		document, err := authorityDecode(data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := document.status().Kind; got != kind {
			t.Fatalf("%s: status %d, want %d", name, got, kind)
		}
		encoded, err := authorityEncode(document)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(encoded, data) {
			t.Fatalf("%s: encoded\n%s\nwant\n%s", name, encoded, data)
		}
	}
}

func TestAuthorityPublishedBytesEqualRust(t *testing.T) {
	root := t.TempDir()
	source := authorityNewFixedSource(t, root, false)
	authority := New(filepath.Join(root, "authority"))
	path := filepath.Join(authority.Directory(), authorityDocumentName)

	status, err := authority.PublishFrom(source, false, "policy")
	authorityExpect(t, status, err, AuthorizationDisabled)
	if got, want := authorityReadFile(t, path), authorityFixture(t, "disabled-unseen"); !bytes.Equal(got, want) {
		t.Fatalf("disabled-unseen:\n%s\nwant\n%s", got, want)
	}

	authorityWriteFile(t, filepath.Join(source.directory, "preferences.json"), []byte("{}"))
	consent := authorityEnabledOf(t)(authority.PublishFrom(source, true, "policy"))
	// The published consent is new (a random epoch from now on, never before the source's start), so it is put into the Rust document in place of the one Rust drew.
	rust := string(authorityFixture(t, "enabled"))
	start := strings.Index(rust, `"consent":`)
	end := strings.Index(rust, `,"suspended"`)
	want := rust[:start] + `"consent":{"epoch":"` + consent.Epoch.String() + `","since_unix_ms":` + strconv.FormatUint(consent.SinceUnixMS, 10) + `}` + rust[end:]
	if got := authorityReadFile(t, path); string(got) != want {
		t.Fatalf("enabled:\n%s\nwant\n%s", got, want)
	}
	if consent.SinceUnixMS < authorityFixtureSince {
		t.Fatalf("consent begins at %d, before the source's %d", consent.SinceUnixMS, authorityFixtureSince)
	}

	status, err = authority.PublishFrom(source, false, "policy")
	authorityExpect(t, status, err, AuthorizationDisabled)
	if got, want := authorityReadFile(t, path), authorityFixture(t, "disabled-seen"); !bytes.Equal(got, want) {
		t.Fatalf("disabled-seen:\n%s\nwant\n%s", got, want)
	}

	source.broken = true
	status, err = authority.PublishFrom(source, true, "other")
	authorityExpect(t, status, err, AuthorizationSuspended)
	if got, want := authorityReadFile(t, path), authorityFixture(t, "suspended-other-policy"); !bytes.Equal(got, want) {
		t.Fatalf("suspended-other-policy:\n%s\nwant\n%s", got, want)
	}
}

func TestAuthorityPublishingOverRustDocumentsKeepsTheirBytes(t *testing.T) {
	root := t.TempDir()
	source := authorityNewFixedSource(t, root, true)
	authority := New(filepath.Join(root, "authority"))
	path := filepath.Join(authority.Directory(), authorityDocumentName)
	if err := os.MkdirAll(authority.Directory(), 0o700); err != nil {
		t.Fatal(err)
	}
	enabled := authorityFixture(t, "enabled")
	authorityWriteFile(t, path, enabled)

	// The same source under the same policy keeps the Rust consent and leaves the file as Rust wrote it.
	if _, err := authority.PublishFrom(source, true, "policy"); err != nil {
		t.Fatal(err)
	}
	if got := authorityReadFile(t, path); !bytes.Equal(got, enabled) {
		t.Fatalf("unchanged publication rewrote the document:\n%s", got)
	}

	// An unreadable source suspends the Rust document and changes nothing else.
	source.broken = true
	status, err := authority.PublishFrom(source, true, "policy")
	authorityExpect(t, status, err, AuthorizationSuspended)
	want := bytes.Replace(enabled, []byte(`"suspended":false`), []byte(`"suspended":true`), 1)
	if got := authorityReadFile(t, path); !bytes.Equal(got, want) {
		t.Fatalf("suspended:\n%s\nwant\n%s", got, want)
	}
}
