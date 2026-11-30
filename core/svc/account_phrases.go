package svc

import (
	"context"

	"msime/core/account"
	"msime/core/base/sjson"
)

type accountPhrasesLoadAction struct {
	_         sjson.DenyUnknownFields
	Operation string `json:"operation"`
}

type accountPhrasesSaveAction struct {
	_         sjson.DenyUnknownFields
	Operation string            `json:"operation"`
	Revision  int64             `json:"revision"`
	Phrases   *[]account.Phrase `json:"phrases"`
}

func accountPhrasesActionValid(operation string, raw []byte) bool {
	switch operation {
	case "phrases_load":
		var action accountPhrasesLoadAction
		return sjson.Unmarshal(raw, &action) == nil && action.Operation == operation
	case "phrases_save":
		var action accountPhrasesSaveAction
		return sjson.Unmarshal(raw, &action) == nil && action.Operation == operation && action.Revision >= 0 && action.Phrases != nil && account.ValidPhrases(*action.Phrases)
	default:
		return false
	}
}

func accountPhrasesLoadCall(ctx context.Context, session *account.Session, raw []byte) []byte {
	if !accountPhrasesActionValid("phrases_load", raw) {
		return Err(account.Invalid.Code(), nil)
	}
	phrases, err := session.Phrases(ctx)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(phrases)
}

func accountPhrasesSaveCall(ctx context.Context, session *account.Session, raw []byte) []byte {
	if !accountPhrasesActionValid("phrases_save", raw) {
		return Err(account.Invalid.Code(), nil)
	}
	var action accountPhrasesSaveAction
	if sjson.Unmarshal(raw, &action) != nil {
		return Err(account.Invalid.Code(), nil)
	}
	phrases, err := session.PutPhrases(ctx, account.Phrases{Revision: action.Revision, Phrases: *action.Phrases})
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	return OK(phrases)
}
