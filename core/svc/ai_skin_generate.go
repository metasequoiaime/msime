package svc

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"msime/core/account"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/text"
	"msime/core/providers/skin"
	"msime/core/wire"
)

const (
	aiSkinGenerateRequestLimit = 64 * 1024
	aiSkinCancelRequestLimit   = 4 * 1024
	aiSkinMaxArtworkSeconds    = 200
)

var aiSkinRequests = account.NewChatStreamRequests()

type aiSkinGenerateRequest struct {
	_               sjson.DenyUnknownFields
	Directory       *string `json:"directory"`
	LegacyDirectory *string `json:"legacy_directory"`
	SessionStore    *uint64 `json:"session_store"`
	RequestID       string  `json:"request_id"`
	Prompt          string  `json:"prompt"`
}

type aiSkinCancelRequest struct {
	_         sjson.DenyUnknownFields
	RequestID string `json:"request_id"`
}

type aiSkinProposal struct {
	Name          string                `json:"name"`
	Description   string                `json:"description"`
	Design        skin.AiSkinDesign     `json:"design"`
	ArtworkPrompt string                `json:"artworkPrompt"`
	Artwork       account.AiSkinArtwork `json:"artwork"`
}

type aiSkinAuthenticator func(context.Context, *string) (account.SharedAccessToken, error)

type aiSkinCodeError string

func (e aiSkinCodeError) Error() string { return string(e) }

func init() { addArea("ai_skin_generate", aiSkinGenerateRegister) }

func aiSkinGenerateRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:         "ai_skin_generate",
		Flags:        FlagJobRequired | FlagCancellable | FlagAcceptsStore,
		Shape:        wire.ShapeBuf,
		Args:         []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
		CancelTarget: "ai_skin_cancel",
		RequestID:    true,
	}, func(r *Request) []byte { return aiSkinGenerate(r, d) })
	Handle(c, Spec{
		Name:  "ai_skin_cancel",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return aiSkinCancel(r) })
}

func aiSkinCancel(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > aiSkinCancelRequestLimit {
		return Err("ai_skin_invalid", nil)
	}
	var request aiSkinCancelRequest
	if sjson.Unmarshal(r.Params, &request) != nil || !text.IsBoundedASCIIIdentifier(request.RequestID, 96) {
		return Err("ai_skin_invalid", nil)
	}
	if aiSkinRequests.Cancel(request.RequestID) {
		return OK(true)
	}
	return OK(false)
}

func aiSkinGenerate(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > aiSkinGenerateRequestLimit {
		return Err("ai_skin_invalid", nil)
	}
	var request aiSkinGenerateRequest
	if sjson.Unmarshal(r.Params, &request) != nil ||
		!text.IsBoundedASCIIIdentifier(request.RequestID, 96) ||
		request.Prompt == "" || !text.IsBoundedChars(request.Prompt, skin.MaxPromptCharacters) ||
		(request.Directory == nil) == (request.SessionStore == nil) ||
		request.Directory != nil && (len(*request.Directory) > 16*1024 || !pathtrust.IsAbs(*request.Directory)) ||
		request.LegacyDirectory != nil && (len(*request.LegacyDirectory) > 16*1024 || !pathtrust.IsAbs(*request.LegacyDirectory)) ||
		request.SessionStore != nil && request.LegacyDirectory != nil {
		return Err("ai_skin_invalid", nil)
	}
	if request.LegacyDirectory != nil {
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}
	if d.Network == nil {
		return Err(account.Unavailable.Code(), nil)
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return aiSkinErrorResponse(err)
	}
	defer api.Close()
	ctx, finish, err := aiSkinRequests.Begin(r.Ctx, request.RequestID)
	if err != nil {
		var failure account.Failure
		if errors.As(err, &failure) && failure.Code() == "account_busy" {
			return Err("ai_skin_busy", nil)
		}
		return aiSkinErrorResponse(err)
	}
	defer finish()
	authenticate, err := aiSkinAuthenticatorFor(d, api, request)
	if err != nil {
		return aiSkinErrorResponse(err)
	}
	access, err := authenticate(ctx, nil)
	if err == account.Unauthorized {
		var ensureErr error
		if request.Directory != nil {
			ensureErr = account.EnsureAnonymousAccountWith(ctx, api, *request.Directory)
		} else {
			ensureErr = aiSkinEnsureAnonymous(ctx, d.Rust, *request.SessionStore)
		}
		if ensureErr != nil {
			return aiSkinErrorResponse(ensureErr)
		}
		access, err = authenticate(ctx, nil)
	}
	if err != nil {
		return aiSkinErrorResponse(err)
	}
	models, err := aiSkinAuthenticated(ctx, api, authenticate, access.UserID, func(client *account.BackendClient, token string) (account.ChatModels, error) {
		return client.ChatModelsDetailed(ctx, token)
	})
	if err != nil {
		return aiSkinErrorResponse(err)
	}
	if err := ctx.Err(); err != nil {
		return aiSkinErrorResponse(err)
	}
	reply, err := aiSkinAuthenticated(ctx, api, authenticate, access.UserID, func(client *account.BackendClient, token string) (string, error) {
		return client.ChatDetailed(ctx, []account.ChatMessage{
			{Role: "system", Content: skin.AISystemPrompt},
			{Role: "user", Content: request.Prompt},
		}, models.DefaultModel, token)
	})
	if err != nil {
		return aiSkinErrorResponse(err)
	}
	plans, ok := skin.ParsePlans([]byte(reply))
	if !ok {
		return Err("ai_skin_invalid", nil)
	}
	proposals, err := aiSkinIllustrateAll(ctx, api, authenticate, access.UserID, plans, r.Job)
	if err != nil {
		return aiSkinErrorResponse(err)
	}
	return OK(proposals)
}

func aiSkinAuthenticatorFor(d *Deps, api *account.BackendClient, request aiSkinGenerateRequest) (aiSkinAuthenticator, error) {
	if request.SessionStore != nil {
		return func(ctx context.Context, rejected *string) (account.SharedAccessToken, error) {
			return aiSkinStoreAccessToken(ctx, d.Rust, *request.SessionStore, rejected)
		}, nil
	}
	if request.Directory == nil {
		return nil, account.Invalid
	}
	signedIn := account.NewSession(api, account.NewFileSessionStorage(*request.Directory, account.NativeLayout))
	anonymous := account.NewSession(api, account.NewAnonymousSessionStorage(*request.Directory))
	if _, err := signedIn.Status(); err != nil && err != account.Unauthorized {
		return nil, err
	}
	return func(ctx context.Context, rejected *string) (account.SharedAccessToken, error) {
		return account.SharedAccessTokenIn(ctx, signedIn, anonymous, rejected, nil)
	}, nil
}

func aiSkinAuthenticated[T any](ctx context.Context, api *account.BackendClient, authenticate aiSkinAuthenticator, userID string, operation func(*account.BackendClient, string) (T, error)) (T, error) {
	var zero T
	access, err := authenticate(ctx, nil)
	if err != nil {
		return zero, err
	}
	if access.UserID != userID {
		return zero, account.Cancelled
	}
	value, err := operation(api, access.AccessToken)
	if failure, ok := err.(account.Failure); ok && failure.IsUnauthorized() {
		replacement, replacementErr := authenticate(ctx, &access.AccessToken)
		if replacementErr != nil {
			return zero, replacementErr
		}
		if replacement.UserID != userID {
			return zero, account.Cancelled
		}
		value, err = operation(api, replacement.AccessToken)
	}
	if err != nil {
		return zero, err
	}
	return value, nil
}

func aiSkinStoreAccessToken(ctx context.Context, rust interface {
	Call(context.Context, string, []byte) ([]byte, error)
}, store uint64, rejected *string) (account.SharedAccessToken, error) {
	var zero account.SharedAccessToken
	if rust == nil || store == 0 {
		return zero, aiSkinCodeError(wire.CodeHostUnavailable)
	}
	request := map[string]any{"session_store": store}
	if rejected != nil {
		request["rejected_token"] = *rejected
	}
	params, err := json.Marshal(request)
	if err != nil {
		return zero, account.Invalid
	}
	answer, err := rust.Call(ctx, "account_access_token", params)
	if err != nil {
		return zero, account.Unavailable
	}
	envelope, err := wire.ParseEnvelope(answer)
	if err != nil {
		return zero, account.Unavailable
	}
	if !envelope.OK {
		return zero, aiSkinAccountError(envelope.Err.Code)
	}
	if json.Unmarshal(envelope.Value, &zero) != nil || zero.AccessToken == "" || zero.UserID == "" {
		return zero, account.Unavailable
	}
	return zero, nil
}

func aiSkinEnsureAnonymous(ctx context.Context, rust interface {
	Call(context.Context, string, []byte) ([]byte, error)
}, store uint64) error {
	if rust == nil || store == 0 {
		return aiSkinCodeError(wire.CodeHostUnavailable)
	}
	params, err := json.Marshal(map[string]any{
		"session_store": store,
		"action":        map[string]string{"operation": "ensure_anonymous"},
	})
	if err != nil {
		return account.Invalid
	}
	answer, err := rust.Call(ctx, "account", params)
	if err != nil {
		return account.Unavailable
	}
	envelope, err := wire.ParseEnvelope(answer)
	if err != nil {
		return account.Unavailable
	}
	if !envelope.OK {
		return aiSkinAccountError(envelope.Err.Code)
	}
	return nil
}

func aiSkinAccountError(code string) error {
	if len(code) >= len("account_") && code[:len("account_")] == "account_" {
		return account.Error(code)
	}
	return aiSkinCodeError(code)
}

type aiSkinIllustrationResult struct {
	index    int
	proposal aiSkinProposal
	err      error
}

func aiSkinIllustrateAll(ctx context.Context, api *account.BackendClient, authenticate aiSkinAuthenticator, userID string, plans []skin.AiSkinPlan, job *wire.Job) ([]aiSkinProposal, error) {
	workCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make(chan aiSkinIllustrationResult, len(plans))
	var workers sync.WaitGroup
	for index, plan := range plans {
		workers.Add(1)
		go func(index int, plan skin.AiSkinPlan) {
			defer workers.Done()
			proposal, err := aiSkinIllustrate(workCtx, api, authenticate, userID, plan)
			results <- aiSkinIllustrationResult{index: index, proposal: proposal, err: err}
		}(index, plan)
	}
	go func() {
		workers.Wait()
		close(results)
	}()
	ordered := make([]aiSkinProposal, len(plans))
	var first error
	completed := uint64(0)
	for result := range results {
		if result.err != nil {
			if first == nil {
				first = result.err
				cancel()
			}
			continue
		}
		ordered[result.index] = result.proposal
		completed++
		if job != nil {
			job.Progress(map[string]uint64{"completed": completed})
		}
	}
	if first != nil {
		return nil, first
	}
	return ordered, nil
}

func aiSkinIllustrate(ctx context.Context, api *account.BackendClient, authenticate aiSkinAuthenticator, userID string, plan skin.AiSkinPlan) (proposal aiSkinProposal, err error) {
	job, err := aiSkinAuthenticated(ctx, api, authenticate, userID, func(client *account.BackendClient, token string) (account.AiSkinJob, error) {
		return client.CreateAiSkinJob(ctx, plan.ArtworkPrompt, token)
	})
	if err != nil {
		return aiSkinProposal{}, err
	}
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = aiSkinAuthenticated(cleanupCtx, api, authenticate, userID, func(client *account.BackendClient, token string) (struct{}, error) {
			return struct{}{}, client.DeleteAiSkinJob(cleanupCtx, job.ID, token)
		})
	}()
	var artwork *account.AiSkinArtwork
	deadline := time.Now().Add(aiSkinMaxArtworkSeconds * time.Second)
	for artwork == nil {
		if err := ctx.Err(); err != nil {
			return aiSkinProposal{}, err
		}
		if !time.Now().Before(deadline) {
			return aiSkinProposal{}, account.Unavailable
		}
		value, pollErr := aiSkinAuthenticated(ctx, api, authenticate, userID, func(client *account.BackendClient, token string) (account.AiSkinJob, error) {
			return client.GetAiSkinJob(ctx, job.ID, token)
		})
		if pollErr != nil {
			return aiSkinProposal{}, pollErr
		}
		switch value.State {
		case "running":
			timer := time.NewTimer(5 * time.Second)
			select {
			case <-ctx.Done():
				if !timer.Stop() {
					<-timer.C
				}
				return aiSkinProposal{}, ctx.Err()
			case <-timer.C:
			}
		case "succeeded":
			if value.Artwork == nil {
				return aiSkinProposal{}, errors.New("ai_skin_invalid")
			}
			artwork = value.Artwork
		case "failed":
			return aiSkinProposal{}, account.Unavailable
		default:
			return aiSkinProposal{}, account.Unavailable
		}
	}
	return aiSkinProposal{
		Name:          plan.Name,
		Description:   plan.Description,
		Design:        plan.Design,
		ArtworkPrompt: plan.ArtworkPrompt,
		Artwork:       *artwork,
	}, nil
}

func aiSkinErrorResponse(err error) []byte {
	if err == context.Canceled || err == context.DeadlineExceeded || err == account.Cancelled {
		return Err("ai_skin_cancelled", nil)
	}
	if err != nil && err.Error() == "ai_skin_invalid" {
		return Err("ai_skin_invalid", nil)
	}
	if code, ok := err.(aiSkinCodeError); ok {
		return Err(string(code), nil)
	}
	return accountDetailedError(err)
}
