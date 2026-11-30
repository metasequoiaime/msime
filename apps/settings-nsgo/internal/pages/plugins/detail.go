package plugins

import (
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/plugins/locales"
	"msime/settings-nsgo/internal/pages/plugins/pluginkit"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

// Settings pages a detail links to.
const (
	pageInput          = "input"
	pageScreenKeyboard = "screen-keyboard"
)

// infoGroup is the metadata every pack shows; kind-specific rows go before the description.
func infoGroup(cx *core.Scope, p pluginkit.Package, kindLabel string, extra ...core.Node) core.Node {
	rows := []core.Node{
		valueRow(cx, locales.InfoKind(cx), kindLabel, nil, "info-kind"),
		valueRow(cx, locales.InfoVersion(cx), p.Version, nil, "info-version"),
	}
	if p.AuthorName() != "" {
		rows = append(rows, valueRow(cx, locales.InfoAuthor(cx), p.AuthorName(), nil, "info-author"))
	}
	rows = append(rows, valueRow(cx, locales.InfoLicense(cx), p.License, nil, "info-license"))
	rows = append(rows, extra...)
	var about func() string
	if d := p.About(); d != "" {
		about = func() string { return d }
	}
	return row.Group{Title: locales.InfoGroup(cx), Rows: rows, Note: about, TestID: "info"}
}

// packView is one installed pack: what is in it, how to make it its kind's current one, editing a pack of the user's own and deleting one that is not built in.
func (s *section) packView(cx *core.Scope, p pluginkit.Package) core.Node {
	back := func() { s.backToList() }
	nodes := []core.Node{header(cx, p.Name, back)}
	nodes = append(nodes, core.Dynamic(func(cx *core.Scope) core.Node {
		js := s.justSaved.Get()
		if js == nil || js.PackKind != p.Kind || js.ID != p.ID {
			return core.View{}
		}
		pr := s.prefs()
		modeOn := s.commandMode()
		if p.Kind == pluginkit.KindPhraseTable {
			modeOn = s.quickPhraseMode()
		}
		text := SaveNote(cx, p.Kind, slices.Contains(pr.Tables(p.Kind), p.ID), modeOn)
		return core.View{Style: core.Style{Padding: core.Symmetric(0, 12)}, Children: []core.Node{noteFunc(cx, func() string { return text }, "saved-note", false)}}
	}))
	var extra []core.Node
	if p.Builtin {
		extra = append(extra, valueRow(cx, locales.InfoSource(cx), locales.BuiltinSource(cx), nil, "info-source"))
	}
	nodes = append(nodes, infoGroup(cx, p, pluginkit.PackKindLabel(cx, p), extra...))
	nodes = append(nodes, packContent(cx, p)...)
	nodes = append(nodes, s.stable(cx, func() any { return []any{s.prefs(), s.modes(), s.scheme(), s.localMode("mention", false)} }, func(cx *core.Scope) core.Node {
		return row.Group{Title: locales.UseGroup(cx), TestID: "use", Rows: s.packActions(cx, p)}
	}))
	if s.f.authoring && !p.Builtin && IsAuthoredKind(p.Kind) {
		nodes = append(nodes, row.Group{TestID: "edit-group", Rows: []core.Node{
			row.Row{Title: locales.EditTitle(cx), Help: []string{locales.EditHelp(cx)}, TestID: "edit",
				Control: ui.Button{Text: locales.Edit(cx), Label: locales.EditLabel(cx, p.Name), Variant: ui.ButtonSecondary, TestID: "edit-button",
					Disabled: s.working.Get, OnPress: func() {
						s.justSaved.Set(nil)
						s.open(View{Kind: viewEdit, PackKind: p.Kind, ID: p.ID})
					}}},
		}})
	}
	if !p.Builtin {
		nodes = append(nodes, s.removeGroup(cx, p, locales.RemoveHelp(cx)))
	}
	return core.View{TestID: "pack-detail", Style: core.Style{Gap: 16}, Children: nodes}
}

// removeGroup is a pack's 删除 with its "?".
func (s *section) removeGroup(cx *core.Scope, p pluginkit.Package, help string) core.Node {
	return row.Group{TestID: "remove-group", Rows: []core.Node{
		row.Row{Title: locales.RemoveRowTitle(cx), Help: []string{help}, TestID: "remove",
			Control: ui.Button{Text: locales.Remove(cx), Label: locales.RemoveLabel(cx, p.Name), Variant: ui.ButtonSecondary, Color: ui.ColorsOf(cx).Danger,
				TestID: "remove-button", Disabled: s.working.Get, OnPress: func() { s.removePack(p) }}},
	}}
}

// packContent is a kind's own content: a music pack's tracks, a table's commands or phrases, an effect's style, a helpcode table's or word book's first entries, a symbol set's groups.
func packContent(cx *core.Scope, p pluginkit.Package) []core.Node {
	switch p.Kind {
	case pluginkit.KindSymbolSet:
		var groups []core.Node
		for i, g := range p.Groups {
			tab := locales.TabSymbols(cx)
			if g.Tab == "kaomoji" {
				tab = locales.TabKaomoji(cx)
			}
			items := g.Items
			more := ""
			if len(items) > SymbolPreviewItems {
				items = items[:SymbolPreviewItems]
				more = " …"
			}
			text := strings.Join(items, " ") + more
			groups = append(groups, row.Group{Title: locales.SymbolGroupTitle(cx, tab, g.Title, strconv.Itoa(len(g.Items))), TestID: "symbols-" + strconv.Itoa(i),
				Rows: []core.Node{core.View{Style: core.Style{Padding: core.Symmetric(8, 12)}, Children: []core.Node{note(cx, text, "symbols-"+strconv.Itoa(i)+"-items")}}}})
		}
		return groups
	case pluginkit.KindWordbook:
		words := p.First
		if len(words) > WordbookPreview {
			words = words[:WordbookPreview]
		}
		total := len(words)
		if p.Words != nil {
			total = *p.Words
		}
		var rows []core.Node
		for i, w := range words {
			rows = append(rows, row.Row{Title: w, TestID: "word-" + strconv.Itoa(i)})
		}
		var more func() string
		if total > len(words) {
			more = func() string { return locales.OnlyFirstWords(cx, strconv.Itoa(len(words))) }
		}
		return []core.Node{row.Group{Title: locales.WordsGroup(cx, strconv.Itoa(total)), Rows: rows, Note: more, TestID: "words"}}
	case pluginkit.KindHelpcode:
		total := len(p.Preview)
		if p.Entries != nil {
			total = *p.Entries
		}
		var rows []core.Node
		for i, e := range p.Preview {
			rows = append(rows, valueRow(cx, e.Character, e.Code, nil, "helpcode-"+strconv.Itoa(i)))
		}
		var more func() string
		if total > len(p.Preview) {
			more = func() string { return locales.OnlyFirstCharacters(cx, strconv.Itoa(len(p.Preview))) }
		}
		return []core.Node{row.Group{Title: locales.HelpcodeGroup(cx, strconv.Itoa(total)), Rows: rows, Note: more, TestID: "helpcodes"}}
	case pluginkit.KindPhraseTable:
		shown := p.Phrases
		if len(shown) > PhrasePreviewRows {
			shown = shown[:PhrasePreviewRows]
		}
		var rows []core.Node
		for i, ph := range shown {
			rows = append(rows, valueRow(cx, ph.Key, ph.Text, nil, "phrase-"+strconv.Itoa(i)))
		}
		var more func() string
		if len(p.Phrases) > len(shown) {
			more = func() string { return locales.OnlyFirstPhrases(cx, strconv.Itoa(PhrasePreviewRows)) }
		}
		return []core.Node{row.Group{Title: locales.PhrasesGroup(cx, strconv.Itoa(len(p.Phrases))), Rows: rows, Note: more, TestID: "phrases"}}
	case pluginkit.KindMusic:
		var rows []core.Node
		for i, t := range p.Tracks {
			rows = append(rows, row.Row{Title: t, TestID: "track-" + strconv.Itoa(i)})
		}
		var empty func() string
		if len(p.Tracks) == 0 {
			empty = func() string { return locales.NoTracks(cx) }
		}
		return []core.Node{row.Group{Title: locales.TracksGroup(cx, strconv.Itoa(len(p.Tracks))), Rows: rows, Note: empty, TestID: "tracks"}}
	case pluginkit.KindCommandTable:
		var rows []core.Node
		for _, c := range p.Commands {
			rows = append(rows, valueRow(cx, "/"+c.Trigger, c.Title, nil, "command-"+c.Trigger))
		}
		var empty func() string
		if len(p.Commands) == 0 {
			empty = func() string { return locales.NoCommands(cx) }
		}
		return []core.Node{row.Group{Title: locales.CommandsGroup(cx, strconv.Itoa(len(p.Commands))), Rows: rows, Note: empty, TestID: "commands"}}
	case pluginkit.KindEffect:
		var rows []core.Node
		if p.Style != "" {
			rows = append(rows, valueRow(cx, locales.EffectStyleTitle(cx), EffectStyleLabel(cx, p.Style), nil, "effect-style"))
		}
		if p.Intensity != nil {
			rows = append(rows, valueRow(cx, locales.EffectIntensityTitle(cx), strconv.Itoa(*p.Intensity)+"%", nil, "effect-intensity"))
		}
		if len(p.Colors) > 0 {
			var swatches []core.Node
			for _, c := range p.Colors {
				col, ok := parseHex(c)
				var dot core.Node = core.View{}
				if ok {
					dot = core.View{Style: core.Style{Width: core.Pt(12), Height: core.Pt(12), CornerRadius: 6, Background: col, BorderWidth: 1, BorderColor: ui.ColorsOf(cx).Border()}}
				}
				swatches = append(swatches, core.View{Style: core.Style{Direction: core.Row, Gap: 4, AlignItems: core.AlignCenter}, Children: []core.Node{dot, ui.Text(c, 12, ui.Regular, ui.ColorsOf(cx).Muted)}})
			}
			rows = append(rows, row.Row{Title: locales.EffectColors(cx), TestID: "effect-colors",
				Control: core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 6}, Children: swatches}})
		}
		if p.Duration != nil {
			rows = append(rows, valueRow(cx, locales.EffectDuration(cx), locales.Milliseconds(cx, strconv.Itoa(*p.Duration)), nil, "effect-duration"))
		}
		if p.Particles != nil {
			rows = append(rows, valueRow(cx, locales.EffectParticles(cx), strconv.Itoa(*p.Particles), nil, "effect-particles"))
		}
		return []core.Node{row.Group{Title: locales.EffectGroup(cx), Rows: rows, TestID: "effect"}}
	}
	return nil
}

// parseHex reads #RRGGBB.
func parseHex(s string) (core.Color, bool) {
	if len(s) != 7 || s[0] != '#' {
		return 0, false
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return 0, false
	}
	return core.RGB(uint32(v)), true
}

// packActions are 使用's rows for p's kind: choosing a pack is using it, so a pack chosen while what plays it is off can still be chosen, which turns it back on.
func (s *section) packActions(cx *core.Scope, p pluginkit.Package) []core.Node {
	pr := s.prefs()
	sel := func() { s.change(WithPackSelected(pr, p)) }
	busy := func() bool { return false }
	switch p.Kind {
	case pluginkit.KindSound:
		if s.f.touch {
			return s.touchSoundActions(cx, p, pr)
		}
		if !s.f.keySound {
			return []core.Node{actionBlock(cx, locales.NoSounds(cx), "sound-action")}
		}
		if p.Mode == "sequence" {
			selected := pr.MelodyPack == p.ID
			playing := MelodyPlays(pr)
			status := ""
			if !playing {
				status = locales.MelodyOff(cx)
			}
			label := locales.SetMelody(cx)
			if selected {
				label = locales.TurnOnMelody(cx)
				if playing {
					label = locales.InUse(cx)
				}
			}
			return []core.Node{useRow(locales.UseMelodyTitle(cx), locales.MelodyHelp(cx), status, "sound-action", button(label, "select", func() bool { return selected && playing }, sel))}
		}
		selected := pr.KeySoundPack == p.ID
		keys := pr.KeySoundEnabled
		playing := keys && pr.KeySoundMode == "keys"
		status := ""
		switch {
		case !keys:
			status = locales.KeysOff(cx)
		case !playing:
			status = locales.KeysMelodyMode(cx)
		}
		label := locales.SetSoundPack(cx)
		if selected {
			switch {
			case playing:
				label = locales.InUse(cx)
			case keys:
				label = locales.UseKeySounds(cx)
			default:
				label = locales.TurnOnKeySound(cx)
			}
		}
		return []core.Node{useRow(locales.UseSoundTitle(cx), locales.KeysHelp(cx), status, "sound-action", button(label, "select", func() bool { return selected && playing }, sel))}
	case pluginkit.KindEffect:
		if !s.effectPacksDrawn() {
			return []core.Node{actionBlock(cx, locales.NoEffects(cx), "effect-action")}
		}
		var b core.Node
		if pr.EffectPack == p.ID {
			b = button(locales.StopUsing(cx), "stop", busy, func() {
				next := pr
				next.EffectPack = ""
				s.change(next)
			})
		} else {
			b = button(locales.UseEffect(cx), "select", busy, sel)
		}
		return []core.Node{row.Row{Title: locales.EffectUseTitle(cx), Help: []string{locales.EffectUseHelp(cx)}, TestID: "effect-use",
			Status: func() string {
				if s.prefs().EffectPack == p.ID {
					return locales.InUse(cx)
				}
				return ""
			}, Control: b}}
	case pluginkit.KindMusic:
		if !s.f.music {
			return []core.Node{actionBlock(cx, locales.NoMusic(cx), "music-action")}
		}
		selected := pr.MusicPack == p.ID
		playing := pr.MusicEnabled
		status := ""
		if !playing {
			status = locales.MusicOff(cx)
		}
		label := locales.SetMusicPack(cx)
		if selected {
			label = locales.TurnOnMusic(cx)
			if playing {
				label = locales.InUse(cx)
			}
		}
		buttons := []core.Node{button(label, "select", func() bool { return selected && playing }, sel)}
		if selected {
			buttons = append(buttons, button(locales.StopUsingMusic(cx), "stop", busy, func() {
				next := pr
				next.MusicPack = ""
				s.change(next)
			}))
		}
		return []core.Node{useRow(locales.UseMusicTitle(cx), locales.MusicHelp(cx), status, "music-action", buttons...)}
	case pluginkit.KindCommandTable, pluginkit.KindPhraseTable:
		return s.tableActions(cx, p, pr)
	case pluginkit.KindSymbolSet:
		if !s.f.symbol {
			return []core.Node{actionBlock(cx, locales.SymbolSetNone(cx), "symbol-action")}
		}
		return []core.Node{row.Row{Title: locales.SymbolPanel(cx), Help: []string{locales.SymbolSetShown(cx)}, Status: func() string { return locales.SymbolPanelShown(cx) }, TestID: "symbol-action"}}
	case pluginkit.KindWordbook:
		if !s.f.wordbooks || !s.f.vocabulary {
			return []core.Node{actionBlock(cx, locales.WordbookNone(cx), "wordbook-action")}
		}
		return []core.Node{row.Row{Title: locales.WordbookTitle(cx), Help: []string{locales.WordbookHelp(cx)}, TestID: "wordbook-use",
			Control: button(locales.OpenWordbook(cx), "open-wordbook", s.working.Get, func() { s.openWordbook(WordbookBookID(p.ID)) })}}
	case pluginkit.KindHelpcode:
		if !s.f.helpcode {
			return []core.Node{actionBlock(cx, locales.NoHelpcode(cx), "helpcode-action")}
		}
		toggle := func(quanpin bool) func(bool) {
			return func(on bool) {
				next := s.prefs()
				v := ""
				if on {
					v = p.ID
				}
				if quanpin {
					next.HelpcodeQuanpin = v
				} else {
					next.HelpcodeShuangpn = v
				}
				s.change(next)
			}
		}
		return []core.Node{
			switchrow.Row{Title: locales.UseForQuanpin(cx), Help: []string{locales.UseForHelp(cx)}, TestID: "use-quanpin",
				Checked: func() bool { return s.prefs().HelpcodeQuanpin == p.ID }, OnChange: toggle(true)},
			switchrow.Row{Title: locales.UseForShuangpin(cx), Help: []string{locales.UseForHelp(cx)}, TestID: "use-shuangpin",
				Checked: func() bool { return s.prefs().HelpcodeShuangpn == p.ID }, OnChange: toggle(false)},
			row.Row{Title: locales.HelpcodeSettings(cx), Help: []string{locales.HelpcodeSettingsHelp(cx)}, TestID: "helpcode-settings",
				Control: button(locales.GoToHelpcode(cx), "open-input", busy, func() { s.openPage(pageInput) })},
		}
	}
	return nil
}

// tableActions are a command or phrase table's 启用, and what keeps it from being read: its quick mode off, or a scheme that cannot open it.
func (s *section) tableActions(cx *core.Scope, p pluginkit.Package, pr Prefs) []core.Node {
	if !s.f.triggers {
		text := locales.NoCommandMode(cx)
		if p.Kind == pluginkit.KindPhraseTable {
			text = locales.NoPhraseMode(cx)
		}
		return []core.Node{actionBlock(cx, text, "table-action")}
	}
	command := p.Kind == pluginkit.KindCommandTable
	limit := MaxCommandTables
	help := locales.CommandEnableHelp(cx)
	mode := locales.ModeCommand(cx)
	if !command {
		limit = MaxPhraseTables
		help = locales.PhraseEnableHelp(cx)
		mode = locales.ModeQuickPhrase(cx)
	}
	i := slices.Index(pr.Tables(p.Kind), p.ID)
	full := i < 0 && len(pr.Tables(p.Kind)) >= limit
	status := ""
	switch {
	case i >= 0:
		status = locales.Position(cx, strconv.Itoa(i+1))
	case full && command:
		status = locales.CommandTablesFull(cx, strconv.Itoa(MaxCommandTables))
	case full:
		status = locales.PhraseTablesFull(cx, strconv.Itoa(MaxPhraseTables))
	}
	rows := []core.Node{switchrow.Row{Title: locales.Enable(cx), Help: []string{help}, TestID: "enable",
		Status: func() string { return status }, Checked: func() bool { return i >= 0 }, Disabled: func() bool { return full },
		OnChange: func(on bool) { s.setTable(p.Kind, p.ID, on) }}}
	if command && !s.commandMode() {
		text := locales.CommandModeOff(cx)
		if s.f.touch {
			text = locales.CommandModeOffTouch(cx)
		}
		rows = append(rows, actionBlock(cx, text, "command-mode",
			button(locales.EnableCommandMode(cx), "enable-command-mode", nil, func() { s.enableLocalMode("command") })))
	}
	if !command && !s.quickPhraseMode() {
		text := locales.QuickPhraseOff(cx)
		if s.f.touch {
			text = locales.QuickPhraseOffTouch(cx)
		}
		rows = append(rows, actionBlock(cx, text, "phrase-mode", button(locales.GoToInput(cx), "open-input", nil, func() { s.openPage(pageInput) })))
	}
	if n := SchemeModeNote(cx, s.scheme(), mode); n != "" {
		rows = append(rows, actionBlock(cx, n, "scheme-note"))
	}
	return rows
}

// touchSoundActions are a touch keyboard's sound pack: it plays key sounds only, no melody, commit or achievement sounds. The pack lives in the shared plugins.key_sound.pack; the 按键音 switch is the host's own key feedback setting under 键盘 → 按键反馈, which this page cannot read, so it reads as on and the page names where the switch is.
func (s *section) touchSoundActions(cx *core.Scope, p pluginkit.Package, pr Prefs) []core.Node {
	if p.Mode == "sequence" {
		return []core.Node{actionBlock(cx, locales.TouchNoMelody(cx), "sound-action")}
	}
	selected := pr.KeySoundPack == p.ID
	label := locales.SetKeySound(cx)
	if selected {
		label = locales.InUse(cx)
	}
	return []core.Node{useRow(locales.UseKeySoundTitle(cx), locales.TouchKeySounds(cx), "", "sound-action",
		button(label, "select", func() bool { return selected }, func() {
			next := pr
			next.KeySoundPack = p.ID
			s.change(next)
		}),
		button(locales.GoToKeyFeedback(cx), "open-screen-keyboard", nil, func() { s.openPage(pageScreenKeyboard) }),
	)}
}

// useRow is one way of using a pack: its title, what it does behind the "?", what keeps it from playing now and its buttons.
func useRow(title, help, status, id string, buttons ...core.Node) core.Node {
	var st func() string
	if status != "" {
		st = func() string { return status }
	}
	return row.Row{Title: title, Help: []string{help}, Status: st, TestID: id,
		Control: core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 6}, Children: buttons}}
}

// missingView is a selection naming a pack gone from this machine, or a sound pack of the wrong mode, with the one way out: dropping it as removing the pack would have.
func (s *section) missingView(cx *core.Scope, m Missing) core.Node {
	label := pluginkit.KindLabel(cx, m.Kind)
	action := locales.DropOther(cx)
	switch m.Kind {
	case pluginkit.KindSound:
		action = locales.DropSound(cx)
	case pluginkit.KindCommandTable, pluginkit.KindPhraseTable:
		action = locales.DropTable(cx)
	case pluginkit.KindHelpcode:
		action = locales.DropHelpcode(cx)
	}
	text := locales.MissingGoneNote(cx, m.UsesText(cx), m.ID, label, action)
	if m.Mismatched {
		text = locales.MissingMismatchNote(cx, m.UsesText(cx), m.ID, m.Reason(cx), action, label)
	}
	return core.View{TestID: "missing-detail", Style: core.Style{Gap: 16}, Children: []core.Node{
		header(cx, m.Title(cx), s.backToList),
		row.Group{Rows: []core.Node{actionBlock(cx, text, "missing-action", ui.Button{Text: action, Variant: ui.ButtonSecondary, TestID: "drop",
			OnPress: func() {
				s.edit(m.Dropped)
				s.backToList()
			}})}},
	}}
}
