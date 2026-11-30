// Package privacy is the 隐私 settings page of the phones (route settings:privacy, under 我的; pages/privacy-page.tsx): what stays on the phone and when anything leaves it, the anonymous usage reporting switch, the blocked community authors and the full privacy policy. The sentences agree with PRIVACY.md: cloud suggestions are off by default, voice and AI chat send only what one uses them on, skins, dictionaries and statistics never upload by themselves, and usage reporting is on by default without any typed text.
//
// The HarmonyOS-only rows of the React page (the privacy consent and the screen capture protection) have no host here.
package privacy

import (
	"context"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/blockedauthors"
	"msime/settings-nsgo/internal/pages/community/skins/kit"
	"msime/settings-nsgo/internal/pages/privacy/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

// ID is the page's route id.
const ID = "privacy"

// UsageReportingKey is the preference of anonymous usage reporting, on when absent.
const UsageReportingKey = "usage_reporting"

// PolicyURL is the full privacy policy.
const PolicyURL = "https://msime.app/privacy/"

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.Shield, New: New})
}

// New builds the page.
func New(cx *core.Scope) core.Node {
	c := caps.Use(cx)
	ai := c.Bool("ai_generation", true)
	voiceTitle, voiceHelp := locales.VoiceAndAI(cx), locales.VoiceAndAIHelp(cx)
	if !ai {
		voiceTitle, voiceHelp = locales.Voice(cx), locales.VoiceHelp(cx)
	}
	groups := []core.Node{
		row.Group{Title: locales.DataGroup(cx), TestID: "data", Rows: []core.Node{
			row.Row{Title: locales.TypingStays(cx), Help: []string{locales.TypingStaysHelp(cx)}, TestID: "typing-stays"},
			row.Row{Title: voiceTitle, Help: []string{voiceHelp}, TestID: "voice"},
			row.Row{Title: locales.NoAutoUpload(cx), Help: []string{locales.NoAutoUploadHelp(cx)}, TestID: "no-auto-upload"},
		}},
	}
	if st := prefs.Use(cx); st != nil {
		rows := []core.Node{switchrow.Row{Title: locales.UsageReporting(cx), Help: []string{locales.UsageReportingHelp(cx)}, TestID: "usage-reporting",
			Checked:  prefs.Bool(st, UsageReportingKey, true),
			OnChange: func(on bool) { st.Set(UsageReportingKey, on) },
			Disabled: func() bool { return st.State() != prefs.Ready }}}
		if _, ok := shell.Lookup("usage-reporting"); ok && c.Page("usage-reporting") {
			rows = append(rows, row.Row{Title: locales.UsageDetails(cx), TestID: "usage-details",
				Control: ui.Button{Text: locales.Open(cx), Variant: ui.ButtonGhost, TestID: "usage-details-open",
					OnPress: func() { shell.Navigate(cx, "settings:usage-reporting") }}})
		}
		groups = append(groups, row.Group{Title: locales.UsageGroup(cx), Rows: rows, TestID: "usage"})
	}
	if client := rust.Use(cx); blockedauthors.Offered(client) {
		groups = append(groups, row.Group{Title: locales.CommunityGroup(cx), TestID: "community", Rows: []core.Node{blockedRow(cx, client)}})
	}
	if c.Can(platform.CanOpenURL) {
		problem := core.NewSignal(cx, "")
		sh := platform.Use(cx)
		groups = append(groups, row.Group{TestID: "policy", Rows: []core.Node{
			row.Row{Title: locales.Policy(cx), Problem: problem.Get, TestID: "policy-row",
				Control: ui.Button{Text: locales.Open(cx), Variant: ui.ButtonGhost, TestID: "policy-open", OnPress: func() {
					problem.Set("")
					rust.Do(cx, func(ctx context.Context) error { return sh.OpenURL(ctx, PolicyURL) }, func(err error) {
						if err != nil {
							problem.Set(locales.OpenFailed(cx))
						}
					})
				}}},
		}})
	}
	return core.View{TestID: "privacy", Style: core.Style{Gap: 20}, Children: groups}
}

// blockedRow is 已屏蔽的作者, worded as on iOS and Android: signed in it opens the list, signed out it says 登录后可用 and leads to the sign-in. It asks whether one is signed in each time the page shows, so coming back from the sign-in follows it.
func blockedRow(cx *core.Scope, client *rust.Client) core.Node {
	where := kit.WhereOf(hostenv.UsePaths(cx))
	// signedIn is unknown (0) until asked, then signed in (1) or not (-1); a failed question counts as not.
	signedIn := core.NewSignal(cx, 0)
	var in bool
	rust.Do(cx, func(ctx context.Context) error {
		var err error
		in, err = kit.SignedIn(ctx, client, where)
		return err
	}, func(err error) {
		if err == nil && in {
			signedIn.Set(1)
		} else {
			signedIn.Set(-1)
		}
	})
	return row.Row{Title: locales.Blocked(cx), Help: []string{locales.BlockedHelp(cx)}, TestID: "blocked-authors",
		Status: func() string {
			if signedIn.Get() < 0 {
				return locales.SignInFirst(cx)
			}
			return ""
		},
		Control: core.Dynamic(func(cx *core.Scope) core.Node {
			if signedIn.Get() < 0 {
				return ui.Button{Text: locales.SignIn(cx), Variant: ui.ButtonSecondary, TestID: "blocked-authors-login", OnPress: func() { kit.Login(cx) }}
			}
			return ui.Button{Text: locales.Open(cx), Variant: ui.ButtonGhost, TestID: "blocked-authors-open", Disabled: func() bool { return signedIn.Get() == 0 },
				OnPress: func() { shell.Navigate(cx, "settings:"+blockedauthors.ID) }}
		})}
}
