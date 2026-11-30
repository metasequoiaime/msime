//go:build (darwin && !ios) || (linux && !android) || windows

package rust

import (
	"context"
	"errors"
	"path/filepath"
	"sync"

	"msime/core/base/storage"
	"msime/core/dictionary/snapshot"
	"msime/core/engine"
	"msime/core/svc"
)

type snapshotStageReader struct {
	reader    *snapshotReader
	remaining int
	complete  bool
}

func (r *snapshotStageReader) next(buffer []byte) int64 {
	for {
		n := r.reader.next(buffer)
		if n < 0 {
			return -1
		}
		if n == 0 {
			r.complete = r.remaining == 0
			if !r.complete {
				return -1
			}
			return 0
		}
		if r.remaining == 0 {
			return -1
		}
		r.remaining--
		record, err := convertSnapshotRecord(buffer[:n])
		if err != nil || len(record) > len(buffer) {
			return -1
		}
		if len(record) > 0 {
			return int64(copy(buffer, record))
		}
	}
}

func (p *hostSnapshotProcessor) prepareEngineSnapshot(ctx context.Context, request svc.SnapshotPrepareRequest) (svc.PreparedSnapshot, error) {
	if request.EngineRecords < 0 || request.EngineRecords > snapshot.MaxRecords {
		return svc.PreparedSnapshot{}, errors.New("invalid snapshot bounds")
	}
	options := append([]byte(nil), request.Options...)
	checkVersion := func() error {
		version, err := p.version(options)
		if err != nil {
			return err
		}
		_, digest, ok := snapshot.SplitLocalVersion(version)
		if !ok || digest != request.ExpectedDigest {
			return errors.New("snapshot source changed")
		}
		return nil
	}
	if err := checkVersion(); err != nil {
		return svc.PreparedSnapshot{}, err
	}
	paths, contentID, schemes, err := svc.SnapshotStageConfiguration(options)
	if err != nil {
		return svc.PreparedSnapshot{}, err
	}
	scratch, discard, err := snapshot.CreateStagingDirectory(request.StagingRoot, paths)
	if err != nil {
		return svc.PreparedSnapshot{}, err
	}
	prepared := false
	defer func() {
		if !prepared {
			_ = discard()
		}
	}()
	file, err := storage.OpenPrivateFileIn(request.SnapshotPath)
	if err != nil {
		return svc.PreparedSnapshot{}, err
	}
	defer file.Close()
	reader := snapshotStageReader{
		reader:    newSnapshotReader(ctx, file, request.SnapshotSHA256),
		remaining: request.EngineRecords,
	}
	generation := filepath.Join(scratch, "generation")
	active := engine.SnapshotStagePaths(paths)
	result, err := p.stage(active, generation, contentID, uint32(max(1, request.EngineRecords)), schemes, reader.next)
	if err != nil {
		return svc.PreparedSnapshot{}, err
	}
	if !reader.complete {
		return svc.PreparedSnapshot{}, errors.New("snapshot stream did not reach verified EOF")
	}
	if request.ActivationID != "" {
		if err := snapshot.WriteActivationReceipt(result.UserData, request.ActivationID); err != nil {
			return svc.PreparedSnapshot{}, err
		}
	}
	if err := checkVersion(); err != nil {
		return svc.PreparedSnapshot{}, err
	}
	prepared = true
	var mu sync.Mutex
	var consumed bool
	return svc.PreparedSnapshot{
		Activate: func(expectedDigest string) (string, error) {
			mu.Lock()
			defer mu.Unlock()
			if consumed {
				return "", errors.New("snapshot preparation consumed")
			}
			if expectedDigest != request.ExpectedDigest {
				return "", errors.New("snapshot source changed")
			}
			if err := p.host.engine.SnapshotActivate(active, result, expectedDigest, schemes, request.KeepLocalLearning, publishSnapshot); err != nil {
				return "", err
			}
			consumed = true
			_ = discard()
			return p.version(options)
		},
		Discard: func() error {
			mu.Lock()
			defer mu.Unlock()
			consumed = true
			return discard()
		},
	}, nil
}
