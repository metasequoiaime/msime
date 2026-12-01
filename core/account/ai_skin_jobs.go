package account

import (
	"context"
	"encoding/base64"
	"strings"

	"msime/core/base/serde"
	"msime/core/base/text"
)

const (
	maxAiSkinJobPromptChars = 1200
	maxAiSkinJobReasonBytes = 256
	maxAiSkinArtworkBytes   = 8 * 1024 * 1024
)

// AiSkinArtwork 是 AI 皮肤任务返回的图片。
type AiSkinArtwork struct {
	_        serde.Serde `serde:"AiSkinArtwork"`
	B64JSON  string      `json:"b64_json" serde:"b64_json"`
	MimeType string      `json:"mime_type" serde:"mime_type"`
	Width    uint32      `json:"width" serde:"width"`
	Height   uint32      `json:"height" serde:"height"`
}

// AiSkinJob 是 AI 皮肤插画任务的状态。
type AiSkinJob struct {
	_         serde.Serde    `serde:"AiSkinJob"`
	ID        string         `json:"id" serde:"id"`
	State     string         `json:"state" serde:"state"`
	Artwork   *AiSkinArtwork `json:"artwork,omitempty" serde:"artwork,default"`
	Reason    *string        `json:"reason,omitempty" serde:"reason,default"`
	ExpiresAt *string        `json:"expires_at,omitempty" serde:"expires_at,default"`
}

func (c *BackendClient) CreateAiSkinJob(ctx context.Context, prompt, token string) (AiSkinJob, error) {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" || !text.IsBoundedChars(prompt, maxAiSkinJobPromptChars) || strings.IndexByte(prompt, 0) >= 0 {
		return AiSkinJob{}, accountFailure(Invalid, true)
	}
	value, err := requestJSON[AiSkinJob](ctx, c, "POST", "/v1/skins/jobs", &token, struct {
		Prompt string `json:"prompt"`
	}{prompt}, jsonPolicy(), true)
	if err == nil {
		err = accountFailure(validateAiSkinJob(value), true)
	}
	return value, err
}

func (c *BackendClient) GetAiSkinJob(ctx context.Context, id, token string) (AiSkinJob, error) {
	if !text.IsLowerHex(id, 48) {
		return AiSkinJob{}, accountFailure(Invalid, true)
	}
	value, err := requestJSON[AiSkinJob](ctx, c, "GET", "/v1/skins/jobs/"+id, &token, nil, jsonPolicy(), true)
	if err == nil {
		err = accountFailure(validateAiSkinJob(value), true)
		if err == nil && value.ID != id {
			err = accountFailure(Unavailable, true)
		}
	}
	return value, err
}

func (c *BackendClient) DeleteAiSkinJob(ctx context.Context, id, token string) error {
	if !text.IsLowerHex(id, 48) {
		return accountFailure(Invalid, true)
	}
	_, err := c.requestDetailed(ctx, "DELETE", "/v1/skins/jobs/"+id, &token, nil, jsonPolicy())
	return err
}

func validateAiSkinJob(job AiSkinJob) error {
	if !text.IsLowerHex(job.ID, 48) || job.State != "running" && job.State != "succeeded" && job.State != "failed" {
		return Unavailable
	}
	if job.Reason != nil && len(*job.Reason) > maxAiSkinJobReasonBytes {
		job.Reason = nil
	}
	if job.Artwork != nil {
		if !validateAiSkinArtwork(*job.Artwork) {
			return Unavailable
		}
	}
	return nil
}

func validateAiSkinArtwork(artwork AiSkinArtwork) bool {
	if artwork.MimeType != "image/png" && artwork.MimeType != "image/jpeg" || artwork.Width < 1 || artwork.Width > 2048 || artwork.Height < 1 || artwork.Height > 2048 || len(artwork.B64JSON) > 11*1024*1024 {
		return false
	}
	data, err := base64.StdEncoding.DecodeString(artwork.B64JSON)
	if err != nil || len(data) == 0 || len(data) > maxAiSkinArtworkBytes {
		return false
	}
	if artwork.MimeType == "image/png" {
		return strings.HasPrefix(string(data), "\x89PNG\r\n\x1a\n")
	}
	return strings.HasPrefix(string(data), "\xff\xd8\xff")
}
