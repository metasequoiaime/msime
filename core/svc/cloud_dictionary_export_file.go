package svc

import (
	"msime/core/account"
	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/dictionary/snapshot"
)

func cloudDictionaryExportFile(r *Request, d *Deps, call cloudDictionaryCall, operation string) []byte {
	if call.SnapshotDir == nil {
		return Err("invalid_cloud_dictionary", nil)
	}
	var destination, kind, format string
	if operation == "snapshot_export_file" {
		var action struct {
			_         serde.Serde `serde:"Export,deny_unknown_fields"`
			Operation string      `serde:"operation"`
			Path      string      `serde:"path"`
		}
		if serde.Parse(call.Action, &action) != nil {
			return Err("invalid_cloud_dictionary", nil)
		}
		destination = action.Path
	} else {
		var action struct {
			_         serde.Serde `serde:"DictionaryExport,deny_unknown_fields"`
			Operation string      `serde:"operation"`
			Kind      string      `serde:"kind"`
			Format    string      `serde:"format"`
			Path      string      `serde:"path"`
		}
		if serde.Parse(call.Action, &action) != nil || !account.ValidCloudDictionaryExport(action.Kind, action.Format) {
			return Err("invalid_cloud_dictionary", nil)
		}
		destination, kind, format = action.Path, action.Kind, action.Format
	}
	if len(destination) > 16*1024 || !pathtrust.IsAbs(destination) {
		return Err("invalid_cloud_dictionary", nil)
	}
	session, closeSession, err := call.openSession(r.Ctx, d)
	if err != nil {
		return Err(accountCloudDictionaryCode(err), nil)
	}
	defer closeSession()
	if operation == "snapshot_export_file" {
		metadata, err := session.ExportCloudDictionarySnapshot(r.Ctx, *call.SnapshotDir, destination)
		if err != nil {
			return Err(accountCloudDictionaryCode(err), nil)
		}
		return OK(map[string]any{
			"path":     destination,
			"filename": "msime-dictionary-snapshot.ndjson",
			"snapshot": cloudDictionaryPublicSnapshot(metadata),
		})
	}
	result, err := session.ExportCloudDictionary(r.Ctx, kind, format, *call.SnapshotDir, destination)
	if err != nil {
		return Err(accountCloudDictionaryCode(err), nil)
	}
	return OK(result)
}

func cloudDictionaryPublicSnapshot(metadata snapshot.Metadata) map[string]any {
	return map[string]any{
		"cloudRevision": metadata.CloudRevision,
		"sha256":        metadata.SHA256,
		"bytes":         metadata.Bytes,
		"records":       metadata.Records,
		"entries":       metadata.Entries,
		"overlays":      metadata.Overlays,
		"positions":     metadata.Positions,
		"selections":    metadata.Selections,
	}
}
