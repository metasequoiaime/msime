package svc

import (
	"msime/core/account"
	"msime/core/base/pathtrust"
	"msime/core/base/serde"
)

func cloudDictionaryExportFile(r *Request, d *Deps, call cloudDictionaryCall) []byte {
	var action struct {
		_         serde.Serde `serde:"DictionaryExport,deny_unknown_fields"`
		Operation string      `serde:"operation"`
		Kind      string      `serde:"kind"`
		Format    string      `serde:"format"`
		Path      string      `serde:"path"`
	}
	if serde.Parse(call.Action, &action) != nil || call.SnapshotDir == nil ||
		!account.ValidCloudDictionaryExport(action.Kind, action.Format) ||
		len(action.Path) > 16*1024 || !pathtrust.IsAbs(action.Path) {
		return Err("invalid_cloud_dictionary", nil)
	}
	if call.LegacyDirectory != nil {
		account.AdoptLegacyAccountSession(*call.LegacyDirectory, *call.Directory)
	}
	if d.Network == nil {
		return Err(account.Unavailable.Code(), nil)
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return Err(accountCloudDictionaryCode(err), nil)
	}
	defer api.Close()
	session := account.NewSession(api, account.NewFileSessionStorage(*call.Directory, account.NativeLayout))
	result, err := session.ExportCloudDictionary(r.Ctx, action.Kind, action.Format, *call.SnapshotDir, action.Path)
	if err != nil {
		return Err(accountCloudDictionaryCode(err), nil)
	}
	return OK(result)
}
