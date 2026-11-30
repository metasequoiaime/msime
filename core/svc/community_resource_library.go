package svc

import (
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/community/resource"
	"msime/core/wire"
	"uuid"
)

const communityResourceLibraryRequestLimit = 4_000_000

type communityResourceLibraryRequest struct {
	sjson.DenyUnknownFields
	File   *string                        `json:"file"`
	Action communityResourceLibraryAction `json:"action"`
}

type communityResourceLibraryAction struct {
	sjson.DenyUnknownFields
	Operation string             `json:"operation"`
	Item      *resource.Resource `json:"item"`
	ID        *string            `json:"id"`
}

func init() { addArea("community_resource_library", communityResourceLibraryRegister) }

func communityResourceLibraryRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "community_resource_library",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, communityResourceLibrary)
}

func communityResourceLibrary(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > communityResourceLibraryRequestLimit {
		return Err("community_storage", nil)
	}
	var request communityResourceLibraryRequest
	if err := sjson.Unmarshal(r.Params, &request); err != nil || request.File == nil {
		return Err("community_invalid", nil)
	}
	if !pathtrust.IsAbs(*request.File) {
		return Err("community_storage", nil)
	}
	store := resource.New(*request.File)
	var err error
	switch request.Action.Operation {
	case "load":
	case "save_reply":
		if request.Action.Item == nil {
			return Err("community_invalid", nil)
		}
		err = store.SaveReply(*request.Action.Item)
	case "remove":
		if request.Action.ID == nil {
			return Err("community_invalid", nil)
		}
		id, parseErr := uuid.Parse(*request.Action.ID)
		if parseErr != nil {
			return Err("community_invalid", nil)
		}
		err = store.Remove(id)
	default:
		return Err("community_invalid", nil)
	}
	if err != nil {
		return Err(communityResourceLibraryCode(err), nil)
	}
	items, err := store.Load()
	if err != nil {
		return Err(communityResourceLibraryCode(err), nil)
	}
	return OK(items)
}

func communityResourceLibraryCode(err error) string {
	if value, ok := err.(*resource.Error); ok {
		switch value.Kind {
		case resource.ErrorFormat:
			return "community_resource_library_format"
		case resource.ErrorInvalid:
			return "community_resource_library_format"
		default:
			return "community_storage"
		}
	}
	return "community_storage"
}
