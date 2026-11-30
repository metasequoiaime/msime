package telemetry

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRecordCrashCreatesOneAtomicSessionRecord(t *testing.T) {
	directory := t.TempDir()
	started, err := Begin(BeginRequest{Directory: directory, Platform: "linux", Version: "1.2.3", Component: "input", Enabled: true}, time.Unix(1_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	recorded, err := RecordCrash(CrashRequest{Directory: directory, Message: "synthetic fault\nextra", Stack: "synthetic-frame", Session: &started.SessionID})
	if err != nil || !recorded {
		t.Fatalf("record = %v, err=%v", recorded, err)
	}
	path := filepath.Join(directory, crashDirectory, started.SessionID+".crash")
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "synthetic fault\nsynthetic-frame") {
		t.Fatalf("record = %q, err=%v", data, err)
	}
	recorded, err = RecordCrash(CrashRequest{Directory: directory, Message: "second", Session: &started.SessionID})
	if err != nil || recorded {
		t.Fatalf("duplicate record = %v, err=%v", recorded, err)
	}
}

func TestRecordCrashReturnsFalseWithoutAnActiveSession(t *testing.T) {
	directory := t.TempDir()
	recorded, err := RecordCrash(CrashRequest{Directory: directory, Message: "synthetic"})
	if err != nil || recorded {
		t.Fatalf("record without session = %v, err=%v", recorded, err)
	}
	if _, err := os.Stat(filepath.Join(directory, crashDirectory)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("crash directory created, err=%v", err)
	}
}
