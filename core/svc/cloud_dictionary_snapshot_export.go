package svc

import (
	"io"

	"msime/core/base/pathtrust"
	"msime/core/base/storage"
	"uuid"
)

const cloudDictionarySnapshotExportPrefix = ".msime-text-export-"

func cloudDictionarySnapshotExport(r *Request, d *Deps, call cloudDictionaryCall) []byte {
	if call.SnapshotDir == nil || !pathtrust.IsAbs(*call.SnapshotDir) {
		return Err("invalid_cloud_dictionary", nil)
	}
	if created, err := storage.CreateDirectoryAndCheck(*call.SnapshotDir); err != nil || !created {
		return Err("account_unavailable", nil)
	}
	path := pathtrust.Join(*call.SnapshotDir, cloudDictionarySnapshotExportPrefix+uuid.NewV4().String()+".ndjson")
	session, closeSession, err := call.openSession(r.Ctx, d)
	if err != nil {
		return Err(accountCloudDictionaryCode(err), nil)
	}
	defer closeSession()
	metadata, err := session.ExportCloudDictionarySnapshot(r.Ctx, *call.SnapshotDir, path)
	if err != nil {
		return Err(accountCloudDictionaryCode(err), nil)
	}
	file, err := storage.OpenPrivateFileIn(path)
	if err != nil {
		_ = storage.RemovePrivateFile(path)
		return Err("account_unavailable", nil)
	}
	contents, readErr := io.ReadAll(file)
	_ = file.Close()
	_ = storage.RemovePrivateFile(path)
	if readErr != nil {
		return Err("account_unavailable", nil)
	}
	return OK(map[string]any{
		"text":     string(contents),
		"filename": "msime-dictionary-snapshot.ndjson",
		"snapshot": cloudDictionaryPublicSnapshot(metadata),
	})
}
