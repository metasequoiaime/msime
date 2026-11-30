package prefs

import (
	"strings"

	"msime/core/base/sjson"
	"msime/core/base/text"
)

// ---- EffectStyle ----

// EffectStyle is the typing effect a host draws on keys and commits (preferences.rs:2289-2314). A closed set: every style is built into the hosts, and an effect pack can only pick one of them and tune it within effect_pack's bounds.
type EffectStyle uint8

const (
	EffectStyleOff EffectStyle = iota
	// EffectStyleFlash flashes the host's own candidate area briefly.
	EffectStyleFlash
	// EffectStyleSparks draws sparks where the host can, and flashes elsewhere.
	EffectStyleSparks
	// EffectStylePowerMode is sparks and vibration plus a combo that grows stronger with the count.
	EffectStylePowerMode
)

var sectionsInputEffectStyleCodec = enumsCodec{rust: "EffectStyle", names: []string{"off", "flash", "sparks", "power_mode"}}

func (s EffectStyle) String() string { return sectionsInputEffectStyleCodec.name(uint8(s)) }

func ParseEffectStyle(s string) (EffectStyle, bool) {
	v, ok := sectionsInputEffectStyleCodec.parse(s)
	return EffectStyle(v), ok
}

// Code is EffectStyle::code, the style's number in the msime_client_typing_effect answer.
func (s EffectStyle) Code() uint32 { return uint32(s) }

func (s EffectStyle) MarshalText() ([]byte, error) {
	return sectionsInputEffectStyleCodec.marshalText(uint8(s))
}

func (s *EffectStyle) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&sectionsInputEffectStyleCodec, data, s)
}

// ---- KeySoundMode ----

// KeySoundMode is what a key sounds like (preferences.rs:2415-2424).
type KeySoundMode uint8

const (
	// KeySoundModeKeys plays the sound pack's sample for the key's class.
	KeySoundModeKeys KeySoundMode = iota
	// KeySoundModeMelody plays the next note of the melody pack.
	KeySoundModeMelody
)

var sectionsInputKeySoundModeCodec = enumsCodec{rust: "KeySoundMode", names: []string{"keys", "melody"}}

func (m KeySoundMode) String() string { return sectionsInputKeySoundModeCodec.name(uint8(m)) }

func ParseKeySoundMode(s string) (KeySoundMode, bool) {
	v, ok := sectionsInputKeySoundModeCodec.parse(s)
	return KeySoundMode(v), ok
}

func (m KeySoundMode) MarshalText() ([]byte, error) {
	return sectionsInputKeySoundModeCodec.marshalText(uint8(m))
}

func (m *KeySoundMode) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&sectionsInputKeySoundModeCodec, data, m)
}

const (
	// DefaultSoundPack is DEFAULT_SOUND_PACK, the sound pack a fresh profile selects (preferences.rs:2426).
	DefaultSoundPack = "default"
	// DefaultMelodyPack is DEFAULT_MELODY_PACK, the melody pack a fresh profile selects (preferences.rs:2428).
	DefaultMelodyPack = "twinkle"
)

// ---- KeySoundPreferences ----

// KeySoundPreferences is plugins.key_sound (preferences.rs:2430-2451), #[serde(default)].
type KeySoundPreferences struct {
	Enabled bool         `json:"enabled"`
	Mode    KeySoundMode `json:"mode"`
	// Pack is the sound pack keys, commits and achievements are played from.
	Pack string `json:"pack"`
	// Volume is 0-100, for every effect sound: keys, the melody, commits and achievements.
	Volume uint8 `json:"volume"`
}

// DefaultKeySoundPreferences is KeySoundPreferences::default.
func DefaultKeySoundPreferences() KeySoundPreferences {
	return KeySoundPreferences{Pack: DefaultSoundPack, Volume: 50}
}

func (p *KeySoundPreferences) UnmarshalJSON(data []byte) error {
	type plain KeySoundPreferences
	v := plain(DefaultKeySoundPreferences())
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = KeySoundPreferences(v)
	return nil
}

// ---- CommitSoundPreferences ----

// CommitSoundPreferences is plugins.commit_sound (preferences.rs:2453-2458), #[serde(default)]: a sound from the key sound pack's commit sample when text is committed, independent of the key sound switch. The zero value is the default.
type CommitSoundPreferences struct {
	Enabled bool `json:"enabled"`
}

func (p *CommitSoundPreferences) UnmarshalJSON(data []byte) error {
	type plain CommitSoundPreferences
	var v plain
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = CommitSoundPreferences(v)
	return nil
}

// ---- MelodyPreferences ----

// MelodyPreferences is plugins.melody (preferences.rs:2460-2473), #[serde(default)]: the sequence pack a key plays a note of when key_sound.mode is melody.
type MelodyPreferences struct {
	Pack string `json:"pack"`
}

// DefaultMelodyPreferences is MelodyPreferences::default.
func DefaultMelodyPreferences() MelodyPreferences { return MelodyPreferences{Pack: DefaultMelodyPack} }

func (p *MelodyPreferences) UnmarshalJSON(data []byte) error {
	type plain MelodyPreferences
	v := plain(DefaultMelodyPreferences())
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = MelodyPreferences(v)
	return nil
}

// ---- MusicPreferences ----

// MusicPreferences is plugins.music (preferences.rs:2475-2493), #[serde(default)]: background music streamed from an installed music pack while the input method is active; off and with no pack until the user picks one.
type MusicPreferences struct {
	Enabled bool   `json:"enabled"`
	Pack    string `json:"pack"`
	// Volume is 0-100.
	Volume uint8 `json:"volume"`
}

// DefaultMusicPreferences is MusicPreferences::default.
func DefaultMusicPreferences() MusicPreferences { return MusicPreferences{Volume: 30} }

func (p *MusicPreferences) UnmarshalJSON(data []byte) error {
	type plain MusicPreferences
	v := plain(DefaultMusicPreferences())
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = MusicPreferences(v)
	return nil
}

// ---- AchievementPreferences ----

// AchievementPreferences is plugins.achievements (preferences.rs:2495-2500), #[serde(default)]: a jingle from the key sound pack's achievement sample when the commit count passes a milestone. The zero value is the default.
type AchievementPreferences struct {
	Enabled bool `json:"enabled"`
}

func (p *AchievementPreferences) UnmarshalJSON(data []byte) error {
	type plain AchievementPreferences
	var v plain
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = AchievementPreferences(v)
	return nil
}

// ---- PluginPreferences ----

const (
	// PluginMaxCommandTables is PluginPreferences::MAX_COMMAND_TABLES, the command tables enabled at once.
	PluginMaxCommandTables = 16
	// PluginMaxPhraseTables is PluginPreferences::MAX_PHRASE_TABLES, the phrase tables enabled at once.
	PluginMaxPhraseTables = 16
	// PluginMaxOrderEntries is the plugin_order limit PluginPreferences::validate applies.
	PluginMaxOrderEntries = 256
)

// PluginPreferences is the plugins section (preferences.rs:2316-2414), #[serde(default)]: which packs sound and how loud, which command and phrase tables the / and K modes read, the typing effect and the helpcode packs. Everything is off in a fresh profile; a host that cannot find a named pack stays silent instead of falling back. Left out of the document while it equals the default (IsZero).
type PluginPreferences struct {
	KeySound     KeySoundPreferences    `json:"key_sound"`
	CommitSound  CommitSoundPreferences `json:"commit_sound"`
	Melody       MelodyPreferences      `json:"melody"`
	Music        MusicPreferences       `json:"music"`
	Achievements AchievementPreferences `json:"achievements"`
	// CommandTables are the installed command-table packs the / mode reads, in priority order: the first pack that defines a trigger wins.
	CommandTables []string `json:"command_tables"`
	// EffectStyle is the typing effect a host draws; Off draws nothing.
	EffectStyle EffectStyle `json:"effect_style"`
	// EffectIntensity is 0-100, how large and how long the effect is drawn; only the host reads it.
	EffectIntensity uint8 `json:"effect_intensity"`
	// EffectPack is an installed effect pack that replaces EffectStyle and EffectIntensity; empty for none. Left out while empty.
	EffectPack string `json:"effect_pack,omitempty"`
	// ComboCounter counts consecutive keys and shows the count.
	ComboCounter bool `json:"combo_counter"`
	// ComboTierSound plays the key sound pack's commit sample, pitched up, at the combo milestones.
	ComboTierSound bool `json:"combo_tier_sound"`
	// PhraseTables are the installed phrase-table packs the K mode reads, in priority order, at most PluginMaxPhraseTables. Left out while empty.
	PhraseTables []string `json:"phrase_tables,omitempty"`
	// PluginOrder is the display order of the settings page's plugin list, entries kind/id; it orders nothing that runs. Left out while empty.
	PluginOrder []string `json:"plugin_order,omitempty"`
	// HelpcodePackQuanpin is the installed helpcode pack quanpin uses; empty keeps quanpin_helpcode.schema, which is also the fallback when the pack does not load. Left out while empty.
	HelpcodePackQuanpin string `json:"helpcode_pack_quanpin,omitempty"`
	// HelpcodePackShuangpin is the same for shuangpin.
	HelpcodePackShuangpin string `json:"helpcode_pack_shuangpin,omitempty"`
}

// DefaultPluginPreferences is PluginPreferences::default.
func DefaultPluginPreferences() PluginPreferences {
	return PluginPreferences{
		KeySound:        DefaultKeySoundPreferences(),
		Melody:          DefaultMelodyPreferences(),
		Music:           DefaultMusicPreferences(),
		EffectIntensity: 50,
	}
}

// Equal is the derived PartialEq.
func (p PluginPreferences) Equal(other PluginPreferences) bool {
	return p.KeySound == other.KeySound && p.CommitSound == other.CommitSound && p.Melody == other.Melody && p.Music == other.Music && p.Achievements == other.Achievements && sectionsInputEqualStrings(p.CommandTables, other.CommandTables) && p.EffectStyle == other.EffectStyle && p.EffectIntensity == other.EffectIntensity && p.EffectPack == other.EffectPack && p.ComboCounter == other.ComboCounter && p.ComboTierSound == other.ComboTierSound && sectionsInputEqualStrings(p.PhraseTables, other.PhraseTables) && sectionsInputEqualStrings(p.PluginOrder, other.PluginOrder) && p.HelpcodePackQuanpin == other.HelpcodePackQuanpin && p.HelpcodePackShuangpin == other.HelpcodePackShuangpin
}

// IsZero is PluginPreferences::is_default.
func (p PluginPreferences) IsZero() bool { return p.Equal(DefaultPluginPreferences()) }

// Validate is PluginPreferences::validate (preferences.rs:2383-2413): every pack id empty or a safe id, volumes and intensity at most 100, at most 16 command tables and 16 phrase tables, each a safe id and unique, and at most 256 plugin_order entries, each kind/id with both halves safe ids and unique.
func (p PluginPreferences) Validate() bool {
	pack := func(id string) bool { return id == "" || text.SafeID(id) }
	if !pack(p.KeySound.Pack) || !pack(p.Melody.Pack) || !pack(p.Music.Pack) || !pack(p.EffectPack) {
		return false
	}
	if p.KeySound.Volume > 100 || p.Music.Volume > 100 || p.EffectIntensity > 100 {
		return false
	}
	if len(p.CommandTables) > PluginMaxCommandTables || !sectionsInputUniqueSafeIDs(p.CommandTables) {
		return false
	}
	if !pack(p.HelpcodePackQuanpin) || !pack(p.HelpcodePackShuangpin) {
		return false
	}
	if len(p.PhraseTables) > PluginMaxPhraseTables || !sectionsInputUniqueSafeIDs(p.PhraseTables) {
		return false
	}
	if len(p.PluginOrder) > PluginMaxOrderEntries {
		return false
	}
	for index, key := range p.PluginOrder {
		kind, id, found := strings.Cut(key, "/")
		if !found || !text.SafeID(kind) || !text.SafeID(id) || sectionsInputContains(p.PluginOrder[:index], key) {
			return false
		}
	}
	return true
}

// sectionsInputUniqueSafeIDs reports whether every id is a safe id that does not occur earlier in the list.
func sectionsInputUniqueSafeIDs(ids []string) bool {
	for index, id := range ids {
		if !text.SafeID(id) || sectionsInputContains(ids[:index], id) {
			return false
		}
	}
	return true
}

// UnmarshalJSON starts from the default, as #[serde(default)] does.
func (p *PluginPreferences) UnmarshalJSON(data []byte) error {
	type plain PluginPreferences
	v := plain(DefaultPluginPreferences())
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = PluginPreferences(v)
	return nil
}
