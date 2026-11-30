package account

import (
	"context"
	"net/http"
	"slices"

	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/text"
)

var downloadLinkPlatforms = [...]string{"windows", "macos", "linux", "harmony-pc", "ios", "android", "harmony"}

type DownloadLink struct {
	SentTo *string `json:"sent_to"`
}

func ValidDownloadLinkPlatform(platform string) bool {
	return slices.Contains(downloadLinkPlatforms[:], platform)
}

func (c *BackendClient) DownloadLink(ctx context.Context, platform, token string) (DownloadLink, error) {
	if !ValidDownloadLinkPlatform(platform) || !text.IsLowerHex(token, 64) {
		return DownloadLink{}, Failure{Err: Invalid}
	}
	body, err := sjson.Marshal(struct {
		Platform string `json:"platform"`
	}{platform})
	if err != nil {
		return DownloadLink{}, Failure{Err: Invalid}
	}
	data, err := c.requestDetailed(ctx, http.MethodPost, "/v1/users/me/download-link", &token, body, jsonPolicy())
	if err != nil {
		return DownloadLink{}, err
	}
	var response struct {
		_      serde.Serde `serde:"Response"`
		SentTo string      `serde:"sent_to"`
	}
	if serde.Parse(data, &response) != nil || response.SentTo == "" || !text.IsBoundedText(response.SentTo, 320) {
		return DownloadLink{}, nil
	}
	return DownloadLink{SentTo: &response.SentTo}, nil
}

func (s *Session) DownloadLink(ctx context.Context, platform string) (DownloadLink, error) {
	if !ValidDownloadLinkPlatform(platform) {
		return DownloadLink{}, Failure{Err: Invalid}
	}
	_, value, _, err := authenticatedWithUserAt(ctx, s, nil, true, func(api *BackendClient, token string) (DownloadLink, error) {
		return api.DownloadLink(ctx, platform, token)
	})
	return value, err
}
