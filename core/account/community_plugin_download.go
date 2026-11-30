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

type CommunityPluginDownload = plugins.CommunityDownload

func (s *Session) DownloadCommunityPlugin(ctx context.Context, id uuid.UUID) (CommunityPluginDownload, error) {
	if id == uuid.Nil() {
		return CommunityPluginDownload{}, Invalid
	}
	policy := jsonPolicy()
	policy.responseLimit, policy.timeout = 11_300_000, 90*time.Second
	return withOptionalAccount(ctx, s, true, func(api *BackendClient, token *string) (CommunityPluginDownload, error) {
		path := communityPluginPath + "/" + id.String() + "/download"
		download, err := requestJSON[CommunityPluginDownload](ctx, api, http.MethodPost, path, token, struct{}{}, policy, false)
		if err != nil {
			return CommunityPluginDownload{}, err
		}
		actual, err := uuid.Parse(download.ID)
		if err != nil || actual == uuid.Nil() || actual != id || !download.Kind.ValidExternalID(download.PluginID) ||
			strings.TrimSpace(download.Version) == "" || !text.IsBoundedText(download.Version, 32) ||
			download.Size == 0 || download.Size > plugins.MaxCommunityArchiveBytes || !text.IsLowerHex(download.SHA256, 64) ||
			download.Archive == "" || len(download.Archive) > base64.StdEncoding.EncodedLen(plugins.MaxCommunityArchiveBytes) {
			return CommunityPluginDownload{}, Unavailable
		}
		download.ID = actual.String()
		return download, nil
	})
}
