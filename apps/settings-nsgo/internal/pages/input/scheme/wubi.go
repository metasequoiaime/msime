package scheme

import (
	"context"
	"encoding/json"
	"os"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/input/scheme/locales"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

// methodDictionary answers the settings pages' dictionary requests; wubi_codes is its read-only code lookup.
const methodDictionary = "settings_dictionary"

// wubiLookupMaxLength is how many characters the lookup field takes: the host refuses text over 4096 bytes, and a thousand characters (four bytes each in the extension planes) stay within it.
const wubiLookupMaxLength = 1000

// maxHostOptionsBytes bounds the HostOptions document the lookup sends.
const maxHostOptionsBytes = 1 << 20

// wubiSelection is wubi_candidate_selection.
type wubiSelection struct {
	enabled       bool
	second, third string
}

func (t *tab) wubiSelection() wubiSelection {
	s := wubiSelection{second: ";", third: "'"}
	if m, ok := t.st.Get("wubi_candidate_selection").(map[string]any); ok {
		s.enabled, _ = m["enabled"].(bool)
		if v, ok := m["second_key"].(string); ok {
			s.second = v
		}
		if v, ok := m["third_key"].(string); ok {
			s.third = v
		}
	}
	return s
}

func (t *tab) setWubiSelection(s wubiSelection) {
	t.st.Set("wubi_candidate_selection", map[string]any{"enabled": s.enabled, "second_key": s.second, "third_key": s.third})
}

// wubiSwitch is one of Wubi's switches; an absent member shows its factory behaviour without writing it (wubiControlState).
func (t *tab) wubiSwitch(cx *core.Scope, key, title, help, path string, def func() bool) core.Node {
	return switchrow.Row{Title: title, Help: []string{help}, TestID: key, Disabled: t.notReady,
		Checked: func() bool {
			if v, ok := t.st.Get(path).(bool); ok {
				return v
			}
			return def()
		},
		OnChange: func(on bool) { t.st.Set(path, on) }}
}

func constant(v bool) func() bool { return func() bool { return v } }

func (t *tab) wubiRow(cx *core.Scope, key string) core.Node {
	switch key {
	case "wubi-mixed":
		// Without the member the switch shows the edition's default.
		return t.wubiSwitch(cx, key, locales.WubiMixedPinyin(cx), locales.WubiMixedPinyinHelp(cx), "wubi_mixed_pinyin", func() bool {
			return t.h.edition != nil && t.h.edition.WubiMixedPinyinDefault
		})
	case "wubi-hint":
		return t.wubiSwitch(cx, key, locales.WubiCodeHint(cx), locales.WubiCodeHintHelp(cx), "wubi_code_hint", constant(true))
	case "wubi-z":
		return t.wubiSwitch(cx, key, locales.WubiZWildcard(cx), locales.WubiZWildcardHelp(cx), "wubi_z_wildcard", constant(false))
	case "wubi-fifth":
		return t.wubiSwitch(cx, key, locales.WubiFifthCode(cx), locales.WubiFifthCodeHelp(cx), "wubi_fifth_code_top_commit", constant(true))
	case "wubi-auto":
		return t.wubiSwitch(cx, key, locales.WubiAutoCommit(cx), locales.WubiAutoCommitHelp(cx), "wubi_auto_commit_unique", constant(true))
	case "wubi-quick":
		return switchrow.Row{Title: locales.WubiQuickSelect(cx), Help: []string{locales.WubiQuickSelectHelp(cx)}, TestID: key, Disabled: t.notReady,
			Checked: func() bool { return t.wubiSelection().enabled },
			OnChange: func(on bool) {
				s := t.wubiSelection()
				s.enabled = on
				t.setWubiSelection(s)
			}}
	case "wubi-second":
		return t.wubiKeyRow(cx, key, locales.WubiSecondKey(cx), true)
	case "wubi-third":
		return t.wubiKeyRow(cx, key, locales.WubiThirdKey(cx), false)
	case "wubi-keys":
		valid := func() bool { return validWubiKeys(t.wubiDraft.second.Get(), t.wubiDraft.third.Get()) }
		return row.Row{Title: locales.WubiSelectionKeys(cx), Help: []string{locales.WubiSelectionKeysHelp(cx)}, TestID: key,
			Problem: func() string {
				if valid() {
					return ""
				}
				return locales.WubiSelectionKeysInvalid(cx)
			},
			Control: ui.Button{Text: locales.WubiSaveKeys(cx), Variant: ui.ButtonSecondary, TestID: "wubi-keys-save",
				Disabled: func() bool {
					s := t.wubiSelection()
					return t.notReady() || !valid() || (t.wubiDraft.second.Get() == s.second && t.wubiDraft.third.Get() == s.third)
				},
				OnPress: func() {
					s := t.wubiSelection()
					s.second, s.third = t.wubiDraft.second.GetUntracked(), t.wubiDraft.third.GetUntracked()
					t.setWubiSelection(s)
				}}}
	}
	return nil
}

// wubiDraft holds the two selection keys while they are edited; both are saved together so they can be swapped, and an empty one never reaches the document.
type wubiDraft struct {
	second, third *core.Signal[string]
}

// startWubiDraft follows the saved keys: whenever they change the draft starts over from them.
func (t *tab) startWubiDraft(cx *core.Scope) {
	s := core.Untracked(cx, t.wubiSelection)
	t.wubiDraft = wubiDraft{second: core.NewSignal(cx, s.second), third: core.NewSignal(cx, s.third)}
	saved := core.NewMemo(cx, func() string { s := t.wubiSelection(); return s.second + "\x00" + s.third })
	cx.Effect(func() {
		parts := strings.SplitN(saved.Get(), "\x00", 2)
		t.wubiDraft.second.Set(parts[0])
		if len(parts) == 2 {
			t.wubiDraft.third.Set(parts[1])
		}
	})
}

func (t *tab) wubiKeyRow(cx *core.Scope, key, title string, second bool) core.Node {
	draft := t.wubiDraft.third
	if second {
		draft = t.wubiDraft.second
	}
	return row.Row{Title: title, TestID: key, Disabled: t.notReady,
		Control: ui.Input{Value: draft.Get, OnChange: draft.Set, MaxLength: 1, Label: title, TestID: key + "-input",
			NoAutoCorrect: true, AutoCapitalize: core.AutoCapitalizeNone, Style: core.Style{Width: core.Pt(56)}}}
}

// ---- code lookup ----

// wubiCodes is one row of the lookup: a text and its codes in each Wubi version, short codes first.
type wubiCodes struct {
	Text    string   `json:"text"`
	Wubi86  []string `json:"wubi86"`
	Wubi98  []string `json:"wubi98"`
	WubiXsj []string `json:"wubixsj"`
}

func (c wubiCodes) of(profile string) []string {
	switch profile {
	case "wubi98":
		return c.Wubi98
	case "wubixsj":
		return c.WubiXsj
	}
	return c.Wubi86
}

// wubiLookup is the answer of settings_dictionary's wubi_codes: the whole text as a phrase (null unless it is 2 to 16 characters some table has), each distinct character in order, and whether characters were left out.
type wubiLookup struct {
	Phrase     *wubiCodes  `json:"phrase"`
	Characters []wubiCodes `json:"characters"`
	Truncated  bool        `json:"truncated"`
}

// wubiLookupAvailable reports whether the lookup can run: the host answers dictionary requests and the HostOptions document they need is known.
func (t *tab) wubiLookupAvailable() bool { return t.has(methodDictionary) && t.env.HostOptions != "" }

// readHostOptions reads the HostOptions document the dictionary requests carry.
func readHostOptions(path string) (json.RawMessage, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data := make([]byte, 0, 16*1024)
	buf := make([]byte, 32*1024)
	for {
		n, err := f.Read(buf)
		data = append(data, buf[:n]...)
		if len(data) > maxHostOptionsBytes {
			return nil, os.ErrInvalid
		}
		if err != nil {
			break
		}
	}
	if !json.Valid(data) {
		return nil, os.ErrInvalid
	}
	return data, nil
}

func (t *tab) wubiLookupGroup(cx *core.Scope) core.Node {
	text := core.NewSignal(cx, "")
	result := anySignal[*wubiLookup](cx, nil)
	failed := core.NewSignal(cx, "")
	busy := core.NewSignal(cx, false)
	gen := 0
	search := func() {
		q := text.GetUntracked()
		if busy.GetUntracked() || strings.TrimSpace(q) == "" {
			return
		}
		gen++
		mine := gen
		busy.Set(true)
		failed.Set("")
		options := t.env.HostOptions
		var answer wubiLookup
		rust.Do(cx, func(ctx context.Context) error {
			doc, err := readHostOptions(options)
			if err != nil {
				return err
			}
			return t.client.Call(ctx, methodDictionary, map[string]any{"options": doc, "action": map[string]any{"operation": "wubi_codes", "text": q}}, &answer)
		}, func(err error) {
			if mine != gen {
				return
			}
			busy.Set(false)
			if err != nil {
				result.Set(nil)
				failed.Set(locales.WubiLookupFailed(cx))
				return
			}
			result.Set(&answer)
		})
	}
	field := ui.Input{Value: text.Get, Multiline: true, MaxLength: wubiLookupMaxLength, Label: locales.WubiLookupField(cx),
		Placeholder: locales.WubiLookupPlaceholder(cx), TestID: "wubi-lookup-input",
		OnChange: func(s string) {
			gen++
			busy.Set(false)
			text.Set(s)
			result.Set(nil)
			failed.Set("")
		}}
	button := ui.Button{Text: locales.WubiLookupButton(cx), Variant: ui.ButtonSecondary, TestID: "wubi-lookup-button", OnPress: search,
		Disabled: func() bool { return busy.Get() || strings.TrimSpace(text.Get()) == "" }}
	lookup := row.Row{Title: locales.WubiLookupField(cx), Help: []string{locales.WubiLookupHelp(cx)}, Problem: failed.Get, Stacked: true,
		TestID: "wubi-lookup", Control: core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
			field,
			core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifyEnd}, Children: []core.Node{button}},
			core.Dynamic(func(cx *core.Scope) core.Node { return t.wubiResults(cx, result.Get()) }),
		}}}
	return row.Group{Title: locales.WubiLookupGroup(cx), Rows: []core.Node{lookup}, TestID: "wubi-lookup-group"}
}

// wubiResults is the lookup's table: a row per text with the three versions' codes, the version in use marked; empty while there is no answer.
func (t *tab) wubiResults(cx *core.Scope, r *wubiLookup) core.Node {
	if r == nil {
		return core.View{}
	}
	colors := ui.ColorsOf(cx)
	var rows []wubiCodes
	if r.Phrase != nil {
		rows = append(rows, *r.Phrase)
	}
	rows = append(rows, r.Characters...)
	if len(rows) == 0 {
		return ui.Textf(func() string { return locales.WubiLookupEmpty(cx) }, 12.5, ui.Regular, colors.Muted)
	}
	current := knownWubiProfile(core.Untracked(cx, func() string { return t.str("wubi_profile", "wubi86") }))
	cellStyle := core.Style{Width: core.Pct(25), Padding: core.Symmetric(4, 6)}
	header := []core.Node{ui.Text(locales.WubiLookupText(cx), 12, ui.Medium, colors.Muted)}
	for _, p := range wubiProfiles {
		title := wubiLabel(cx, p)
		if p == current {
			title = locales.WubiLookupCurrent(cx, title)
		}
		header = append(header, ui.Text(title, 12, ui.Medium, colors.Muted))
	}
	wrap := func(cells []core.Node, id string) core.Node {
		var out []core.Node
		for _, c := range cells {
			out = append(out, core.View{Style: cellStyle, Children: []core.Node{c}})
		}
		return core.View{TestID: id, Style: core.Style{Direction: core.Row}, Children: out}
	}
	table := []core.Node{wrap(header, "wubi-lookup-header")}
	for i, item := range rows {
		cells := []core.Node{ui.Text(item.Text, 13, ui.Regular, colors.Text)}
		for _, p := range wubiProfiles {
			codes := strings.Join(item.of(p), " ")
			if codes == "" {
				codes = "—"
			}
			cells = append(cells, ui.Text(codes, 13, ui.Regular, colors.Text))
		}
		table = append(table, wrap(cells, "wubi-lookup-row-"+strconv.Itoa(i)))
	}
	if r.Truncated {
		table = append(table, ui.Textf(func() string { return locales.WubiLookupTruncated(cx, strconv.Itoa(len(r.Characters))) }, 12, ui.Regular, colors.Muted))
	}
	return core.View{TestID: "wubi-lookup-results", Style: core.Style{Gap: 2}, Children: table}
}
