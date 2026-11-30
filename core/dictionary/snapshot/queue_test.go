package snapshot

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"uuid"

	"msime/core/base/sjson"
)

func testVersion(digest byte) string {
	const hex = "0123456789abcdef"
	value := make([]byte, 64)
	for i := range value {
		value[i] = hex[int(digest)&15]
	}
	return "local-v1:legacy:" + string(value)
}

func legacyStateBytes(version string) []byte {
	data := make([]byte, 0, 13+len(version))
	magic := make([]byte, 4)
	binary.BigEndian.PutUint32(magic, 0x4d535131)
	data = append(data, magic...)
	binary.BigEndian.PutUint32(magic, 1)
	data = append(data, magic...)
	data = append(data, 1)
	length := make([]byte, 2)
	binary.BigEndian.PutUint16(length, uint16(len(version)))
	data = append(data, length...)
	data = append(data, version...)
	data = append(data, 0)
	return data
}

func TestCancelAcknowledgesOwnedActiveRequest(t *testing.T) {
	directory := t.TempDir()
	id := uuid.New()
	version := testVersion(3)
	state := State{
		Version:      1,
		LocalVersion: &version,
		Request: &Request{
			ID:                   id,
			AccountID:            "account-synthetic",
			CloudRevision:        9,
			ExpectedLocalVersion: version,
			FileSHA256:           "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
			Status:               StatusQueued,
		},
	}
	data, err := sjson.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, stateName), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, id.String()+".ndjson"), []byte("synthetic\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := Cancel(directory, "account-synthetic")
	if err != nil {
		t.Fatal(err)
	}
	if got.Request == nil || got.Request.Status != StatusCancelled {
		t.Fatalf("cancel result = %+v", got)
	}
	if _, err := os.Stat(filepath.Join(directory, id.String()+".ndjson")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("snapshot file still exists, err=%v", err)
	}
	after, err := Read(directory)
	if err != nil {
		t.Fatal(err)
	}
	if after.Request != nil || after.LocalVersion == nil || *after.LocalVersion != version {
		t.Fatalf("acknowledged state = %+v", after)
	}
}

func TestReadDoesNotCreateAnAbsentQueue(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "missing")
	state, err := Read(directory)
	if err != nil || state.Version != 1 || state.Request != nil {
		t.Fatalf("read absent queue = %+v, %v", state, err)
	}
	if _, err := os.Stat(directory); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("read created queue, err=%v", err)
	}
}

func TestReadDecodesAndroidV1QueueWithoutWriting(t *testing.T) {
	directory := t.TempDir()
	version := testVersion(4)
	if err := os.WriteFile(filepath.Join(directory, legacyName), legacyStateBytes(version), 0o600); err != nil {
		t.Fatal(err)
	}
	state, err := Read(directory)
	if err != nil || state.LocalVersion == nil || *state.LocalVersion != version {
		t.Fatalf("Read legacy = %+v, err=%v", state, err)
	}
	if _, err := os.Stat(filepath.Join(directory, stateName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Read wrote state.json, err=%v", err)
	}
}

func TestImportAndroidV1ConvertsStateInPlace(t *testing.T) {
	directory := t.TempDir()
	version := testVersion(5)
	if err := os.WriteFile(filepath.Join(directory, legacyName), legacyStateBytes(version), 0o600); err != nil {
		t.Fatal(err)
	}
	imported, state, err := ImportAndroidV1(directory)
	if err != nil || !imported || state.LocalVersion == nil || *state.LocalVersion != version {
		t.Fatalf("ImportAndroidV1 = imported=%v state=%+v err=%v", imported, state, err)
	}
	if _, err := os.Stat(filepath.Join(directory, legacyName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("state.bin remains, err=%v", err)
	}
}

func TestEnqueueCopiesAndPublishesSnapshotAtomically(t *testing.T) {
	directory := t.TempDir()
	source := filepath.Join(t.TempDir(), "source.ndjson")
	content := []byte("synthetic snapshot\n")
	if err := os.WriteFile(source, content, 0o600); err != nil {
		t.Fatal(err)
	}
	version := testVersion(6)
	stateData, err := sjson.Marshal(State{Version: 1, LocalVersion: &version})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, stateName), stateData, 0o600); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(content)
	state, err := Enqueue(directory, source, "account-synthetic", 7, version, hex.EncodeToString(digest[:]), true)
	if err != nil {
		t.Fatal(err)
	}
	if state.Request == nil || state.Request.Status != StatusQueued || state.Request.ID == uuid.Nil() {
		t.Fatalf("enqueue state = %+v", state)
	}
	stored, err := os.ReadFile(filepath.Join(directory, state.Request.ID.String()+".ndjson"))
	if err != nil || string(stored) != string(content) {
		t.Fatalf("stored snapshot = %q, err=%v", stored, err)
	}
	after, err := Read(directory)
	if err != nil || after.Request == nil || after.Request.ID != state.Request.ID {
		t.Fatalf("stored state = %+v, err=%v", after, err)
	}
}

func TestEnqueueRejectsBusyAndVersionConflict(t *testing.T) {
	directory := t.TempDir()
	source := filepath.Join(t.TempDir(), "source.ndjson")
	content := []byte("synthetic snapshot\n")
	if err := os.WriteFile(source, content, 0o600); err != nil {
		t.Fatal(err)
	}
	version := testVersion(7)
	stateData, err := sjson.Marshal(State{Version: 1, LocalVersion: &version, Request: &Request{ID: uuid.New(), AccountID: "account-synthetic", CloudRevision: 1, ExpectedLocalVersion: version, FileSHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", Status: StatusQueued}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, stateName), stateData, 0o600); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(content)
	if _, err := Enqueue(directory, source, "account-synthetic", 1, version, hex.EncodeToString(digest[:]), true); !errors.Is(err, ErrBusy) {
		t.Fatalf("busy enqueue err = %v", err)
	}
	stateData, err = sjson.Marshal(State{Version: 1, LocalVersion: &version})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, stateName), stateData, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Enqueue(directory, source, "account-synthetic", 1, testVersion(8), hex.EncodeToString(digest[:]), true); !errors.Is(err, ErrConflict) {
		t.Fatalf("conflict enqueue err = %v", err)
	}
}

func TestTakeStateAcknowledgesOnlyTerminalRequests(t *testing.T) {
	directory := t.TempDir()
	version := testVersion(9)
	id := uuid.New()
	stateData, err := sjson.Marshal(State{Version: 1, LocalVersion: &version, Request: &Request{ID: id, AccountID: "account-synthetic", CloudRevision: 1, ExpectedLocalVersion: version, FileSHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", Status: StatusApplied}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, stateName), stateData, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, id.String()+".ndjson"), []byte("synthetic\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := TakeState(directory)
	if err != nil || got.Request == nil || got.Request.Status != StatusApplied {
		t.Fatalf("take state = %+v, err=%v", got, err)
	}
	after, err := Read(directory)
	if err != nil || after.Request != nil || after.LocalVersion == nil || *after.LocalVersion != version {
		t.Fatalf("acknowledged state = %+v, err=%v", after, err)
	}
}

func TestPublishLocalVersionCompletesMatchingGeneration(t *testing.T) {
	directory := t.TempDir()
	old := testVersion(1)
	id := uuid.New()
	stateData, err := sjson.Marshal(State{Version: 1, LocalVersion: &old, Request: &Request{ID: id, AccountID: "account-synthetic", CloudRevision: 1, ExpectedLocalVersion: old, FileSHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", Status: StatusPreparing}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, stateName), stateData, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, id.String()+".ndjson"), []byte("synthetic\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	next := "local-v1:" + id.String() + ":" + strings.Repeat("b", 64)
	if err := PublishLocalVersion(directory, next); err != nil {
		t.Fatal(err)
	}
	state, err := Read(directory)
	if err != nil || state.LocalVersion == nil || *state.LocalVersion != next || state.Request == nil || state.Request.Status != StatusApplied {
		t.Fatalf("published state = %+v, err=%v", state, err)
	}
	if _, err := os.Stat(filepath.Join(directory, id.String()+".ndjson")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("applied snapshot remains, err=%v", err)
	}
}

func TestWorkerClaimAndCompleteOwnRequest(t *testing.T) {
	directory := t.TempDir()
	version := testVersion(10)
	id := uuid.New()
	stateData, err := sjson.Marshal(State{Version: 1, LocalVersion: &version, Request: &Request{ID: id, AccountID: "account-synthetic", CloudRevision: 1, ExpectedLocalVersion: version, FileSHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", Status: StatusQueued}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, stateName), stateData, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, id.String()+".ndjson"), []byte("synthetic\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	worker, err := AcquireWorker(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer worker.Close()
	account := "account-synthetic"
	claimed, err := worker.Claim(&account)
	if err != nil || claimed == nil || claimed.Status != StatusPreparing {
		t.Fatalf("claimed = %+v, err=%v", claimed, err)
	}
	next := "local-v1:" + id.String() + ":" + strings.Repeat("c", 64)
	applied, err := worker.Complete(id, version, &account, func() (string, error) { return next, nil })
	if err != nil || !applied {
		t.Fatalf("complete = applied=%v err=%v", applied, err)
	}
	state, err := Read(directory)
	if err != nil || state.Request == nil || state.Request.Status != StatusApplied || state.LocalVersion == nil || *state.LocalVersion != next {
		t.Fatalf("completed state = %+v, err=%v", state, err)
	}
}

func TestWorkerClaimCancelsOtherAccount(t *testing.T) {
	directory := t.TempDir()
	version := testVersion(11)
	id := uuid.New()
	stateData, err := sjson.Marshal(State{Version: 1, LocalVersion: &version, Request: &Request{ID: id, AccountID: "other-account", CloudRevision: 1, ExpectedLocalVersion: version, FileSHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", Status: StatusQueued}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, stateName), stateData, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, id.String()+".ndjson"), []byte("synthetic\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	worker, err := AcquireWorker(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer worker.Close()
	account := "current-account"
	claimed, err := worker.Claim(&account)
	if err != nil || claimed != nil {
		t.Fatalf("claimed other account = %+v, err=%v", claimed, err)
	}
	state, err := Read(directory)
	if err != nil || state.Request == nil || state.Request.Status != StatusCancelled {
		t.Fatalf("cancelled state = %+v, err=%v", state, err)
	}
}

func TestDiscardPendingLearningRemovesLearningAndHabitsFiles(t *testing.T) {
	directory := t.TempDir()
	for _, name := range pendingLearningFiles {
		if err := os.WriteFile(filepath.Join(directory, name), []byte("synthetic"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := DiscardPendingLearning(directory); err != nil {
		t.Fatal(err)
	}
	for _, name := range pendingLearningFiles {
		if _, err := os.Stat(filepath.Join(directory, name)); !os.IsNotExist(err) {
			t.Fatalf("%s remains: %v", name, err)
		}
	}
	if err := DiscardPendingLearning(directory); err != nil {
		t.Fatal(err)
	}
}
