package plugins

import (
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/plugins/locales"
	"msime/settings-nsgo/internal/pages/plugins/pluginkit"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/sliderrow"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

// packLabel is a pack's name, marked when built in.
func packLabel(cx *core.Scope, p pluginkit.Package) string {
	if p.Builtin {
		return locales.BuiltinName(cx, p.Name)
	}
	return p.Name
}

// selectedName names the pack a selection points at: none when there is none, the id itself where no pack store lists anything, and marked unusable or not found when the catalog lacks it in that mode.
func (s *section) selectedName(cx *core.Scope, kind, id, none, soundUse string) string {
	if id == "" {
		return none
	}
	packs := s.catalog.Get().Packages
	if p, ok := SelectedPack(packs, kind, id, soundUse); ok {
		return packLabel(cx, p)
	}
	if !s.listed() {
		return id
	}
	for _, p := range packs {
		if p.Kind == kind && p.ID == id {
			return locales.MissingUnusable(cx, id)
		}
	}
	return locales.MissingNotFound(cx, id)
}

// segmentRow is a row choosing one of a few values with a segmented control.
func segmentRow(title string, help []string, options []ui.Option[string], value func() string, disabled func() bool, change func(string), id string) core.Node {
	return row.Row{Title: title, Help: help, Disabled: disabled, TestID: id, Stacked: true,
		Control: ui.Tabs[string]{Variant: ui.TabsSegmented, Label: title, Options: options, Value: value, OnChange: change, TestID: id + "-tabs"}}
}

func percent(v float64) string { return strconv.Itoa(int(v)) + "%" }

// soundView is 声音与效果: the switches, modes and volumes that belong to no one pack. Which pack is current is chosen on the pack's own detail, so here it is only named.
func (s *section) soundView(cx *core.Scope) core.Node {
	choose := locales.ChooseInList(cx)
	if !s.f.hasClient {
		choose = locales.BuiltinOnly(cx)
	}
	nodes := []core.Node{header(cx, locales.SoundEffects(cx), s.backToList)}
	setBool := func(edit func(*Prefs, bool)) func(bool) {
		return func(v bool) {
			next := core.Untracked(cx, s.prefs)
			edit(&next, v)
			s.change(next)
		}
	}
	setInt := func(edit func(*Prefs, int64)) func(float64) {
		return func(v float64) {
			next := core.Untracked(cx, s.prefs)
			edit(&next, int64(v))
			s.change(next)
		}
	}
	if s.f.keySound {
		modes := []ui.Option[string]{{Value: "keys", Label: locales.ModeKeys(cx), TestID: "mode-keys"}, {Value: "melody", Label: locales.ModeMelody(cx), TestID: "mode-melody"}}
		// Achievements count through the typing statistics, so with those off the switch would sound nothing; one already on can still be turned off.
		blocked := func() bool {
			e := s.statsEnabled.Get()
			return e != nil && !*e && !s.prefs().Achievements
		}
		achievementHelp := func() []string {
			return []string{locales.AchievementsHelp(cx)}
		}
		more := core.NewSignal(cx, false)
		extra := []core.Node{
			switchrow.Row{Title: locales.Achievements(cx), Help: achievementHelp(), TestID: "achievements",
				Status: func() string {
					if blocked() {
						return locales.AchievementsNeedStatistics(cx)
					}
					return ""
				},
				Checked: func() bool { return s.prefs().Achievements }, Disabled: blocked,
				OnChange: setBool(func(p *Prefs, v bool) { p.Achievements = v })},
		}
		// The tier-up sound plays from the sound pack wherever the host counts combos, Linux too, which draws no style.
		if s.f.typingEffects {
			extra = append(extra, switchrow.Row{Title: locales.TierSound(cx), Help: []string{locales.TierSoundHelp(cx)}, TestID: "tier-sound",
				Status: func() string {
					if !s.prefs().ComboCounter {
						return locales.TierSoundNeedsCombo(cx)
					}
					return ""
				},
				Checked: func() bool { return s.prefs().ComboTierSound }, Disabled: func() bool { return !s.prefs().ComboCounter },
				OnChange: setBool(func(p *Prefs, v bool) { p.ComboTierSound = v })})
		}
		rows := []core.Node{
			switchrow.Row{Title: locales.KeySound(cx), Help: []string{locales.KeySoundHelp(cx)}, TestID: "key-sound",
				Checked: func() bool { return s.prefs().KeySoundEnabled }, OnChange: setBool(func(p *Prefs, v bool) { p.KeySoundEnabled = v })},
			segmentRow(locales.SoundMode(cx), []string{locales.SoundModeHelp(cx)}, modes, func() string { return s.prefs().KeySoundMode },
				func() bool { return !s.prefs().KeySoundEnabled }, func(v string) {
					next := core.Untracked(cx, s.prefs)
					next.KeySoundMode = v
					s.change(next)
				}, "sound-mode"),
			core.Dynamic(func(cx *core.Scope) core.Node {
				p := s.prefs()
				return valueRow(cx, locales.SoundPack(cx), s.selectedName(cx, pluginkit.KindSound, p.KeySoundPack, p.KeySoundPack, "keys"),
					[]string{locales.SoundPackHelp(cx), choose}, "sound-pack")
			}),
			core.Show{When: func() bool { return s.prefs().KeySoundMode == "melody" }, Then: func(cx *core.Scope) core.Node {
				return core.Dynamic(func(cx *core.Scope) core.Node {
					p := s.prefs()
					return valueRow(cx, locales.MelodyPack(cx), s.selectedName(cx, pluginkit.KindSound, p.MelodyPack, p.MelodyPack, "sequence"), []string{choose}, "melody-pack")
				})
			}},
			sliderrow.Row{Title: locales.SoundVolume(cx), Help: []string{locales.SoundVolumeHelp(cx)}, TestID: "sound-volume", Min: 0, Max: 100, Step: 1, Format: percent,
				Value: func() float64 { return float64(s.prefs().KeySoundVolume) }, OnCommit: setInt(func(p *Prefs, v int64) { p.KeySoundVolume = v })},
			switchrow.Row{Title: locales.CommitSound(cx), Help: []string{locales.CommitSoundHelp(cx)}, TestID: "commit-sound",
				Checked: func() bool { return s.prefs().CommitSound }, OnChange: setBool(func(p *Prefs, v bool) { p.CommitSound = v })},
			core.View{Style: core.Style{Padding: core.Symmetric(6, 12)}, Children: []core.Node{
				ui.Collapsible{Text: locales.MoreSounds(cx), Open: more.Get, OnOpenChange: more.Set, TestID: "more-sounds",
					Content: core.View{Children: extra}},
			}},
		}
		nodes = append(nodes, row.Group{Title: locales.KeySoundGroup(cx), Rows: rows, TestID: "key-sound-group"})
	}
	if s.f.typingEffects {
		var rows []core.Node
		packSelected := func() bool { return s.f.effectPacks && s.prefs().EffectPack != "" }
		if s.f.effectStyles {
			if s.f.effectPacks {
				rows = append(rows, core.Dynamic(func(cx *core.Scope) core.Node {
					help := []string{choose}
					if packSelected() {
						help = []string{locales.EffectPackReplaces(cx)}
					}
					return valueRow(cx, locales.EffectPack(cx), s.selectedName(cx, pluginkit.KindEffect, s.prefs().EffectPack, locales.EffectNone(cx), ""), help, "effect-pack")
				}))
			}
			var styles []ui.Option[string]
			for _, st := range EffectStyles {
				styles = append(styles, ui.Option[string]{Value: st, Label: EffectStyleLabel(cx, st), TestID: "style-" + st})
			}
			rows = append(rows, segmentRow(locales.EffectStyleTitle(cx), []string{locales.EffectStyleHelp(cx)}, styles, func() string { return s.prefs().EffectStyle },
				packSelected, func(v string) {
					next := core.Untracked(cx, s.prefs)
					next.EffectStyle = v
					s.change(next)
				}, "effect-style"))
			if s.f.effectIntensity {
				rows = append(rows, sliderrow.Row{Title: locales.EffectIntensityTitle(cx), Help: []string{locales.EffectIntensityHelp(cx)}, TestID: "effect-intensity",
					Min: 0, Max: 100, Step: 1, Format: percent,
					Value:    func() float64 { return float64(s.prefs().EffectIntensity) },
					Disabled: func() bool { return packSelected() || s.prefs().EffectStyle == "off" },
					OnCommit: setInt(func(p *Prefs, v int64) { p.EffectIntensity = v })})
			}
		}
		rows = append(rows, switchrow.Row{Title: locales.ComboCounter(cx), Help: []string{locales.ComboCounterHelp(cx)}, TestID: "combo-counter",
			Checked: func() bool { return s.prefs().ComboCounter }, OnChange: setBool(func(p *Prefs, v bool) { p.ComboCounter = v })})
		nodes = append(nodes, row.Group{Title: locales.TypingEffectsGroup(cx), Rows: rows, TestID: "effects-group"})
	}
	if s.f.music {
		// The host plays only with the switch on and a pack chosen, so turning it on with none chosen picks one rather than turning on a silent switch; with no music pack at all it cannot turn on.
		musicPack := func() string {
			if p := s.prefs().MusicPack; p != "" {
				return p
			}
			return MusicPackToSelect(s.catalog.Get().Packages, s.listed())
		}
		rows := []core.Node{
			switchrow.Row{Title: locales.Music(cx), Help: []string{locales.MusicSwitchHelp(cx)}, TestID: "music",
				Checked:  func() bool { return s.prefs().MusicEnabled },
				Disabled: func() bool { return !s.prefs().MusicEnabled && musicPack() == "" },
				OnChange: func(on bool) {
					next := core.Untracked(cx, s.prefs)
					next.MusicEnabled = on
					if on {
						next.MusicPack = core.Untracked(cx, musicPack)
					}
					s.change(next)
				}},
			core.Dynamic(func(cx *core.Scope) core.Node {
				help := []string{choose}
				var status func() string
				if s.listed() && !hasKind(s.catalog.Get().Packages, pluginkit.KindMusic) {
					status = func() string { return locales.NoMusicPacks(cx) }
				}
				r := row.Row{Title: locales.MusicPack(cx), Help: help, Status: status, TestID: "music-pack",
					Control: ui.Text(s.selectedName(cx, pluginkit.KindMusic, s.prefs().MusicPack, locales.NotChosen(cx), ""), 13, ui.Regular, ui.ColorsOf(cx).Muted)}
				return r
			}),
			sliderrow.Row{Title: locales.MusicVolume(cx), TestID: "music-volume", Min: 0, Max: 100, Step: 1, Format: percent,
				Value: func() float64 { return float64(s.prefs().MusicVolume) }, OnCommit: setInt(func(p *Prefs, v int64) { p.MusicVolume = v })},
		}
		nodes = append(nodes, row.Group{Title: locales.MusicGroup(cx), Rows: rows, TestID: "music-group"})
	}
	return core.View{TestID: "sound-view", Style: core.Style{Gap: 16}, Children: nodes}
}

func hasKind(packs []pluginkit.Package, kind string) bool {
	for _, p := range packs {
		if p.Kind == kind {
			return true
		}
	}
	return false
}
