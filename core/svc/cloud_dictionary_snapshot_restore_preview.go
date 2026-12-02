package svc

import (
	"errors"

	"msime/core/account"
	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/base/storage"
	"msime/core/base/text"
	"uuid"
)

const cloudDictionarySnapshotRestorePreviewPrefix = ".msime-text-restore-preview-"

func cloudDictionarySnapshotRestorePreview(r *Request, d *Deps, call cloudDictionaryCall) []byte {
	if call.SnapshotDir == nil || !pathtrust.IsAbs(*call.SnapshotDir) {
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
	if created, err := storage.CreateDirectoryAndCheck(*call.SnapshotDir); err != nil || !created {
		return Err("account_unavailable", nil)
	}
	name := cloudDictionarySnapshotRestorePreviewPrefix + uuid.NewV4().String() + ".ndjson"
	directory, err := storage.OpenPrivateDirectory(*call.SnapshotDir)
	if err != nil {
		return Err("account_unavailable", nil)
	}
	stage, err := storage.NewStagedFile(directory)
	if err != nil {
		_ = directory.Close()
		return Err("account_unavailable", nil)
	}
	_ = directory.Close()
	if _, err := stage.File().WriteString(action.Text); err != nil || stage.Persist(name) != nil {
		stage.Discard()
		return Err("account_unavailable", nil)
	}
	path := pathtrust.Join(*call.SnapshotDir, name)
	defer storage.RemovePrivateFile(path)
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
