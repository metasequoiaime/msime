package svc

import (
	"msime/core/account"
	"msime/core/base/sjson"
	"msime/core/wire"
)

const accountGlossRequestLimit = 4 * 1024 * 1024

type accountGlossRequest struct {
	sjson.DenyUnknownFields
	Operation  string   `json:"operation"`
	Texts      []string `json:"texts"`
	SourceLang string   `json:"source_lang"`
	TargetLang string   `json:"target_lang"`
	Status     uint16   `json:"status"`
	Body       string   `json:"body"`
	RetryAfter *string  `json:"retry_after"`
}

func init() { addArea("account_gloss", accountGlossRegister) }

func accountGlossRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "account_gloss",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return accountGloss(r, d) })
}

func accountGloss(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > accountGlossRequestLimit {
		return Err("account_invalid", nil)
	}
	if d != nil && d.AccountGlossEngine != nil {
		answer, err := d.AccountGlossEngine.AccountGloss(r.Params)
		if err != nil {
			return Err("account_unavailable", nil)
		}
		return answer
	}
	var request accountGlossRequest
	if err := sjson.Unmarshal(r.Params, &request); err != nil {
		return Err("account_invalid", nil)
	}
	switch request.Operation {
	case "request":
		body, failure := account.TranslateRequestBody(account.TranslateRequest{Texts: request.Texts, SourceLang: request.SourceLang, TargetLang: request.TargetLang})
		if failure.Err != "" {
			return accountGlossFailure(failure)
		}
		return OK(struct {
			Method string `json:"method"`
			Path   string `json:"path"`
			Body   string `json:"body"`
		}{Method: "POST", Path: account.TranslatePath, Body: string(body)})
	case "parse":
		translations, failure := account.TranslateResponse(request.Texts, request.Status, []byte(request.Body), request.RetryAfter)
		if failure.Err != "" {
			return accountGlossFailure(failure)
		}
		return OK(translations)
	default:
		return Err("account_invalid", nil)
	}
}

func accountGlossFailure(failure account.Failure) []byte {
	if failure.RetryAfterSeconds != nil {
		return Err(failure.Code(), map[string]uint64{"retry_after_seconds": *failure.RetryAfterSeconds})
	}
	return Err(failure.Code(), nil)
}
