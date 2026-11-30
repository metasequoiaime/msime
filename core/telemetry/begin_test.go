package telemetry

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBeginCreatesSessionMarkerActiveEventAndCrashCapturePath(t *testing.T) {
	directory := t.TempDir()
	result, err := Begin(BeginRequest{Directory: directory, Platform: "linux", Version: "1.2.3", Component: "input", Enabled: true}, time.Unix(1_000_000, 0))
	if err != nil || !result.Enabled || result.SessionID == "" || result.CrashRecordPath == "" || result.CrashRecordHeader == "" {
		t.Fatalf("begin = %+v, err=%v", result, err)
	}
	if _, err := os.Stat(result.CrashRecordPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("crash file unexpectedly exists, err=%v", err)
	}
	marker, err := os.ReadFile(filepath.Join(directory, sessionFile))
	if err != nil || len(marker) == 0 {
		t.Fatalf("marker = %q, err=%v", marker, err)
	}
	queue, err := os.ReadFile(filepath.Join(directory, queueFile))
	if err != nil || len(queue) == 0 {
		t.Fatalf("queue = %q, err=%v", queue, err)
	}
	ended, err := End(directory, &result.SessionID)
	if err != nil || !ended {
		t.Fatalf("end = %v, err=%v", ended, err)
	}
}

func TestBeginCaptureOnlyDoesNotCreateAWorkingSession(t *testing.T) {
	directory := t.TempDir()
	result, err := Begin(BeginRequest{Directory: directory, Platform: "linux", Version: "1.2.3", Component: "helper", CaptureOnly: true, Enabled: true}, time.Unix(1_000_000, 0))
	if err != nil || !result.Enabled || result.SessionID == "" {
		t.Fatalf("capture begin = %+v, err=%v", result, err)
	}
	if _, err := os.Stat(filepath.Join(directory, sessionFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("capture created a session marker, err=%v", err)
	}
}

func TestBeginDisabledClearsAndReturnsDisabled(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, queueFile), []byte(`[]`), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := Begin(BeginRequest{Directory: directory, Platform: "linux", Version: "1.2.3", Component: "input"}, time.Unix(1_000_000, 0))
	if err != nil || result.Enabled {
		t.Fatalf("disabled begin = %+v, err=%v", result, err)
	}
	if _, err := os.Stat(filepath.Join(directory, queueFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("queue remains, err=%v", err)
	}
}

func TestHasCrashRecordsOnlyReportsPendingEntries(t *testing.T) {
	directory := t.TempDir()
	if HasCrashRecords(directory) {
		t.Fatal("missing crash directory reported a record")
	}
	crashes := filepath.Join(directory, crashDirectory)
	if err := os.MkdirAll(crashes, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(crashes, "synthetic.crash"), []byte("synthetic"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !HasCrashRecords(directory) {
		t.Fatal("pending crash record was not found")
	}
}
