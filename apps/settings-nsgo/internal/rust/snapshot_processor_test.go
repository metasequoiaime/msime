//go:build (darwin && !ios) || (linux && !android) || windows

package rust

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ebitengine/purego"

	"msime/core/base/sjson"
	"msime/core/svc"
)

func TestReadSnapshotRecordStreamsLinesAndEOF(t *testing.T) {
	const position = `{"type":"position","data":{"context":"abc","code":"abc","word":"合成","position":1}}`
	const selection = `{"type":"selection","data":{"context":"abc","code":"abc","word":"合成","count":1}}`
	const document = `{"type":"header"}` + "\n" + `{"type":"entry"}` + "\n" + position + "\n" + selection + "\n" + `{"type":"footer"}` + "\n"
	file, err := os.CreateTemp(t.TempDir(), "snapshot.ndjson")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString(document); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	file, err = os.Open(file.Name())
	if err != nil {
		t.Fatal(err)
	}
	reader := newSnapshotReader(context.Background(), file, snapshotFixtureDigest(document))
	contextID := registerSnapshotReader(reader)
	defer func() {
		unregisterSnapshotReader(contextID)
		file.Close()
	}()
	buffer := make([]byte, 128)
	if got := readSnapshotRecord(purego.CDecl{}, contextID, &buffer[0], uintptr(len(buffer))); got <= 0 || string(buffer[:got]) != position {
		t.Fatalf("first callback = %d %q", got, buffer[:maxInt64Slice(got)])
	}
	if got := readSnapshotRecord(purego.CDecl{}, contextID, &buffer[0], uintptr(len(buffer))); got <= 0 || string(buffer[:got]) != selection {
		t.Fatalf("second callback = %d %q", got, buffer[:maxInt64Slice(got)])
	}
	if got := readSnapshotRecord(purego.CDecl{}, contextID, &buffer[0], uintptr(len(buffer))); got != 0 {
		t.Fatalf("EOF callback = %d", got)
	}
}

func TestReadSnapshotRecordRejectsReplacedFileAtEOF(t *testing.T) {
	const record = `{"type":"position"}` + "\n"
	const inspected = record + `{"type":"footer","records":1}` + "\n"
	const replaced = record + `{"type":"footer","records":2}` + "\n"
	path := filepath.Join(t.TempDir(), "snapshot.ndjson")
	if err := os.WriteFile(path, []byte(replaced), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	reader := newSnapshotReader(context.Background(), file, snapshotFixtureDigest(inspected))
	contextID := registerSnapshotReader(reader)
	defer unregisterSnapshotReader(contextID)
	buffer := make([]byte, 128)
	if got := readSnapshotRecord(purego.CDecl{}, contextID, &buffer[0], uintptr(len(buffer))); got <= 0 {
		t.Fatalf("callback did not stream the first line: %d", got)
	}
	if got := readSnapshotRecord(purego.CDecl{}, contextID, &buffer[0], uintptr(len(buffer))); got != -1 {
		t.Fatalf("replacement returned %d at EOF, want stream failure", got)
	}
}

func snapshotFixtureDigest(text string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(text)))
}

func TestSnapshotPrepareRequestKeepsOptionsAsObject(t *testing.T) {
	payload, err := sjson.Marshal(snapshotPrepareRequest{
		Options:           json.RawMessage(`{"resources":"/synthetic/resources","user_data":"/synthetic/user","cache":"/synthetic/cache","dictionaries":"/synthetic/dictionaries"}`),
		StagingRoot:       "/synthetic/staging",
		ExpectedVersion:   strings.Repeat("a", 64),
		Records:           3,
		ActivationID:      "synthetic-id",
		KeepLocalLearning: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatal(err)
	}
	if _, ok := decoded["options"].(map[string]any); !ok {
		t.Fatalf("options = %#v, want object", decoded["options"])
	}
}

func TestHostSnapshotProcessorOwnsPreparedHandleLifecycle(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "snapshot.ndjson")
	const record = `{"type":"overlay","deleted":false,"data":{"kind":"quick","code":"test","word":"合成","weight":1}}`
	const document = `{"type":"header"}` + "\n" + `{"type":"entry"}` + "\n" + record + "\n" + `{"type":"footer"}` + "\n"
	if err := os.WriteFile(path, []byte(document), 0o600); err != nil {
		t.Fatal(err)
	}
	var prepareCalled, activateCalled, discardCalled bool
	response := func(value string) *byte {
		data := append([]byte(value), 0)
		return &data[0]
	}
	host := &hostAPITransport{
		free: func(*byte) {},
		snapshotVersion: func(*byte, uintptr) *byte {
			return response(`{"ok":true,"value":{"version":"` + strings.Repeat("a", 64) + `","generation":"legacy"}}`)
		},
		snapshotPrepare: func(_ *byte, length uintptr, _ uintptr, contextID uintptr) *byte {
			prepareCalled = length > 0
			buffer := make([]byte, 128)
			got := readSnapshotRecord(purego.CDecl{}, contextID, &buffer[0], uintptr(len(buffer)))
			if got <= 0 || string(buffer[:got]) != record {
				t.Errorf("native callback's first record = %d %q", got, buffer[:maxInt64Slice(got)])
			}
			if got := readSnapshotRecord(purego.CDecl{}, contextID, &buffer[0], uintptr(len(buffer))); got != 0 {
				t.Errorf("native callback EOF = %d", got)
			}
			return response(`{"ok":true,"value":{"handle":7,"source_version":"` + strings.Repeat("a", 64) + `"}}`)
		},
		snapshotActivate: func(handle uint64, _ *byte, length uintptr) *byte {
			activateCalled = handle == 7 && length == 64
			return response(`{"ok":true,"value":{"activated":true}}`)
		},
		snapshotDiscard: func(handle uint64) *byte {
			discardCalled = handle == 7
			return response(`{"ok":true,"value":{"discarded":true}}`)
		},
	}
	processor := &hostSnapshotProcessor{host: host}
	options := []byte(`{"resources":"/synthetic/resources","user_data":"/synthetic/user","cache":"/synthetic/cache","dictionaries":"/synthetic/dictionaries"}`)
	if got, err := processor.PreviewLocalVersion(options); err != nil || got != "local-v1:legacy:"+strings.Repeat("a", 64) {
		t.Fatalf("legacy processor version = %q, err = %v", got, err)
	}
	prepared, err := processor.PrepareSnapshot(context.Background(), svc.SnapshotPrepareRequest{
		Options:     options,
		StagingRoot: "/synthetic/staging", SnapshotPath: path, SnapshotSHA256: snapshotFixtureDigest(document),
		ExpectedDigest: strings.Repeat("a", 64), EngineRecords: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := prepared.Activate(strings.Repeat("a", 64)); err != nil {
		t.Fatal(err)
	}
	if err := prepared.Discard(); err != nil {
		t.Fatal(err)
	}
	if !prepareCalled || !activateCalled || !discardCalled {
		t.Fatalf("lifecycle calls = prepare=%v activate=%v discard=%v", prepareCalled, activateCalled, discardCalled)
	}
}

func maxInt64Slice(value int64) int {
	if value < 0 {
		return 0
	}
	return int(value)
}
