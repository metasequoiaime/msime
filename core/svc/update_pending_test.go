package svc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"msime/core/base/sjson"
	"msime/core/prefs"
)

func updatePendingString(value string) *string { return &value }

func updatePendingBool(value bool) *bool { return &value }

func updatePendingReleaseFixture() updatePendingRelease {
	return updatePendingRelease{
		Version:         &updatePendingVersion{Display: "9.9.9", Parts: []uint64{9, 9, 9}},
		ReleaseURL:      updatePendingString("https://github.com/metasequoiaime/msime/releases/tag/linux-v9.9.9-beta"),
		InstallerName:   updatePendingString("msime-linux_9.9.9_amd64.deb"),
		InstallerSHA256: updatePendingString(strings.Repeat("a", 64)),
		Signed:          updatePendingBool(false),
		Channel:         prefs.UpdateChannelBeta,
		BuildRun:        updatePendingUint64(42),
	}
}

func updatePendingUint64(value uint64) *uint64 { return &value }

func TestUpdatePendingReadsOnlyNewMatchingChannel(t *testing.T) {
	directory := t.TempDir()
	record := updatePendingRecord{Channel: prefs.UpdateChannelBeta, Available: updatePendingReleasePtr(updatePendingReleaseFixture())}
	data, err := sjson.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeUpdatePendingRecord(directory, data); err != nil {
		t.Fatal(err)
	}
	request := func(channel, current string) []byte {
		return []byte(`{"directory":"` + directory + `","platform":"linux","current_version":"` + current + `","channel":"` + channel + `"}`)
	}
	if got := string(updatePending(&Request{Method: "update_pending", Params: request("beta", "1.2.3")})); got != `{"ok":true,"value":{"status":"available","update":{"version":{"display":"9.9.9","parts":[9,9,9]},"release_url":"https://github.com/metasequoiaime/msime/releases/tag/linux-v9.9.9-beta","installer_name":"msime-linux_9.9.9_amd64.deb","installer_sha256":"`+strings.Repeat("a", 64)+`","signed":false,"channel":"beta","build_run":42}}}` {
		t.Fatalf("available = %s", got)
	}
	if got := string(updatePending(&Request{Method: "update_pending", Params: request("stable", "1.2.3")})); got != `{"ok":true,"value":null}` {
		t.Fatalf("channel mismatch = %s", got)
	}
	if got := string(updatePending(&Request{Method: "update_pending", Params: request("beta", "9.9.9")})); got != `{"ok":true,"value":null}` {
		t.Fatalf("same version = %s", got)
	}
}

func TestUpdatePendingRejectsInvalidRequestsAndOversizedRecords(t *testing.T) {
	directory := t.TempDir()
	bad := []string{
		`{"directory":"relative","platform":"linux","current_version":"1.2.3"}`,
		`{"directory":"` + directory + `","platform":"linux","current_version":"1.2.3","channel":"canary"}`,
		`{"directory":"` + directory + `","platform":"linux","current_version":"unknown"}`,
		`{"directory":"` + directory + `","platform":"linux","current_version":"1.2.3","extra":true}`,
	}
	for _, params := range bad {
		if got := string(updatePending(&Request{Method: "update_pending", Params: []byte(params)})); got != `{"error":"invalid update check request","ok":false}` {
			t.Errorf("invalid request %s -> %s", params, got)
		}
	}
	if err := writeUpdatePendingRecord(directory, []byte(`{"channel":"beta","available":null}`+strings.Repeat(" ", updatePendingRecordLimit))); err != nil {
		t.Fatal(err)
	}
	if got := string(updatePending(&Request{Method: "update_pending", Params: []byte(`{"directory":"` + directory + `","platform":"linux","current_version":"1.2.3","channel":"beta"}`)})); got != `{"ok":true,"value":null}` {
		t.Fatalf("oversized record = %s", got)
	}
}

func TestParseUpdatePendingVersionMatchesRustRules(t *testing.T) {
	for _, value := range []string{"1.2.3", "v1.2", "V1.2.0-beta", " 1.2.0+build "} {
		if parseUpdatePendingVersion(value) == nil {
			t.Errorf("parse %q", value)
		}
	}
	for _, value := range []string{"", "1..2", "1.a", "1.2."} {
		if parseUpdatePendingVersion(value) != nil {
			t.Errorf("accepted %q", value)
		}
	}
	if compareUpdatePendingVersions(*parseUpdatePendingVersion("1.2"), *parseUpdatePendingVersion("1.2.0")) != 0 {
		t.Fatal("missing version components should compare as zero")
	}
}

func updatePendingReleasePtr(value updatePendingRelease) *updatePendingRelease { return &value }

func writeUpdatePendingRecord(directory string, data []byte) error {
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(directory, "update-check.json"), data, 0o600)
}
