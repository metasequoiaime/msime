package telemetry

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"uuid"
)

func TestClearRemovesTelemetryFilesAndPreservesInstallID(t *testing.T) {
	directory := t.TempDir()
	if err := os.MkdirAll(filepath.Join(directory, crashDirectory), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{queueFile, sessionFile, filepath.Join(crashDirectory, "session.crash")} {
		if err := os.WriteFile(filepath.Join(directory, name), []byte("synthetic"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	fixture := state{InstallID: "synthetic-install-id", ActiveDay: "20261120", RetryAfterUnixMS: 42, OpenSessions: []telemetrySession{{ID: "synthetic-session"}}, CrashedProcesses: []uint32{7}, ReceivedCrashes: []string{"synthetic-crash"}, ConsentEpoch: stringPointer("synthetic-epoch")}
	data, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, stateFile), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Clear(directory); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{queueFile, sessionFile, crashDirectory} {
		if _, err := os.Stat(filepath.Join(directory, name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s remains, err=%v", name, err)
		}
	}
	read, err := os.ReadFile(filepath.Join(directory, stateFile))
	if err != nil {
		t.Fatal(err)
	}
	var got state
	if err := json.Unmarshal(read, &got); err != nil {
		t.Fatal(err)
	}
	if got.InstallID != "synthetic-install-id" || got.ActiveDay != "" || got.RetryAfterUnixMS != 0 || len(got.OpenSessions) != 0 || got.ConsentEpoch != nil {
		t.Fatalf("cleared state = %+v", got)
	}
}

func TestClearRejectsRelativeDirectory(t *testing.T) {
	if err := Clear("relative"); err != ErrInvalid {
		t.Fatalf("err = %v", err)
	}
}

func TestEndQueuesSessionAndRemovesTheMarker(t *testing.T) {
	directory := t.TempDir()
	session := telemetrySession{ID: uuid.New().String(), Platform: "linux", Version: "1.2.3"}
	fixture := state{OpenSessions: []telemetrySession{session}}
	stateData, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, stateFile), stateData, 0o600); err != nil {
		t.Fatal(err)
	}
	markerData, err := json.Marshal(session)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, sessionFile), markerData, 0o600); err != nil {
		t.Fatal(err)
	}
	ended, err := End(directory, nil)
	if err != nil || !ended {
		t.Fatalf("end = %v, err=%v", ended, err)
	}
	if _, err := os.Stat(filepath.Join(directory, sessionFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("marker remains, err=%v", err)
	}
	readStateData, err := os.ReadFile(filepath.Join(directory, stateFile))
	if err != nil {
		t.Fatal(err)
	}
	var read state
	if err := json.Unmarshal(readStateData, &read); err != nil || len(read.OpenSessions) != 0 || !validInstallID(read.InstallID) {
		t.Fatalf("state = %+v, err=%v", read, err)
	}
	queueData, err := os.ReadFile(filepath.Join(directory, queueFile))
	if err != nil {
		t.Fatal(err)
	}
	var queue []telemetryEvent
	if err := json.Unmarshal(queueData, &queue); err != nil || len(queue) != 1 || queue[0].ID != "session-"+session.ID || queue[0].Kind != "session" {
		t.Fatalf("queue = %+v, err=%v", queue, err)
	}
	ended, err = End(directory, nil)
	if err != nil || ended {
		t.Fatalf("second end = %v, err=%v", ended, err)
	}
}

func stringPointer(value string) *string { return &value }
