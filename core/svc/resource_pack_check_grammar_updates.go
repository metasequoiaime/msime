package svc

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/netx"
	"msime/core/prefs"
	"msime/core/resources"
	"msime/core/wire"
)

const (
	resourcePackGrammarCatalogRequestLimit = 16 * 1024
	resourcePackGrammarCatalogURL          = "https://raw.githubusercontent.com/metasequoiaime/msime/develop/resources/grammar-models.catalog.json"
	resourcePackGrammarCatalogLimit        = 1024 * 1024
)

func init() { addArea("resource_pack_check_grammar_updates", resourcePackCheckGrammarUpdatesRegister) }

type resourcePackGrammarCatalogRequest struct {
	_         sjson.DenyUnknownFields
	StateRoot string `json:"state_root"`
	Channel   string `json:"channel"`
}

func resourcePackCheckGrammarUpdatesRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "resource_pack_check_grammar_updates",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return resourcePackCheckGrammarUpdates(r, d) })
}

func resourcePackCheckGrammarUpdates(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > resourcePackGrammarCatalogRequestLimit {
		return Err("invalid resource pack request", nil)
	}
	var request resourcePackGrammarCatalogRequest
	if sjson.Unmarshal(r.Params, &request) != nil {
		return Err("invalid resource pack request", nil)
	}
	if len(request.StateRoot) > 4096 || !pathtrust.IsAbs(request.StateRoot) {
		return Err("invalid state root", nil)
	}
	channel := prefs.UpdateChannelStable
	if request.Channel != "" {
		parsed, ok := prefs.ParseUpdateChannel(request.Channel)
		if !ok {
			return Err("invalid resource pack request", nil)
		}
		channel = parsed
	}
	if d.Network == nil {
		return Err("local_model_network: network unavailable", nil)
	}
	catalog, err := fetchGrammarCatalog(r.Ctx, d.Network, resourcePackGrammarCatalogURL)
	if err != nil {
		return Err(err.Error(), nil)
	}
	return OK(resources.CheckGrammarUpdates(request.StateRoot, channel.String(), catalog))
}

func fetchGrammarCatalog(ctx context.Context, network *netx.Service, endpoint string) (resources.GrammarCatalog, error) {
	if network == nil || endpoint == "" {
		return resources.GrammarCatalog{}, errors.New("local_model_network: network unavailable")
	}
	httpsOnly := strings.HasPrefix(endpoint, "https://")
	client, err := network.Client(netx.Profile{
		Endpoint:        endpoint,
		UserAgent:       "msime/nsgo",
		TotalTimeout:    30 * time.Second,
		ConnectTimeout:  15 * time.Second,
		ReadIdleTimeout: 30 * time.Second,
		RedirectLimit:   5,
		HTTPSOnly:       httpsOnly,
	})
	if err != nil {
		return resources.GrammarCatalog{}, fmt.Errorf("local_model_network: %w", err)
	}
	defer client.Close()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return resources.GrammarCatalog{}, fmt.Errorf("local_model_network: %w", err)
	}
	response, err := client.Do(request)
	if err != nil {
		return resources.GrammarCatalog{}, fmt.Errorf("local_model_network: %w", err)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		_ = response.Body.Close()
		return resources.GrammarCatalog{}, fmt.Errorf("local_model_network: grammar catalog HTTP status %d", response.StatusCode)
	}
	body, err := netx.ReadBounded(response, resourcePackGrammarCatalogLimit)
	if err != nil {
		if errors.Is(err, netx.ErrBodyLimit) {
			return resources.GrammarCatalog{}, errors.New("local_model_network: grammar catalog too large")
		}
		return resources.GrammarCatalog{}, fmt.Errorf("local_model_network: %w", err)
	}
	return resources.ParseGrammarCatalog(body)
}
