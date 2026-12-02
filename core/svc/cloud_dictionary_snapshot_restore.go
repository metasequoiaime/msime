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

const cloudDictionarySnapshotRestorePrefix = ".msime-text-restore-"

func cloudDictionarySnapshotRestore(r *Request, d *Deps, call cloudDictionaryCall) []byte {
	if call.SnapshotDir == nil {
		return Err("invalid_cloud_dictionary", nil)
	}
	var action struct {
		_              serde.Serde `serde:"SnapshotRestore,deny_unknown_fields"`
		Operation      string      `serde:"operation"`
		Text           string      `serde:"text"`
		ExpectedSHA256 string      `serde:"expected_sha256"`
		Revision       int64       `serde:"revision"`
	}
	if serde.Parse(call.Action, &action) != nil || action.Text == "" || !text.IsBoundedTextWithOptions(action.Text, account.MaxDictionarySnapshotBytes, true) || !text.IsLowerHex(action.ExpectedSHA256, 64) || action.Revision < 0 {
		return Err("invalid_cloud_dictionary", nil)
	}
	path, err := cloudDictionaryStageSnapshotText(*call.SnapshotDir, action.Text, cloudDictionarySnapshotRestorePrefix)
	if err != nil {
		return Err("account_unavailable", nil)
	}
	defer removeCloudDictionarySnapshotText(path)
	session, closeSession, err := call.openSession(r.Ctx, d)
	if err != nil {
		return Err(accountCloudDictionaryCode(err), nil)
	}
	defer closeSession()
	result, err := session.RestoreCloudDictionarySnapshot(r.Ctx, *call.SnapshotDir, path, action.ExpectedSHA256, action.Revision)
	if err != nil {
		if errors.Is(err, account.ErrInvalidCloudDictionaryBackup) {
			return Err("invalid_cloud_dictionary", nil)
		}
		return Err(accountCloudDictionaryCode(err), nil)
	}
	return OK(result)
}

func cloudDictionaryStageSnapshotText(snapshotDir, contents, prefix string) (string, error) {
	if !pathtrust.IsAbs(snapshotDir) {
		return "", storage.ErrUnsupportedPrefix
	}
	if created, err := storage.CreateDirectoryAndCheck(snapshotDir); err != nil || !created {
		if err != nil {
			return "", err
		}
		return "", storage.ErrNotDirectory
	}
	name := prefix + uuid.NewV4().String() + ".ndjson"
	directory, err := storage.OpenPrivateDirectory(snapshotDir)
	if err != nil {
		return "", err
	}
	stage, err := storage.NewStagedFile(directory)
	_ = directory.Close()
	if err != nil {
		return "", err
	}
	if _, err := stage.File().WriteString(contents); err != nil {
		stage.Discard()
		return "", err
	}
	if err := stage.Persist(name); err != nil {
		stage.Discard()
		return "", err
	}
	return pathtrust.Join(snapshotDir, name), nil
}

func removeCloudDictionarySnapshotText(path string) {
	_ = storage.RemovePrivateFile(path)
}
