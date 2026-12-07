package account

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"uuid"

	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/text"
	"msime/core/prefs"
)

const communitySkinPath = "/v1/community/skins"

// CommunitySkinCategory 是键盘皮肤和候选皮肤共用的发布分类。
func CommunitySkinCategory(value string) string {
	switch value {
	case "nature", "guofeng", "acg", "cute", "food", "tech", "minimal":
		return value
	default:
		return "other"
	}
}

type CommunitySkin struct {
	_             serde.Serde                   `serde:"CommunitySkin,deny_unknown_fields"`
	ID            string                        `serde:"id" json:"id"`
	Name          string                        `serde:"name" json:"name"`
	Description   string                        `serde:"description" json:"description"`
	Author        string                        `serde:"author" json:"author"`
	Design        prefs.TouchKeyboardSkinDesign `serde:"design" json:"design"`
	Downloads     uint64                        `serde:"downloads" json:"downloads"`
	RatingCount   uint64                        `serde:"rating_count" json:"rating_count"`
	RatingAverage float64                       `serde:"rating_average" json:"rating_average"`
	Owned         bool                          `serde:"owned" json:"owned"`
	MyRating      uint8                         `serde:"my_rating" json:"my_rating"`
	Moderation    *string                       `serde:"moderation,default" json:"moderation,omitempty"`
	Category      *string                       `serde:"category,default" json:"category,omitempty"`
	Origin        *string                       `serde:"origin,default" json:"origin,omitempty"`
}

type CommunitySkinPage struct {
	_       serde.Serde     `serde:"CommunitySkinPage,deny_unknown_fields"`
	Skins   []CommunitySkin `serde:"skins" json:"skins"`
	HasMore bool            `serde:"has_more" json:"has_more"`
}

type communitySkinPublishRequest struct {
	ID          uuid.UUID                     `json:"id"`
	Name        string                        `json:"name"`
	Description string                        `json:"description"`
	Design      prefs.TouchKeyboardSkinDesign `json:"design"`
	Category    *string                       `json:"category,omitempty"`
}

func (item *CommunitySkin) validate() error {
	id, err := uuid.Parse(item.ID)
	if err != nil || id == uuid.Nil() || !validCommunityName(item.Name, 32) ||
		!validCommunityDescription(item.Description) || !validCommunityName(item.Author, 128) ||
		!item.Design.Validate() || item.Downloads > maxCommunityCount || item.RatingCount > maxCommunityCount ||
		item.MyRating > 5 || item.RatingAverage < 0 || item.RatingAverage > 5 ||
		item.RatingCount == 0 && item.RatingAverage != 0 {
		return Unavailable
	}
	item.ID = id.String()
	if item.Category != nil {
		value := CommunitySkinCategory(*item.Category)
		item.Category = &value
	}
	if item.Moderation != nil {
		switch *item.Moderation {
		case "approved", "pending", "removed":
		default:
			value := "unknown"
			item.Moderation = &value
		}
	}
	if item.Origin != nil {
		switch *item.Origin {
		case "user", "ai":
		default:
			value := "unknown"
			item.Origin = &value
		}
	}
	return nil
}

func validateCommunitySkinPage(page *CommunitySkinPage) error {
	if len(page.Skins) > 20 || page.HasMore && len(page.Skins) == 0 {
		return Unavailable
	}
	seen := make(map[string]struct{}, len(page.Skins))
	for i := range page.Skins {
		if err := page.Skins[i].validate(); err != nil {
			return err
		}
		if _, ok := seen[page.Skins[i].ID]; ok {
			return Unavailable
		}
		seen[page.Skins[i].ID] = struct{}{}
	}
	return nil
}

func validateCommunitySkinQuery(offset uint64, search string) error {
	if offset > 1_000_000 || !text.IsBoundedChars(search, 128) {
		return Invalid
	}
	return nil
}

func (s *Session) CommunitySkins(ctx context.Context, offset uint64, search string, mine bool, category *string, excludeAI bool) (CommunitySkinPage, error) {
	if err := validateCommunitySkinQuery(offset, search); err != nil {
		return CommunitySkinPage{}, err
	}
	if category != nil {
		value := CommunitySkinCategory(*category)
		category = &value
	}
	path := communitySkinPath + "?offset=" + strconv.FormatUint(offset, 10) + "&q=" + accountPercentEncode(search)
	switch {
	case mine && excludeAI:
		path += "&scope=mine&fields=moderation,origin"
	case mine:
		path += "&scope=mine&fields=moderation"
	case excludeAI:
		path += "&fields=origin"
	}
	if category != nil {
		path += "&category=" + *category
	}
	path += "&include=category"
	if excludeAI {
		path += "&exclude=ai"
	}
	return withOptionalAccount(ctx, s, mine, func(api *BackendClient, token *string) (CommunitySkinPage, error) {
		page, err := communitySkinJSON[CommunitySkinPage](ctx, api, http.MethodGet, path, token, nil, excludeAI)
		if err != nil {
			return CommunitySkinPage{}, err
		}
		if err := validateCommunitySkinPage(&page); err != nil {
			return CommunitySkinPage{}, err
		}
		if excludeAI {
			filtered := page.Skins[:0]
			for _, skin := range page.Skins {
				if skin.Origin != nil && *skin.Origin == "user" {
					filtered = append(filtered, skin)
				}
			}
			page.Skins = filtered
		}
		return page, nil
	})
}

func (s *Session) CommunitySkin(ctx context.Context, id uuid.UUID, excludeAI bool) (CommunitySkin, error) {
	if id == uuid.Nil() {
		return CommunitySkin{}, Invalid
	}
	fields := "fields=moderation"
	if excludeAI {
		fields = "fields=moderation,origin"
	}
	path := communitySkinPath + "/" + id.String() + "?" + fields + "&include=category"
	if excludeAI {
		path += "&exclude=ai"
	}
	return withOptionalAccount(ctx, s, false, func(api *BackendClient, token *string) (CommunitySkin, error) {
		item, err := communitySkinJSON[CommunitySkin](ctx, api, http.MethodGet, path, token, nil, excludeAI)
		if err != nil {
			return CommunitySkin{}, err
		}
		if err := item.validate(); err != nil || item.ID != id.String() {
			return CommunitySkin{}, Unavailable
		}
		if excludeAI && (item.Origin == nil || *item.Origin != "user") {
			return CommunitySkin{}, NotFound
		}
		return item, nil
	})
}

func (s *Session) DownloadCommunitySkin(ctx context.Context, id uuid.UUID, excludeAI bool) (prefs.TouchKeyboardSkinDesign, error) {
	if id == uuid.Nil() {
		return prefs.TouchKeyboardSkinDesign{}, Invalid
	}
	return withOptionalAccount(ctx, s, true, func(api *BackendClient, token *string) (prefs.TouchKeyboardSkinDesign, error) {
		return downloadCommunitySkinWithToken(ctx, api, token, id, excludeAI)
	})
}

func DownloadCommunitySkinWithToken(ctx context.Context, api *BackendClient, token string, id uuid.UUID, excludeAI bool) (prefs.TouchKeyboardSkinDesign, error) {
	if id == uuid.Nil() || token == "" {
		return prefs.TouchKeyboardSkinDesign{}, Invalid
	}
	return downloadCommunitySkinWithToken(ctx, api, &token, id, excludeAI)
}

func downloadCommunitySkinWithToken(ctx context.Context, api *BackendClient, token *string, id uuid.UUID, excludeAI bool) (prefs.TouchKeyboardSkinDesign, error) {
	path := communitySkinPath + "/" + id.String() + "/download"
	if excludeAI {
		path += "?exclude=ai"
	}
	var result struct {
		_      serde.Serde                   `serde:"CommunitySkinDownload,deny_unknown_fields"`
		Design prefs.TouchKeyboardSkinDesign `serde:"design" json:"design"`
	}
	result, err := communitySkinJSON[struct {
		_      serde.Serde                   `serde:"CommunitySkinDownload,deny_unknown_fields"`
		Design prefs.TouchKeyboardSkinDesign `serde:"design" json:"design"`
	}](ctx, api, http.MethodPost, path, token, nil, excludeAI)
	if err != nil {
		return prefs.TouchKeyboardSkinDesign{}, err
	}
	if !result.Design.Validate() {
		return prefs.TouchKeyboardSkinDesign{}, Unavailable
	}
	return result.Design.Normalized(), nil
}

func (s *Session) RateCommunitySkin(ctx context.Context, id uuid.UUID, stars uint8) error {
	if id == uuid.Nil() || stars < 1 || stars > 5 {
		return Invalid
	}
	return s.rateCommunityItem(ctx, communitySkinPath, id, stars)
}

func RateCommunitySkinWithToken(ctx context.Context, api *BackendClient, token string, id uuid.UUID, stars uint8) error {
	return rateCommunityItemWithToken(ctx, api, communitySkinPath, token, id, stars)
}

func (s *Session) PublishCommunitySkin(ctx context.Context, id uuid.UUID, name, description string, design prefs.TouchKeyboardSkinDesign, category *string) error {
	if err := validateCommunitySkinPublish(id, name, description, design); err != nil {
		return err
	}
	if category != nil {
		value := CommunitySkinCategory(*category)
		category = &value
	}
	_, _, _, err := authenticatedWithUserAt(ctx, s, nil, false, func(api *BackendClient, token string) (struct{}, error) {
		return struct{}{}, publishCommunitySkinWithToken(ctx, api, token, id, name, description, design, category)
	})
	return err
}

func PublishCommunitySkinWithToken(ctx context.Context, api *BackendClient, token string, id uuid.UUID, name, description string, design prefs.TouchKeyboardSkinDesign, category *string) error {
	if err := validateCommunitySkinPublish(id, name, description, design); err != nil {
		return err
	}
	return publishCommunitySkinWithToken(ctx, api, token, id, name, description, design, category)
}

func publishCommunitySkinWithToken(ctx context.Context, api *BackendClient, token string, id uuid.UUID, name, description string, design prefs.TouchKeyboardSkinDesign, category *string) error {
	if category != nil {
		value := CommunitySkinCategory(*category)
		category = &value
	}
	var result struct {
		ID uuid.UUID `json:"id"`
	}
	result, err := requestJSON[struct {
		ID uuid.UUID `json:"id"`
	}](ctx, api, http.MethodPost, communitySkinPath, &token, communitySkinPublishRequest{ID: id, Name: name, Description: description, Design: design, Category: category}, jsonPolicy(), false)
	if err != nil {
		return err
	}
	if result.ID != id {
		return Unavailable
	}
	return nil
}

func (s *Session) SetCommunitySkinCategory(ctx context.Context, id uuid.UUID, category string) (CommunitySkin, error) {
	if id == uuid.Nil() {
		return CommunitySkin{}, Invalid
	}
	category = CommunitySkinCategory(category)
	return s.patchCommunitySkinCategory(ctx, id, category, nil)
}

func SetCommunitySkinCategoryWithToken(ctx context.Context, api *BackendClient, token string, id uuid.UUID, category string) (CommunitySkin, error) {
	if id == uuid.Nil() {
		return CommunitySkin{}, Invalid
	}
	return patchCommunitySkinCategoryWithToken(ctx, api, token, id, CommunitySkinCategory(category))
}

func patchCommunitySkinCategoryWithToken(ctx context.Context, api *BackendClient, token string, id uuid.UUID, category string) (CommunitySkin, error) {
	var result CommunitySkin
	result, err := requestJSON[CommunitySkin](ctx, api, http.MethodPatch, communitySkinPath+"/"+id.String()+"?include=category", &token, map[string]string{"category": category}, jsonPolicy(), false)
	if err != nil {
		return CommunitySkin{}, err
	}
	if err := result.validate(); err != nil || result.ID != id.String() || result.Category == nil || *result.Category != category {
		return CommunitySkin{}, Unavailable
	}
	return result, nil
}

func (s *Session) patchCommunitySkinCategory(ctx context.Context, id uuid.UUID, category string, _ *loginGeneration) (CommunitySkin, error) {
	_, result, _, err := authenticatedWithUserAt(ctx, s, nil, false, func(api *BackendClient, token string) (CommunitySkin, error) {
		return patchCommunitySkinCategoryWithToken(ctx, api, token, id, category)
	})
	return result, err
}

func (s *Session) UnpublishCommunitySkin(ctx context.Context, id uuid.UUID) error {
	return s.deleteCommunityItem(ctx, nil, communitySkinPath, id)
}

func UnpublishCommunitySkinWithToken(ctx context.Context, api *BackendClient, token string, id uuid.UUID) error {
	return deleteCommunityItemWithToken(ctx, api, communitySkinPath, token, id)
}

func validateCommunitySkinPublish(id uuid.UUID, name, description string, design prefs.TouchKeyboardSkinDesign) error {
	if id == uuid.Nil() || !validCommunityName(name, 32) || !validCommunityDescription(description) || !design.Validate() {
		return Invalid
	}
	return nil
}

func communitySkinJSON[T any](ctx context.Context, api *BackendClient, method, path string, token *string, body any, excludeAI bool) (T, error) {
	var value T
	if !excludeAI {
		return requestJSON[T](ctx, api, method, path, token, body, jsonPolicy(), false)
	}
	data, err := requestBody(ctx, api, method, path, token, body)
	if err != nil {
		return value, err
	}
	if !strings.EqualFold(data.Header.Get("X-MSIME-Skin-Origin"), "v1") {
		_ = data.Body.Close()
		return value, Unavailable
	}
	if data.Body != nil {
		defer data.Body.Close()
	}
	decoded, err := readDetailedResponse(data, maxJSONBytes)
	if err != nil {
		if failure, ok := err.(Failure); ok && failure.Err == Invalid {
			return value, Unavailable
		}
		return value, err
	}
	if serde.Parse(decoded, &value) != nil {
		return value, Unavailable
	}
	return value, nil
}

// requestBody 保留成功响应头，供只接受声明了能力的社区请求使用。
func requestBody(ctx context.Context, api *BackendClient, method, path string, token *string, body any) (*http.Response, error) {
	var data []byte
	var err error
	if body != nil {
		data, err = sjsonMarshal(body)
		if err != nil {
			return nil, Invalid
		}
	}
	request, err := api.prepare(ctx, method, path, token, data, jsonPolicy())
	if err != nil {
		return nil, err
	}
	return api.send(request, jsonPolicy().timeout)
}

func sjsonMarshal(value any) ([]byte, error) {
	return sjson.Marshal(value)
}
