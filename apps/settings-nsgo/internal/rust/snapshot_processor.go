//go:build (darwin && !ios) || (linux && !android) || windows

package rust

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"

	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/svc"
)

type hostSnapshotProcessor struct {
	host *hostAPITransport
}

type snapshotPrepareRequest struct {
	Options           json.RawMessage `json:"options"`
	StagingRoot       string          `json:"staging_root"`
	ExpectedVersion   string          `json:"expected_version"`
	Records           int             `json:"records"`
	ActivationID      string          `json:"activation_id,omitempty"`
	KeepLocalLearning bool            `json:"keep_local_learning"`
}

type snapshotResponse struct {
	OK    bool            `json:"ok"`
	Error string          `json:"error"`
	Value json.RawMessage `json:"value"`
}

type snapshotVersionResponse struct {
	Version string `json:"version"`
}

func decodeSnapshotResponse(raw []byte) (json.RawMessage, error) {
	var response snapshotResponse
	if err := json.Unmarshal(raw, &response); err != nil {
		return nil, err
	}
	if !response.OK {
		if response.Error == "" {
			return nil, errors.New("snapshot operation failed")
		}
		return nil, errors.New(response.Error)
	}
	return response.Value, nil
}

func decodeSnapshotVersion(raw []byte) (string, error) {
	value, err := decodeSnapshotResponse(raw)
	if err != nil {
		return "", err
	}
	var response snapshotVersionResponse
	if err := json.Unmarshal(value, &response); err != nil || response.Version == "" {
		return "", errors.New("snapshot version response is invalid")
	}
	return response.Version, nil
}

func (p *hostSnapshotProcessor) version(options []byte) (string, error) {
	if len(options) == 0 {
		return "", errors.New("snapshot options are empty")
	}
	params := append([]byte(nil), options...)
	if err := p.checkEngineRevision(params); err != nil {
		return "", err
	}
	ptr, length := bytesArgForSnapshot(params)
	raw, err := takeCString(p.host.snapshotVersion(ptr, length), p.host.free)
	if err != nil {
		return "", err
	}
	return decodeSnapshotVersion(raw)
}

type snapshotEnginePaths struct {
	Resources    string `json:"resources"`
	UserData     string `json:"user_data"`
	Cache        string `json:"cache"`
	Dictionaries string `json:"dictionaries"`
}

// checkEngineRevision makes the Go snapshot path use the formal Engine ABI when
// the loaded image provides ABI 1.4. Older host-api images retain the existing
// snapshot-version fallback until they are rebuilt with that ABI.
func (p *hostSnapshotProcessor) checkEngineRevision(options []byte) error {
	if p.host.engine == nil || p.host.engine.ABIVersion()&0xffff < 4 {
		return nil
	}
	var paths snapshotEnginePaths
	if err := sjson.Unmarshal(options, &paths); err != nil || paths.Resources == "" || paths.UserData == "" || paths.Cache == "" || paths.Dictionaries == "" {
		return errors.New("snapshot options are invalid")
	}
	_, err := p.host.engine.DictionaryStateRevision(paths.Resources, paths.UserData, paths.Cache, paths.Dictionaries)
	if err != nil {
		return err
	}
	return nil
}

// bytesArgForSnapshot keeps the direct C call sites readable without exposing the transport helper.
func bytesArgForSnapshot(value []byte) (*byte, uintptr) {
	if len(value) == 0 {
		return nil, 0
	}
	return &value[0], uintptr(len(value))
}

func (p *hostSnapshotProcessor) PreviewLocalVersion(options []byte) (string, error) {
	return p.version(options)
}

func (p *hostSnapshotProcessor) DurableLocalVersion(options []byte) (string, error) {
	return p.version(options)
}

type snapshotReader struct {
	file *os.File
	read *bufio.Reader
	ctx  context.Context
}

var snapshotReaders = struct {
	sync.RWMutex
	next    uintptr
	readers map[uintptr]*snapshotReader
}{readers: make(map[uintptr]*snapshotReader)}

var snapshotReaderCallback = sync.OnceValue(func() uintptr {
	return purego.NewCallback(readSnapshotRecord)
})

func registerSnapshotReader(reader *snapshotReader) uintptr {
	snapshotReaders.Lock()
	defer snapshotReaders.Unlock()
	snapshotReaders.next++
	if snapshotReaders.next == 0 {
		snapshotReaders.next++
	}
	id := snapshotReaders.next
	snapshotReaders.readers[id] = reader
	return id
}

func unregisterSnapshotReader(id uintptr) {
	snapshotReaders.Lock()
	delete(snapshotReaders.readers, id)
	snapshotReaders.Unlock()
}

func lookupSnapshotReader(id uintptr) *snapshotReader {
	snapshotReaders.RLock()
	reader := snapshotReaders.readers[id]
	snapshotReaders.RUnlock()
	return reader
}

func readSnapshotRecord(_ purego.CDecl, context uintptr, buffer *byte, capacity uintptr) (result int64) {
	result = -1
	defer func() {
		if recover() != nil {
			result = -1
		}
	}()
	reader := lookupSnapshotReader(context)
	if reader == nil || buffer == nil || capacity == 0 || capacity > uintptr(^uint(0)>>1) {
		return result
	}
	if err := reader.ctx.Err(); err != nil {
		return result
	}
	line, err := reader.read.ReadBytes('\n')
	if errors.Is(err, io.EOF) && len(line) == 0 {
		return 0
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return result
	}
	if len(line) > 0 && line[len(line)-1] == '\n' {
		line = line[:len(line)-1]
	}
	if len(line) == 0 || (len(line) > 0 && line[len(line)-1] == '\r') || uintptr(len(line)) > capacity {
		return result
	}
	copy(unsafeBytes(buffer, int(capacity))[:len(line)], line)
	return int64(len(line))
}

// unsafeBytes is isolated so the callback's C memory copy remains visibly bounded.
func unsafeBytes(pointer *byte, length int) []byte {
	return unsafe.Slice(pointer, length)
}

func (p *hostSnapshotProcessor) PrepareSnapshot(ctx context.Context, request svc.SnapshotPrepareRequest) (svc.PreparedSnapshot, error) {
	file, err := storage.OpenPrivateFileIn(request.SnapshotPath)
	if err != nil {
		return svc.PreparedSnapshot{}, err
	}
	reader := &snapshotReader{file: file, read: bufio.NewReaderSize(file, 65_536), ctx: ctx}
	contextID := registerSnapshotReader(reader)
	defer func() {
		unregisterSnapshotReader(contextID)
		file.Close()
	}()
	options := append([]byte(nil), request.Options...)
	prepare := snapshotPrepareRequest{Options: options, StagingRoot: request.StagingRoot, ExpectedVersion: request.ExpectedDigest, Records: request.EngineRecords, ActivationID: request.ActivationID, KeepLocalLearning: request.KeepLocalLearning}
	payload, err := sjson.Marshal(prepare)
	if err != nil {
		return svc.PreparedSnapshot{}, err
	}
	ptr, length := bytesArgForSnapshot(payload)
	raw, err := takeCString(p.host.snapshotPrepare(ptr, length, snapshotReaderCallback(), contextID), p.host.free)
	if err != nil {
		return svc.PreparedSnapshot{}, err
	}
	value, err := decodeSnapshotResponse(raw)
	if err != nil {
		return svc.PreparedSnapshot{}, err
	}
	var prepared struct {
		Handle uint64 `json:"handle"`
	}
	if err := json.Unmarshal(value, &prepared); err != nil || prepared.Handle == 0 {
		return svc.PreparedSnapshot{}, errors.New("snapshot prepare response is invalid")
	}
	handle := prepared.Handle
	return svc.PreparedSnapshot{
		Activate: func(expectedDigest string) (string, error) {
			digest := []byte(expectedDigest)
			ptr, length := bytesArgForSnapshot(digest)
			raw, err := takeCString(p.host.snapshotActivate(handle, ptr, length), p.host.free)
			if err != nil {
				return "", err
			}
			if _, err := decodeSnapshotResponse(raw); err != nil {
				return "", err
			}
			return p.version(options)
		},
		Discard: func() error {
			raw, err := takeCString(p.host.snapshotDiscard(handle), p.host.free)
			if err != nil {
				return err
			}
			_, err = decodeSnapshotResponse(raw)
			return err
		},
	}, nil
}
