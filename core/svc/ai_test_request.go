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

func init() { addArea("ai_test", aiTestRegister) }

type aiTestRequest struct {
	Endpoint string `json:"endpoint"`
	Model    string `json:"model"`
	Prompt   string `json:"prompt"`
	Token    string `json:"token"`
	Text     string `json:"text"`
}

func aiTestRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "ai_test",
		Flags: FlagJobAllowed,
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return aiTest(r, d) })
}

func aiTest(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > ai.ModelsRequestLimit {
		return Err("ai_invalid", nil)
	}
	var request aiTestRequest
	if sjson.Unmarshal(r.Params, &request) != nil {
		return Err("ai_invalid", nil)
	}
	if err := ai.ValidateTestRequest(request.Endpoint, request.Model, request.Prompt, request.Token, request.Text); err != nil {
		return Err(err.Error(), nil)
	}
	if d.Network == nil {
		return Err(ai.ErrTestUnavailable.Error(), nil)
	}
	reply, err := fetchAITest(r.Ctx, d.Network, request)
	if err != nil {
		return Err(err.Error(), nil)
	}
	return OK(reply)
}

func fetchAITest(ctx context.Context, network *netx.Service, request aiTestRequest) (string, error) {
	client, err := network.Client(netx.Profile{
		Endpoint:        request.Endpoint,
		UserAgent:       "msime/nsgo",
		TotalTimeout:    15 * time.Second,
		ConnectTimeout:  5 * time.Second,
		ReadIdleTimeout: 15 * time.Second,
		RedirectLimit:   0,
		HTTPSOnly:       strings.HasPrefix(request.Endpoint, "https://"),
	})
	if err != nil {
		return "", ai.ErrTestUnavailable
	}
	defer client.Close()
	body, err := sjson.Marshal(ai.TestBody(request.Endpoint, request.Model, request.Prompt, request.Text))
	if err != nil {
		return "", ai.ErrTestInvalid
	}
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, request.Endpoint, strings.NewReader(string(body)))
	if err != nil {
		return "", ai.ErrTestUnavailable
	}
	httpRequest.Header.Set("Content-Type", "application/json")
	if request.Token != "" {
		httpRequest.Header.Set("Authorization", "Bearer "+request.Token)
	}
	response, err := client.Do(httpRequest)
	if err != nil {
		return "", ai.ErrTestUnavailable
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		_ = response.Body.Close()
		return "", ai.ErrTestUnavailable
	}
	data, err := netx.ReadBounded(response, ai.ModelsResponseLimit)
	if err != nil {
		if errors.Is(err, netx.ErrBodyLimit) {
			return "", ai.ErrTestInvalid
		}
		return "", ai.ErrTestUnavailable
	}
	return ai.ParseTestReply(data)
}
