package account

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"uuid"

	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/text"
	"msime/core/plugins"
)

const (
	communityPluginPath   = "/v1/community/plugins"
	maxPluginArchiveBytes = plugins.MaxCommunityArchiveBytes
)

type CommunityPlugin struct {
	_             serde.Serde  `serde:"CommunityPlugin,deny_unknown_fields"`
	ID            string       `serde:"id" json:"id"`
	Kind          plugins.Kind `serde:"kind" json:"kind"`
	PluginID      string       `serde:"plugin_id" json:"plugin_id"`
	Name          string       `serde:"name" json:"name"`
	Description   string       `serde:"description" json:"description"`
	Author        string       `serde:"author" json:"author"`
	Version       string       `serde:"version" json:"version"`
	License       string       `serde:"license" json:"license"`
	Size          uint64       `serde:"size" json:"size"`
	SHA256        string       `serde:"sha256" json:"sha256"`
	Downloads     uint64       `serde:"downloads" json:"downloads"`
	RatingCount   uint64       `serde:"rating_count" json:"rating_count"`
	RatingAverage float64      `serde:"rating_average" json:"rating_average"`
	Owned         bool         `serde:"owned" json:"owned"`
	MyRating      uint8        `serde:"my_rating" json:"my_rating"`
	CreatedAt     string       `serde:"created_at" json:"created_at"`
	Moderation    *string      `serde:"moderation" json:"moderation,omitzero"`
	Permissions   []string     `serde:"permissions,default" json:"permissions,omitempty"`
}

func (item *CommunityPlugin) validate() error {
	id, err := uuid.Parse(item.ID)
	if err != nil || id == uuid.Nil() || !item.Kind.ValidExternalID(item.PluginID) ||
		!validCommunityName(item.Name, 32) || !validCommunityName(item.Author, 128) ||
		!validCommunityDescription(item.Description) || strings.TrimSpace(item.Version) == "" ||
		!text.IsBoundedText(item.Version, 32) || strings.TrimSpace(item.License) == "" || !text.IsBoundedText(item.License, 64) ||
		item.Size == 0 || item.Size > maxPluginArchiveBytes || !text.IsLowerHex(item.SHA256, 64) ||
		item.Downloads > maxCommunityCount || item.RatingCount > maxCommunityCount || item.MyRating > 5 ||
		!(item.RatingAverage >= 0 && item.RatingAverage <= 5) || item.RatingCount == 0 && item.RatingAverage != 0 ||
		item.CreatedAt == "" || !text.IsBoundedText(item.CreatedAt, 64) || !item.validPermissions() {
		return Unavailable
	}
	item.ID = id.String()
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

func (item CommunityPlugin) validPermissions() bool {
	if item.Kind != plugins.Script {
		return len(item.Permissions) == 0
	}
	if len(item.Permissions) > 16 {
		return false
	}
	seen := make(map[string]struct{}, len(item.Permissions))
	for _, name := range item.Permissions {
		if name == "" || len(name) > 32 {
			return false
		}
		for i := range len(name) {
			if name[i] != '_' && (name[i] < 'a' || name[i] > 'z') {
				return false
			}
		}
		if _, duplicate := seen[name]; duplicate {
			return false
		}
		seen[name] = struct{}{}
	}
	return true
}

type CommunityPluginPage struct {
	Plugins []CommunityPlugin `json:"plugins"`
	HasMore bool              `json:"has_more"`
	Skipped int               `json:"skipped"`
}

type communityPluginPageWire struct {
	_       serde.Serde       `serde:"CommunityPluginPageWire,deny_unknown_fields"`
	Plugins []json.RawMessage `serde:"plugins"`
	HasMore bool              `serde:"has_more"`
}

func decodeCommunityPluginPage(wire communityPluginPageWire) (CommunityPluginPage, error) {
	if len(wire.Plugins) > 20 || wire.HasMore && len(wire.Plugins) == 0 {
		return CommunityPluginPage{}, Unavailable
	}
	page := CommunityPluginPage{Plugins: []CommunityPlugin{}, HasMore: wire.HasMore}
	seen := make(map[string]struct{}, len(wire.Plugins))
	for _, raw := range wire.Plugins {
		var probe struct {
			Kind any `json:"kind"`
		}
		// 只有不认识的字符串类型跳过。其余字段或结构不合法仍拒绝整页。
		if sjson.Unmarshal(raw, &probe) != nil {
			return CommunityPluginPage{}, Unavailable
		}
		if kind, ok := probe.Kind.(string); ok && !plugins.Kind(kind).Supported() {
			page.Skipped++
			continue
		}
		var item CommunityPlugin
		if serde.Parse(raw, &item) != nil || item.validate() != nil {
			return CommunityPluginPage{}, Unavailable
		}
		if _, duplicate := seen[item.ID]; duplicate {
			return CommunityPluginPage{}, Unavailable
		}
		seen[item.ID] = struct{}{}
		page.Plugins = append(page.Plugins, item)
	}
	return page, nil
}

func (s *Session) CommunityPlugins(ctx context.Context, offset uint64, search string, kind *plugins.Kind, mine bool) (CommunityPluginPage, error) {
	if offset > 100_000 || len(search) > 128 || !text.IsBoundedChars(search, 128) || kind != nil && !kind.Supported() {
		return CommunityPluginPage{}, Invalid
	}
	path := communityPluginPath + "?offset=" + strconv.FormatUint(offset, 10) + "&q=" + accountPercentEncode(search)
	if kind != nil {
		path += "&kind=" + string(*kind)
	}
	if mine {
		path += "&scope=mine&fields=moderation"
	}
	path += "&" + plugins.CommunityKindsDeclaration()
	return withOptionalAccount(ctx, s, mine, func(api *BackendClient, token *string) (CommunityPluginPage, error) {
		wire, err := requestJSON[communityPluginPageWire](ctx, api, http.MethodGet, path, token, nil, jsonPolicy(), false)
		if err != nil {
			return CommunityPluginPage{}, err
		}
		return decodeCommunityPluginPage(wire)
	})
}

func (s *Session) CommunityPluginDetail(ctx context.Context, id uuid.UUID) (CommunityPlugin, error) {
	if id == uuid.Nil() {
		return CommunityPlugin{}, Invalid
	}
	return withOptionalAccount(ctx, s, false, func(api *BackendClient, token *string) (CommunityPlugin, error) {
		path := communityPluginPath + "/" + id.String() + "?fields=moderation&" + plugins.CommunityKindsDeclaration()
		item, err := requestJSON[CommunityPlugin](ctx, api, http.MethodGet, path, token, nil, jsonPolicy(), false)
		if err != nil {
			return CommunityPlugin{}, err
		}
		if item.validate() != nil || item.ID != id.String() {
			return CommunityPlugin{}, Unavailable
		}
		return item, nil
	})
}

func (s *Session) RateCommunityPlugin(ctx context.Context, id uuid.UUID, stars uint8) error {
	if id == uuid.Nil() || stars < 1 || stars > 5 {
		return Invalid
	}
	return s.rateCommunityItem(ctx, communityPluginPath, id, stars)
}

func (s *Session) DeleteCommunityPlugin(ctx context.Context, id uuid.UUID) error {
	return s.deleteCommunityItem(ctx, nil, communityPluginPath, id)
}
