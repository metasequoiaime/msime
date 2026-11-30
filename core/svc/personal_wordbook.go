package svc

import (
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/vocabulary"
	"msime/core/wire"
)

func init() { addArea("personal_wordbook_add", personalWordbookAddRegister) }

func personalWordbookAddRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "personal_wordbook_add",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte {
		return personalWordbookAdd(r)
	})
}

func personalWordbookAdd(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > 64*1024 {
		return Err("invalid", nil)
	}
	var request struct {
		sjson.DenyUnknownFields
		Directory     string `json:"directory"`
		Candidate     string `json:"candidate"`
		Gloss         string `json:"gloss"`
		Pronunciation string `json:"pronunciation"`
	}
	if err := sjson.Unmarshal(r.Params, &request); err != nil || len(request.Directory) > 16*1024 || !pathtrust.IsAbs(request.Directory) {
		return Err("invalid", nil)
	}
	entry, ok := vocabulary.PersonalEntryFromGloss(request.Candidate, request.Gloss, request.Pronunciation)
	if !ok {
		return OK(vocabulary.PersonalReplyForOutcome(vocabulary.PersonalInvalid))
	}
	outcome, err := vocabulary.NewLibrary(request.Directory).AddPersonal(entry)
	if err != nil {
		if vocabulary.ErrorKindOf(err) == vocabulary.ErrorPersonalFull {
			return OK(vocabulary.PersonalReplyForOutcome(vocabulary.PersonalFull))
		}
		if vocabulary.ErrorKindOf(err) == vocabulary.ErrorInvalidEntry {
			return OK(vocabulary.PersonalReplyForOutcome(vocabulary.PersonalInvalid))
		}
		return Err("storage", nil)
	}
	return OK(vocabulary.PersonalReplyForOutcome(outcome))
}
