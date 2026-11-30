package update

import (
	"encoding/json"
	"strings"
	"testing"

	"msime/core/prefs"
)

const testReleasePage = ReleasesPageURL

func testDigest(char byte) string { return "sha256:" + strings.Repeat(string(char), 64) }

func testRelease(tag string, assets []map[string]any) map[string]any {
	return map[string]any{
		"tag_name": tag,
		"html_url": testReleasePage + "/tag/" + tag,
		"assets":   assets,
	}
}

func testAssets(version string) []map[string]any {
	return []map[string]any{
		{"name": "MetasequoiaIME-Full_Setup_v" + version + ".exe", "digest": testDigest('a')},
		{"name": "MetasequoiaIME-Wubi_Setup_v" + version + ".exe", "digest": testDigest('b')},
	}
}

func TestSelectChannelReleaseKeepsEditionAndArchitectureBoundaries(t *testing.T) {
	linux := testRelease("linux-v1.2.0", []map[string]any{
		{"name": "msime-linux_1.2.0_amd64.deb", "digest": testDigest('a')},
		{"name": "msime-linux_1.2.0_arm64.deb", "digest": testDigest('b')},
		{"name": "msime-linux-wubi_1.2.0_amd64.deb", "digest": testDigest('c')},
		{"name": "msime-linux-legacy_1.2.0_amd64.deb", "digest": testDigest('d')},
	})
	arch := "aarch64"
	full, ok := SelectPlatformRelease([]map[string]any{linux}, "linux", nil, &arch)
	if !ok || full.InstallerName == nil || *full.InstallerName != "msime-linux_1.2.0_arm64.deb" {
		t.Fatalf("full arm64 package = %+v, ok=%v", full, ok)
	}
	edition, ok := SelectPlatformRelease([]map[string]any{linux}, "linux", stringPtr("wubi"), stringPtr("x86_64"))
	if !ok || edition.InstallerName == nil || *edition.InstallerName != "msime-linux-wubi_1.2.0_amd64.deb" {
		t.Fatalf("wubi package = %+v, ok=%v", edition, ok)
	}
}

func TestSelectChannelReleaseUsesStableBetaAndNightlyRules(t *testing.T) {
	stable := testRelease("windows-v1.2.0", testAssets("1.2.0"))
	stable["body"] = "<!-- msime-build {\"run\":600} -->\n"
	beta := testRelease("windows-v1.3.0-beta", testAssets("1.3.0"))
	beta["prerelease"] = true
	beta["body"] = "<!-- msime-build {\"run\":700} -->\n"
	alpha := testRelease("windows-v1.4.0-alpha", testAssets("1.4.0"))
	alpha["prerelease"] = true
	releases := []map[string]any{alpha, beta, stable}
	selected, ok := SelectChannelRelease(releases, "windows", nil, nil, prefs.UpdateChannelBeta)
	if !ok || selected.Version.Display != "1.3.0" || selected.Channel != prefs.UpdateChannelBeta || selected.BuildRun == nil || *selected.BuildRun != 700 {
		t.Fatalf("beta selection = %+v, ok=%v", selected, ok)
	}
	selected, ok = SelectChannelRelease(releases, "windows", nil, nil, prefs.UpdateChannelStable)
	if !ok || selected.Version.Display != "1.2.0" || selected.Channel != prefs.UpdateChannelStable {
		t.Fatalf("stable selection = %+v, ok=%v", selected, ok)
	}

	nightly := map[string]any{
		"tag_name": "nightly",
		"html_url": ReleasesPageURL + "/tag/nightly",
		"body":     "<!-- msime-nightly-state\n" + `{"version":1,"platforms":{"windows":{"version":"1.5.0","run":900,"files":[{"name":"MetasequoiaIME-Full_Setup_v1.5.0-nightly.900.1.exe","sha256":"` + strings.Repeat("e", 64) + `"}]}}}` + "\n-->\n",
		"assets":   []map[string]any{{"name": "MetasequoiaIME-Full_Setup_v1.5.0-nightly.900.1.exe", "digest": testDigest('e')}},
	}
	selected, ok = SelectChannelRelease(append(releases, nightly), "windows", nil, nil, prefs.UpdateChannelNightly)
	if !ok || selected.Version.Display != "1.5.0" || selected.InstallerName == nil || !strings.Contains(*selected.InstallerName, "nightly.900.1") {
		t.Fatalf("nightly selection = %+v, ok=%v", selected, ok)
	}
}

func TestEvaluateUpdateMatchesResponseShapeAndRejectsInvalidDocuments(t *testing.T) {
	list, err := json.Marshal([]map[string]any{testRelease("windows-v1.2.0", testAssets("1.2.0"))})
	if err != nil {
		t.Fatal(err)
	}
	result, err := EvaluateUpdate(list, CheckRequest{Platform: "windows", CurrentVersion: "1.1.0"}, nil)
	if err != nil || result.Status != "available" || result.Update == nil || result.Update.Version.Display != "1.2.0" {
		t.Fatalf("result = %+v, err=%v", result, err)
	}
	raw, err := json.Marshal(result)
	if err != nil || !strings.Contains(string(raw), `"status":"available"`) || !strings.Contains(string(raw), `"installer_name":"MetasequoiaIME-Full_Setup_v1.2.0.exe"`) {
		t.Fatalf("encoded result = %s, err=%v", raw, err)
	}
	if _, err := EvaluateUpdate([]byte(`{"message":"rate limited"}`), CheckRequest{Platform: "windows", CurrentVersion: "1.0.0"}, nil); err != ErrUnavailable {
		t.Fatalf("bad release document err = %v", err)
	}
	if _, err := EvaluateUpdate(list, CheckRequest{Platform: "windows", CurrentVersion: "unknown"}, nil); err != ErrInvalid {
		t.Fatalf("bad request err = %v", err)
	}
}

func TestWindows7SelectionRequiresItsArchitectureAndInstaller(t *testing.T) {
	release := testRelease("windows7-v1.2.0", []map[string]any{
		{"name": "MetasequoiaIME-Full_Setup_v1.2.0_win7_x64.exe", "digest": testDigest('a')},
		{"name": "MetasequoiaIME-Full_Setup_v1.2.0_win7_x86.exe", "digest": testDigest('b')},
	})
	selected, ok := SelectChannelRelease([]map[string]any{release}, "windows7", nil, stringPtr("x64"), prefs.UpdateChannelNightly)
	if !ok || selected.Channel != prefs.UpdateChannelStable || selected.InstallerName == nil || *selected.InstallerName != "MetasequoiaIME-Full_Setup_v1.2.0_win7_x64.exe" {
		t.Fatalf("windows7 selection = %+v, ok=%v", selected, ok)
	}
	if _, ok := SelectChannelRelease([]map[string]any{release}, "windows7", nil, nil, prefs.UpdateChannelStable); ok {
		t.Fatal("windows7 selection accepted an unknown architecture")
	}
}

func TestBuildMarkerRunIsStrict(t *testing.T) {
	valid := "说明\r\n\r\n<!-- msime-build {\"run\":123,\"source\":\"synthetic\"} -->\r\n\r\n"
	parsed := buildMarkerRun(stringPtr(valid))
	if parsed == nil || *parsed != 123 {
		t.Fatalf("marker = %v", parsed)
	}
	for _, body := range []string{"<!-- msime-build {\"run\":0} -->", "前缀 <!-- msime-build {\"run\":123} -->", "<!-- msime-build {\"run\":123}", "<!-- msime-build not json -->"} {
		if got := buildMarkerRun(&body); got != nil {
			t.Fatalf("accepted marker %q as %v", body, *got)
		}
	}
}

func stringPtr(value string) *string { return &value }
