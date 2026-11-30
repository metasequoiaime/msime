//go:build (darwin && !ios) || (linux && !android) || windows

package rust

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"hash"
	"io"
	"os"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"

	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/dictionary/snapshot"
	"msime/core/engine"
	"msime/core/svc"
)

type hostSnapshotProcessor struct {
	host        *hostAPITransport
	readVersion func(snapshot.VersionPaths) (string, error)
	stage       func(engine.SnapshotStagePaths, string, string, uint32, uint32, engine.SnapshotRecordStream) (engine.SnapshotStagePaths, error)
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
	Version    string `json:"version"`
	Generation string `json:"generation"`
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
	if err := json.Unmarshal(value, &response); err != nil {
		return "", errors.New("snapshot version response is invalid")
	}
	return snapshot.LocalVersion(response.Generation, response.Version)
}

func (p *hostSnapshotProcessor) version(options []byte) (string, error) {
	if len(options) == 0 {
		return "", errors.New("snapshot options are empty")
	}
	if p.readVersion != nil {
		paths, err := svc.SnapshotVersionPaths(options)
		if err != nil {
			return "", err
		}
		return p.readVersion(paths)
	}
	if p.host.snapshotVersion == nil {
		return "", errors.New("snapshot version unavailable")
	}
	params := append([]byte(nil), options...)
	ptr, length := bytesArgForSnapshot(params)
	raw, err := takeCString(p.host.snapshotVersion(ptr, length), p.host.free)
	if err != nil {
		return "", err
	}
	return decodeSnapshotVersion(raw)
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
	read     *bufio.Reader
	limit    *io.LimitedReader
	hash     hash.Hash
	expected string
	ctx      context.Context
}

func newSnapshotReader(ctx context.Context, file *os.File, expected string) *snapshotReader {
	limit := &io.LimitedReader{R: file, N: int64(snapshot.MaxBytes) + 1}
	digest := sha256.New()
	return &snapshotReader{
		read:  bufio.NewReaderSize(io.TeeReader(limit, digest), snapshot.MaxLineBytes+1),
		limit: limit, hash: digest, expected: expected, ctx: ctx,
	}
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
	return reader.next(unsafeBytes(buffer, int(capacity)))
}

func (reader *snapshotReader) next(buffer []byte) int64 {
	for reader.ctx.Err() == nil {
		line, err := reader.read.ReadSlice('\n')
		if errors.Is(err, io.EOF) && len(line) == 0 {
			// Engine 只有在收到成功 EOF 时才提交暂存事务。
			if reader.limit.N == 0 || hex.EncodeToString(reader.hash.Sum(nil)) != reader.expected {
				return -1
			}
			return 0
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return -1
		}
		if len(line) > 0 && line[len(line)-1] == '\n' {
			line = line[:len(line)-1]
		}
		if len(line) == 0 || line[len(line)-1] == '\r' || len(line) > len(buffer) {
			return -1
		}
		var record hostSnapshotRecord
		if err := json.Unmarshal(line, &record); err != nil {
			return -1
		}
		switch record.Type {
		case "header", "entry", "footer":
			continue
		case "overlay", "position", "selection":
			return int64(copy(buffer, line))
		default:
			return -1
		}
	}
	return -1
}

// unsafeBytes is isolated so the callback's C memory copy remains visibly bounded.
func unsafeBytes(pointer *byte, length int) []byte {
	return unsafe.Slice(pointer, length)
}

func (p *hostSnapshotProcessor) PrepareSnapshot(ctx context.Context, request svc.SnapshotPrepareRequest) (svc.PreparedSnapshot, error) {
	if p.stage != nil {
		return p.prepareEngineSnapshot(ctx, request)
	}
	file, err := storage.OpenPrivateFileIn(request.SnapshotPath)
	if err != nil {
		return svc.PreparedSnapshot{}, err
	}
	reader := newSnapshotReader(ctx, file, request.SnapshotSHA256)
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
			if err := p.activate(handle, expectedDigest); err != nil {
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

func (p *hostSnapshotProcessor) activate(handle uint64, expectedDigest string) error {
	digest := []byte(expectedDigest)
	ptr, length := bytesArgForSnapshot(digest)
	var result *byte
	if p.host.snapshotPublish != nil {
		result = p.host.snapshotPublish(handle, ptr, length, snapshotPublishCallback())
	} else {
		result = p.host.snapshotActivate(handle, ptr, length)
	}
	raw, err := takeCString(result, p.host.free)
	if err != nil {
		return err
	}
	_, err = decodeSnapshotResponse(raw)
	return err
}
