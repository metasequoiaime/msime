package svc

import (
	"time"

	"msime/core/account"
	"msime/core/base/serde"
	"msime/core/base/sjson"
)

type accountSharedChatAction struct {
	_         serde.Serde           `serde:"Chat,deny_unknown_fields"`
	Operation string                `serde:"operation"`
	Messages  []account.ChatMessage `serde:"messages"`
	Model     string                `serde:"model"`
}

type accountSharedTranslateAction struct {
	_          serde.Serde `serde:"Translate,deny_unknown_fields"`
	Operation  string      `serde:"operation"`
	Texts      []string    `serde:"texts"`
	SourceLang string      `serde:"source_lang"`
	TargetLang string      `serde:"target_lang"`
	TimeoutMS  *uint64     `serde:"timeout_ms,default"`
}

func accountValidateSharedRequest(raw []byte, operation string) error {
	switch operation {
	case "chat":
		var action accountSharedChatAction
		if serde.Parse(raw, &action) != nil || action.Operation != operation {
			return account.Invalid
		}
		return account.PrepareChat(action.Messages, action.Model)
	case "chat_models":
		var action accountEmptyAction
		if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation {
			return account.Invalid
		}
		return nil
	case "translate":
		var action accountSharedTranslateAction
		if serde.Parse(raw, &action) != nil || action.Operation != operation {
			return account.Invalid
		}
		timeout := uint64(10000)
		if action.TimeoutMS != nil {
			timeout = *action.TimeoutMS
		}
		if timeout < 1000 || timeout > 30000 {
			return account.Invalid
		}
		translation := account.TranslateRequest{Texts: action.Texts, SourceLang: action.SourceLang, TargetLang: action.TargetLang}
		_, failure := account.TranslateRequestBody(translation)
		if failure.Err != "" {
			return failure
		}
		return nil
	default:
		return account.Invalid
	}
}

func accountSharedRequestCall(r *Request, d *Deps, request accountRequest, operation string) []byte {
	var perform func(*account.BackendClient, string) (any, error)
	switch operation {
	case "chat":
		var action accountSharedChatAction
		if serde.Parse(request.Action, &action) != nil {
			return Err(account.Invalid.Code(), nil)
		}
		if err := account.PrepareChat(action.Messages, action.Model); err != nil {
			return accountDetailedError(err)
		}
		perform = func(api *account.BackendClient, token string) (any, error) {
			content, err := api.ChatDetailed(r.Ctx, action.Messages, action.Model, token)
			return map[string]string{"content": content}, err
		}
	case "chat_models":
		var action accountEmptyAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation {
			return Err(account.Invalid.Code(), nil)
		}
		perform = func(api *account.BackendClient, token string) (any, error) {
			models, err := api.ChatModelsDetailed(r.Ctx, token)
			return map[string]any{"data": models.Data, "defaultModel": models.DefaultModel}, err
		}
	case "translate":
		var action accountSharedTranslateAction
		if serde.Parse(request.Action, &action) != nil {
			return Err(account.Invalid.Code(), nil)
		}
		timeout := uint64(10000)
		if action.TimeoutMS != nil {
			timeout = *action.TimeoutMS
		}
		if timeout < 1000 || timeout > 30000 {
			return Err(account.Invalid.Code(), nil)
		}
		translation := account.TranslateRequest{Texts: action.Texts, SourceLang: action.SourceLang, TargetLang: action.TargetLang}
		_, failure := account.TranslateRequestBody(translation)
		if failure.Err != "" {
			return accountDetailedError(failure)
		}
		perform = func(api *account.BackendClient, token string) (any, error) {
			return api.Translate(r.Ctx, translation, time.Duration(timeout)*time.Millisecond, token)
		}
	default:
		return Err(account.Invalid.Code(), nil)
	}

	directory := *request.Directory
	if request.LegacyDirectory != nil {
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, directory)
	}
	api, err := newAccountClient(d.Network, request.ClientAgent)
	if err != nil {
		return accountDetailedError(err)
	}
	defer api.Close()
	signedIn := account.NewSession(api, account.NewFileSessionStorage(directory, account.NativeLayout))
	anonymous := account.NewSession(api, account.NewAnonymousSessionStorage(directory))
	result, access, err := account.WithSharedAccessToken(r.Ctx, signedIn, anonymous, nil, perform)
	if err != nil {
		return accountDetailedError(err)
	}
	if operation != "translate" {
		session := signedIn
		if access.Anonymous {
			session = anonymous
		}
		user, err := session.Status()
		if err != nil {
			return accountDetailedError(err)
		}
		if user == nil || user.ID != access.UserID {
			return accountDetailedError(account.Cancelled)
		}
	}
	return OK(result)
}

func accountSharedRequestStoreCall(r *Request, d *Deps, raw []byte, store uint64, operation string) []byte {
	if err := accountValidateSharedRequest(raw, operation); err != nil {
		return accountDetailedError(err)
	}
	api, signedIn, anonymous, _, err := newHostSessionPair(r.Ctx, d, store)
	if err != nil {
		return accountDetailedError(err)
	}
	defer api.Close()
	var perform func(*account.BackendClient, string) (any, error)
	switch operation {
	case "chat":
		var action accountSharedChatAction
		if serde.Parse(raw, &action) != nil {
			return Err(account.Invalid.Code(), nil)
		}
		perform = func(client *account.BackendClient, token string) (any, error) {
			content, callErr := client.ChatDetailed(r.Ctx, action.Messages, action.Model, token)
			return map[string]string{"content": content}, callErr
		}
	case "chat_models":
		perform = func(client *account.BackendClient, token string) (any, error) {
			models, callErr := client.ChatModelsDetailed(r.Ctx, token)
			return map[string]any{"data": models.Data, "defaultModel": models.DefaultModel}, callErr
		}
	case "translate":
		var action accountSharedTranslateAction
		if serde.Parse(raw, &action) != nil {
			return Err(account.Invalid.Code(), nil)
		}
		timeout := uint64(10000)
		if action.TimeoutMS != nil {
			timeout = *action.TimeoutMS
		}
		translation := account.TranslateRequest{Texts: action.Texts, SourceLang: action.SourceLang, TargetLang: action.TargetLang}
		perform = func(client *account.BackendClient, token string) (any, error) {
			return client.Translate(r.Ctx, translation, time.Duration(timeout)*time.Millisecond, token)
		}
	default:
		return Err(account.Invalid.Code(), nil)
	}
	value, access, err := account.WithSharedAccessToken(r.Ctx, signedIn, anonymous, nil, perform)
	if err != nil {
		return accountDetailedError(err)
	}
	if operation != "translate" {
		session := signedIn
		if access.Anonymous {
			session = anonymous
		}
		user, statusErr := session.Status()
		if statusErr != nil {
			return accountDetailedError(statusErr)
		}
		if user == nil || user.ID != access.UserID {
			return accountDetailedError(account.Cancelled)
		}
	}
	return OK(value)
}
