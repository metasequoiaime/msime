package svc

import (
	"context"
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
	"msime/core/dictionary/snapshot"
	"msime/core/wire"
)

type snapshotQueueRustTestCaller struct{ called bool }

type snapshotQueueNativeEngineFake struct{ calls int }

func (f *snapshotQueueNativeEngineFake) SnapshotQueue([]byte) ([]byte, error) {
	f.calls++
	return []byte(`{"ok":true,"value":{"from":"native"}}`), nil
}

type snapshotQueueProcessorFake struct{}

func (snapshotQueueProcessorFake) PreviewLocalVersion([]byte) (string, error) {
	return "local-v1:legacy:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", nil
}

func (snapshotQueueProcessorFake) DurableLocalVersion([]byte) (string, error) {
	return "local-v1:legacy:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", nil
}

func (snapshotQueueProcessorFake) PrepareSnapshot(context.Context, SnapshotPrepareRequest) (PreparedSnapshot, error) {
	return PreparedSnapshot{}, errors.New("should not prepare an idle queue")
}

type snapshotQueueProcessFake struct {
	version   string
	next      string
	fileSHA   string
	prepared  bool
	activated bool
}

func (f *snapshotQueueProcessFake) PreviewLocalVersion([]byte) (string, error) { return f.version, nil }
func (f *snapshotQueueProcessFake) DurableLocalVersion([]byte) (string, error) { return f.version, nil }
func (f *snapshotQueueProcessFake) PrepareSnapshot(_ context.Context, request SnapshotPrepareRequest) (PreparedSnapshot, error) {
	if request.EngineRecords != 1 || request.ExpectedDigest != strings.Split(f.version, ":")[2] || request.SnapshotSHA256 != f.fileSHA {
		return PreparedSnapshot{}, errors.New("unexpected prepare request")
	}
	f.prepared = true
	return PreparedSnapshot{
		Activate: func(string) (string, error) { f.activated = true; return f.next, nil },
		Discard:  func() error { return nil },
	}, nil
}

func (c *snapshotQueueRustTestCaller) Call(_ context.Context, method string, params []byte) ([]byte, error) {
	if (method != "snapshot_queue" && method != "snapshot_version") || len(params) == 0 {
		return nil, errors.New("unexpected call")
	}
	c.called = true
	return []byte(`{"ok":true,"value":{"from":"rust"}}`), nil
}

func TestSnapshotQueueGoBoundaryReportsUnavailableWithoutProcessor(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	snapshotQueueRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "snapshot_queue", []byte(`{"action":{"operation":"state","directory":"/synthetic"}}`))
	if err != nil || string(raw) != `{"error":"snapshot_unavailable","ok":false}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}

func TestSnapshotQueueGoBoundaryRejectsMissingAction(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	snapshotQueueRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "snapshot_queue", []byte(`{"directory":"/synthetic"}`))
	if err != nil || string(raw) != `{"error":"snapshot_invalid","ok":false}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}

func TestSnapshotQueueGoBoundaryCancelsDirectAction(t *testing.T) {
	directory := t.TempDir()
	id := uuid.New()
	version := "local-v1:legacy:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	state := snapshot.State{
		Version:      1,
		LocalVersion: &version,
		Request: &snapshot.Request{
			ID:                   id,
			AccountID:            "account-synthetic",
			CloudRevision:        1,
			ExpectedLocalVersion: version,
			FileSHA256:           "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
			Status:               snapshot.StatusQueued,
		},
	}
	data, err := sjson.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "state.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, id.String()+".ndjson"), []byte("synthetic\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := wire.New(wire.Options{})
	defer c.Close()
	snapshotQueueRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "snapshot_queue", []byte(`{"operation":"cancel","directory":"`+directory+`","account_id":"account-synthetic"}`))
	if err != nil || string(raw) == "" {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
	if string(raw) != `{"ok":true,"value":{"version":1,"localVersion":"`+version+`","request":{"id":"`+id.String()+`","accountId":"account-synthetic","cloudRevision":1,"expectedLocalVersion":"`+version+`","fileSha256":"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef","status":"cancelled"}}}` {
		t.Fatalf("response = %s", raw)
	}
}

func TestSnapshotQueueGoBoundaryImportsAndroidV1(t *testing.T) {
	directory := t.TempDir()
	version := "local-v1:legacy:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	legacy := make([]byte, 0, 13+len(version))
	header := make([]byte, 4)
	binary.BigEndian.PutUint32(header, 0x4d535131)
	legacy = append(legacy, header...)
	binary.BigEndian.PutUint32(header, 1)
	legacy = append(legacy, header...)
	legacy = append(legacy, 1, 0, byte(len(version)))
	legacy = append(legacy, version...)
	legacy = append(legacy, 0)
	if err := os.WriteFile(filepath.Join(directory, "state.bin"), legacy, 0o600); err != nil {
		t.Fatal(err)
	}
	c := wire.New(wire.Options{})
	defer c.Close()
	snapshotQueueRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "snapshot_queue", []byte(`{"operation":"import_android_v1","directory":"`+directory+`"}`))
	want := `{"ok":true,"value":{"imported":true,"state":{"version":1,"localVersion":"` + version + `","request":null}}}`
	if err != nil || string(raw) != want {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}

func TestSnapshotQueueGoBoundaryReadsIdleState(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	snapshotQueueRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "snapshot_queue", []byte(`{"operation":"state","directory":"`+directory+`","skip_when_idle":true}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"version":1,"localVersion":null,"request":null}}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}

func TestSnapshotQueueGoBoundaryPublishesStateVersionWithEngine(t *testing.T) {
	directory := t.TempDir()
	version := "local-v1:legacy:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	stateData, err := sjson.Marshal(snapshot.State{
		Version:      1,
		LocalVersion: nil,
		Request: &snapshot.Request{
			ID:                   uuid.New(),
			AccountID:            "account-synthetic",
			CloudRevision:        1,
			ExpectedLocalVersion: version,
			FileSHA256:           strings.Repeat("a", 64),
			Status:               snapshot.StatusQueued,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "state.json"), stateData, 0o600); err != nil {
		t.Fatal(err)
	}
	c := wire.New(wire.Options{})
	defer c.Close()
	snapshotQueueRegister(c, &Deps{SnapshotProcessor: snapshotQueueProcessorFake{}})
	raw, err := c.Call(context.Background(), "snapshot_queue", []byte(`{"operation":"state","directory":"`+directory+`","options":{}}`))
	if err != nil || !strings.Contains(string(raw), `"localVersion":"`+version+`"`) || !strings.Contains(string(raw), `"status":"queued"`) {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}

func TestSnapshotQueueGoBoundaryPublishesStateVersionWithStandaloneReader(t *testing.T) {
	directory := t.TempDir()
	version := "local-v1:legacy:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	stateData, err := sjson.Marshal(snapshot.State{Version: 1, Request: &snapshot.Request{
		ID: uuid.New(), AccountID: "account-synthetic", CloudRevision: 1,
		ExpectedLocalVersion: version, FileSHA256: strings.Repeat("a", 64), Status: snapshot.StatusQueued,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "state.json"), stateData, 0o600); err != nil {
		t.Fatal(err)
	}
	c := wire.New(wire.Options{})
	defer c.Close()
	snapshotQueueRegister(c, &Deps{SnapshotVersionReader: snapshotQueueProcessorFake{}})
	raw, err := c.Call(context.Background(), "snapshot_queue", []byte(`{"operation":"state","directory":"`+directory+`","options":{}}`))
	if err != nil || !strings.Contains(string(raw), `"localVersion":"`+version+`"`) || !strings.Contains(string(raw), `"status":"queued"`) {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}

func TestSnapshotQueueGoBoundaryProcessesIdleQueueWithoutEngineWork(t *testing.T) {
	directory := t.TempDir()
	c := wire.New(wire.Options{})
	defer c.Close()
	snapshotQueueRegister(c, &Deps{SnapshotProcessor: snapshotQueueProcessorFake{}})
	raw, err := c.Call(context.Background(), "snapshot_queue", []byte(`{"operation":"process","directory":"`+directory+`","staging_root":"/synthetic/staging","options":{},"skip_when_idle":true}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"version":1,"localVersion":null,"request":null}}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}

func TestSnapshotQueueGoProcessorPrecedesNativeProcessEngine(t *testing.T) {
	directory := t.TempDir()
	native := &snapshotQueueNativeEngineFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	snapshotQueueRegister(c, &Deps{SnapshotProcessor: snapshotQueueProcessorFake{}, SnapshotQueueEngine: native})
	raw, err := c.Call(context.Background(), "snapshot_queue", []byte(`{"operation":"process","directory":"`+directory+`","staging_root":"/synthetic/staging","options":{},"skip_when_idle":true}`))
	if err != nil || !strings.Contains(string(raw), `"request":null`) || native.calls != 0 {
		t.Fatalf("response=%s err=%v native_calls=%d", raw, err, native.calls)
	}
}

func TestSnapshotQueueNativeProcessInvalidShapeStopsBeforeEngine(t *testing.T) {
	native := &snapshotQueueNativeEngineFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	snapshotQueueRegister(c, &Deps{SnapshotQueueEngine: native})
	for _, request := range []string{
		`{"operation":"process","directory":"/synthetic","staging_root":"relative","options":{}}`,
		`{"operation":"process","directory":"/synthetic","staging_root":"/synthetic/staging"}`,
	} {
		raw, err := c.Call(context.Background(), "snapshot_queue", []byte(request))
		if err != nil || string(raw) != `{"error":"snapshot_invalid","ok":false}` || native.calls != 0 {
			t.Fatalf("request=%s response=%s err=%v native_calls=%d", request, raw, err, native.calls)
		}
	}
}

func TestSnapshotQueueGoBoundaryProcessesQueuedSnapshot(t *testing.T) {
	testSnapshotQueueProcess(t, false)
}

func TestSnapshotQueueGoBoundaryRejectsReplacedQueuedSnapshot(t *testing.T) {
	testSnapshotQueueProcess(t, true)
}

func testSnapshotQueueProcess(t *testing.T, replace bool) {
	t.Helper()
	directory := t.TempDir()
	source := filepath.Join(t.TempDir(), "snapshot.ndjson")
	body := "{" + `"type":"header","format":"msime-dictionary-snapshot","version":1,"revision":7` + "}\n"
	body += "{" + `"type":"entry","data":{"id":"fixture","kind":"quick","code":"test","word":"合成","weight":1,"revision":1,"updated_at":"2026-09-01T00:00:00Z"}` + "}\n"
	body += "{" + `"type":"overlay","deleted":false,"data":{"id":"fixture","kind":"quick","code":"test","word":"合成","weight":1,"revision":1,"updated_at":"2026-09-01T00:00:00Z"}` + "}\n"
	makeSnapshot := func(body string) []byte {
		digest := sha256.Sum256([]byte(body))
		return []byte(body + `{"type":"footer","records":3,"sha256":"` + hex.EncodeToString(digest[:]) + `"}` + "\n")
	}
	content := makeSnapshot(body)
	if err := os.WriteFile(source, content, 0o600); err != nil {
		t.Fatal(err)
	}
	fileDigest := sha256.Sum256(content)
	version := "local-v1:legacy:" + strings.Repeat("a", 64)
	next := "local-v1:legacy:" + strings.Repeat("b", 64)
	stateData, err := sjson.Marshal(snapshot.State{Version: 1, LocalVersion: &version})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "state.json"), stateData, 0o600); err != nil {
		t.Fatal(err)
	}
	fileSHA := hex.EncodeToString(fileDigest[:])
	enqueued, err := snapshot.Enqueue(directory, source, "account-synthetic", 7, version, fileSHA, true)
	if err != nil {
		t.Fatal(err)
	}
	if replace {
		replacement := makeSnapshot(strings.ReplaceAll(body, "合成", "替换"))
		queuedPath, err := snapshot.SnapshotPath(directory, enqueued.Request.ID)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(queuedPath, replacement, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := snapshot.Inspect(queuedPath); err != nil {
			t.Fatalf("replacement is not a well-formed snapshot: %v", err)
		}
	}
	processor := &snapshotQueueProcessFake{version: version, next: next, fileSHA: fileSHA}
	c := wire.New(wire.Options{})
	defer c.Close()
	snapshotQueueRegister(c, &Deps{SnapshotProcessor: processor})
	staging := filepath.Join(t.TempDir(), "staging")
	payload, err := sjson.Marshal(map[string]any{"operation": "process", "directory": directory, "staging_root": staging, "options": map[string]any{}, "account_id": "account-synthetic"})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := c.Call(context.Background(), "snapshot_queue", payload)
	if replace {
		if err != nil || !strings.Contains(string(raw), `"status":"failed"`) || processor.prepared || processor.activated {
			t.Fatalf("response = %s, err=%v, prepared=%v, activated=%v", raw, err, processor.prepared, processor.activated)
		}
		return
	}
	if err != nil || !strings.Contains(string(raw), `"status":"applied"`) || !processor.prepared || !processor.activated {
		t.Fatalf("response = %s, err=%v, prepared=%v, activated=%v", raw, err, processor.prepared, processor.activated)
	}
}
