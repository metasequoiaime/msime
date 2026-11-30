package svc

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"msime/core/base/sjson"
	"msime/core/netx"
	"msime/core/providers/ai"
	"msime/core/wire"
)

func init() { addArea("ai_models", aiModelsRegister) }

type aiModelsRequest struct {
	Endpoint string `json:"endpoint"`
	Token    string `json:"token"`
}

func aiModelsRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "ai_models",
		Flags: FlagJobAllowed,
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return aiModels(r, d) })
}

func aiModels(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > ai.ModelsRequestLimit {
		return Err("ai_invalid", nil)
	}
	var request aiModelsRequest
	if sjson.Unmarshal(r.Params, &request) != nil {
		return Err("ai_invalid", nil)
	}
	if err := ai.ValidateModelsToken(request.Token); err != nil {
		return Err(err.Error(), nil)
	}
	modelsURL, err := ai.ModelsURL(request.Endpoint)
	if err != nil {
		return Err(err.Error(), nil)
	}
	if d.Network == nil {
		return Err(ai.ErrModelsUnavailable.Error(), nil)
	}
	models, err := fetchAIModels(r.Ctx, d.Network, modelsURL, request.Token)
	if err != nil {
		return Err(err.Error(), nil)
	}
	return OK(models)
}

func fetchAIModels(ctx context.Context, network *netx.Service, endpoint, token string) ([]string, error) {
	client, err := network.Client(netx.Profile{
		Endpoint:        endpoint,
		UserAgent:       "msime/nsgo",
		TotalTimeout:    15 * time.Second,
		ConnectTimeout:  5 * time.Second,
		ReadIdleTimeout: 15 * time.Second,
		RedirectLimit:   0,
		HTTPSOnly:       strings.HasPrefix(endpoint, "https://"),
	})
	if err != nil {
		return nil, ai.ErrModelsUnavailable
	}
	defer client.Close()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, ai.ErrModelsUnavailable
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, ai.ErrModelsUnavailable
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		_ = response.Body.Close()
		return nil, ai.ErrModelsUnavailable
	}
	body, err := netx.ReadBounded(response, ai.ModelsResponseLimit)
	if err != nil {
		if errors.Is(err, netx.ErrBodyLimit) {
			return nil, ai.ErrModelsInvalid
		}
		return nil, ai.ErrModelsUnavailable
	}
	return ai.ParseModels(body)
}
