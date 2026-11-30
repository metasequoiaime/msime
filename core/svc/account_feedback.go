package svc

import (
	"msime/core/account"
	"msime/core/base/serde"
)

type accountFeedbackAction struct {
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

func accountFeedbackInput(raw []byte) (account.FeedbackInput, error) {
	var action accountFeedbackAction
	if serde.Parse(raw, &action) != nil || action.Operation != "feedback" {
		return account.FeedbackInput{}, account.Invalid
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
	return input, nil
}

func accountPreparedFeedback(raw []byte) (account.Feedback, error) {
	input, err := accountFeedbackInput(raw)
	if err != nil {
		return account.Feedback{}, err
	}
	return account.PrepareFeedback(input)
}

func accountFeedbackCall(r *Request, d *Deps, request accountRequest) []byte {
	feedback, err := accountPreparedFeedback(request.Action)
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
