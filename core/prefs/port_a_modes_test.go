package prefs

import (
	"bytes"
	"runtime"
	"slices"
	"testing"
)

// Ports of crates/client-core/src/preferences/tests.rs:3436-3941: the default IME mode, the local quick modes, helpcode enablement, the candidate window fit switch and the plugin section.

// portALegacyWithout writes PreferencesSnapshot::default() without the member key of its preferences, edited further by edit when it is not nil, and returns the bytes written.
func portALegacyWithout(t *testing.T, s *PreferencesStore, key string, edit func(preferences map[string]any)) []byte {
	t.Helper()
	legacy := portObject(t, DefaultPreferencesSnapshot())
	preferences := portSection(t, legacy, "preferences")
	if key != "" {
		delete(preferences, key)
	}
	if edit != nil {
		edit(preferences)
	}
	encoded := portMarshal(t, legacy)
	portWrite(t, s.Path(), encoded)
	return encoded
}

func TestPortADefaultImeModeLegacy(t *testing.T) {
	// rust: preferences/tests.rs::default_ime_mode_legacy_defaults_and_roundtrips
	store := portStore(t)
	portALegacyWithout(t, store, "default_ime_mode", nil)
	// A document written before the field existed takes the platform default: English on Windows, as the source product's factory template, and Chinese everywhere else.
	expected := DefaultImeModeChinese
	if runtime.GOOS == "windows" {
		expected = DefaultImeModeEnglish
	}
	if DefaultDefaultImeMode() != expected || DefaultPreferences().DefaultImeMode != expected {
		t.Errorf("default %v, preferences %v, want %v", DefaultDefaultImeMode(), DefaultPreferences().DefaultImeMode, expected)
	}
	if got := portLoad(t, store).Preferences.DefaultImeMode; got != expected {
		t.Errorf("legacy reads %v", got)
	}
	// An explicit English is still English; only the absent case moved.
	value := portObject(t, DefaultPreferences())
	value["default_ime_mode"] = "english"
	saved := portSave(t, store, 0, portMust[Preferences](t, value))
	if got := portLoad(t, store).Preferences.DefaultImeMode; got != DefaultImeModeEnglish {
		t.Errorf("loaded %v", got)
	}
	if saved.Preferences.DefaultImeMode != DefaultImeModeEnglish {
		t.Errorf("saved %v", saved.Preferences.DefaultImeMode)
	}
}

func TestPortALocalModeDefaultsAndSwitches(t *testing.T) {
	// rust: preferences/tests.rs::local_mode_defaults_and_each_switch_roundtrip
	store := portStore(t)
	encoded := portALegacyWithout(t, store, "local_modes", nil)
	portExpectEqual(t, portLoad(t, store).Preferences.LocalModes, DefaultLocalModePreferences(), "legacy")
	if !bytes.Equal(portRead(t, store.Path()), encoded) {
		t.Error("loading rewrote the legacy document")
	}
	for revision, key := range []string{"unicode", "date_time", "quick_phrase", "emoji", "kaomoji", "super_jianpin", "temporary_english", "temporary_japanese"} {
		value := portObject(t, DefaultPreferences())
		portSection(t, value, "local_modes")[key] = false
		saved := portSave(t, store, uint64(revision), portMust[Preferences](t, value))
		portExpectEqual(t, portLoad(t, store), saved, key)
	}
}

func TestPortAGeneratedLocalModesOff(t *testing.T) {
	// rust: preferences/tests.rs::generated_local_modes_are_off_by_default_and_when_absent
	defaults := DefaultLocalModePreferences()
	if defaults.Expression || defaults.Command || defaults.Mention || defaults.MentionPlaces {
		t.Error("the generated modes default off")
	}

	// A document without the switches loads with the factory values and the rest as written.
	store := portStore(t)
	encoded := portALegacyWithout(t, store, "", func(preferences map[string]any) {
		localModes := portSection(t, preferences, "local_modes")
		for _, key := range []string{"expression", "command", "mention", "mention_places"} {
			if removed, ok := localModes[key]; !ok || removed != false {
				t.Errorf("%s was %v, %v", key, removed, ok)
			}
			delete(localModes, key)
		}
		localModes["unicode"] = false
	})
	want := DefaultLocalModePreferences()
	want.Unicode = false
	portExpectEqual(t, portLoad(t, store).Preferences.LocalModes, want, "sparse")
	if !bytes.Equal(portRead(t, store.Path()), encoded) {
		t.Error("loading rewrote the sparse document")
	}

	for revision, key := range []string{"expression", "command", "mention", "mention_places"} {
		value := portObject(t, DefaultPreferences())
		portSection(t, value, "local_modes")[key] = true
		saved := portSave(t, store, uint64(revision), portMust[Preferences](t, value))
		loaded := portLoad(t, store)
		portExpectEqual(t, loaded, saved, key)
		modes := loaded.Preferences.LocalModes
		got := []bool{modes.Expression, modes.Command, modes.Mention, modes.MentionPlaces}
		if wanted := []bool{key == "expression", key == "command", key == "mention", key == "mention_places"}; !slices.Equal(got, wanted) {
			t.Errorf("%s: %v", key, got)
		}
		if portAt(portDisk(t, store), "preferences", "local_modes", key) != true {
			t.Errorf("%s is written on", key)
		}
	}

	// Any other key is a newer version's mode: it reads, is recorded as unknown and is written back as it is when saving.
	unknown := portObject(t, DefaultPreferences())
	portSection(t, unknown, "local_modes")["calculator"] = true
	if got := portUnknownPaths(t, unknown); !slices.EqualFunc(got, [][]string{{"local_modes", "calculator"}}, slices.Equal) {
		t.Errorf("unknown paths %v", got)
	}
}

func TestPortAShiftLetterEntry(t *testing.T) {
	// rust: preferences/tests.rs::shift_letter_entry_defaults_on_and_survives_a_save
	if !DefaultLocalModePreferences().ShiftLetterEntry {
		t.Error("defaults on")
	}

	// A document older than the master switch has no key and reads on; the mode switches stay as written.
	store := portStore(t)
	portALegacyWithout(t, store, "", func(preferences map[string]any) {
		localModes := portSection(t, preferences, "local_modes")
		if removed, ok := localModes["shift_letter_entry"]; !ok || removed != true {
			t.Errorf("shift_letter_entry was %v, %v", removed, ok)
		}
		delete(localModes, "shift_letter_entry")
		localModes["date_time"] = false
	})
	loaded := portLoad(t, store).Preferences.LocalModes
	if !loaded.ShiftLetterEntry || loaded.DateTime || !loaded.Unicode {
		t.Errorf("sparse reads %+v", loaded)
	}

	// Turning the master switch off changes only itself; the mode switches stay.
	value := portObject(t, DefaultPreferences())
	portSection(t, value, "local_modes")["shift_letter_entry"] = false
	saved := portSave(t, store, 0, portMust[Preferences](t, value))
	snapshot := portLoad(t, store)
	portExpectEqual(t, snapshot, saved, "load")
	want := DefaultLocalModePreferences()
	want.ShiftLetterEntry = false
	portExpectEqual(t, snapshot.Preferences.LocalModes, want, "modes")
}

func TestPortASymbolModeWrittenOnlyWhenOff(t *testing.T) {
	// rust: preferences/tests.rs::symbol_mode_defaults_on_and_is_written_only_when_off
	// As the Windows release's factory config: a missing key reads on, and the document does not write it.
	if !DefaultLocalModePreferences().Symbol {
		t.Error("defaults on")
	}
	if portHas(portObject(t, DefaultPreferences()), "local_modes", "symbol") {
		t.Error("on is written")
	}

	// A document older than the symbol mode has no key and reads on; the other mode switches stay as written.
	store := portStore(t)
	portALegacyWithout(t, store, "", func(preferences map[string]any) {
		localModes := portSection(t, preferences, "local_modes")
		if removed, ok := localModes["symbol"]; ok {
			t.Errorf("symbol was %v", removed)
		}
		localModes["emoji"] = false
	})
	loaded := portLoad(t, store).Preferences.LocalModes
	if !loaded.Symbol || loaded.Emoji || !loaded.Unicode {
		t.Errorf("sparse reads %+v", loaded)
	}

	// Off is written as false and reads back off.
	value := portObject(t, DefaultPreferences())
	portSection(t, value, "local_modes")["symbol"] = false
	portSave(t, store, 0, portMust[Preferences](t, value))
	if portLoad(t, store).Preferences.LocalModes.Symbol {
		t.Error("off is kept")
	}
	if got := portAt(portDisk(t, store), "preferences", "local_modes", "symbol"); got != false {
		t.Errorf("on disk %v", got)
	}
}

func TestPortAChaiziUnsetUntilFlipped(t *testing.T) {
	// rust: preferences/tests.rs::chaizi_is_unset_until_the_user_flips_it
	// The default is unset: host-api reads a missing key by the host form (on for touch, off for desktops), and the document does not write it, so older versions read it as before.
	if DefaultLocalModePreferences().Chaizi != nil {
		t.Error("defaults unset")
	}
	if portHas(portObject(t, DefaultPreferences()), "local_modes", "chaizi") {
		t.Error("unset is written")
	}

	store := portStore(t)
	portWrite(t, store.Path(), portMarshal(t, portObject(t, DefaultPreferencesSnapshot())))
	if got := portLoad(t, store).Preferences.LocalModes.Chaizi; got != nil {
		t.Errorf("reads %v", *got)
	}

	// Once the user flips it, the explicit boolean is saved and read back as it is.
	for revision, flag := range []bool{false, true} {
		value := portObject(t, DefaultPreferences())
		portSection(t, value, "local_modes")["chaizi"] = flag
		saved := portSave(t, store, uint64(revision), portMust[Preferences](t, value))
		loaded := portLoad(t, store)
		portExpectEqual(t, loaded, saved, "load")
		if got := loaded.Preferences.LocalModes.Chaizi; got == nil || *got != flag {
			t.Errorf("%v reads %v", flag, got)
		}
		if got := portAt(portDisk(t, store), "preferences", "local_modes", "chaizi"); got != flag {
			t.Errorf("%v on disk %v", flag, got)
		}
	}
}

func TestPortAHelpcodeEnabledByFamily(t *testing.T) {
	// rust: preferences/tests.rs::helpcode_enabled_defaults_by_family
	// Quanpin helpcode defaults on and shuangpin off; an existing section without the switch still reads on, and a written value takes effect as it is.
	if !DefaultHelpcodePreferences().Enabled {
		t.Error("HelpcodePreferences::default is on")
	}
	preferences := DefaultPreferences()
	if !preferences.QuanpinHelpcode.Enabled || preferences.ShuangpinHelpcode.Enabled {
		t.Error("quanpin on, shuangpin off")
	}
	value := portObject(t, preferences)
	delete(value, "shuangpin_helpcode")
	if portMust[Preferences](t, value).ShuangpinHelpcode.Enabled {
		t.Error("a missing shuangpin section reads off")
	}
	for _, section := range []HelpcodePreferences{DefaultShuangpinHelpcode(), DefaultQuanpinHelpcode()} {
		value := portObject(t, section)
		delete(value, "enabled")
		if !portMust[HelpcodePreferences](t, value).Enabled {
			t.Errorf("a section without enabled reads on: %v", value)
		}
	}
	for _, flag := range []bool{true, false} {
		helpcode := portMust[HelpcodePreferences](t, map[string]any{"enabled": flag, "schema": "lantian"})
		if helpcode.Enabled != flag {
			t.Errorf("%v reads %v", flag, helpcode.Enabled)
		}
	}
}

func TestPortACandidateWindowFitContent(t *testing.T) {
	// rust: preferences/tests.rs::candidate_window_fit_content_defaults_off
	// The Windows appearance.candidate_window_fit_content ships off: a missing key reads off, it is written only while on, and a written on is not overridden.
	preferences := DefaultPreferences()
	if preferences.CandidateWindowFitContent {
		t.Error("defaults off")
	}
	written := portObject(t, preferences)
	if portHas(written, "candidate_window_fit_content") {
		t.Error("off is written")
	}
	value := portCloneObject(written)
	value["candidate_window_fit_content"] = true
	if !portMust[Preferences](t, value).CandidateWindowFitContent {
		t.Error("a written on is read")
	}
}

func TestPortAPluginPreferencesDefaults(t *testing.T) {
	// rust: preferences/tests.rs::plugin_preferences_are_off_by_default_and_absent_from_older_documents
	defaults := DefaultPluginPreferences()
	if defaults.KeySound.Enabled || defaults.KeySound.Mode != KeySoundModeKeys || defaults.KeySound.Pack != DefaultSoundPack || defaults.Melody.Pack != DefaultMelodyPack {
		t.Errorf("key sound and melody defaults %+v %+v", defaults.KeySound, defaults.Melody)
	}
	if defaults.CommitSound.Enabled || defaults.Music.Enabled || defaults.Achievements.Enabled {
		t.Error("commit sound, music and achievements default off")
	}
	if defaults.Music.Pack != "" || len(defaults.CommandTables) != 0 || defaults.EffectStyle != EffectStyleOff || defaults.EffectIntensity != 50 || defaults.EffectPack != "" || len(defaults.PhraseTables) != 0 || defaults.HelpcodePackQuanpin != "" || defaults.HelpcodePackShuangpin != "" || defaults.ComboCounter || defaults.ComboTierSound {
		t.Errorf("defaults %+v", defaults)
	}

	// Untouched, the section is not written, so a build from before plugins reads the document; a document from before plugins loads with them off and is not rewritten.
	serialized := portObject(t, DefaultPreferences())
	if portHas(serialized, "plugins") {
		t.Error("the default section is written")
	}
	store := portStore(t)
	legacy := portWriteLegacy(t, store)
	portExpectEqual(t, portLoad(t, store).Preferences.Plugins, defaults, "legacy")
	if !bytes.Equal(portRead(t, store.Path()), legacy) {
		t.Error("loading rewrote the legacy document")
	}

	// A partial section fills the rest from the defaults.
	value := portCloneObject(serialized)
	value["plugins"] = map[string]any{"key_sound": map[string]any{"enabled": true}}
	partial := portMust[Preferences](t, value)
	if !partial.Plugins.KeySound.Enabled || partial.Plugins.KeySound.Volume != defaults.KeySound.Volume || partial.Plugins.Melody != defaults.Melody || partial.Plugins.EffectStyle != defaults.EffectStyle || partial.Plugins.EffectIntensity != 50 {
		t.Errorf("partial %+v", partial.Plugins)
	}

	// Every part round-trips through the store.
	chosen := DefaultPreferences()
	chosen.Plugins = PluginPreferences{
		KeySound:              KeySoundPreferences{Enabled: true, Mode: KeySoundModeMelody, Pack: "typewriter", Volume: 100},
		CommitSound:           CommitSoundPreferences{Enabled: true},
		Melody:                MelodyPreferences{Pack: "scale"},
		Music:                 MusicPreferences{Enabled: true, Pack: "rain", Volume: 0},
		Achievements:          AchievementPreferences{Enabled: true},
		CommandTables:         []string{"sig", "work.notes"},
		EffectStyle:           EffectStylePowerMode,
		EffectIntensity:       100,
		EffectPack:            "neon",
		ComboCounter:          true,
		ComboTierSound:        true,
		PhraseTables:          []string{"office", "names"},
		PluginOrder:           []string{"command_table/sig", "phrase_table/office"},
		HelpcodePackQuanpin:   "radicals",
		HelpcodePackShuangpin: "strokes",
	}
	saved := portSave(t, store, 0, chosen)
	portExpectEqual(t, saved.Preferences.Plugins, chosen.Plugins, "saved")
	portExpectEqual(t, portLoad(t, store).Preferences.Plugins, chosen.Plugins, "loaded")
	written := portDisk(t, store)
	if got := portAt(written, "preferences", "plugins", "key_sound", "mode"); got != "melody" {
		t.Errorf("mode %v", got)
	}
	plugins := portSection(t, written, "preferences", "plugins")
	if plugins["effect_style"] != "power_mode" || !portSameJSON(t, plugins["effect_intensity"], 100) || plugins["effect_pack"] != "neon" {
		t.Errorf("effect %v %v %v", plugins["effect_style"], plugins["effect_intensity"], plugins["effect_pack"])
	}
	// No pack selected: the key is left out, so a build from before effect packs reads the section.
	unselected := chosen
	unselected.Plugins.EffectPack = ""
	if portHas(portObject(t, unselected), "plugins", "effect_pack") {
		t.Error("an empty effect pack is written")
	}
	if !portSameJSON(t, plugins["phrase_tables"], []string{"office", "names"}) || plugins["helpcode_pack_quanpin"] != "radicals" || plugins["helpcode_pack_shuangpin"] != "strokes" {
		t.Errorf("phrase tables and helpcode packs %v %v %v", plugins["phrase_tables"], plugins["helpcode_pack_quanpin"], plugins["helpcode_pack_shuangpin"])
	}
	if !portSameJSON(t, plugins["plugin_order"], []string{"command_table/sig", "phrase_table/office"}) {
		t.Errorf("plugin_order %v", plugins["plugin_order"])
	}
	// Without phrase tables and helpcode packs the three keys are left out, so older versions without them still read the section.
	unselected = chosen
	unselected.Plugins.PhraseTables = nil
	unselected.Plugins.HelpcodePackQuanpin = ""
	unselected.Plugins.HelpcodePackShuangpin = ""
	unselectedValue := portObject(t, unselected)
	for _, key := range []string{"phrase_tables", "helpcode_pack_quanpin", "helpcode_pack_shuangpin"} {
		if portHas(unselectedValue, "plugins", key) {
			t.Errorf("%s is written", key)
		}
	}
	if plugins["combo_counter"] != true || plugins["combo_tier_sound"] != true {
		t.Errorf("combo %v %v", plugins["combo_counter"], plugins["combo_tier_sound"])
	}
	// Restoring defaults turns them all off again.
	portExpectEqual(t, chosen.RestoredToDefaults().Plugins, defaults, "restored")

	// Closed to anything else, at every level.
	for _, c := range []struct{ section, key string }{{"", "scripts"}, {"key_sound", "command"}, {"music", "url"}} {
		value := portCloneObject(serialized)
		section := map[string]any{}
		value["plugins"] = section
		expected := []string{"plugins"}
		if c.section == "" {
			section[c.key] = true
		} else {
			section[c.section] = map[string]any{c.key: true}
			expected = append(expected, c.section)
		}
		expected = append(expected, c.key)
		if got := portUnknownPaths(t, value); !slices.EqualFunc(got, [][]string{expected}, slices.Equal) {
			t.Errorf("%s: unknown paths %v", c.key, got)
		}
	}
	value = portCloneObject(serialized)
	value["plugins"] = map[string]any{"key_sound": map[string]any{"mode": "random"}}
	if _, err := portFrom[Preferences](value); err == nil {
		t.Error("an unknown key sound mode reads")
	}
	value = portCloneObject(serialized)
	value["plugins"] = map[string]any{"effect_style": "rainbow"}
	if _, err := portFrom[Preferences](value); err == nil {
		t.Error("an unknown effect style reads")
	}
}
