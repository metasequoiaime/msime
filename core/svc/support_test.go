package svc

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	"msime"
	"msime/core/wire"
)

// supportTestRequest is a call of method with params, as the dispatcher hands it.
func supportTestRequest(method, params string) *Request {
	return &Request{Ctx: context.Background(), Method: method, Params: []byte(params)}
}

// TestSupportVersionIsTheReleaseOneBeforeTheCrateOne is the_version_is_the_release_one_before_the_crate_one (support.rs:117-123).
func TestSupportVersionIsTheReleaseOneBeforeTheCrateOne(t *testing.T) {
	for _, c := range []struct{ explicit, platform, want string }{
		{" 1.2.3 \n", "0.9.0\n", "1.2.3"},
		{"", "0.9.0\n", "0.9.0"},
		{"", " \n", supportCrateVersion},
		{"", "", supportCrateVersion},
	} {
		if got := supportAppVersion(c.explicit, c.platform); got != c.want {
			t.Errorf("supportAppVersion(%q, %q) = %q, want %q", c.explicit, c.platform, got, c.want)
		}
	}
}

// TestSupportCrateVersionIsTheWorkspaceVersion keeps supportCrateVersion in step with env!("CARGO_PKG_VERSION") of msime-host-api, which takes the workspace version.
func TestSupportCrateVersionIsTheWorkspaceVersion(t *testing.T) {
	root := svcTestRepoRoot(t)
	crate, err := os.ReadFile(filepath.Join(root, "crates/host-api/Cargo.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`(?m)^version\.workspace = true$`).Match(crate) {
		t.Fatal("msime-host-api no longer takes the workspace version")
	}
	workspace, err := os.ReadFile(filepath.Join(root, "Cargo.toml"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^version = "([^"]*)"$`).FindSubmatch(workspace)
	if m == nil || string(m[1]) != supportCrateVersion {
		t.Errorf("the workspace version is %q, supportCrateVersion %q", m, supportCrateVersion)
	}
}

// TestSupportReleaseDateIsACalendarDateOrNothing is a_release_date_is_a_calendar_date_or_nothing (support.rs:125-145).
func TestSupportReleaseDateIsACalendarDateOrNothing(t *testing.T) {
	for value, want := range map[string]string{"2026-10-19": "2026-10-19", " 2026-10-19\n": "2026-10-19"} {
		if got, ok := supportReleaseDate(value); !ok || got != want {
			t.Errorf("supportReleaseDate(%q) = %q, %v", value, got, ok)
		}
	}
	for _, value := range []string{"2026-13-01", "2026-00-10", "2026-1-19", "20261019", "abcd-ef-gh", "", "2026-01-32", "2026-01-00", "２026-01-01"} {
		if got, ok := supportReleaseDate(value); ok {
			t.Errorf("supportReleaseDate(%q) = %q", value, got)
		}
	}
}

// TestSupportExplicitReleaseDateComesBeforeTheEmbeddedOne is the_explicit_release_date_comes_before_the_embedded_one (support.rs:147-164).
func TestSupportExplicitReleaseDateComesBeforeTheEmbeddedOne(t *testing.T) {
	for _, c := range []struct{ explicit, embedded, want string }{
		{"2026-11-01", "2026-10-19", "2026-11-01"},
		{"", "2026-10-19", "2026-10-19"},
		{"not a date", "2026-10-19", "2026-10-19"},
		{"", "", ""},
		{"", "2026-1-9", ""},
	} {
		got := supportAppReleaseDate(c.explicit, c.embedded)
		if (got == nil) != (c.want == "") || (got != nil && *got != c.want) {
			t.Errorf("supportAppReleaseDate(%q, %q) = %v, want %q", c.explicit, c.embedded, got, c.want)
		}
	}
}

// TestSupportVCSDateIsTheLocalDateOfTheStampedCommit shows the release date's last fallback: vcs.time, the committer time in UTC, as its date in the given zone, and nothing without a stamp or with one that does not parse.
func TestSupportVCSDateIsTheLocalDateOfTheStampedCommit(t *testing.T) {
	tokyo := time.FixedZone("+0900", 9*60*60)
	for _, c := range []struct {
		settings []debug.BuildSetting
		zone     *time.Location
		want     string
	}{
		{[]debug.BuildSetting{{Key: "vcs", Value: "git"}, {Key: "vcs.time", Value: "2026-11-16T19:16:02Z"}}, time.UTC, "2026-11-16"},
		{[]debug.BuildSetting{{Key: "vcs.time", Value: "2026-11-16T19:16:02Z"}}, tokyo, "2026-11-17"},
		{[]debug.BuildSetting{{Key: "vcs.time", Value: "2026-11-17T04:16:02+09:00"}}, time.UTC, "2026-11-16"},
		{[]debug.BuildSetting{{Key: "vcs.time", Value: "yesterday"}}, time.UTC, ""},
		{[]debug.BuildSetting{{Key: "vcs.revision", Value: "406cb40a"}}, time.UTC, ""},
		{nil, time.UTC, ""},
	} {
		if got := supportVCSDateOf(c.settings, c.zone); got != c.want {
			t.Errorf("%v in %s: %q, want %q", c.settings, c.zone, got, c.want)
		}
	}
}

// TestSupportAppInfoAnswersThePlatformVersion is app_info_answers_the_platform_version (support.rs:166-182) over the registered method: the platform's version.txt without a build version, and params refused as Rust refuses them.
func TestSupportAppInfoAnswersThePlatformVersion(t *testing.T) {
	c := wire.New(wire.Options{})
	supportRegister(c, &Deps{})
	platform := svcTestPlatform(t)
	text, err := fs.ReadFile(msime.PlatformVersions, "platforms/"+platform+"/version.txt")
	if err != nil {
		t.Fatal(err)
	}
	env, err := c.Call(context.Background(), "support.app_info", []byte("null"))
	if err != nil {
		t.Fatal(err)
	}
	var answer struct {
		OK    bool `json:"ok"`
		Value struct {
			Version     string  `json:"version"`
			ReleaseDate *string `json:"release_date"`
		} `json:"value"`
	}
	if err := json.Unmarshal(env, &answer); err != nil || !answer.OK {
		t.Fatalf("%s: %v", env, err)
	}
	if supportBuildVersion == "" && answer.Value.Version != strings.TrimSpace(string(text)) {
		t.Errorf("version %q, want %q", answer.Value.Version, strings.TrimSpace(string(text)))
	}
	if !strings.Contains(string(env), `"value":{"release_date":`) {
		t.Errorf("members out of key order: %s", env)
	}
	info := supportInfo{Version: "1.0.0"}
	for params, want := range map[string]string{
		`null`:    `{"ok":true,"value":{"release_date":null,"version":"1.0.0"}}`,
		`{}`:      `{"ok":true,"value":{"release_date":null,"version":"1.0.0"}}`,
		`{"x":1}`: `{"detail":"takes no params","error":"dispatch_invalid_params","method":"support.app_info","ok":false}`,
		`[]`:      `{"detail":"takes no params","error":"dispatch_invalid_params","method":"support.app_info","ok":false}`,
		`7`:       `{"detail":"takes no params","error":"dispatch_invalid_params","method":"support.app_info","ok":false}`,
	} {
		if got := string(supportAppInfo(supportTestRequest("support.app_info", params), info)); got != want {
			t.Errorf("%s: %s, want %s", params, got, want)
		}
	}
	deep := strings.Repeat("[", 200) + strings.Repeat("]", 200)
	if got := string(supportAppInfo(supportTestRequest("support.app_info", deep), info)); !strings.Contains(got, "recursion limit exceeded") {
		t.Errorf("params past serde_json's depth: %s", got)
	}
	date := "2026-11-16"
	if got := string(supportAppInfo(supportTestRequest("support.app_info", "null"), supportInfo{Version: "0.7.4", ReleaseDate: &date})); got != `{"ok":true,"value":{"release_date":"2026-11-16","version":"0.7.4"}}` {
		t.Errorf("with a date: %s", got)
	}
}
