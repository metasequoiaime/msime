package svc

import (
	"encoding/json"
	"strings"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/prefs"
	"msime/core/skin/library"
	"msime/core/wire"
	"uuid"
)

const customSkinLibraryRequestLimit = 9_000_000

func init() { addArea("custom_skin_library", customSkinLibraryRegister) }

type customSkinLibraryRequest struct {
	sjson.DenyUnknownFields
	Directory string          `json:"directory"`
	Action    json.RawMessage `json:"action"`
}

func customSkinLibraryRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "custom_skin_library",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, customSkinLibrary)
}

func customSkinLibrary(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > customSkinLibraryRequestLimit {
		return Err("community_storage", nil)
	}
	var request customSkinLibraryRequest
	if err := sjson.Unmarshal(r.Params, &request); err != nil {
		return Err("community_invalid", nil)
	}
	if !pathtrust.IsAbs(request.Directory) {
		return Err("community_storage", nil)
	}
	store := library.New(request.Directory)
	if len(request.Action) == 0 || string(request.Action) == "null" {
		items, err := store.Load()
		if err != nil {
			return Err(customSkinLibraryCode(err), nil)
		}
		return OK(items)
	}
	var operation struct {
		sjson.DenyUnknownFields
		Operation string          `json:"operation"`
		Name      string          `json:"name"`
		ID        string          `json:"id"`
		Design    json.RawMessage `json:"design"`
	}
	if err := sjson.Unmarshal(request.Action, &operation); err != nil {
		return Err("community_invalid", nil)
	}
	var items []library.Item
	var err error
	switch operation.Operation {
	case "create":
		items, err = customSkinLibraryCreate(store, operation.Name, operation.Design)
	case "rename":
		items, err = customSkinLibraryRename(store, operation.ID, operation.Name)
	case "update":
		items, err = customSkinLibraryUpdate(store, operation.ID, operation.Design)
	case "delete":
		items, err = customSkinLibraryDelete(store, operation.ID)
	default:
		return Err("community_invalid", nil)
	}
	if err != nil {
		return Err(customSkinLibraryCode(err), nil)
	}
	return OK(items)
}

func customSkinLibraryCreate(store *library.Store, name string, data []byte) ([]library.Item, error) {
	design, err := prefs.DeserializeTouchKeyboardSkinDesign(data)
	if err != nil {
		return nil, &library.Error{Kind: library.ErrorInvalid, Err: err}
	}
	return store.Create(name, design)
}

func customSkinLibraryRename(store *library.Store, id, name string) ([]library.Item, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return nil, &library.Error{Kind: library.ErrorInvalid}
	}
	return store.Rename(parsed, name)
}

func customSkinLibraryUpdate(store *library.Store, id string, data []byte) ([]library.Item, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return nil, &library.Error{Kind: library.ErrorInvalid}
	}
	design, err := prefs.DeserializeTouchKeyboardSkinDesign(data)
	if err != nil {
		return nil, &library.Error{Kind: library.ErrorInvalid, Err: err}
	}
	return store.Update(parsed, design)
}

func customSkinLibraryDelete(store *library.Store, id string) ([]library.Item, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return nil, &library.Error{Kind: library.ErrorInvalid}
	}
	return store.Delete(parsed)
}

func customSkinLibraryCode(err error) string {
	if value, ok := err.(*library.Error); ok {
		switch value.Kind {
		case library.ErrorFull:
			return "community_skin_library_full"
		case library.ErrorName:
			return "community_skin_invalid_name"
		case library.ErrorDuplicate:
			return "community_skin_duplicate_name"
		case library.ErrorNotFound:
			return "community_not_found"
		case library.ErrorFormat, library.ErrorInvalid:
			return "community_skin_library_format"
		default:
			return "community_storage"
		}
	}
	if strings.Contains(err.Error(), "invalid") {
		return "community_skin_library_format"
	}
	return "community_storage"
}
