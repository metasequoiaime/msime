package svc

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/dictionary/snapshot"
	"msime/core/router"
	"msime/core/wire"
)

const snapshotQueueRequestLimit = 2 * 1024 * 1024

type snapshotQueueRequest struct {
	sjson.DenyUnknownFields
	Action map[string]any `json:"action"`
}

type snapshotQueueOperation struct {
	Operation string `json:"operation"`
}

type snapshotQueueCancelAction struct {
	sjson.DenyUnknownFields
	Operation string `json:"operation"`
	Directory string `json:"directory"`
	AccountID string `json:"account_id"`
}

type snapshotQueueStateAction struct {
	sjson.DenyUnknownFields
	Operation    string          `json:"operation"`
	Directory    string          `json:"directory"`
	Options      json.RawMessage `json:"options"`
	Acknowledge  bool            `json:"acknowledge"`
	SkipWhenIdle bool            `json:"skip_when_idle"`
}

type snapshotQueueImportAction struct {
	sjson.DenyUnknownFields
	Operation string `json:"operation"`
	Directory string `json:"directory"`
}

type snapshotQueueEnqueueAction struct {
	sjson.DenyUnknownFields
	Operation            string `json:"operation"`
	Directory            string `json:"directory"`
	Source               string `json:"source"`
	AccountID            string `json:"account_id"`
	CloudRevision        int64  `json:"cloud_revision"`
	ExpectedLocalVersion string `json:"expected_local_version"`
	FileSHA256           string `json:"file_sha256"`
	KeepLocalLearning    bool   `json:"keep_local_learning"`
}

type snapshotQueueProcessAction struct {
	sjson.DenyUnknownFields
	Operation    string          `json:"operation"`
	Directory    string          `json:"directory"`
	StagingRoot  string          `json:"staging_root"`
	Options      json.RawMessage `json:"options"`
	AccountID    *string         `json:"account_id"`
	SkipWhenIdle bool            `json:"skip_when_idle"`
}

func init() { addArea("snapshot_queue", snapshotQueueRegister) }

func snapshotQueueRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "snapshot_queue",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return snapshotQueue(r, d) })
}

func snapshotQueue(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > snapshotQueueRequestLimit {
		return Err("snapshot_invalid", nil)
	}
	var request snapshotQueueRequest
	wrapped := sjson.Unmarshal(r.Params, &request) == nil && request.Action != nil
	operationBytes := r.Params
	if wrapped {
		var err error
		operationBytes, err = sjson.Marshal(request.Action)
		if err != nil {
			return Err("snapshot_invalid", nil)
		}
	} else {
		operationBytes = r.Params
	}
	var operation snapshotQueueOperation
	if sjson.Unmarshal(operationBytes, &operation) != nil || !snapshotQueueKnownOperation(operation.Operation) {
		return Err("snapshot_invalid", nil)
	}
	var cancel snapshotQueueCancelAction
	if sjson.Unmarshal(operationBytes, &cancel) == nil && cancel.Operation == "cancel" {
		state, err := snapshot.Cancel(cancel.Directory, cancel.AccountID)
		if err == nil {
			return OK(state)
		}
		return Err(snapshotQueueErrorCode(err), nil)
	}
	var imported snapshotQueueImportAction
	if sjson.Unmarshal(operationBytes, &imported) == nil && imported.Operation == "import_android_v1" {
		converted, state, err := snapshot.ImportAndroidV1(imported.Directory)
		if err != nil {
			return Err(snapshotQueueErrorCode(err), nil)
		}
		return OK(map[string]any{"imported": converted, "state": state})
	}
	var enqueued snapshotQueueEnqueueAction
	if sjson.Unmarshal(operationBytes, &enqueued) == nil && enqueued.Operation == "enqueue" {
		state, err := snapshot.Enqueue(enqueued.Directory, enqueued.Source, enqueued.AccountID, enqueued.CloudRevision, enqueued.ExpectedLocalVersion, enqueued.FileSHA256, enqueued.KeepLocalLearning)
		if err != nil {
			return Err(snapshotQueueErrorCode(err), nil)
		}
		return OK(state)
	}
	var processed snapshotQueueProcessAction
	if d.SnapshotQueueEngine != nil && sjson.Unmarshal(operationBytes, &processed) == nil && processed.Operation == "process" {
		answer, err := d.SnapshotQueueEngine.SnapshotQueue(operationBytes)
		if err != nil {
			return Err("snapshot_unavailable", nil)
		}
		return answer
	}
	if d.SnapshotProcessor != nil && sjson.Unmarshal(operationBytes, &processed) == nil && processed.Operation == "process" {
		return snapshotQueueProcess(r, d.SnapshotProcessor, processed)
	}
	var stateAction snapshotQueueStateAction
	if sjson.Unmarshal(operationBytes, &stateAction) == nil && stateAction.Operation == "state" {
		state, err := snapshot.Read(stateAction.Directory)
		if err != nil {
			return Err(snapshotQueueErrorCode(err), nil)
		}
		idle := state.Request == nil || (state.Request.Status != snapshot.StatusQueued && state.Request.Status != snapshot.StatusPreparing)
		if stateAction.SkipWhenIdle && idle {
			if stateAction.Acknowledge {
				state, err = snapshot.TakeState(stateAction.Directory)
				if err != nil {
					return Err(snapshotQueueErrorCode(err), nil)
				}
			}
			return OK(state)
		}
		var reader SnapshotVersionReader
		if d.SnapshotProcessor != nil {
			reader = d.SnapshotProcessor
		} else {
			reader = d.SnapshotVersionReader
		}
		if reader == nil {
			return snapshotQueueRust(r, d.Rust)
		}
		if len(stateAction.Options) == 0 || string(stateAction.Options) == "null" {
			return Err("snapshot_invalid", nil)
		}
		version, err := reader.PreviewLocalVersion(stateAction.Options)
		if err != nil {
			return Err("snapshot_unavailable", nil)
		}
		if err := snapshot.PublishLocalVersion(stateAction.Directory, version); err != nil {
			return Err(snapshotQueueErrorCode(err), nil)
		}
		if stateAction.Acknowledge {
			state, err = snapshot.TakeState(stateAction.Directory)
			if err != nil {
				return Err(snapshotQueueErrorCode(err), nil)
			}
		} else {
			state, err = snapshot.Read(stateAction.Directory)
			if err != nil {
				return Err(snapshotQueueErrorCode(err), nil)
			}
		}
		return OK(state)
	}
	return snapshotQueueRust(r, d.Rust)
}

func snapshotQueueKnownOperation(operation string) bool {
	switch operation {
	case "state", "enqueue", "cancel", "process", "import_android_v1":
		return true
	default:
		return false
	}
}

func snapshotQueueRust(r *Request, rust router.Caller) []byte {
	if rust == nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	answer, err := rust.Call(context.WithoutCancel(r.Ctx), "snapshot_queue", r.Params)
	if err != nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	return answer
}

func snapshotQueueProcess(r *Request, processor SnapshotProcessor, action snapshotQueueProcessAction) []byte {
	if len(action.Options) == 0 || string(action.Options) == "null" || len(action.StagingRoot) == 0 || !pathtrust.IsAbs(action.StagingRoot) {
		return Err("snapshot_invalid", nil)
	}
	state, err := snapshot.Read(action.Directory)
	if err != nil {
		return Err(snapshotQueueErrorCode(err), nil)
	}
	if action.SkipWhenIdle && (state.Request == nil || (state.Request.Status != snapshot.StatusQueued && state.Request.Status != snapshot.StatusPreparing)) {
		return OK(state)
	}
	preview, err := processor.PreviewLocalVersion(action.Options)
	if err != nil {
		return Err("snapshot_unavailable", nil)
	}
	if err := snapshot.PublishLocalVersion(action.Directory, preview); err != nil {
		return Err(snapshotQueueErrorCode(err), nil)
	}
	worker, err := snapshot.AcquireWorker(action.Directory)
	if err != nil {
		return Err(snapshotQueueErrorCode(err), nil)
	}
	defer worker.Close()
	request, err := worker.Claim(action.AccountID)
	if err != nil {
		return Err(snapshotQueueErrorCode(err), nil)
	}
	if request == nil {
		state, err := snapshot.Read(action.Directory)
		if err != nil {
			return Err(snapshotQueueErrorCode(err), nil)
		}
		return OK(state)
	}
	current, err := processor.DurableLocalVersion(action.Options)
	if err != nil {
		return Err("snapshot_unavailable", nil)
	}
	if request.ExpectedLocalVersion != current {
		_, err := worker.Complete(request.ID, current, action.AccountID, func() (string, error) { return current, nil })
		if err != nil {
			return Err(snapshotQueueErrorCode(err), nil)
		}
		state, err := snapshot.Read(action.Directory)
		if err != nil {
			return Err(snapshotQueueErrorCode(err), nil)
		}
		return OK(state)
	}
	path, err := snapshot.SnapshotPath(action.Directory, request.ID)
	if err != nil {
		return Err(snapshotQueueErrorCode(err), nil)
	}
	metadata, err := snapshot.Inspect(path)
	if err != nil || metadata.FileSHA256 != request.FileSHA256 {
		if failErr := worker.Fail(request.ID); failErr != nil {
			return Err(snapshotQueueErrorCode(failErr), nil)
		}
		state, readErr := snapshot.Read(action.Directory)
		if readErr != nil {
			return Err(snapshotQueueErrorCode(readErr), nil)
		}
		return OK(state)
	}
	prepared, err := processor.PrepareSnapshot(r.Ctx, SnapshotPrepareRequest{
		Options: action.Options, StagingRoot: action.StagingRoot, SnapshotPath: path,
		SnapshotSHA256: request.FileSHA256,
		ExpectedDigest: strings.Split(request.ExpectedLocalVersion, ":")[2], EngineRecords: metadata.EngineRecords,
		ActivationID: request.ID.String(), KeepLocalLearning: request.KeepsLocalLearning(),
	})
	if err != nil {
		latest, latestErr := processor.DurableLocalVersion(action.Options)
		if latestErr == nil && latest != current {
			_, completeErr := worker.Complete(request.ID, latest, action.AccountID, func() (string, error) { return latest, nil })
			if completeErr != nil {
				return Err(snapshotQueueErrorCode(completeErr), nil)
			}
		} else if failErr := worker.Fail(request.ID); failErr != nil {
			return Err(snapshotQueueErrorCode(failErr), nil)
		}
		state, readErr := snapshot.Read(action.Directory)
		if readErr != nil {
			return Err(snapshotQueueErrorCode(readErr), nil)
		}
		return OK(state)
	}
	if prepared.Activate == nil || prepared.Discard == nil {
		if prepared.Discard != nil {
			_ = prepared.Discard()
		}
		return Err("snapshot_unavailable", nil)
	}
	consumed := false
	_, err = worker.Complete(request.ID, current, action.AccountID, func() (string, error) {
		next, activateErr := prepared.Activate(strings.Split(request.ExpectedLocalVersion, ":")[2])
		if activateErr == nil {
			consumed = true
		}
		return next, activateErr
	})
	if !consumed {
		_ = prepared.Discard()
	}
	if err != nil {
		return Err(snapshotQueueErrorCode(err), nil)
	}
	state, err = snapshot.Read(action.Directory)
	if err != nil {
		return Err(snapshotQueueErrorCode(err), nil)
	}
	return OK(state)
}

func snapshotQueueErrorCode(err error) string {
	switch {
	case errors.Is(err, snapshot.ErrInvalid):
		return "snapshot_invalid"
	case errors.Is(err, snapshot.ErrBusy):
		return "snapshot_busy"
	case errors.Is(err, snapshot.ErrConflict):
		return "snapshot_conflict"
	case errors.Is(err, snapshot.ErrUnavailable):
		return "snapshot_unavailable"
	default:
		return "snapshot_unavailable"
	}
}
