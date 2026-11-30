package update

import (
	"context"
	"testing"
	"time"

	"msime/core/prefs"
)

func TestBackgroundCheckDueAndNotificationRespectChannelAndBuild(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	record := BackgroundRecord{Channel: prefs.UpdateChannelStable, CheckedAt: uint64(now.Unix()), AttemptedAt: uint64(now.Unix())}
	if BackgroundCheckDue(record, now.Add(time.Hour), prefs.UpdateChannelStable) {
		t.Fatal("recent record was due")
	}
	if !BackgroundCheckDue(record, now.Add(25*time.Hour), prefs.UpdateChannelStable) {
		t.Fatal("daily record was not due")
	}
	if !BackgroundCheckDue(record, now.Add(time.Hour), prefs.UpdateChannelBeta) {
		t.Fatal("channel change was not due")
	}
	run := uint64(42)
	version := "1.2.3"
	update := ReleaseUpdate{Version: Version{Display: version, Parts: []uint64{1, 2, 3}}, BuildRun: &run}
	result := CheckResult{Status: "available", Update: &update}
	if BackgroundNotification(result, BackgroundRecord{NotifiedVersion: &version, NotifiedRun: &run}) != nil {
		t.Fatal("same build was notified twice")
	}
	if BackgroundNotification(result, BackgroundRecord{}) == nil {
		t.Fatal("new build was not notified")
	}
}

func TestRunBackgroundCheckWritesAndReadsTheSharedRecord(t *testing.T) {
	directory := t.TempDir()
	currentRun := uint64(4)
	releaseRun := uint64(5)
	release := ReleaseUpdate{Version: Version{Display: "2.0.0", Parts: []uint64{2}}, ReleaseURL: "https://github.com/metasequoiaime/msime/releases/tag/linux-v2.0.0", BuildRun: &releaseRun}
	request := CheckRequest{Platform: "linux", CurrentVersion: "1.0.0"}
	check := func(context.Context, CheckRequest) (CheckResult, error) {
		return CheckResult{Status: "available", Update: &release}, nil
	}
	outcome, err := runBackgroundCheckWith(context.Background(), directory, request, prefs.UpdateChannelStable, time.Unix(1_000_000, 0), &currentRun, check)
	if err != nil || outcome.Status != "checked" || outcome.Notify == nil {
		t.Fatalf("first check = %+v, err=%v", outcome, err)
	}
	record := ReadBackgroundRecord(directory)
	if record.Available == nil || record.NotifiedVersion == nil || *record.NotifiedVersion != "2.0.0" {
		t.Fatalf("record = %+v", record)
	}
	second, err := runBackgroundCheckWith(context.Background(), directory, request, prefs.UpdateChannelStable, time.Unix(1_000_001, 0), &currentRun, check)
	if err != nil || second.Status != "not_due" || second.Notify != nil {
		t.Fatalf("second check = %+v, err=%v", second, err)
	}
	pending := PendingFromRecord(record, "1.0.0", prefs.UpdateChannelStable, &currentRun)
	if pending == nil || pending.Update == nil || pending.Update.Version.Display != "2.0.0" {
		t.Fatalf("pending = %+v", pending)
	}
}

func TestBackgroundCheckDisabledUsesExactEnvironmentRule(t *testing.T) {
	if !BackgroundCheckDisabled("build", "") || !BackgroundCheckDisabled("", "1") {
		t.Fatal("nonzero disable values were ignored")
	}
	if BackgroundCheckDisabled("0", "") {
		t.Fatal("zero build value disabled checks")
	}
}
