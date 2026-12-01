package svc

import (
	"errors"

	"msime/core/account"
	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/base/text"
)

func cloudDictionaryRestoreFile(r *Request, d *Deps, call cloudDictionaryCall, operation string) []byte {
	if call.SnapshotDir == nil {
		return Err("invalid_cloud_dictionary", nil)
	}
	var path, expectedSHA256 string
	var revision int64
	preview := operation == "snapshot_restore_preview_file"
	if preview {
		var action struct {
			_         serde.Serde `serde:"RestorePreview,deny_unknown_fields"`
			Operation string      `serde:"operation"`
			Path      string      `serde:"path"`
		}
		if serde.Parse(call.Action, &action) != nil {
			return Err("invalid_cloud_dictionary", nil)
		}
		path = action.Path
	} else {
		var action struct {
			_              serde.Serde `serde:"Restore,deny_unknown_fields"`
			Operation      string      `serde:"operation"`
			Path           string      `serde:"path"`
			ExpectedSHA256 string      `serde:"expected_sha256"`
			Revision       int64       `serde:"revision"`
		}
		if serde.Parse(call.Action, &action) != nil || !text.IsLowerHex(action.ExpectedSHA256, 64) || action.Revision < 0 {
			return Err("invalid_cloud_dictionary", nil)
		}
		path, expectedSHA256, revision = action.Path, action.ExpectedSHA256, action.Revision
	}
	if len(path) > 16*1024 || !pathtrust.IsAbs(path) {
		return Err("invalid_cloud_dictionary", nil)
	}
	session, closeSession, err := call.openSession(r.Ctx, d)
	if err != nil {
		return Err(accountCloudDictionaryCode(err), nil)
	}
	defer closeSession()

	if preview {
		metadata, expectedRevision, err := session.PreviewCloudDictionaryRestore(r.Ctx, *call.SnapshotDir, path)
		if err != nil {
			return cloudDictionaryRestoreFileError(err)
		}
		return OK(map[string]any{"snapshot": cloudDictionaryPublicSnapshot(metadata), "expectedRevision": expectedRevision})
	}
	result, err := session.RestoreCloudDictionarySnapshot(r.Ctx, *call.SnapshotDir, path, expectedSHA256, revision)
	if err != nil {
		return cloudDictionaryRestoreFileError(err)
	}
	return OK(result)
}

func cloudDictionaryRestoreFileError(err error) []byte {
	if errors.Is(err, account.ErrInvalidCloudDictionaryBackup) {
		return Err("invalid_cloud_dictionary", nil)
	}
	return Err(accountCloudDictionaryCode(err), nil)
}
