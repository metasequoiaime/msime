// Package community is the 社区皮肤 tab of the 主题 page: the desktop gallery of candidate window skins (community/community-candidate-skins.tsx and use-community-candidate-skin-gallery.ts), to browse by category, search, install into the skin root, rate, report or block their authors, sync with one's own skin library, and publish an installed skin through the publish dialog (candidate-skin-publish-dialog.tsx), whose package check and repairs follow the host's candidate_skin_* codes.
package community

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"sync"

	"msime/settings-nsgo/internal/pages/community/skins/kit"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/candidatepreview"
)

// License is an entry's licence, each field "" when the manifest has none.
type License struct {
	Code   string `json:"code"`
	Assets string `json:"assets"`
	Source string `json:"source"`
}

// Skin is one gallery entry (CommunityCandidateSkin); package_id is its manifest id and the folder it installs into.
type Skin struct {
	ID            string  `json:"id"`
	PackageID     string  `json:"package_id"`
	Name          string  `json:"name"`
	Description   string  `json:"description"`
	Author        string  `json:"author"`
	Version       string  `json:"version"`
	License       License `json:"license"`
	Size          int     `json:"size"`
	FileCount     int     `json:"file_count"`
	Downloads     int     `json:"downloads"`
	RatingCount   int     `json:"rating_count"`
	RatingAverage float64 `json:"rating_average"`
	Owned         bool    `json:"owned"`
	MyRating      int     `json:"my_rating"`
	CreatedAt     string  `json:"created_at"`
	Visibility    string  `json:"visibility"`
	UpdatedAt     string  `json:"updated_at"`
	Moderation    string  `json:"moderation"`
	Category      string  `json:"category"`
}

// ItemID implements kit.Item.
func (s Skin) ItemID() string { return s.ID }

// Visibilities of a package.
const (
	Public  = "public"
	Private = "private"
)

// PackPreview is what the packer reads of an installed package before uploading (candidate_skin_pack_preview).
type PackPreview struct {
	SuggestedName string `json:"suggestedName"`
	License       struct {
		Code   *string `json:"code"`
		Assets *string `json:"assets"`
		Source *string `json:"source"`
	} `json:"license"`
	FileCount int `json:"fileCount"`
	Size      int `json:"size"`
}

// SyncReport is one sync of the skin root with one's library (candidate_skin_sync).
type SyncReport struct {
	Uploaded     []string `json:"uploaded"`
	Downloaded   []string `json:"downloaded"`
	DeletedLocal []string `json:"deleted_local"`
	DeletedCloud []string `json:"deleted_cloud"`
	Skipped      []struct {
		PackageID string `json:"package_id"`
		Code      string `json:"code"`
	} `json:"skipped"`
	Stopped *string `json:"stopped"`
}

// client is the candidate skin side of msime_client_community for one skin root.
type client struct {
	rust  *rust.Client
	where kit.Where
}

func (c client) call(ctx context.Context, action map[string]any, out any) error {
	return kit.Call(ctx, c.rust, c.where, action, out)
}

func (c client) list(ctx context.Context, offset int, search string, mine bool, category string) (kit.Page[Skin], error) {
	action := map[string]any{"operation": "candidate_skin_list", "offset": offset, "search": search, "mine": mine}
	if category != "" {
		action["category"] = category
	}
	var page struct {
		Skins   []Skin `json:"skins"`
		HasMore bool   `json:"has_more"`
	}
	err := c.call(ctx, action, &page)
	return kit.Page[Skin]{Items: page.Skins, HasMore: page.HasMore}, err
}

func (c client) detail(ctx context.Context, id string) (Skin, error) {
	var s Skin
	err := c.call(ctx, map[string]any{"operation": "candidate_skin_detail", "id": id}, &s)
	return s, err
}

func (c client) rate(ctx context.Context, id string, stars int) error {
	return c.call(ctx, map[string]any{"operation": "candidate_skin_rate", "id": id, "stars": stars}, nil)
}

func (c client) unpublish(ctx context.Context, id string) error {
	return c.call(ctx, map[string]any{"operation": "candidate_skin_unpublish", "id": id}, nil)
}

func (c client) report(ctx context.Context, id, reason, detail string) error {
	action := map[string]any{"operation": "report", "kind": kit.KindCandidateSkins, "id": id, "reason": reason}
	if detail != "" {
		action["detail"] = detail
	}
	return c.call(ctx, action, nil)
}

func (c client) install(ctx context.Context, id string, replace bool) error {
	return c.call(ctx, map[string]any{"operation": "candidate_skin_install", "id": id, "replace": replace}, nil)
}

func (c client) update(op, key string) func(ctx context.Context, id string) (Skin, error) {
	return func(ctx context.Context, id string) (Skin, error) {
		var s Skin
		err := c.call(ctx, map[string]any{"operation": op, "id": id, strings.TrimPrefix(op, "candidate_skin_set_"): key}, &s)
		return s, err
	}
}

// errPreview is a preview that is not a PNG or JPEG data URL.
var errPreview = errors.New("community: the preview is not an image data URL")

func (c client) preview(ctx context.Context, id string) ([]byte, error) {
	var out struct {
		DataURL string `json:"dataUrl"`
	}
	if err := c.call(ctx, map[string]any{"operation": "candidate_skin_preview", "id": id}, &out); err != nil {
		return nil, err
	}
	head, data, ok := strings.Cut(out.DataURL, ",")
	if !ok || !strings.HasPrefix(head, "data:image/") || !strings.HasSuffix(head, ";base64") {
		return nil, errPreview
	}
	return base64.StdEncoding.DecodeString(data)
}

// previewCacheCapacity is how many previews the gallery keeps.
const previewCacheCapacity = 16

// previews remember each entry's preview with the updated_at it was read at: an author replacing a work in place keeps its id and changes updated_at, so the new preview replaces the old one.
type previews struct {
	mu    sync.Mutex
	order []string
	byID  map[string]cachedPreview
}

type cachedPreview struct {
	revision string
	data     []byte
}

func (p *previews) get(id, revision string) ([]byte, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	c, ok := p.byID[id]
	if !ok || c.revision != revision {
		return nil, false
	}
	return c.data, true
}

func (p *previews) put(id, revision string, data []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.byID == nil {
		p.byID = map[string]cachedPreview{}
	}
	if _, ok := p.byID[id]; ok {
		for i, x := range p.order {
			if x == id {
				p.order = append(p.order[:i], p.order[i+1:]...)
				break
			}
		}
	}
	p.byID[id] = cachedPreview{revision: revision, data: data}
	p.order = append(p.order, id)
	for len(p.order) > previewCacheCapacity {
		delete(p.byID, p.order[0])
		p.order = p.order[1:]
	}
}

// installedPackage reports whether the skin root holds package id, which an install would replace.
func installedPackage(cat candidatepreview.Catalog, id string) bool {
	_, ok := cat.Find(id)
	return ok
}
