package netx

import (
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"

	"msime/core/base/sjson"
)

func TestSystemProxyMatcherAgainstEveryOriginalRustVector(t *testing.T) {
	data, err := os.ReadFile("testdata/system-proxy.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []struct {
			ID            string            `json:"id"`
			Mode          string            `json:"mode"`
			All           string            `json:"all"`
			HTTP          string            `json:"http"`
			HTTPS         string            `json:"https"`
			NoProxy       string            `json:"no_proxy"`
			Target        string            `json:"target"`
			Environment   map[string]string `json:"environment"`
			ExpectedProxy *string           `json:"proxy"`
			ExpectedAuth  *string           `json:"basic_auth"`
			ExpectedHost  *string           `json:"host"`
			ExpectedPort  *uint16           `json:"port"`
		} `json:"cases"`
	}
	if err := sjson.Unmarshal(data, &fixture); err != nil || len(fixture.Cases) != 410 {
		t.Fatalf("invalid original fixture: %v", err)
	}
	for _, row := range fixture.Cases {
		snapshot := systemProxySnapshot{all: row.All, http: row.HTTP, https: row.HTTPS, noProxy: row.NoProxy}
		if row.Mode == "env" {
			snapshot = captureSystemProxy(func(key string) (string, bool) { value, ok := row.Environment[key]; return value, ok }, func() systemProxySettings { return systemProxySettings{} })
		}
		target, err := url.Parse(row.Target)
		if err != nil {
			t.Fatal(err)
		}
		got := snapshot.matcher().intercept(target)
		if row.ExpectedProxy == nil {
			if got != nil {
				t.Errorf("%s: Go proxied a Rust direct connection", row.ID)
			}
			continue
		}
		if got == nil || got.uri != *row.ExpectedProxy {
			actual := "DIRECT"
			if got != nil {
				actual = got.uri
			}
			t.Errorf("%s: Go=%q Rust=%q", row.ID, actual, *row.ExpectedProxy)
			continue
		}
		expectedAuth := ""
		if row.ExpectedAuth != nil {
			expectedAuth = *row.ExpectedAuth
		}
		if got.authorization != expectedAuth {
			t.Errorf("%s: proxy authorization differs", row.ID)
		}
		if row.ExpectedHost == nil || got.url.Hostname() != strings.Trim(*row.ExpectedHost, "[]") || got.url.User != nil {
			t.Errorf("%s: connection host or credential scope differs", row.ID)
		}
		if row.ExpectedPort != nil {
			if got.url.Port() != strconv.Itoa(int(*row.ExpectedPort)) {
				t.Errorf("%s: connection port differs", row.ID)
			}
		} else if port := got.url.Port(); port != "" {
			want := "80"
			if got.url.Scheme == "https" {
				want = "443"
			}
			if port != want {
				t.Errorf("%s: original connector default port differs", row.ID)
			}
		}
	}
}
