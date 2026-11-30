package telemetry

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"uuid"
)

func TestBeginCollectsPendingCrashRecordsWithTheirSessionIdentity(t *testing.T) {
	directory := t.TempDir()
	first, err := Begin(BeginRequest{Directory: directory, Platform: "linux", Version: "1.2.3", Component: "input", Enabled: true}, time.Unix(1_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(first.CrashRecordPath, []byte(first.CrashRecordHeader+"synthetic fault /fixture/user/MSIME/input\n/fixture/home/msime.so+0x12\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	next, err := Begin(BeginRequest{Directory: directory, Platform: "linux", Version: "2.0.0", Component: "input", Enabled: true}, time.Unix(1_000_001, 0))
	if err != nil {
		t.Fatal(err)
	}
	if next.Crashes != 1 || !next.PreviousSessionCrashed {
		t.Fatalf("begin result = %+v", next)
	}
	if _, err := os.Stat(first.CrashRecordPath); !os.IsNotExist(err) {
		t.Fatalf("crash record remains, err=%v", err)
	}

	data, err := os.ReadFile(filepath.Join(directory, queueFile))
	if err != nil {
		t.Fatal(err)
	}
	var events []telemetryEvent
	if err := json.Unmarshal(data, &events); err != nil {
		t.Fatal(err)
	}
	var crash, sessionCrash *telemetryEvent
	for index := range events {
		switch events[index].Kind {
		case "crash":
			crash = &events[index]
		case "session_crash":
			sessionCrash = &events[index]
		}
	}
	if crash == nil || sessionCrash == nil {
		t.Fatalf("events = %+v", events)
	}
	if crash.Version != "1.2.3" || sessionCrash.Version != "1.2.3" {
		t.Fatalf("crash versions = %q, %q", crash.Version, sessionCrash.Version)
	}
	if strings.Contains(crash.Message, "fixture") || crash.Stack != "msime.so+0x12" {
		t.Fatalf("sanitized crash = %+v", *crash)
	}
}

func TestBeginLeavesCrashRecordsWhenOnlyCrashQueueSlotsRemain(t *testing.T) {
	directory := t.TempDir()
	first, err := Begin(BeginRequest{Directory: directory, Platform: "linux", Version: "1.2.3", Component: "input", Enabled: true}, time.Unix(1_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(first.CrashRecordPath, []byte("synthetic fault\nmodule.so+0x12\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	installID := "0123456789abcdef0123456789abcdef"
	queue := make([]telemetryEvent, maxQueuedEvents)
	for index := range queue {
		queue[index] = telemetryEvent{ID: "crash-" + strings.Repeat("a", 32) + string(rune('a'+index%26)), Kind: "crash", Platform: "linux", Version: "1.0.0", Message: "synthetic", InstallID: installID}
	}
	data, err := json.Marshal(queue)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, queueFile), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Begin(BeginRequest{Directory: directory, Platform: "linux", Version: "2.0.0", Component: "input", Enabled: true}, time.Unix(1_000_001, 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(first.CrashRecordPath); err != nil {
		t.Fatalf("crash record was acknowledged despite a full crash queue: %v", err)
	}
}

func TestCrashTextCleaningKeepsPathsPrivateAndStacksOnLineBoundaries(t *testing.T) {
	if got := stripCrashDirectories("NSURL=file:///Users/bob/Library/MSIME/x.json"); got != "NSURL=file:x.json" {
		t.Fatalf("URL path = %q", got)
	}
	if got := stripCrashDirectories("msime.dll!foo+0x12 (D:\\a\\b\\c.cpp:3)"); got != "msime.dll!foo+0x12 (c.cpp:3)" {
		t.Fatalf("Windows path = %q", got)
	}
	line := "frame " + strings.Repeat("界", 100)
	stack := cleanCrashStack(strings.Repeat(line+"\n", 400))
	for _, kept := range strings.Split(stack, "\n") {
		if kept != line {
			t.Fatalf("stack ended inside a frame: %q", kept)
		}
	}
}

func TestRecordActiveCollectsCrashWrittenAfterCaptureBegin(t *testing.T) {
	directory := t.TempDir()
	started, err := Begin(BeginRequest{Directory: directory, Platform: "linux", Version: "1.2.3", Component: "settings", CaptureOnly: true, Enabled: true}, time.Unix(1_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(started.CrashRecordPath, []byte(started.CrashRecordHeader+"synthetic settings fault\nsettings.so+0x12\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := recordActive(BeginRequest{Directory: directory, Platform: "linux", Version: "1.2.3", Component: "settings", Enabled: true}, time.Unix(1_000_001, 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(started.CrashRecordPath); !os.IsNotExist(err) {
		t.Fatalf("capture record remains, err=%v", err)
	}
	data, err := os.ReadFile(filepath.Join(directory, queueFile))
	if err != nil || !strings.Contains(string(data), `"kind":"crash"`) {
		t.Fatalf("queue = %q, err=%v", data, err)
	}
}

func TestCaptureOnlyLeavesPendingCrashRecordsForTheNextSession(t *testing.T) {
	directory := t.TempDir()
	first, err := Begin(BeginRequest{Directory: directory, Platform: "linux", Version: "1.2.3", Component: "input", Enabled: true}, time.Unix(1_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(first.CrashRecordPath, []byte(first.CrashRecordHeader+"synthetic fault\nmodule.so+0x12\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	capture, err := Begin(BeginRequest{Directory: directory, Platform: "linux", Version: "1.2.3", Component: "settings", CaptureOnly: true, Enabled: true}, time.Unix(1_000_001, 0))
	if err != nil || capture.Crashes != 0 || capture.PreviousSessionCrashed {
		t.Fatalf("capture begin = %+v, err=%v", capture, err)
	}
	if _, err := os.Stat(first.CrashRecordPath); err != nil {
		t.Fatalf("capture consumed crash record: %v", err)
	}
}

func TestRecordActiveRemovesAConsumedSessionMarker(t *testing.T) {
	directory := t.TempDir()
	started, err := Begin(BeginRequest{Directory: directory, Platform: "linux", Version: "1.2.3", Component: "input", Enabled: true}, time.Unix(1_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(started.CrashRecordPath, []byte("synthetic fault\nmodule.so+0x12\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := recordActive(BeginRequest{Directory: directory, Platform: "linux", Version: "1.2.3", Component: "input", Enabled: true}, time.Unix(1_000_001, 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(directory, sessionFile)); !os.IsNotExist(err) {
		t.Fatalf("consumed session marker remains, err=%v", err)
	}
}

func TestBeginDiscardsARecordFromAnObsoleteConsentEpoch(t *testing.T) {
	directory := t.TempDir()
	oldEpoch := uuid.New().String()
	newEpoch := uuid.New().String()
	first, err := Begin(BeginRequest{Directory: directory, Platform: "linux", Version: "1.2.3", Component: "input", Enabled: true, ConsentEpoch: oldEpoch}, time.Unix(1_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Begin(BeginRequest{Directory: directory, Platform: "linux", Version: "1.2.3", Component: "input", Enabled: true, ConsentEpoch: newEpoch}, time.Unix(1_000_001, 0)); err != nil {
		t.Fatal(err)
	}
	late := filepath.Join(directory, crashDirectory, first.SessionID+".crash")
	if err := os.WriteFile(late, []byte(first.CrashRecordHeader+"obsolete fault\nmodule.so+0x12\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Begin(BeginRequest{Directory: directory, Platform: "linux", Version: "1.2.3", Component: "input", Enabled: true, ConsentEpoch: newEpoch}, time.Unix(1_000_002, 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(late); !os.IsNotExist(err) {
		t.Fatalf("obsolete crash record remains, err=%v", err)
	}
}
