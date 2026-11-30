package svc

import (
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/skin/catalog"
	skinsync "msime/core/skin/sync"
	"msime/core/wire"
)

const skinDeleteRequestLimit = 65_536

type skinDeleteRequest struct {
	sjson.DenyUnknownFields
	Directory            *string `json:"directory"`
	PreferencesDirectory *string `json:"preferences_directory"`
	ID                   *string `json:"id"`
}

func init() { addArea("skin_delete", skinDeleteRegister) }

func skinDeleteRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "skin_delete",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return skinDelete(r, d) })
}

func skinDelete(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > skinDeleteRequestLimit {
		return Err("invalid skin delete request", nil)
	}
	var request skinDeleteRequest
	if err := sjson.Unmarshal(r.Params, &request); err != nil {
		return Err("invalid skin delete request", nil)
	}
	if request.Directory == nil || request.PreferencesDirectory == nil || request.ID == nil {
		return Err("invalid skin delete request", nil)
	}
	if !pathtrust.IsAbs(*request.Directory) || !pathtrust.IsAbs(*request.PreferencesDirectory) {
		return Err("skin paths must be absolute", nil)
	}
	if !catalog.IsExternalID(*request.ID) {
		return Err(skinsync.ErrorPackage, nil)
	}
	snapshot, err := d.preferencesStore(*request.PreferencesDirectory).Load()
	if err != nil {
		return Err(skinsync.ErrorPreferencesUnreadable, nil)
	}
	synced, err := skinsync.DeleteUnselected(*request.Directory, skinsync.StatePath(*request.Directory), snapshot.Preferences.CustomTheme, *request.ID)
	if err != nil {
		return Err(err.Error(), nil)
	}
	value := catalog.Scan(*request.Directory)
	if value.Packages == nil {
		value.Packages = []catalog.SkinSummary{}
	}
	if value.Issues == nil {
		value.Issues = []catalog.SkinIssue{}
	}
	return OK(map[string]any{
		"directory": *request.Directory,
		"issues":    value.Issues,
		"packages":  value.Packages,
		"synced":    synced,
	})
}
