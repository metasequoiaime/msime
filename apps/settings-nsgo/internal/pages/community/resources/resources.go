// Package resources is the 词库 and 回复模板 tabs of the 社区 page (community-resources.tsx, community-resource-detail.tsx, community-resource-editor.tsx and their hooks): browse shared dictionaries and reply templates by scope and search, save, rate, report, block an author, import a dictionary into the account's cloud dictionary or the local one, keep a reply template for the phone's 高情商回复 keyboard, and publish or update one's own.
//
// Every operation is one msime_client_community request (resource_list, resource_detail, resource_save, resource_rate, resource_apply, resource_publish, resource_unpublish, report), authenticated by the account session of the account directory on desktop and by the injected session store on phones. The reply library the phone's keyboard reads is msime_client_community_resource_library on the file the host names; the local dictionary import is the dictionary page's dictionary.settings.
package resources

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/community"
	"msime/settings-nsgo/internal/pages/community/home"
	"msime/settings-nsgo/internal/pages/community/resources/locales"
	"msime/settings-nsgo/internal/pages/community/skins/kit"
	"msime/settings-nsgo/internal/rust"
)

// The tabs' places on the 社区 page: after the 皮肤 tab, the dictionaries, then the reply templates (CommunityCategoryTabs).
const (
	DictionaryOrder = 20
	ReplyOrder      = 30
)

// Resource kinds, as the community service names them.
const (
	KindDictionary = "dictionary"
	KindReply      = "reply"
)

// Method names this package calls, checked against dispatch.describe by its bridge test.
const (
	MethodCommunity         = "community"
	MethodLibrary           = "community_resource_library"
	MethodDictionarySetting = "dictionary.settings"
)

// ParamCommunityLibrary is the phone host's parameter naming the reply library file its keyboard reads (CommunityLibrary.json: Android's private files directory, iOS's app group container). Without it the 高情商回复 buttons do not show, as on desktops, which have no such keyboard.
const ParamCommunityLibrary = "community_library"

// Bounds of a publication (useCommunityResourcePublication).
const (
	MaxEntries     = 128
	MaxPromptChars = 2000
	DefaultWeight  = "100000"
)

func init() {
	community.RegisterTab(home.TabDictionaries, DictionaryOrder, locales.DictionaryTab, func(cx *core.Scope) core.Node { return New(cx, KindDictionary) }, DictionariesOffered)
	community.RegisterTab(home.TabReplies, ReplyOrder, locales.ReplyTab, func(cx *core.Scope) core.Node { return New(cx, KindReply) }, RepliesOffered)
}

// DictionariesOffered reports whether the 社区 page has the resource galleries: the phones, and Windows and Linux, whose settings host the community resources (macOS browses only candidate skins there).
func DictionariesOffered(cx *core.Scope) bool {
	client := rust.Use(cx)
	if client == nil || !client.Has(MethodCommunity) {
		return false
	}
	c := caps.Use(cx)
	return c.Mobile || c.Platform == hostenv.PlatformWindows || c.Platform == hostenv.PlatformLinux
}

// RepliesOffered adds to DictionariesOffered that the host offers AI generation, whose 高情商回复 prompts the reply templates are (CommunityCategoryTabs' hasReplies).
func RepliesOffered(cx *core.Scope) bool {
	return DictionariesOffered(cx) && caps.Use(cx).Bool("ai_generation", true)
}

// Word is one shared dictionary entry (SharedWord).
type Word struct {
	Kind   string `json:"kind"`
	Code   string `json:"code"`
	Word   string `json:"word"`
	Weight int64  `json:"weight"`
}

// Phrase is one entry of a shared phrase pack, which these tabs only carry along.
type Phrase struct {
	Text  string `json:"text"`
	Group string `json:"group,omitempty"`
}

// Content is a resource's payload: a dictionary's entries or a reply template's prompt.
type Content struct {
	Entries []Word   `json:"entries,omitempty"`
	Prompt  *string  `json:"prompt,omitempty"`
	Phrases []Phrase `json:"phrases,omitempty"`
}

// Resource is one shared dictionary or reply template (CommunityResource). It goes back to the core as it came, to keep a reply template in the library, so its JSON is the service's.
type Resource struct {
	ID            string  `json:"id"`
	Kind          string  `json:"kind"`
	Name          string  `json:"name"`
	Description   string  `json:"description"`
	Author        string  `json:"author"`
	Content       Content `json:"content"`
	Revision      uint32  `json:"revision"`
	Saves         int     `json:"saves"`
	Saved         bool    `json:"saved"`
	Owned         bool    `json:"owned"`
	RatingCount   int     `json:"rating_count"`
	RatingAverage float64 `json:"rating_average"`
	MyRating      int     `json:"my_rating"`
	Moderation    *string `json:"moderation,omitempty"`
}

// ItemID implements kit.Item.
func (r Resource) ItemID() string { return r.ID }

// Removed reports whether moderators took one's own resource down.
func (r Resource) Removed() bool { return r.Owned && r.Moderation != nil && *r.Moderation == "removed" }

// PromptText is a reply template's prompt, "" without one.
func (r Resource) PromptText() string {
	if r.Content.Prompt == nil {
		return ""
	}
	return *r.Content.Prompt
}

// reportKind is the report and block kind of a resource kind.
func reportKind(kind string) string {
	if kind == KindDictionary {
		return "dictionaries"
	}
	return "replies"
}

// api is the community resource service of one account session. Its methods block on the network: call them off the graph goroutine.
type api struct {
	client      *rust.Client
	where       kit.Where
	hostOptions string
	library     string
}

func (a api) call(ctx context.Context, action map[string]any, out any) error {
	return kit.Call(ctx, a.client, a.where, action, out)
}

// page is resource_list's answer.
type page struct {
	Items   []Resource `json:"items"`
	HasMore bool       `json:"has_more"`
}

func (a api) list(ctx context.Context, kind, scope, search string, offset int) (kit.Page[Resource], error) {
	var p page
	err := a.call(ctx, map[string]any{"operation": "resource_list", "kind": kind, "scope": scope, "search": search, "offset": offset}, &p)
	return kit.Page[Resource]{Items: p.Items, HasMore: p.HasMore}, err
}

func (a api) detail(ctx context.Context, id string) (Resource, error) {
	var r Resource
	err := a.call(ctx, map[string]any{"operation": "resource_detail", "id": id}, &r)
	return r, err
}

func (a api) save(ctx context.Context, id string, saved bool) error {
	return a.call(ctx, map[string]any{"operation": "resource_save", "id": id, "saved": saved}, nil)
}

func (a api) rate(ctx context.Context, id string, stars int) error {
	return a.call(ctx, map[string]any{"operation": "resource_rate", "id": id, "stars": stars}, nil)
}

func (a api) unpublish(ctx context.Context, id string) error {
	return a.call(ctx, map[string]any{"operation": "resource_unpublish", "id": id}, nil)
}

// Application is resource_apply's answer: the cloud dictionary's revision and how many entries it took.
type Application struct {
	Revision         int64  `json:"revision"`
	Imported         int    `json:"imported"`
	ResourceRevision uint32 `json:"resource_revision"`
}

// apply merges a dictionary at revision into the account's cloud dictionary; the service refuses a revision that is no longer the current one.
func (a api) apply(ctx context.Context, id string, revision uint32) (Application, error) {
	var out Application
	err := a.call(ctx, map[string]any{"operation": "resource_apply", "id": id, "resource_revision": revision}, &out)
	return out, err
}

func (a api) report(ctx context.Context, kind, id, reason, detail string) error {
	action := map[string]any{"operation": "report", "kind": reportKind(kind), "id": id, "reason": reason}
	if detail != "" {
		action["detail"] = detail
	}
	return a.call(ctx, action, nil)
}

func (a api) publish(ctx context.Context, id, kind, name, description string, content Content, revision uint32) error {
	return a.call(ctx, map[string]any{"operation": "resource_publish", "id": id, "kind": kind, "name": name, "description": description,
		"content": content, "revision": revision}, nil)
}

// canImportLocally reports whether the host has a local dictionary to import into: dictionary.settings on the HostOptions document.
func (a api) canImportLocally() bool {
	return a.hostOptions != "" && a.client.Has(MethodDictionarySetting)
}

// localKind is the local dictionary kind of a shared entry kind.
func localKind(kind string) string {
	if kind == "quick" {
		return "quick_phrase"
	}
	return kind
}

// importLocally imports a dictionary's entries into the local dictionary, one standard-format import per entry kind in the order the kinds first appear, and returns how many entries were applied (importCommunityDictionary).
func (a api) importLocally(ctx context.Context, entries []Word, now time.Time) (int64, error) {
	var order []string
	groups := map[string][]Word{}
	for _, e := range entries {
		if _, ok := groups[e.Kind]; !ok {
			order = append(order, e.Kind)
		}
		groups[e.Kind] = append(groups[e.Kind], e)
	}
	var applied int64
	for _, kind := range order {
		lines := make([]string, 0, len(groups[kind]))
		for _, e := range groups[kind] {
			lines = append(lines, e.Word+"\t"+e.Code+"\t"+strconv.FormatInt(e.Weight, 10))
		}
		action := map[string]any{"operation": "import", "kind": localKind(kind), "format": "standard", "text": strings.Join(lines, "\n"),
			"request_id": fmt.Sprintf("community-local-%d-%s", now.UnixMilli(), kind)}
		job, err := a.client.Start(ctx, MethodDictionarySetting, map[string]any{"host_options": a.hostOptions, "action": action})
		if err != nil {
			return applied, err
		}
		var r struct {
			Applied int64 `json:"applied"`
		}
		if err := job.Wait(ctx, &r); err != nil {
			return applied, err
		}
		applied += r.Applied
	}
	return applied, nil
}

// libraryCall runs one reply library operation; every one answers with the whole library, which these tabs do not need.
func (a api) libraryCall(ctx context.Context, action map[string]any) error {
	var library json.RawMessage
	return a.client.Call(ctx, MethodLibrary, map[string]any{"file": a.library, "action": action}, &library)
}

// storeReply keeps a reply template for the 高情商回复 keyboard.
func (a api) storeReply(ctx context.Context, item Resource) error {
	return a.libraryCall(ctx, map[string]any{"operation": "save_reply", "item": item})
}

// removeReply forgets a kept reply template; the community save stays.
func (a api) removeReply(ctx context.Context, id string) error {
	return a.libraryCall(ctx, map[string]any{"operation": "remove", "id": id})
}

// libraryFile is the reply library the phone host names, "" on desktops and when the host names none or a relative path.
func libraryFile(cx *core.Scope, mobile bool) string {
	if !mobile {
		return ""
	}
	file, _ := cx.HostParams()[ParamCommunityLibrary].(string)
	if !filepath.IsAbs(file) {
		return ""
	}
	return file
}

// Message words a resource gallery failure (resourceMessage): the moderation refusals, the community status codes with this gallery's own sentence for a storage failure, an unreadable reply library, and the shared fallback; never the server's text.
func Message(cx *core.Scope, err error) string {
	if m := kit.ModerationMessage(cx, err); m != "" {
		return m
	}
	switch kit.Code(err) {
	case "community_forbidden":
		return locales.StatusForbidden(cx)
	case "community_unauthorized":
		return locales.StatusUnauthorized(cx)
	case "community_not_found":
		return locales.StatusNotFound(cx)
	case "community_cancelled":
		return locales.StatusCancelled(cx)
	case "community_storage":
		return locales.StatusStorage(cx)
	case "community_conflict":
		return locales.StatusConflict(cx)
	case "community_rate_limited":
		return locales.StatusRateLimited(cx)
	case "community_invalid":
		return locales.StatusInvalid(cx)
	case "community_resource_library_format":
		return locales.LibraryFormat(cx)
	}
	return locales.Unavailable(cx)
}

// KindTitle names a kind: 词库 or 回复模板.
func KindTitle(cx *core.Scope, kind string) string {
	if kind == KindDictionary {
		return locales.KindDictionary(cx)
	}
	return locales.KindReply(cx)
}
