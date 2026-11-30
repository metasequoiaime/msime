package plugins

import (
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/pages/plugins/locales"
	"msime/settings-nsgo/internal/pages/plugins/pluginkit"
	"msime/settings-nsgo/internal/prefs"
)

// Defaults of client-core's PluginPreferences: a fresh profile plays nothing.
const (
	DefaultSoundPack  = "default"
	DefaultMelodyPack = "twinkle"
	// MaxCommandTables and MaxPhraseTables are PluginPreferences::MAX_COMMAND_TABLES and MAX_PHRASE_TABLES.
	MaxCommandTables = 16
	MaxPhraseTables  = 16
)

// BuiltinMusicPacks are the music packs the bundle ships (client-services' BUILTIN_MUSIC_PACKS), in the order the default is picked from.
var BuiltinMusicPacks = []string{"msime-music-lofi", "msime-music-ambient"}

// Prefs is client-core's PluginPreferences as the page edits it: the document leaves out what is at its defaults, so each member reads its default where it is missing (pluginPreferences).
type Prefs struct {
	KeySoundEnabled  bool
	KeySoundMode     string
	KeySoundPack     string
	KeySoundVolume   int64
	CommitSound      bool
	MelodyPack       string
	MusicEnabled     bool
	MusicPack        string
	MusicVolume      int64
	Achievements     bool
	CommandTables    []string
	EffectStyle      string
	EffectIntensity  int64
	EffectPack       string
	ComboCounter     bool
	ComboTierSound   bool
	PhraseTables     []string
	PluginOrder      []string
	HelpcodeQuanpin  string
	HelpcodeShuangpn string
}

// The document paths of Prefs' members.
const (
	pathKeySoundEnabled = "plugins.key_sound.enabled"
	pathKeySoundMode    = "plugins.key_sound.mode"
	pathKeySoundPack    = "plugins.key_sound.pack"
	pathKeySoundVolume  = "plugins.key_sound.volume"
	pathCommitSound     = "plugins.commit_sound.enabled"
	pathMelodyPack      = "plugins.melody.pack"
	pathMusicEnabled    = "plugins.music.enabled"
	pathMusicPack       = "plugins.music.pack"
	pathMusicVolume     = "plugins.music.volume"
	pathAchievements    = "plugins.achievements.enabled"
	pathCommandTables   = "plugins.command_tables"
	pathEffectStyle     = "plugins.effect_style"
	pathEffectIntensity = "plugins.effect_intensity"
	pathEffectPack      = "plugins.effect_pack"
	pathComboCounter    = "plugins.combo_counter"
	pathComboTierSound  = "plugins.combo_tier_sound"
	pathPhraseTables    = "plugins.phrase_tables"
	pathPluginOrder     = "plugins.plugin_order"
	pathHelpcodeQuanpin = "plugins.helpcode_pack_quanpin"
	pathHelpcodeShuang  = "plugins.helpcode_pack_shuangpin"
	pathScheme          = "scheme"
	pathLocalModes      = "local_modes"
)

// stringList reads a list of strings at path, def when absent; the store holds decoded lists as []any and the page's own edits as []string.
func stringList(st *prefs.Store, path string) []string {
	switch v := st.Get(path).(type) {
	case []string:
		return append([]string(nil), v...)
	case []any:
		out := make([]string, 0, len(v))
		for _, x := range v {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// ReadPrefs reads the plugin preferences, tracked.
func ReadPrefs(st *prefs.Store) Prefs {
	return Prefs{
		KeySoundEnabled:  prefs.Bool(st, pathKeySoundEnabled, false)(),
		KeySoundMode:     prefs.String(st, pathKeySoundMode, "keys")(),
		KeySoundPack:     prefs.String(st, pathKeySoundPack, DefaultSoundPack)(),
		KeySoundVolume:   prefs.Int(st, pathKeySoundVolume, 50)(),
		CommitSound:      prefs.Bool(st, pathCommitSound, false)(),
		MelodyPack:       prefs.String(st, pathMelodyPack, DefaultMelodyPack)(),
		MusicEnabled:     prefs.Bool(st, pathMusicEnabled, false)(),
		MusicPack:        prefs.String(st, pathMusicPack, "")(),
		MusicVolume:      prefs.Int(st, pathMusicVolume, 30)(),
		Achievements:     prefs.Bool(st, pathAchievements, false)(),
		CommandTables:    stringList(st, pathCommandTables),
		EffectStyle:      prefs.String(st, pathEffectStyle, "off")(),
		EffectIntensity:  prefs.Int(st, pathEffectIntensity, 50)(),
		EffectPack:       prefs.String(st, pathEffectPack, "")(),
		ComboCounter:     prefs.Bool(st, pathComboCounter, false)(),
		ComboTierSound:   prefs.Bool(st, pathComboTierSound, false)(),
		PhraseTables:     stringList(st, pathPhraseTables),
		PluginOrder:      stringList(st, pathPluginOrder),
		HelpcodeQuanpin:  prefs.String(st, pathHelpcodeQuanpin, "")(),
		HelpcodeShuangpn: prefs.String(st, pathHelpcodeShuang, "")(),
	}
}

// Changes are the document paths whose values differ from old to next, with next's values: one save carries every member a single choice changes, and members it does not change are left as the document has them.
func Changes(old, next Prefs) map[string]any {
	out := map[string]any{}
	set := func(path string, changed bool, v any) {
		if changed {
			out[path] = v
		}
	}
	set(pathKeySoundEnabled, old.KeySoundEnabled != next.KeySoundEnabled, next.KeySoundEnabled)
	set(pathKeySoundMode, old.KeySoundMode != next.KeySoundMode, next.KeySoundMode)
	set(pathKeySoundPack, old.KeySoundPack != next.KeySoundPack, next.KeySoundPack)
	set(pathKeySoundVolume, old.KeySoundVolume != next.KeySoundVolume, next.KeySoundVolume)
	set(pathCommitSound, old.CommitSound != next.CommitSound, next.CommitSound)
	set(pathMelodyPack, old.MelodyPack != next.MelodyPack, next.MelodyPack)
	set(pathMusicEnabled, old.MusicEnabled != next.MusicEnabled, next.MusicEnabled)
	set(pathMusicPack, old.MusicPack != next.MusicPack, next.MusicPack)
	set(pathMusicVolume, old.MusicVolume != next.MusicVolume, next.MusicVolume)
	set(pathAchievements, old.Achievements != next.Achievements, next.Achievements)
	set(pathCommandTables, !slices.Equal(old.CommandTables, next.CommandTables), nonNil(next.CommandTables))
	set(pathEffectStyle, old.EffectStyle != next.EffectStyle, next.EffectStyle)
	set(pathEffectIntensity, old.EffectIntensity != next.EffectIntensity, next.EffectIntensity)
	set(pathEffectPack, old.EffectPack != next.EffectPack, next.EffectPack)
	set(pathComboCounter, old.ComboCounter != next.ComboCounter, next.ComboCounter)
	set(pathComboTierSound, old.ComboTierSound != next.ComboTierSound, next.ComboTierSound)
	set(pathPhraseTables, !slices.Equal(old.PhraseTables, next.PhraseTables), nonNil(next.PhraseTables))
	set(pathPluginOrder, !slices.Equal(old.PluginOrder, next.PluginOrder), nonNil(next.PluginOrder))
	set(pathHelpcodeQuanpin, old.HelpcodeQuanpin != next.HelpcodeQuanpin, next.HelpcodeQuanpin)
	set(pathHelpcodeShuang, old.HelpcodeShuangpn != next.HelpcodeShuangpn, next.HelpcodeShuangpn)
	return out
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func without(list []string, id string) []string {
	out := []string{}
	for _, x := range list {
		if x != id {
			out = append(out, x)
		}
	}
	return out
}

// WithoutRemovedPack is the preferences once the pack of kind and id left the disk: a selection of it goes back to the fresh profile's (no effect pack, the default sound and melody), an enabled table is dropped, and its place in the list order goes, so the document never names a pack that is gone.
func WithoutRemovedPack(p Prefs, kind, id string) Prefs {
	key := pluginkit.Key(kind, id)
	p.PluginOrder = without(p.PluginOrder, key)
	switch kind {
	case pluginkit.KindPhraseTable:
		p.PhraseTables = without(p.PhraseTables, id)
	case pluginkit.KindCommandTable:
		p.CommandTables = without(p.CommandTables, id)
	case pluginkit.KindWordbook, pluginkit.KindSymbolSet, pluginkit.KindScript:
		// No preference names them: the review progress stays in 背单词 and the host drops a script's grant with the pack.
	case pluginkit.KindHelpcode:
		if p.HelpcodeQuanpin == id {
			p.HelpcodeQuanpin = ""
		}
		if p.HelpcodeShuangpn == id {
			p.HelpcodeShuangpn = ""
		}
	case pluginkit.KindEffect:
		if p.EffectPack == id {
			p.EffectPack = ""
		}
	case pluginkit.KindMusic:
		if p.MusicPack == id {
			p.MusicEnabled = false
			p.MusicPack = ""
		}
	default:
		if p.KeySoundPack == id {
			p.KeySoundPack = DefaultSoundPack
		}
		if p.MelodyPack == id {
			p.MelodyPack = DefaultMelodyPack
		}
	}
	return p
}

// WithPackSelected makes pack its kind's current one: choosing a sound or music pack turns on what plays it (and a sound pack's matching mode), an effect pack becomes the effect, and a table is enabled after those already enabled. Word books, symbol sets and scripts have no preference.
func WithPackSelected(p Prefs, pack pluginkit.Package) Prefs {
	switch pack.Kind {
	case pluginkit.KindSound:
		p.KeySoundEnabled = true
		if pack.Mode == "sequence" {
			p.KeySoundMode = "melody"
			p.MelodyPack = pack.ID
		} else {
			p.KeySoundMode = "keys"
			p.KeySoundPack = pack.ID
		}
	case pluginkit.KindEffect:
		p.EffectPack = pack.ID
	case pluginkit.KindMusic:
		p.MusicEnabled = true
		p.MusicPack = pack.ID
	case pluginkit.KindCommandTable:
		if !slices.Contains(p.CommandTables, pack.ID) {
			p.CommandTables = append(slices.Clone(p.CommandTables), pack.ID)
		}
	case pluginkit.KindPhraseTable:
		if !slices.Contains(p.PhraseTables, pack.ID) {
			p.PhraseTables = append(slices.Clone(p.PhraseTables), pack.ID)
		}
	case pluginkit.KindHelpcode:
		p.HelpcodeQuanpin = pack.ID
		p.HelpcodeShuangpn = pack.ID
	}
	return p
}

// SetTable enables or disables a command or phrase table, an enabled one going after the others.
func SetTable(p Prefs, kind, id string, enabled bool) Prefs {
	list := p.CommandTables
	if kind == pluginkit.KindPhraseTable {
		list = p.PhraseTables
	}
	list = without(list, id)
	if enabled {
		list = append(list, id)
	}
	if kind == pluginkit.KindPhraseTable {
		p.PhraseTables = list
	} else {
		p.CommandTables = list
	}
	return p
}

// Tables are the enabled tables of kind, in their order.
func (p Prefs) Tables(kind string) []string {
	if kind == pluginkit.KindPhraseTable {
		return p.PhraseTables
	}
	return p.CommandTables
}

// OrderedKeys is the list order over the catalog: the saved order's keys the catalog has, once each, then the packs it does not mention in catalog order.
func OrderedKeys(packs []pluginkit.Package, order []string) []string {
	available := map[string]bool{}
	for _, p := range packs {
		available[p.Key()] = true
	}
	seen := map[string]bool{}
	var out []string
	for _, k := range order {
		if available[k] && !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	for _, p := range packs {
		if k := p.Key(); !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	return out
}

// Reorder moves the pack keyed source to where target is in the saved order of the whole catalog; it changes the list's order only, never the order packs run in.
func Reorder(p Prefs, packs []pluginkit.Package, source, target string) (Prefs, bool) {
	if source == target {
		return p, false
	}
	keys := OrderedKeys(packs, p.PluginOrder)
	from, to := slices.Index(keys, source), slices.Index(keys, target)
	if from < 0 || to < 0 {
		return p, false
	}
	item := keys[from]
	keys = slices.Delete(keys, from, from+1)
	keys = slices.Insert(keys, to, item)
	p.PluginOrder = keys
	return p, true
}

// MusicPackToSelect is the music pack turning 背景音乐 on picks while none is chosen: the host only plays with a pack chosen, so a bare switch would play nothing. The bundle's first music pack in BuiltinMusicPacks' order, else the first installed one; a host with no pack store lists nothing and plays only the bundled ones. "" when the catalog has no music pack, and the switch cannot turn on.
func MusicPackToSelect(packs []pluginkit.Package, listed bool) string {
	if !listed {
		return BuiltinMusicPacks[0]
	}
	var music []pluginkit.Package
	for _, p := range packs {
		if p.Kind == pluginkit.KindMusic {
			music = append(music, p)
		}
	}
	for _, id := range BuiltinMusicPacks {
		for _, p := range music {
			if p.ID == id && p.Builtin {
				return id
			}
		}
	}
	if len(music) > 0 {
		return music[0].ID
	}
	return ""
}

// SoundUse is the mode a sound pack plays in: keys, or sequence for a melody. A pack without a mode is a key pack.
func SoundUse(p pluginkit.Package) string {
	if p.Mode == "sequence" {
		return "sequence"
	}
	return "keys"
}

// SelectedPack is the installed pack a selection names: kind and id, and for a sound selection the mode it is played in ("" for either).
func SelectedPack(packs []pluginkit.Package, kind, id, soundUse string) (pluginkit.Package, bool) {
	for _, p := range packs {
		if p.Kind == kind && p.ID == id && (kind != pluginkit.KindSound || soundUse == "" || SoundUse(p) == soundUse) {
			return p, true
		}
	}
	return pluginkit.Package{}, false
}

// KeySoundPackPlays reports whether anything plays from the key sound pack: its key samples, its commit sample (the commit sound and the combo's tier-up) or its achievement jingle (host-api's SoundSettings::uses_key_pack).
func KeySoundPackPlays(p Prefs) bool {
	return (p.KeySoundEnabled && p.KeySoundMode == "keys") || p.CommitSound || p.Achievements || (p.ComboCounter && p.ComboTierSound)
}

// MelodyPlays reports whether keys play the selected melody.
func MelodyPlays(p Prefs) bool { return p.KeySoundEnabled && p.KeySoundMode == "melody" }

// SchemeOpensTableModes reports whether a scheme opens the K, / and @ modes (engine::SchemeType::opens_table_modes): quanpin, shuangpin and wubi.
func SchemeOpensTableModes(scheme string) bool {
	return scheme == "quanpin" || scheme == "shuangpin" || scheme == "wubi"
}

// SchemeTitle names an input scheme.
func SchemeTitle(cx *core.Scope, scheme string) string {
	switch scheme {
	case "quanpin":
		return locales.SchemeQuanpin(cx)
	case "shuangpin":
		return locales.SchemeShuangpin(cx)
	case "wubi":
		return locales.SchemeWubi(cx)
	case "japanese":
		return locales.SchemeJapanese(cx)
	case "korean":
		return locales.SchemeKorean(cx)
	case "cantonese":
		return locales.SchemeCantonese(cx)
	case "zhuyin":
		return locales.SchemeZhuyin(cx)
	case "vietnamese":
		return locales.SchemeVietnamese(cx)
	case "tibetan":
		return locales.SchemeTibetan(cx)
	case "stroke":
		return locales.SchemeStroke(cx)
	}
	return scheme
}

// SchemeModeNote says the current scheme cannot open a mode (mode names it, such as 指令（/ 模式）); "" when it can or the scheme is unknown.
func SchemeModeNote(cx *core.Scope, scheme, mode string) string {
	if scheme == "" || SchemeOpensTableModes(scheme) {
		return ""
	}
	return locales.SchemeModeNote(cx, SchemeTitle(cx, scheme), mode)
}

// Modes are what decides whether tables are read: K mode and / commands on (local_modes.quick_phrase and local_modes.command) and whether the scheme opens them.
type Modes struct {
	QuickPhrase, Command, SchemeOpens bool
}

// HelpcodeUses says which schemes use a helpcode pack, "" for none.
func HelpcodeUses(cx *core.Scope, p Prefs, id string) string {
	q, s := p.HelpcodeQuanpin == id, p.HelpcodeShuangpn == id
	switch {
	case q && s:
		return locales.UsedForBoth(cx)
	case q:
		return locales.UsedForQuanpin(cx)
	case s:
		return locales.UsedForShuangpin(cx)
	}
	return ""
}

// Marker is what the preferences do with a pack, as the list marks it, "" when nothing or when the host does not act on its kind (kinds): in use, the current melody, or an enabled table with its place; a pack selected while what plays it is off says that instead, and an enabled table whose mode the scheme cannot open says so first, so the list never calls a pack in use that the input method ignores. touch marks key packs by the touch keyboard's 按键音, which the page cannot read (keySound nil reads as on).
func Marker(cx *core.Scope, pack pluginkit.Package, p Prefs, kinds map[string]bool, modes Modes, touch bool, keySound *bool) string {
	if !kinds[pack.Kind] {
		return ""
	}
	switch pack.Kind {
	case pluginkit.KindSound:
		if touch {
			if SoundUse(pack) == "sequence" || p.KeySoundPack != pack.ID {
				return ""
			}
			if keySound != nil && !*keySound {
				return locales.MarkerSelectedKeySoundOff(cx)
			}
			return locales.MarkerInUse(cx)
		}
		if SoundUse(pack) == "sequence" {
			if p.MelodyPack != pack.ID {
				return ""
			}
			if MelodyPlays(p) {
				return locales.MarkerCurrentMelody(cx)
			}
			return locales.MarkerSelectedMelodyOff(cx)
		}
		if p.KeySoundPack != pack.ID {
			return ""
		}
		if KeySoundPackPlays(p) {
			return locales.MarkerInUse(cx)
		}
		if p.KeySoundEnabled {
			return locales.MarkerSelectedMelodyMode(cx)
		}
		return locales.MarkerSelectedKeySoundOff(cx)
	case pluginkit.KindEffect:
		if p.EffectPack == pack.ID {
			return locales.MarkerInUse(cx)
		}
	case pluginkit.KindMusic:
		if p.MusicPack != pack.ID {
			return ""
		}
		if p.MusicEnabled {
			return locales.MarkerInUse(cx)
		}
		return locales.MarkerSelectedMusicOff(cx)
	case pluginkit.KindCommandTable:
		i := slices.Index(p.CommandTables, pack.ID)
		switch {
		case i < 0:
			return ""
		case !modes.SchemeOpens:
			return locales.MarkerEnabledSchemeNoCommand(cx)
		case modes.Command:
			return locales.MarkerEnabledAt(cx, strconv.Itoa(i+1))
		}
		return locales.MarkerEnabledCommandOff(cx)
	case pluginkit.KindPhraseTable:
		i := slices.Index(p.PhraseTables, pack.ID)
		switch {
		case i < 0:
			return ""
		case !modes.SchemeOpens:
			return locales.MarkerEnabledSchemeNoK(cx)
		case modes.QuickPhrase:
			return locales.MarkerEnabledAt(cx, strconv.Itoa(i+1))
		}
		return locales.MarkerEnabledKOff(cx)
	case pluginkit.KindHelpcode:
		return HelpcodeUses(cx, p, pack.ID)
	}
	return ""
}

// The uses a missing selection is selected as.
const (
	UseSoundPack     = "sound"
	UseMelody        = "melody"
	UseEffectPack    = "effect"
	UseMusicPack     = "music"
	UseCommandTable  = "command_table"
	UsePhraseTable   = "phrase_table"
	UseHelpQuanpin   = "helpcode_quanpin"
	UseHelpShuangpin = "helpcode_shuangpin"
)

// Missing is a selection naming a pack the catalog lacks, and what it is selected as. Mismatched is set when a sound pack of that id is installed in the other mode (a melody named as the key sound pack, or the reverse), so it cannot play the way it is selected.
type Missing struct {
	Kind, ID   string
	Uses       []string
	Mismatched bool
}

// MissingSelections are the selections naming a pack no longer installed, or a sound pack of the wrong mode, one entry per pack in list order. They only mean something once a catalog was read from a host with a pack store; kinds limits them to what the host acts on, and melody is false on touch keyboards, which never play one.
func MissingSelections(p Prefs, packs []pluginkit.Package, kinds map[string]bool, melody bool) []Missing {
	var out []Missing
	add := func(kind, id, use, soundUse string) {
		if id == "" || !kinds[kind] {
			return
		}
		if _, ok := SelectedPack(packs, kind, id, soundUse); ok {
			return
		}
		mismatched := false
		for _, pk := range packs {
			if pk.Kind == kind && pk.ID == id {
				mismatched = true
			}
		}
		for i := range out {
			if out[i].Kind == kind && out[i].ID == id {
				out[i].Uses = append(out[i].Uses, use)
				return
			}
		}
		out = append(out, Missing{Kind: kind, ID: id, Uses: []string{use}, Mismatched: mismatched})
	}
	add(pluginkit.KindSound, p.KeySoundPack, UseSoundPack, "keys")
	if melody {
		add(pluginkit.KindSound, p.MelodyPack, UseMelody, "sequence")
	}
	add(pluginkit.KindEffect, p.EffectPack, UseEffectPack, "")
	add(pluginkit.KindMusic, p.MusicPack, UseMusicPack, "")
	for _, id := range p.CommandTables {
		add(pluginkit.KindCommandTable, id, UseCommandTable, "")
	}
	for _, id := range p.PhraseTables {
		add(pluginkit.KindPhraseTable, id, UsePhraseTable, "")
	}
	add(pluginkit.KindHelpcode, p.HelpcodeQuanpin, UseHelpQuanpin, "")
	add(pluginkit.KindHelpcode, p.HelpcodeShuangpn, UseHelpShuangpin, "")
	return out
}

func useLabel(cx *core.Scope, use string) string {
	switch use {
	case UseSoundPack:
		return locales.UseSoundPack(cx)
	case UseMelody:
		return locales.UseMelody(cx)
	case UseEffectPack:
		return locales.UseEffectPack(cx)
	case UseMusicPack:
		return locales.UseMusicPack(cx)
	case UseCommandTable:
		return locales.UseCommandTable(cx)
	case UsePhraseTable:
		return locales.UsePhraseTable(cx)
	case UseHelpQuanpin:
		return locales.UseHelpcodeQuanpin(cx)
	case UseHelpShuangpin:
		return locales.UseHelpcodeShuangpin(cx)
	}
	return use
}

// UsesText says what a missing selection is selected as.
func (m Missing) UsesText(cx *core.Scope) string {
	parts := make([]string, len(m.Uses))
	for i, u := range m.Uses {
		parts[i] = useLabel(cx, u)
	}
	return strings.Join(parts, "、")
}

// Title is the name a missing selection is listed and headed under.
func (m Missing) Title(cx *core.Scope) string {
	if m.Mismatched {
		return locales.MissingUnusable(cx, m.ID)
	}
	return locales.MissingNotFound(cx, m.ID)
}

// Reason says why a missing selection cannot be used, after what it is selected as.
func (m Missing) Reason(cx *core.Scope) string {
	switch {
	case !m.Mismatched:
		return locales.MissingGone(cx)
	case slices.Contains(m.Uses, UseSoundPack):
		return locales.MissingIsMelody(cx)
	}
	return locales.MissingNotMelody(cx)
}

// Dropped is the preferences without the missing selection, as removing its pack would leave them; a mismatched pack is still installed and may be rightly selected in its own mode, so only the selection that cannot play it goes back to its default.
func (m Missing) Dropped(p Prefs) Prefs {
	if !m.Mismatched {
		return WithoutRemovedPack(p, m.Kind, m.ID)
	}
	if slices.Contains(m.Uses, UseSoundPack) {
		p.KeySoundPack = DefaultSoundPack
	} else {
		p.MelodyPack = DefaultMelodyPack
	}
	return p
}

// EffectStyleLabel names an effect style.
func EffectStyleLabel(cx *core.Scope, style string) string {
	switch style {
	case "off":
		return locales.EffectOff(cx)
	case "flash":
		return locales.EffectFlash(cx)
	case "sparks":
		return locales.EffectSparks(cx)
	case "power_mode":
		return locales.EffectPowerMode(cx)
	}
	return style
}

// EffectStyles are the effect styles in their selector's order.
var EffectStyles = []string{"off", "flash", "sparks", "power_mode"}

// WordbookBookID is a word book plugin's book id in 背单词 (wordbook_pack::book_id).
func WordbookBookID(id string) string { return "pack-" + id }

// Preview bounds of the details.
const (
	PhrasePreviewRows  = 20
	WordbookPreview    = 5
	SymbolPreviewItems = 16
)
