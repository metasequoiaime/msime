package account

import (
	"bytes"
	"context"
	"encoding/base64"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
	"uuid"

	"msime/core/base/serde"
	"msime/core/base/text"
	"msime/core/skin/catalog"
)

const (
	candidateSkinPath         = "/v1/community/candidate-skins"
	candidateSkinFields       = "include=category&resources=canvas-v1"
	candidateSkinDetailFields = "fields=sync&fields=moderation&" + candidateSkinFields
	maxCandidatePreviewBytes  = 256 << 10
	maxCandidatePackageBytes  = 2 << 20
	maxCandidateManifestBytes = 65_536
	maxCandidateFiles         = 37
)

type CandidateSkinVisibility string

func (CandidateSkinVisibility) SerdeVariants() []string { return []string{"public", "private"} }

// CandidateSkinCategory 把未知分类映射到可被旧客户端显示的「其他」。
func CandidateSkinCategory(value string) string {
	switch value {
	case "nature", "guofeng", "acg", "cute", "food", "tech", "minimal":
		return value
	default:
		return "other"
	}
}

type candidateSkinLicense struct {
	_      serde.Serde `serde:"CandidateSkinLicense,deny_unknown_fields"`
	Code   string      `serde:"code" json:"code"`
	Assets string      `serde:"assets" json:"assets"`
	Source string      `serde:"source" json:"source"`
}

type CandidateSkinItem struct {
	_             serde.Serde             `serde:"CandidateSkinItem,deny_unknown_fields"`
	ID            string                  `serde:"id" json:"id"`
	PackageID     string                  `serde:"package_id" json:"package_id"`
	Name          string                  `serde:"name" json:"name"`
	Description   string                  `serde:"description" json:"description"`
	Author        string                  `serde:"author" json:"author"`
	Version       string                  `serde:"version" json:"version"`
	License       candidateSkinLicense    `serde:"license" json:"license"`
	Size          uint64                  `serde:"size" json:"size"`
	FileCount     uint64                  `serde:"file_count" json:"file_count"`
	Downloads     uint64                  `serde:"downloads" json:"downloads"`
	RatingCount   uint64                  `serde:"rating_count" json:"rating_count"`
	RatingAverage float64                 `serde:"rating_average" json:"rating_average"`
	Owned         bool                    `serde:"owned" json:"owned"`
	MyRating      uint8                   `serde:"my_rating" json:"my_rating"`
	CreatedAt     string                  `serde:"created_at" json:"created_at"`
	Visibility    CandidateSkinVisibility `serde:"visibility,default" json:"visibility"`
	UpdatedAt     string                  `serde:"updated_at,default" json:"updated_at"`
	RequestSHA256 string                  `serde:"request_sha256,default" json:"request_sha256,omitzero"`
	Moderation    *string                 `serde:"moderation" json:"moderation,omitzero"`
	Category      *string                 `serde:"category" json:"category,omitzero"`
}

type CandidateSkinPage struct {
	_       serde.Serde         `serde:"CandidateSkinPage,deny_unknown_fields"`
	Skins   []CandidateSkinItem `serde:"skins" json:"skins"`
	HasMore bool                `serde:"has_more" json:"has_more"`
}

type CandidateSkinPackage struct {
	_         serde.Serde       `serde:"CandidateSkinPackage,deny_unknown_fields"`
	ID        string            `serde:"id"`
	PackageID string            `serde:"package_id"`
	Manifest  string            `serde:"manifest"`
	Files     map[string]string `serde:"files"`
}

func (item *CandidateSkinItem) validate() error {
	id, err := uuid.Parse(item.ID)
	if item.Visibility == "" {
		item.Visibility = "public"
	}
	if err != nil || id == uuid.Nil() || !catalog.IsExternalID(item.PackageID) ||
		!validCommunityName(item.Name, 32) || !validCommunityName(item.Author, 128) ||
		!validCommunityDescription(item.Description) ||
		item.Version == "" || !text.IsBoundedText(item.Version, 32) ||
		!text.IsBoundedText(item.License.Code, 120) || !text.IsBoundedText(item.License.Assets, 120) ||
		!text.IsBoundedText(item.License.Source, 500) || item.Visibility == "public" && strings.TrimSpace(item.License.Assets) == "" ||
		item.Size > maxCandidatePackageBytes || item.FileCount > maxCandidateFiles || item.Downloads > maxCommunityCount ||
		item.RatingCount > maxCommunityCount || item.MyRating > 5 || item.RatingAverage < 0 || item.RatingAverage > 5 ||
		item.RatingCount == 0 && item.RatingAverage != 0 ||
		item.CreatedAt == "" || !text.IsBoundedText(item.CreatedAt, 64) || !text.IsBoundedText(item.UpdatedAt, 64) ||
		item.RequestSHA256 != "" && !text.IsLowerHex(item.RequestSHA256, 64) {
		return Unavailable
	}
	item.ID = id.String()
	if item.Category != nil {
		category := CandidateSkinCategory(*item.Category)
		item.Category = &category
	}
	if item.Moderation != nil {
		switch *item.Moderation {
		case "approved", "pending", "removed":
		default:
			unknown := "unknown"
			item.Moderation = &unknown
		}
	}
	return nil
}

func (s *Session) CandidateSkins(ctx context.Context, offset uint64, search string, mine bool, category *string) (CandidateSkinPage, error) {
	if offset > 1_000_000 || !text.IsBoundedChars(search, 128) {
		return CandidateSkinPage{}, Invalid
	}
	target := candidateSkinPath + "?offset=" + strconv.FormatUint(offset, 10) + "&q=" + accountPercentEncode(search)
	if mine {
		target += "&scope=mine&fields=sync&fields=moderation"
	} else {
		target += "&fields=sync"
	}
	if category != nil {
		target += "&category=" + CandidateSkinCategory(*category)
	}
	target += "&" + candidateSkinFields
	return withOptionalAccount(ctx, s, mine, func(api *BackendClient, token *string) (CandidateSkinPage, error) {
		page, err := requestJSON[CandidateSkinPage](ctx, api, http.MethodGet, target, token, nil, jsonPolicy(), false)
		if err != nil {
			return CandidateSkinPage{}, err
		}
		if len(page.Skins) > 20 || page.HasMore && len(page.Skins) == 0 {
			return CandidateSkinPage{}, Unavailable
		}
		seen := make(map[string]struct{}, len(page.Skins))
		for i := range page.Skins {
			item := &page.Skins[i]
			if err := item.validate(); err != nil {
				return CandidateSkinPage{}, err
			}
			if _, duplicate := seen[item.ID]; duplicate {
				return CandidateSkinPage{}, Unavailable
			}
			seen[item.ID] = struct{}{}
		}
		return page, nil
	})
}

func (s *Session) CandidateSkinDetail(ctx context.Context, id uuid.UUID) (CandidateSkinItem, error) {
	if id == uuid.Nil() {
		return CandidateSkinItem{}, Invalid
	}
	return withOptionalAccount(ctx, s, false, func(api *BackendClient, token *string) (CandidateSkinItem, error) {
		return requestCandidateSkinItem(ctx, api, http.MethodGet, id, candidateSkinDetailFields, token, nil, jsonPolicy())
	})
}

func (s *Session) CandidateSkinPreview(ctx context.Context, id uuid.UUID) (string, error) {
	if id == uuid.Nil() {
		return "", Invalid
	}
	type preview struct {
		_           serde.Serde `serde:"CandidateSkinPreview,deny_unknown_fields"`
		Path        string      `serde:"path"`
		ContentType string      `serde:"content_type"`
		Data        string      `serde:"data"`
	}
	policy := jsonPolicy()
	policy.responseLimit = 512 << 10
	return withOptionalAccount(ctx, s, false, func(api *BackendClient, token *string) (string, error) {
		image, err := requestJSON[preview](ctx, api, http.MethodGet, candidateSkinPath+"/"+id.String()+"/preview", token, nil, policy, false)
		if err != nil {
			return "", err
		}
		return candidatePreviewDataURL(image.Path, image.ContentType, image.Data)
	})
}

func candidatePreviewDataURL(name, contentType, encoded string) (string, error) {
	var expected, magic string
	switch strings.ToLower(path.Ext(name)) {
	case ".png":
		expected, magic = "image/png", "\x89PNG\r\n\x1a\n"
	case ".jpg", ".jpeg":
		expected, magic = "image/jpeg", "\xff\xd8\xff"
	default:
		return "", Unavailable
	}
	if contentType != expected || !catalog.SafeResourcePath(name) ||
		len(encoded) > base64.StdEncoding.EncodedLen(maxCandidatePreviewBytes) || strings.ContainsAny(encoded, "\r\n") {
		return "", Unavailable
	}
	data, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || len(data) > maxCandidatePreviewBytes || !bytes.HasPrefix(data, []byte(magic)) {
		return "", Unavailable
	}
	return "data:" + expected + ";base64," + encoded, nil
}

func (s *Session) RateCandidateSkin(ctx context.Context, id uuid.UUID, stars uint8) error {
	if id == uuid.Nil() || stars < 1 || stars > 5 {
		return Invalid
	}
	return s.rateCommunityItem(ctx, candidateSkinPath, id, stars)
}

func (s *Session) SetCandidateSkinCategory(ctx context.Context, id uuid.UUID, category string) (CandidateSkinItem, error) {
	category = CandidateSkinCategory(category)
	return s.patchCandidateSkin(ctx, id, "category", category, func(item CandidateSkinItem) bool {
		return item.Category != nil && *item.Category == category
	})
}

func (s *Session) SetCandidateSkinVisibility(ctx context.Context, id uuid.UUID, visibility CandidateSkinVisibility) (CandidateSkinItem, error) {
	if visibility != "private" && visibility != "public" {
		return CandidateSkinItem{}, Invalid
	}
	return s.patchCandidateSkin(ctx, id, "visibility", string(visibility), func(item CandidateSkinItem) bool {
		return item.Visibility == visibility
	})
}

func (s *Session) patchCandidateSkin(ctx context.Context, id uuid.UUID, field, value string, applied func(CandidateSkinItem) bool) (CandidateSkinItem, error) {
	if id == uuid.Nil() {
		return CandidateSkinItem{}, Invalid
	}
	return s.patchCandidateSkinAt(ctx, nil, id, field, value, applied)
}

func (s *Session) patchCandidateSkinAt(ctx context.Context, expected *loginGeneration, id uuid.UUID, field, value string, applied func(CandidateSkinItem) bool) (CandidateSkinItem, error) {
	_, item, _, err := authenticatedWithUserAt(ctx, s, expected, false, func(api *BackendClient, token string) (CandidateSkinItem, error) {
		item, err := requestCandidateSkinItem(ctx, api, http.MethodPatch, id, candidateSkinFields, &token, map[string]string{field: value}, jsonPolicy())
		if err == nil && !applied(item) {
			return CandidateSkinItem{}, Unavailable
		}
		return item, err
	})
	return item, err
}

func requestCandidateSkinItem(ctx context.Context, api *BackendClient, method string, id uuid.UUID, query string, token *string, body any, policy requestPolicy) (CandidateSkinItem, error) {
	item, err := requestJSON[CandidateSkinItem](ctx, api, method, candidateSkinItemPath(id, query), token, body, policy, false)
	if err != nil {
		return CandidateSkinItem{}, err
	}
	if err := item.validate(); err != nil || item.ID != id.String() {
		return CandidateSkinItem{}, Unavailable
	}
	return item, nil
}

func (s *Session) DownloadCandidateSkin(ctx context.Context, id uuid.UUID) (CandidateSkinPackage, error) {
	return s.downloadCandidateSkinAt(ctx, nil, id)
}

func (s *Session) downloadCandidateSkinAt(ctx context.Context, expected *loginGeneration, id uuid.UUID) (CandidateSkinPackage, error) {
	if id == uuid.Nil() {
		return CandidateSkinPackage{}, Invalid
	}
	policy := jsonPolicy()
	policy.responseLimit, policy.timeout = 4<<20, 90*time.Second
	_, pack, _, err := authenticatedWithUserAt(ctx, s, expected, false, func(api *BackendClient, token string) (CandidateSkinPackage, error) {
		target := candidateSkinPath + "/" + id.String() + "/download?resources=canvas-v1"
		pack, err := requestJSON[CandidateSkinPackage](ctx, api, http.MethodPost, target, &token, nil, policy, false)
		if err != nil {
			return CandidateSkinPackage{}, err
		}
		actual, parseErr := uuid.Parse(pack.ID)
		if parseErr != nil || actual != id || !catalog.IsExternalID(pack.PackageID) ||
			len(pack.Manifest) == 0 || len(pack.Manifest) > maxCandidateManifestBytes || len(pack.Files) == 0 || len(pack.Files) > maxCandidateFiles {
			return CandidateSkinPackage{}, Unavailable
		}
		pack.ID = actual.String()
		return pack, nil
	})
	return pack, err
}

func (s *Session) UnpublishCandidateSkin(ctx context.Context, id uuid.UUID) error {
	return s.unpublishCandidateSkinAt(ctx, nil, id)
}

func (s *Session) unpublishCandidateSkinAt(ctx context.Context, expected *loginGeneration, id uuid.UUID) error {
	return s.deleteCommunityItem(ctx, expected, candidateSkinPath, id)
}
