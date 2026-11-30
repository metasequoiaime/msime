// Package kit is what the skin community pages share: the msime_client_community request (the account session by directory or the phone's injected store, the skin root, the state root), the publication categories and field rules, the community error sentences, a paged gallery with its detail, rating, unpublishing and reporting, and the pieces of their pages (packages/ui's community-gallery.ts, community-helpers.ts and the community-* sections).
package kit

import (
	"context"
	"crypto/rand"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/community/skins/kit/locales"
	"msime/settings-nsgo/internal/rust"
)

// Where names the directories a community request needs: the account session's (empty on phones, whose core injects session_store), the skin root for candidate skin operations and the state root for keyboard skin installs.
type Where struct {
	Account   string
	Skins     string
	StateRoot string
}

// WhereOf is the account directory of the app's paths.
func WhereOf(p hostenv.Paths) Where { return Where{Account: p.AccountDirectory} }

// Request is msime_client_community's request for action.
func (w Where) Request(action map[string]any) map[string]any {
	req := map[string]any{"action": action}
	if w.Account != "" {
		req["directory"] = w.Account
	}
	if w.Skins != "" {
		req["skins_directory"] = w.Skins
	}
	if w.StateRoot != "" {
		req["state_root"] = w.StateRoot
	}
	return req
}

// Call runs one community operation. It blocks on the network: call it off the graph goroutine.
func Call(ctx context.Context, c *rust.Client, w Where, action map[string]any, out any) error {
	return c.Call(ctx, "community", w.Request(action), out)
}

// SignedIn reports whether a 水杉 account is signed in (account status: the device's anonymous account does not count). Call it off the graph goroutine.
func SignedIn(ctx context.Context, c *rust.Client, w Where) (bool, error) {
	req := map[string]any{"action": map[string]any{"operation": "status"}}
	if w.Account != "" {
		req["directory"] = w.Account
	}
	var out struct {
		User any `json:"user"`
	}
	if err := c.Call(ctx, "account", req, &out); err != nil {
		return false, err
	}
	return out.User != nil, nil
}

// UUID is a random version 4 UUID: a publication's id, chosen by the host and kept across retries of the same publication so the server can tell them apart from a second one.
func UUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0F | 0x40
	b[8] = b[8]&0x3F | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// Code is err's envelope code, "" for anything else.
func Code(err error) string {
	if e, ok := err.(*rust.Error); ok {
		return e.Code
	}
	return ""
}

// NeedsSignIn reports whether err asks the user to sign in.
func NeedsSignIn(err error) bool { return Code(err) == "community_unauthorized" }

// Categories are the publication categories, shared with the server's fixed ids, in their filter and form order.
var Categories = []string{"nature", "guofeng", "acg", "cute", "food", "tech", "minimal", "other"}

// CategoryLabel names a category; "" names none (a server older than categories), and an unknown one is "".
func CategoryLabel(cx *core.Scope, c string) string {
	switch c {
	case "nature":
		return locales.CategoryNature(cx)
	case "guofeng":
		return locales.CategoryGuofeng(cx)
	case "acg":
		return locales.CategoryAcg(cx)
	case "cute":
		return locales.CategoryCute(cx)
	case "food":
		return locales.CategoryFood(cx)
	case "tech":
		return locales.CategoryTech(cx)
	case "minimal":
		return locales.CategoryMinimal(cx)
	case "other":
		return locales.CategoryOther(cx)
	}
	return ""
}

// NameLimit and DescriptionLimit are the publication fields' bounds, in characters.
const (
	NameLimit        = 32
	DescriptionLimit = 280
)

// Fields are a publication's trimmed name and description and whether they are valid (communityPublishFields): a name of 1-32 characters and a description of at most 280.
type Fields struct {
	Name, Description        string
	NameValid, DescriptionOK bool
}

// PublishFields checks a publication's name and description.
func PublishFields(name, description string) Fields {
	f := Fields{Name: strings.TrimSpace(name), Description: strings.TrimSpace(description)}
	n := utf8.RuneCountInString(f.Name)
	f.NameValid = n > 0 && n <= NameLimit
	f.DescriptionOK = utf8.RuneCountInString(f.Description) <= DescriptionLimit
	return f
}

// BoundName cuts a name to NameLimit characters, as the name fields do while typing.
func BoundName(s string) string {
	r := []rune(s)
	if len(r) > NameLimit {
		return string(r[:NameLimit])
	}
	return s
}

// ReportReasons are the fixed report reasons in their dialog order, each the exact string sent (CommunityReportReason::ALL).
var ReportReasons = []string{"侵权/抄袭", "色情低俗", "违法违规", "垃圾广告", "恶意插件", "其他"}

// ReportDetailLimit bounds a report's optional detail.
const ReportDetailLimit = 1000

// Kinds of the report and block operations.
const (
	KindKeyboardSkins  = "skins"
	KindCandidateSkins = "candidate-skins"
)
