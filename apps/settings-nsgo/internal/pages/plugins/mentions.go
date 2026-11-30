package plugins

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/plugins/locales"
	"msime/settings-nsgo/internal/pages/plugins/pluginkit"
	"msime/settings-nsgo/internal/widgets/row"
)

// The @ list's limits, client-services' mentions::MAX_ENTRIES, MAX_TEXT_UTF16 (the Windows candidate pipe's text field) and MAX_KEY_BYTES.
const (
	MaxMentions       = 1000
	maxMentionText    = 199
	maxMentionKeySize = 64
)

var mentionKey = regexp.MustCompile(`^[a-z]+(?:'[a-z]+)*$`)

// MentionIssue is why the list cannot be saved as it stands, in the page's words, "" when it can: mentions::validate_entry's rules, checked here so the user sees which row to fix; the host checks again.
func MentionIssue(cx *core.Scope, entries []Mention) string {
	if len(entries) > MaxMentions {
		return locales.MentionsTooMany(cx, strconv.Itoa(MaxMentions))
	}
	seen := map[string]bool{}
	for i, e := range entries {
		n := strconv.Itoa(i + 1)
		switch {
		case blank(e.Text):
			return locales.MentionNoText(cx, n)
		case pluginkit.UTF16Len(e.Text) > maxMentionText:
			return locales.MentionLong(cx, n)
		case control(e.Text):
			return locales.MentionControl(cx, n)
		case e.Key != "" && (len(e.Key) > maxMentionKeySize || !mentionKey.MatchString(e.Key)):
			return locales.MentionKey(cx, n)
		}
		// Compared as saved: the save trims each name before the host looks for duplicates.
		text := strings.TrimSpace(e.Text)
		if seen[text] {
			return locales.MentionDuplicate(cx, text)
		}
		seen[text] = true
	}
	return ""
}

// mentionsView edits the @ list, kept by the section so leaving the view loses nothing; a closed @ mode or a scheme that cannot open it is said first, since the list then gives no candidates.
func (s *section) mentionsView(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	issue := func() string { return MentionIssue(cx, s.mentions.Get()) }
	dirty := func() bool { s.mentions.Get(); s.saved.Get(); return s.mentionsDirty() }
	update := func(i int, edit func(*Mention)) {
		list := slices.Clone(s.mentions.GetUntracked())
		if i < len(list) {
			edit(&list[i])
			s.mentions.Set(list)
		}
	}
	var nodes []core.Node
	nodes = append(nodes, header(cx, locales.MentionsTitle(cx), s.backToList))
	nodes = append(nodes, core.Dynamic(func(cx *core.Scope) core.Node {
		var blocks []core.Node
		if !s.mentionMode() {
			blocks = append(blocks, actionBlock(cx, locales.MentionModeOff(cx), "mention-mode", ui.Button{Text: locales.EnableMentionMode(cx), Variant: ui.ButtonSecondary,
				TestID: "enable-mention-mode", OnPress: func() { s.enableLocalMode("mention") }}))
		}
		if note := SchemeModeNote(cx, s.scheme(), locales.ModeMention(cx)); note != "" {
			blocks = append(blocks, actionBlock(cx, note, "mention-scheme", nil))
		}
		if len(blocks) == 0 {
			return core.View{}
		}
		return core.View{Style: core.Style{Gap: 8}, Children: blocks}
	}))
	indexes := func() []int {
		out := make([]int, len(s.mentions.Get()))
		for i := range out {
			out[i] = i
		}
		return out
	}
	rows := core.Each(indexes, strconv.Itoa, func(cx *core.Scope, item func() int, _ func() int) core.Node {
		index := core.Untracked(cx, item)
		n := strconv.Itoa(index + 1)
		at := func(f func(Mention) string) func() string {
			return func() string {
				if l := s.mentions.Get(); index < len(l) {
					return f(l[index])
				}
				return ""
			}
		}
		return core.View{TestID: "mention-" + n, Style: core.Style{Direction: core.Row, Gap: 8, AlignItems: core.AlignCenter, Padding: core.Symmetric(6, 12)},
			Children: []core.Node{
				ui.Input{Label: locales.MentionText(cx), Placeholder: locales.MentionText(cx), MaxLength: maxMentionText, TestID: "mention-text-" + n,
					Value: at(func(m Mention) string { return m.Text }), Style: core.Style{FlexGrow: 1},
					OnChange: func(v string) { update(index, func(m *Mention) { m.Text = v }) }},
				ui.Input{Label: locales.MentionPinyin(cx), Placeholder: "zhang'san", MaxLength: maxMentionKeySize, TestID: "mention-key-" + n,
					NoAutoCorrect: true, AutoCapitalize: core.AutoCapitalizeNone, Style: core.Style{Width: core.Pt(140)},
					Value:    at(func(m Mention) string { return m.Key }),
					OnChange: func(v string) { update(index, func(m *Mention) { m.Key = v }) }},
				ui.Button{Text: locales.Delete(cx), Label: locales.DeleteRow(cx, n), Variant: ui.ButtonGhost, Size: ui.SizeSmall, TestID: "mention-delete-" + n,
					OnPress: func() {
						l := slices.Clone(s.mentions.GetUntracked())
						if index < len(l) {
							s.mentions.Set(slices.Delete(l, index, index+1))
						}
					}},
			}}
	})
	actions := core.View{Style: core.Style{Direction: core.Row, Gap: 8, Padding: core.Symmetric(8, 12)}, Children: []core.Node{
		ui.Button{Text: locales.Add(cx), Variant: ui.ButtonSecondary, TestID: "mention-add",
			Disabled: func() bool { return len(s.mentions.Get()) >= MaxMentions },
			OnPress:  func() { s.mentions.Set(append(slices.Clone(s.mentions.GetUntracked()), Mention{})) }},
		ui.Button{Text: locales.SaveMentions(cx), Variant: ui.ButtonPrimary, TestID: "mention-save",
			Disabled: func() bool { return s.working.Get() || !dirty() || issue() != "" },
			OnPress:  s.saveMentions},
	}}
	problem := core.Show{When: func() bool { return dirty() && issue() != "" }, Then: func(cx *core.Scope) core.Node {
		t := ui.Textf(issue, 12.5, ui.Regular, colors.Danger)
		t.Role = core.RoleAlert
		t.TestID = "mention-issue"
		return core.View{Style: core.Style{Padding: core.Symmetric(0, 12)}, Children: []core.Node{t}}
	}}
	nodes = append(nodes, row.Group{Title: locales.MentionsGroup(cx), Help: []string{locales.MentionsHelp(cx)}, TestID: "mentions-group",
		Rows: []core.Node{rows, problem, actions}})
	return core.View{TestID: "mentions-view", Style: core.Style{Gap: 16}, Children: nodes}
}
