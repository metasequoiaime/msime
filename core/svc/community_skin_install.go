package svc

import (
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/prefs"
	"msime/core/skin/library"
	"msime/core/wire"
	"uuid"
)

const communitySkinInstallRequestLimit = 9_000_000

type communitySkinInstallRequest struct {
	sjson.DenyUnknownFields
	Directory string                        `json:"directory"`
	ID        string                        `json:"id"`
	Name      string                        `json:"name"`
	Design    prefs.TouchKeyboardSkinDesign `json:"design"`
}

type communitySkinInstallTrial struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

func init() { addArea("community_skin_install", communitySkinInstallRegister) }

func communitySkinInstallRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "community_skin_install",
		Flags: FlagJobAllowed,
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, communitySkinInstall)
}

func communitySkinInstall(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > communitySkinInstallRequestLimit {
		return Err("community_storage", nil)
	}
	var request communitySkinInstallRequest
	if err := sjson.Unmarshal(r.Params, &request); err != nil {
		return Err("community_invalid", nil)
	}
	if !pathtrust.IsAbs(request.Directory) {
		return Err("community_storage", nil)
	}
	id, err := uuid.Parse(request.ID)
	if err != nil || id == uuid.Nil() {
		return Err("community_invalid", nil)
	}
	value, code := communitySkinInstallValue(request.Directory, id, request.Name, request.Design)
	if code != "" {
		return Err(code, nil)
	}
	return OK(value)
}

func communitySkinInstallValue(directory string, id uuid.UUID, name string, design prefs.TouchKeyboardSkinDesign) (map[string]any, string) {
	record, code := keyboardSkinTrialBegin(directory, name, design)
	if code != "" {
		return nil, code
	}
	item, err := library.New(directory).ImportDownload(id, name, design)
	if err != nil {
		_, _ = keyboardSkinTrialApply(directory, keyboardSkinTrialAction{Operation: "finish", ID: record.ID, Keep: false})
		return nil, customSkinLibraryCode(err)
	}
	return map[string]any{
		"skin":  item,
		"trial": communitySkinInstallTrial{ID: uuid.MustParse(record.ID), Name: record.Name},
	}, ""
}
