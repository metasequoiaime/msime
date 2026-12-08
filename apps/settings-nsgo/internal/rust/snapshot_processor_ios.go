//go:build ios

package rust

/*
#cgo CFLAGS: -I${SRCDIR}/../../../../crates/host-api/include
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include "msime_client.h"

extern intptr_t msimeGoSnapshotNext(void *context, uint8_t *buffer, size_t capacity);

static intptr_t msimeGoSnapshotNextBridge(void *context, uint8_t *buffer, size_t capacity) {
	return msimeGoSnapshotNext(context, buffer, capacity);
}

static char *msimeGoSnapshotPrepare(const uint8_t *request, size_t length, uintptr_t context) {
	return msime_client_snapshot_prepare(request, length, msimeGoSnapshotNextBridge, (void *)context);
}
*/
import "C"

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"runtime/cgo"
	"unsafe"

	"msime/core/base/sjson"
	"msime/core/svc"
)

const iosSnapshotLineLimit = 65_536

type iosSnapshotReader struct {
	ctx  context.Context
	read *bufio.Reader
	file *os.File
}

//export msimeGoSnapshotNext
func msimeGoSnapshotNext(contextPointer unsafe.Pointer, buffer *C.uint8_t, capacity C.size_t) C.intptr_t {
	if contextPointer == nil || buffer == nil || capacity == 0 || uint64(capacity) > uint64(int(^uint(0)>>1)) {
		return -1
	}
	reader, ok := cgo.Handle(uintptr(contextPointer)).Value().(*iosSnapshotReader)
	if !ok || reader.ctx.Err() != nil {
		return -1
	}
	line, err := reader.read.ReadBytes('\n')
	if errors.Is(err, io.EOF) && len(line) == 0 {
		return 0
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return -1
	}
	if len(line) > 0 && line[len(line)-1] == '\n' {
		line = line[:len(line)-1]
	}
	if len(line) == 0 || line[len(line)-1] == '\r' || len(line) > iosSnapshotLineLimit || len(line) > int(capacity) {
		return -1
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(buffer)), int(capacity)), line)
	return C.intptr_t(len(line))
}

type iosSnapshotPrepareRequest struct {
	Options           json.RawMessage `json:"options"`
	StagingRoot       string          `json:"staging_root"`
	ExpectedVersion   string          `json:"expected_version"`
	Records           int             `json:"records"`
	ActivationID      string          `json:"activation_id,omitempty"`
	KeepLocalLearning bool            `json:"keep_local_learning"`
}

type iosSnapshotProcessor struct{ transport *cgoTransport }

var _ svc.SnapshotProcessor = iosSnapshotProcessor{}

func (t *cgoTransport) SnapshotProcessor() svc.SnapshotProcessor {
	return iosSnapshotProcessor{transport: t}
}

func (p iosSnapshotProcessor) version(options []byte) (string, error) {
	if len(options) == 0 {
		return "", errors.New("snapshot options are empty")
	}
	if p.transport.closed.Load() {
		return "", ErrClosed
	}
	requestPointer := C.CBytes(options)
	defer C.free(requestPointer)
	out := C.msime_client_snapshot_version((*C.uint8_t)(requestPointer), C.size_t(len(options)))
	if out == nil {
		return "", errors.New("rust: msime_client_snapshot_version returned a null envelope")
	}
	defer C.msime_client_string_free(out)
	data := C.GoBytes(unsafe.Pointer(out), C.int(C.strlen(out)))
	envelope, err := parseEnvelope(data)
	if err != nil {
		return "", err
	}
	if !envelope.OK {
		return "", envelope.Err
	}
	var value struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(envelope.Value, &value); err != nil || value.Version == "" {
		return "", errors.New("rust: invalid snapshot version result")
	}
	return value.Version, nil
}

func (p iosSnapshotProcessor) PreviewLocalVersion(options []byte) (string, error) {
	return p.version(options)
}

func (p iosSnapshotProcessor) DurableLocalVersion(options []byte) (string, error) {
	return p.version(options)
}

func (p iosSnapshotProcessor) PrepareSnapshot(ctx context.Context, request svc.SnapshotPrepareRequest) (svc.PreparedSnapshot, error) {
	if p.transport.closed.Load() {
		return svc.PreparedSnapshot{}, ErrClosed
	}
	file, err := os.Open(request.SnapshotPath)
	if err != nil {
		return svc.PreparedSnapshot{}, err
	}
	reader := &iosSnapshotReader{ctx: ctx, read: bufio.NewReaderSize(file, iosSnapshotLineLimit), file: file}
	handle := cgo.NewHandle(reader)
	defer func() {
		handle.Delete()
		file.Close()
	}()
	payload, err := sjson.Marshal(iosSnapshotPrepareRequest{
		Options:           request.Options,
		StagingRoot:       request.StagingRoot,
		ExpectedVersion:   request.ExpectedDigest,
		Records:           request.EngineRecords,
		ActivationID:      request.ActivationID,
		KeepLocalLearning: request.KeepLocalLearning,
	})
	if err != nil {
		return svc.PreparedSnapshot{}, err
	}
	requestPointer := C.CBytes(payload)
	defer C.free(requestPointer)
	out := C.msimeGoSnapshotPrepare((*C.uint8_t)(requestPointer), C.size_t(len(payload)), C.uintptr_t(handle))
	if out == nil {
		return svc.PreparedSnapshot{}, errors.New("rust: msime_client_snapshot_prepare returned a null envelope")
	}
	defer C.msime_client_string_free(out)
	data := C.GoBytes(unsafe.Pointer(out), C.int(C.strlen(out)))
	envelope, err := parseEnvelope(data)
	if err != nil {
		return svc.PreparedSnapshot{}, err
	}
	if !envelope.OK {
		return svc.PreparedSnapshot{}, envelope.Err
	}
	var value struct {
		Handle uint64 `json:"handle"`
	}
	if err := json.Unmarshal(envelope.Value, &value); err != nil || value.Handle == 0 {
		return svc.PreparedSnapshot{}, errors.New("rust: invalid snapshot prepare result")
	}
	preparedHandle := value.Handle
	options := append([]byte(nil), request.Options...)
	return svc.PreparedSnapshot{
		Activate: func(expectedDigest string) (string, error) {
			if p.transport.closed.Load() {
				return "", ErrClosed
			}
			digestPointer := C.CBytes([]byte(expectedDigest))
			defer C.free(digestPointer)
			result := C.msime_client_snapshot_activate(C.uint64_t(preparedHandle), (*C.uint8_t)(digestPointer), C.size_t(len(expectedDigest)))
			if result == nil {
				return "", errors.New("rust: msime_client_snapshot_activate returned a null envelope")
			}
			defer C.msime_client_string_free(result)
			bytes := C.GoBytes(unsafe.Pointer(result), C.int(C.strlen(result)))
			response, err := parseEnvelope(bytes)
			if err != nil {
				return "", err
			}
			if !response.OK {
				return "", response.Err
			}
			return p.version(options)
		},
		Discard: func() error {
			if p.transport.closed.Load() {
				return ErrClosed
			}
			result := C.msime_client_snapshot_discard(C.uint64_t(preparedHandle))
			if result == nil {
				return errors.New("rust: msime_client_snapshot_discard returned a null envelope")
			}
			defer C.msime_client_string_free(result)
			bytes := C.GoBytes(unsafe.Pointer(result), C.int(C.strlen(result)))
			response, err := parseEnvelope(bytes)
			if err != nil {
				return err
			}
			if !response.OK {
				return response.Err
			}
			return nil
		},
	}, nil
}
