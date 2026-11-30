package svc

import (
	"msime/core/account"
	"msime/core/base/serde"
)

func accountFeedbackCall(r *Request, d *Deps, request accountRequest) []byte {
	var action struct {
		_           serde.Serde        `serde:"Feedback,deny_unknown_fields"`
		Operation   string             `serde:"operation"`
		Kind        string             `serde:"type"`
		Text        string             `serde:"text"`
		Platform    string             `serde:"platform"`
		AppVersion  string             `serde:"app_version"`
		Edition     string             `serde:"edition"`
		Diagnostics *map[string]string `serde:"diagnostics,default"`
		Screenshots *[]string          `serde:"screenshots,default"`
	}
	if serde.Parse(request.Action, &action) != nil {
		return Err(account.Invalid.Code(), nil)
	}
	input := account.FeedbackInput{
		Kind: action.Kind, Text: action.Text, Platform: action.Platform,
		AppVersion: action.AppVersion, Edition: action.Edition,
	}
	if action.Diagnostics != nil {
		input.Diagnostics = *action.Diagnostics
	}
	if action.Screenshots != nil {
		input.Screenshots = *action.Screenshots
	}
	feedback, err := account.PrepareFeedback(input)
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
	signedIn := account.NewSession(api, account.NewFileSessionStorage(directory, account.NativeLayout))
	anonymous := account.NewSession(api, account.NewAnonymousSessionStorage(directory))
	receipt, _, err := account.WithSharedAccessToken(r.Ctx, signedIn, anonymous, nil, func(api *account.BackendClient, token string) (account.FeedbackReceipt, error) {
		return api.SendFeedback(r.Ctx, feedback, token)
	})
	if err != nil {
		return accountDetailedError(err)
	}
	return OK(receipt)
}
