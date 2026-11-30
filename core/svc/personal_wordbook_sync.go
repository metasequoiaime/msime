package svc

import (
	"errors"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/vocabulary"
	"msime/core/wire"
)

const personalWordbookSyncLimit = 64 * 1024

func init() {
	addArea("personal_wordbook_sync", personalWordbookSyncRegister)
}

func personalWordbookSyncRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{Name: "personal_wordbook_merge", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, func(r *Request) []byte {
		return personalWordbookMerge(r)
	})
	Handle(c, Spec{Name: "personal_wordbook_drain", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, func(r *Request) []byte {
		return personalWordbookDrain(r)
	})
}

func personalWordbookMerge(r *Request) []byte {
	var request struct {
		sjson.DenyUnknownFields
		Directory string  `json:"directory"`
		Published string  `json:"published"`
		Previous  *string `json:"previous"`
	}
	if len(r.Params) == 0 || len(r.Params) > personalWordbookSyncLimit || sjson.Unmarshal(r.Params, &request) != nil || !personalWordbookPathsValid(request.Directory, request.Published) || (request.Previous != nil && !personalWordbookPathsValid(request.Directory, *request.Previous)) {
		return Err("invalid", nil)
	}
	previous := ""
	if request.Previous != nil {
		previous = *request.Previous
	}
	report, err := vocabulary.MergePublishedPersonal(request.Directory, request.Published, previous)
	if err != nil {
		if errors.Is(err, vocabulary.ErrPersonalPublishedInvalid) {
			return Err("invalid", nil)
		}
		return Err("storage", nil)
	}
	return OK(report)
}

func personalWordbookDrain(r *Request) []byte {
	var request struct {
		sjson.DenyUnknownFields
		Directory string `json:"directory"`
		Published string `json:"published"`
	}
	if len(r.Params) == 0 || len(r.Params) > personalWordbookSyncLimit || sjson.Unmarshal(r.Params, &request) != nil || !personalWordbookPathsValid(request.Directory, request.Published) {
		return Err("invalid", nil)
	}
	removed, err := vocabulary.DrainPublishedPersonal(request.Directory, request.Published)
	if err != nil {
		if errors.Is(err, vocabulary.ErrPersonalPublishedInvalid) {
			return Err("invalid", nil)
		}
		return Err("storage", nil)
	}
	return OK(map[string]int{"removed": removed})
}

func personalWordbookPathsValid(directory, path string) bool {
	return len(directory) <= 16*1024 && len(path) <= 16*1024 && pathtrust.IsAbs(directory) && pathtrust.IsAbs(path)
}
