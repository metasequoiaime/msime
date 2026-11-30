package svc

import (
	"msime/core/account"
	"msime/core/base/serde"
)

func accountVoiceContributionCall(r *Request, d *Deps, request accountRequest) []byte {
	var action struct {
		_          serde.Serde `serde:"VoiceContribution,deny_unknown_fields"`
		Operation  string      `serde:"operation"`
		Language   string      `serde:"language"`
		Provider   string      `serde:"provider"`
		Transcript string      `serde:"transcript"`
		AppVersion string      `serde:"app_version"`
		Audio      string      `serde:"audio"`
	}
	if serde.Parse(request.Action, &action) != nil {
		return Err(account.Invalid.Code(), nil)
	}
	contribution, err := account.PrepareVoiceContribution(action.Language, action.Provider, action.Transcript, action.AppVersion, action.Audio)
	if err != nil {
		return accountDetailedError(err)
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
	anonymous := account.NewSession(api, account.NewAnonymousSessionStorage(directory))
	result, err := anonymous.SubmitVoiceContribution(r.Ctx, contribution)
	if err != nil {
		return accountDetailedError(err)
	}
	return OK(result)
}
