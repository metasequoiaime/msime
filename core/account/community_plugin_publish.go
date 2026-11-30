package account

import (
	"context"
	"encoding/base64"
	"net/http"
	"strings"
	"time"

	"msime/core/base/text"
	"msime/core/plugins"
	"uuid"
)

type CommunityPluginPublishRequest struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Kind        plugins.Kind `json:"kind"`
	PluginID    string       `json:"plugin_id"`
	Version     string       `json:"version"`
	Archive     string       `json:"archive"`
}

func (s *Session) PublishCommunityPlugin(ctx context.Context, request CommunityPluginPublishRequest) (CommunityPlugin, error) {
	id, err := uuid.Parse(request.ID)
	if err != nil || id == uuid.Nil() || !validCommunityName(request.Name, 32) || !validCommunityDescription(request.Description) || !request.Kind.ValidExternalID(request.PluginID) || strings.TrimSpace(request.Version) == "" || !text.IsBoundedText(request.Version, 32) || request.Archive == "" || len(request.Archive) > base64.StdEncoding.EncodedLen(plugins.MaxCommunityArchiveBytes) {
		return CommunityPlugin{}, Invalid
	}
	request.ID = id.String()
	policy := requestPolicy{requestLimit: 11_300_000, responseLimit: 64 * 1024, timeout: 90 * time.Second, accept: "application/json"}
	return withOptionalAccount(ctx, s, true, func(api *BackendClient, token *string) (CommunityPlugin, error) {
		item, err := requestJSON[CommunityPlugin](ctx, api, http.MethodPost, communityPluginPath, token, request, policy, false)
		if err != nil {
			return CommunityPlugin{}, err
		}
		if item.validate() != nil || item.ID != request.ID || item.Kind != request.Kind || item.PluginID != request.PluginID {
			return CommunityPlugin{}, Unavailable
		}
		return item, nil
	})
}
