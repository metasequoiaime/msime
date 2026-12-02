package svc

import (
	"errors"

	"msime/core/account"
	"msime/core/base/serde"
	"msime/core/base/text"
)

const cloudDictionarySnapshotRestorePreviewPrefix = ".msime-text-restore-preview-"

func cloudDictionarySnapshotRestorePreview(r *Request, d *Deps, call cloudDictionaryCall) []byte {
	if call.SnapshotDir == nil {
		return Err("invalid_cloud_dictionary", nil)
	}
	var action struct {
		_         serde.Serde `serde:"SnapshotRestorePreview,deny_unknown_fields"`
		Operation string      `serde:"operation"`
		Text      string      `serde:"text"`
	}
	if serde.Parse(call.Action, &action) != nil || action.Text == "" || !text.IsBoundedTextWithOptions(action.Text, account.MaxDictionarySnapshotBytes, true) {
		return Err("invalid_cloud_dictionary", nil)
	}
	path, err := cloudDictionaryStageSnapshotText(*call.SnapshotDir, action.Text, cloudDictionarySnapshotRestorePreviewPrefix)
	if err != nil {
		return Err("account_unavailable", nil)
	}
	defer removeCloudDictionarySnapshotText(path)
	session, closeSession, err := call.openSession(r.Ctx, d)
	if err != nil {
		return Err(accountCloudDictionaryCode(err), nil)
	}
	defer closeSession()
	metadata, expectedRevision, err := session.PreviewCloudDictionaryRestore(r.Ctx, *call.SnapshotDir, path)
	if err != nil {
		if errors.Is(err, account.ErrInvalidCloudDictionaryBackup) {
			return Err("invalid_cloud_dictionary", nil)
		}
		return Err(accountCloudDictionaryCode(err), nil)
	}
	return OK(map[string]any{
		"snapshot":         cloudDictionaryPublicSnapshot(metadata),
		"expectedRevision": expectedRevision,
	})
}
