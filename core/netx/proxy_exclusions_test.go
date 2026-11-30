package netx

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"os"
	"strings"
	"testing"

	"msime/core/base/sjson"
)

func TestProxyExclusionsAgainstAllOriginalRustMatcherVectors(t *testing.T) {
	data, err := os.ReadFile("testdata/system-proxy.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		FormatVersion int    `json:"format_version"`
		RecorderHash  string `json:"recorder_source_sha256"`
		Cases         []struct {
			ID      string  `json:"id"`
			NoProxy string  `json:"no_proxy"`
			Target  string  `json:"target"`
			Proxy   *string `json:"proxy"`
		} `json:"cases"`
	}
	if err := sjson.Unmarshal(data, &fixture); err != nil || fixture.FormatVersion != 1 || len(fixture.Cases) != 410 {
		t.Fatalf("invalid original matcher fixture: %v", err)
	}
	recorder, err := os.ReadFile("../../tools/netx-golden/proxy_matcher.rs")
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(recorder)
	if hex.EncodeToString(hash[:]) != fixture.RecorderHash {
		t.Fatal("recorder source differs from the actual Rust fixture")
	}
	count := 0
	for _, row := range fixture.Cases {
		if !strings.HasPrefix(row.ID, "no-proxy-") {
			continue
		}
		count++
		target, err := url.Parse(row.Target)
		if err != nil {
			t.Fatal(err)
		}
		if got := parseProxyExclusions(row.NoProxy).contains(target.Hostname()); got != (row.Proxy == nil) {
			t.Errorf("%s: excluded=%v, Rust proxy=%v", row.ID, got, row.Proxy)
		}
	}
	if count != 170 {
		t.Fatalf("replayed %d exclusion cases, want all 170", count)
	}
}

func TestProxyExclusionsDoNotExpandASCIIOrIPMatching(t *testing.T) {
	for _, row := range []struct {
		exclusion, host string
		want            bool
	}{
		{"K.example", "k.example", false},
		{"PUBLIC.SYNTHETIC", "sub.public.synthetic", true},
		{"192.0.2.0/24", "::ffff:192.0.2.1", false},
		{"::ffff:192.0.2.0/120", "::ffff:192.0.2.1", true},
		{"[2001:db8::1]", "2001:db8::1", false},
		{"2001:db8::1", "[2001:db8::1]", true},
	} {
		if got := parseProxyExclusions(row.exclusion).contains(row.host); got != row.want {
			t.Errorf("%q %q = %v", row.exclusion, row.host, got)
		}
	}
}
