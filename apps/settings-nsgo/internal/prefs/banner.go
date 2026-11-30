package prefs

import (
	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/widgets/banner"
	"msime/settings-nsgo/locales"
)

// StatusBanner shows what the user must know about the preferences above a page: a conflict to resolve, with re-apply and discard; a save the file refused; a file that could not be read. Nothing shows while all is well.
func StatusBanner(cx *core.Scope, s *Store) core.Node {
	return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
		core.Show{When: func() bool { return s.State() == Conflict }, Then: func(cx *core.Scope) core.Node {
			return banner.Banner{Kind: banner.Warning, Title: locales.ConflictTitle(cx), TestID: "prefs-conflict",
				Actions: []banner.Action{
					{Label: locales.ConflictReapply(cx), OnPress: s.Reapply, Primary: true, TestID: "prefs-reapply"},
					{Label: locales.ConflictDiscard(cx), OnPress: s.Discard, TestID: "prefs-discard"},
				}}
		}},
		core.Show{When: func() bool { return s.SaveErr() != "" }, Then: func(cx *core.Scope) core.Node {
			return banner.Banner{Kind: banner.Error, TestID: "prefs-save-error", Text: func() string { return locales.SaveFailed(cx, s.SaveErr()) }}
		}},
		core.Show{When: func() bool { return s.State() == Failed }, Then: func(cx *core.Scope) core.Node {
			return banner.Banner{Kind: banner.Error, TestID: "prefs-load-error", Text: func() string { return locales.LoadFailed(cx, s.Err()) }}
		}},
	}}
}
