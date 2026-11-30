package svc

import (
	"msime/core/account"
	"msime/core/base/serde"
)

type accountVoiceContributionAction struct {
	_          serde.Serde `serde:"VoiceContribution,deny_unknown_fields"`
	Operation  string      `serde:"operation"`
	Language   string      `serde:"language"`
	Provider   string      `serde:"provider"`
	Transcript string      `serde:"transcript"`
	AppVersion string      `serde:"app_version"`
	Audio      string      `serde:"audio"`
}

func accountPreparedVoiceContribution(raw []byte) (account.VoiceContribution, error) {
	var action accountVoiceContributionAction
	if serde.Parse(raw, &action) != nil || action.Operation != "voice_contribution" {
		return account.VoiceContribution{}, account.Invalid
	}
	return account.PrepareVoiceContribution(action.Language, action.Provider, action.Transcript, action.AppVersion, action.Audio)
}

func accountVoiceContributionCall(r *Request, d *Deps, request accountRequest) []byte {
	contribution, err := accountPreparedVoiceContribution(request.Action)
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
