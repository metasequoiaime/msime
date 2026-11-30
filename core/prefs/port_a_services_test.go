package prefs

import (
	"testing"

	"msime/core/edition"
)

// Ports of crates/client-core/src/preferences/tests.rs:2774-3386: the update channel, the switches whose missing value differs from a new profile's, the voice and translation defaults, wubi switches, diagnostic logging and fuzzy pinyin.

func TestPortAUpdateChannel(t *testing.T) {
	// rust: preferences/tests.rs::update_channel_defaults_to_stable_and_reads_unknown_values_as_stable
	defaults := DefaultPreferences()
	if defaults.UpdateChannel != UpdateChannelStable {
		t.Errorf("default %v", defaults.UpdateChannel)
	}
	// The default is not written, so older versions read the same document as before.
	serialized := portObject(t, defaults)
	if portHas(serialized, "update_channel") {
		t.Error("stable is written")
	}
	if got := portMust[Preferences](t, serialized).UpdateChannel; got != UpdateChannelStable {
		t.Errorf("missing reads %v", got)
	}
	for _, c := range []struct {
		value string
		want  UpdateChannel
	}{
		{"beta", UpdateChannelBeta},
		{"nightly", UpdateChannelNightly},
		{"stable", UpdateChannelStable},
		// A channel a later version adds or a hand-edited value reads as stable and the rest of the preferences still read.
		{"canary", UpdateChannelStable},
		{"Beta", UpdateChannelStable},
		{"", UpdateChannelStable},
	} {
		document := portCloneObject(serialized)
		document["update_channel"] = c.value
		if got := portMust[Preferences](t, document).UpdateChannel; got != c.want {
			t.Errorf("%q reads %v", c.value, got)
		}
	}
	malformed := portCloneObject(serialized)
	malformed["update_channel"] = 1
	if _, err := portFrom[Preferences](malformed); err == nil {
		t.Error("a number reads")
	}

	nightly := DefaultPreferences()
	nightly.UpdateChannel = UpdateChannelNightly
	if got := portObject(t, nightly)["update_channel"]; got != "nightly" {
		t.Errorf("written %v", got)
	}
	portKind(t, nightly.Validate(), 0, "nightly")
	store := portStore(t)
	portSave(t, store, 0, nightly)
	if got := portLoad(t, store).Preferences.UpdateChannel; got != UpdateChannelNightly {
		t.Errorf("loaded %v", got)
	}
	// Restoring the defaults goes back to stable.
	if got := portLoad(t, store).Preferences.RestoredToDefaults().UpdateChannel; got != UpdateChannelStable {
		t.Errorf("restored %v", got)
	}

	if got, ok := ParseUpdateChannel("beta"); !ok || got != UpdateChannelBeta {
		t.Errorf("parse beta %v %v", got, ok)
	}
	if _, ok := ParseUpdateChannel("canary"); ok {
		t.Error("canary parses")
	}
	for _, channel := range []UpdateChannel{UpdateChannelStable, UpdateChannelBeta, UpdateChannelNightly} {
		if got, ok := ParseUpdateChannel(channel.String()); !ok || got != channel {
			t.Errorf("parse %v: %v %v", channel, got, ok)
		}
	}
}

// portAEnabledByDefaultOnUpgrade ports the tests of a switch a new profile starts off but a document without it (an upgrade) reads on: the default and restored defaults are off, a missing member reads on, and a chosen on is stored.
func portAEnabledByDefaultOnUpgrade(t *testing.T, key string, field func(*Preferences) *bool) {
	t.Helper()
	defaults := DefaultPreferences()
	restored := defaults.RestoredToDefaults()
	if *field(&defaults) || *field(&restored) {
		t.Errorf("%s starts off", key)
	}
	serialized := portObject(t, defaults)
	delete(serialized, key)
	read := portMust[Preferences](t, serialized)
	if !*field(&read) {
		t.Errorf("a document without %s reads it on", key)
	}
	store := portStore(t)
	chosen := DefaultPreferences()
	*field(&chosen) = true
	portSave(t, store, 0, chosen)
	loaded := portLoad(t, store).Preferences
	if !*field(&loaded) {
		t.Errorf("a chosen %s is stored", key)
	}
}

func TestPortAAppLogoStartsHidden(t *testing.T) {
	// rust: preferences/tests.rs::app_logo_starts_hidden_but_an_upgraded_document_keeps_it
	// An old document without the member reads as shown, as before, so an upgrade does not hide the logo for the user.
	portAEnabledByDefaultOnUpgrade(t, "show_app_logo", func(p *Preferences) *bool { return &p.ShowAppLogo })
}

func TestPortAShuangpinKeymapHint(t *testing.T) {
	// rust: preferences/tests.rs::shuangpin_keymap_hint_stays_out_of_the_document_until_chosen
	defaults := DefaultPreferences()
	if defaults.ShuangpinKeymapHint != nil {
		t.Errorf("default %v", *defaults.ShuangpinKeymapHint)
	}
	// Left out until chosen, so macOS can tell never chosen (it still reads the old choice in its local defaults) from chosen off.
	serialized := portObject(t, defaults)
	if portHas(serialized, "shuangpin_keymap_hint") {
		t.Error("an unchosen hint is written")
	}
	if got := portMust[Preferences](t, serialized).ShuangpinKeymapHint; got != nil {
		t.Errorf("missing reads %v", *got)
	}

	store := portStore(t)
	chosen := DefaultPreferences()
	chosen.ShuangpinKeymapHint = portPointer(false)
	portSave(t, store, 0, chosen)
	// Off is a choice too and is stored, so macOS does not fall back to the old on.
	if got := portLoad(t, store).Preferences.ShuangpinKeymapHint; got == nil || *got {
		t.Errorf("loaded %v", got)
	}
	if got := portObject(t, portLoad(t, store).Preferences)["shuangpin_keymap_hint"]; got != false {
		t.Errorf("written %v", got)
	}
}

func TestPortAShuangpinPreeditSeparated(t *testing.T) {
	// rust: preferences/tests.rs::shuangpin_preedit_separated_is_a_separate_key_left_out_until_chosen
	// #10717: the separated shuangpin preedit is a key of its own beside shuangpin_preedit_uses_raw; the old boolean key is unchanged.
	defaults := DefaultPreferences()
	if !defaults.ShuangpinPreeditUsesRaw || defaults.ShuangpinPreeditSeparated {
		t.Error("uses_raw on, separated off")
	}
	serialized := portObject(t, defaults)
	if portHas(serialized, "shuangpin_preedit_separated") || serialized["shuangpin_preedit_uses_raw"] != true {
		t.Errorf("serialized %v %v", serialized["shuangpin_preedit_separated"], serialized["shuangpin_preedit_uses_raw"])
	}

	store := portStore(t)
	separated := DefaultPreferences()
	separated.ShuangpinPreeditSeparated = true
	portSave(t, store, 0, separated)
	loaded := portLoad(t, store).Preferences
	if !loaded.ShuangpinPreeditUsesRaw || !loaded.ShuangpinPreeditSeparated {
		t.Error("both are kept")
	}
	document := portDisk(t, store)
	// The old key stays a boolean: a version without the new key reads keep the raw keys.
	if portAt(document, "preferences", "shuangpin_preedit_uses_raw") != true || portAt(document, "preferences", "shuangpin_preedit_separated") != true {
		t.Errorf("on disk %v %v", portAt(document, "preferences", "shuangpin_preedit_uses_raw"), portAt(document, "preferences", "shuangpin_preedit_separated"))
	}
}

func TestPortACloudCandidatesStartOff(t *testing.T) {
	// rust: preferences/tests.rs::cloud_candidates_start_off_but_an_upgraded_document_keeps_them
	// An old document without the member reads on, as the behaviour was, so an upgrade does not change it for the user.
	portAEnabledByDefaultOnUpgrade(t, "cloud_candidates", func(p *Preferences) *bool { return &p.CloudCandidates })
}

func TestPortACandidateTranslationsStartOffPerEdition(t *testing.T) {
	// rust: preferences/tests.rs::candidate_translations_start_off_in_each_edition_and_the_first_document
	for _, e := range edition.All() {
		store := NewPreferencesStoreForEdition(t.TempDir(), e)
		initial := portLoad(t, store)
		if initial.Preferences.CandidateTranslations {
			t.Errorf("%s: candidate translations start on", e.ID)
		}
		first, err := store.WriteFirstDocument()
		if err != nil {
			t.Fatalf("%s: %v", e.ID, err)
		}
		if first.Preferences.CandidateTranslations {
			t.Errorf("%s: the first document has them on", e.ID)
		}
		portExpectEqual(t, portLoad(t, store), first, e.ID)
		enabled := first.Preferences
		enabled.CandidateTranslations = true
		if enabled.RestoredToDefaultsFor(e).CandidateTranslations {
			t.Errorf("%s: restoring the defaults keeps them on", e.ID)
		}
	}
}

func TestPortACandidateTranslationsKeepChoices(t *testing.T) {
	// rust: preferences/tests.rs::candidate_translations_keep_legacy_and_explicit_choices
	legacy := portObject(t, DefaultPreferencesSnapshot())
	delete(portSection(t, legacy, "preferences"), "candidate_translations")
	store := portStore(t)
	portWrite(t, store.Path(), portMarshal(t, legacy))
	current := portLoad(t, store)
	if !current.Preferences.CandidateTranslations {
		t.Error("a legacy document reads them on")
	}
	for _, enabled := range []bool{false, true} {
		chosen := current.Preferences
		chosen.CandidateTranslations = enabled
		current = portSave(t, store, current.Revision, chosen)
		portExpectEqual(t, portLoad(t, store), current, "load")
		if current.Preferences.CandidateTranslations != enabled {
			t.Errorf("saved %v, want %v", current.Preferences.CandidateTranslations, enabled)
		}
	}
}

func TestPortAVoiceProviderDefaultsToLocal(t *testing.T) {
	// rust: preferences/tests.rs::voice_provider_defaults_to_the_offline_local_model
	// The factory recognizer is the local model: audio stays on the device and no API key is needed. The factory document itself validates.
	defaults := DefaultPreferences()
	if defaults.VoiceInput.ASRProvider != "local" {
		t.Errorf("default provider %q", defaults.VoiceInput.ASRProvider)
	}
	if err := defaults.Validate(); err != nil {
		t.Fatalf("factory preferences validate: %v", err)
	}
	// Only the factory value changed: doubao written by an older version is kept, not migrated.
	document := portObject(t, defaults)
	portSection(t, document, "voice_input")["asr_provider"] = "doubao"
	legacy := portMust[Preferences](t, document)
	if legacy.VoiceInput.ASRProvider != "doubao" {
		t.Errorf("legacy provider %q", legacy.VoiceInput.ASRProvider)
	}
	if err := legacy.Validate(); err != nil {
		t.Errorf("a stored doubao choice validates: %v", err)
	}
}

func TestPortAVoiceLanguageDefault(t *testing.T) {
	// rust: preferences/tests.rs::voice_language_default_uses_the_bcp47_region_form
	// The shared settings page and the macOS native fallback window both write zh-CN; the shared default used to be zh-cn, so one document could carry both spellings.
	defaults := DefaultPreferences()
	if defaults.VoiceInput.Language != "zh-CN" {
		t.Errorf("default %q", defaults.VoiceInput.Language)
	}
	serialized := portObject(t, defaults)
	if got := portAt(serialized, "voice_input", "language"); got != "zh-CN" {
		t.Errorf("written %v", got)
	}
	if got := portMust[Preferences](t, serialized).VoiceInput.Language; got != "zh-CN" {
		t.Errorf("read %q", got)
	}
	// Only the factory value changed: a short form the user or an older version wrote is kept as it is.
	legacy := portObject(t, defaults)
	portSection(t, legacy, "voice_input")["language"] = "zh-cn"
	if got := portMust[Preferences](t, legacy).VoiceInput.Language; got != "zh-cn" {
		t.Errorf("legacy reads %q", got)
	}
}

func TestPortATranslationAccountIsExplicit(t *testing.T) {
	// rust: preferences/tests.rs::translation_account_is_an_explicit_choice_on_every_platform
	defaults := DefaultPreferences()
	if defaults.TranslationAccount || defaults.RestoredToDefaults().TranslationAccount {
		t.Error("the account starts off")
	}
	// A stored document that never chose the account keeps it off.
	unchosen := DefaultPreferences()
	unchosen.TranslationAccount = false
	serialized := portObject(t, unchosen)
	if serialized["translation_account"] != false {
		t.Errorf("written %v", serialized["translation_account"])
	}
	delete(serialized, "translation_account")
	if portMust[Preferences](t, serialized).TranslationAccount {
		t.Error("missing reads off")
	}
	malformed := portCloneObject(serialized)
	malformed["translation_account"] = "yes"
	if _, err := portFrom[Preferences](malformed); err == nil {
		t.Error("a string reads")
	}

	store := portStore(t)
	chosen := unchosen
	chosen.TranslationAccount = true
	portKind(t, chosen.Validate(), 0, "chosen")
	if got := portObject(t, chosen)["translation_account"]; got != true {
		t.Errorf("written %v", got)
	}
	saved := portSave(t, store, 0, chosen)
	if !saved.Preferences.TranslationAccount || !portLoad(t, store).Preferences.TranslationAccount {
		t.Error("the choice is stored")
	}
}

func TestPortASecondaryTranslationLanguage(t *testing.T) {
	// rust: preferences/tests.rs::secondary_candidate_translation_language_is_optional_and_round_trips
	defaults := DefaultPreferences()
	if portHas(portObject(t, defaults), "translation_secondary_language") {
		t.Error("no secondary language is written")
	}
	enabled := DefaultPreferences()
	enabled.TranslationSecondaryLanguage = portPointer(TranslationTargetJa)
	if got := portRoundTrip(t, enabled).TranslationSecondaryLanguage; got == nil || *got != TranslationTargetJa {
		t.Errorf("round trip %v", got)
	}
	legacyValue := portObject(t, enabled)
	delete(legacyValue, "translation_secondary_language")
	if got := portMust[Preferences](t, legacyValue).TranslationSecondaryLanguage; got != nil {
		t.Errorf("missing reads %v", *got)
	}
}

// portASwitchRoundTrip ports the wubi switch tests: the default, a missing member reading as the default when legacy is set, and the opposite value round-tripping.
func portASwitchRoundTrip(t *testing.T, key string, want bool, legacy bool, field func(*Preferences) *bool) {
	t.Helper()
	defaults := DefaultPreferences()
	if *field(&defaults) != want {
		t.Errorf("%s defaults %v", key, want)
	}
	if legacy {
		document := portObject(t, defaults)
		delete(document, key)
		read := portMust[Preferences](t, document)
		if *field(&read) != want {
			t.Errorf("a missing %s reads %v", key, want)
		}
	}
	flipped := DefaultPreferences()
	*field(&flipped) = !want
	back := portRoundTrip(t, flipped)
	if *field(&back) != !want {
		t.Errorf("%s = %v round-trips", key, !want)
	}
}

func TestPortAWubiCodeHint(t *testing.T) {
	// rust: preferences/tests.rs::wubi_code_hint_defaults_on_and_roundtrips
	portASwitchRoundTrip(t, "wubi_code_hint", true, false, func(p *Preferences) *bool { return &p.WubiCodeHint })
}

func TestPortAWubiAutoCommitUnique(t *testing.T) {
	// rust: preferences/tests.rs::wubi_auto_commit_unique_defaults_on_and_roundtrips
	// A document without the key was written before it existed and still reads on: that was the only possible behaviour then.
	portASwitchRoundTrip(t, "wubi_auto_commit_unique", true, true, func(p *Preferences) *bool { return &p.WubiAutoCommitUnique })
}

func TestPortAWubiZWildcard(t *testing.T) {
	// rust: preferences/tests.rs::wubi_z_wildcard_defaults_off_and_roundtrips
	// The source's factory wubi_z_mode = "off": the new key's default agrees.
	portASwitchRoundTrip(t, "wubi_z_wildcard", false, true, func(p *Preferences) *bool { return &p.WubiZWildcard })
}

func TestPortAWubiFifthCodeTopCommit(t *testing.T) {
	// rust: preferences/tests.rs::wubi_fifth_code_top_commit_defaults_on_and_roundtrips
	// The source's factory wubi_fifth_code_top_commit = true, also the only possible behaviour before the switch.
	portASwitchRoundTrip(t, "wubi_fifth_code_top_commit", true, true, func(p *Preferences) *bool { return &p.WubiFifthCodeTopCommit })
}

func TestPortAWubiMixedPinyin(t *testing.T) {
	// rust: preferences/tests.rs::wubi_mixed_pinyin_defaults_off_and_roundtrips
	portASwitchRoundTrip(t, "wubi_mixed_pinyin", false, true, func(p *Preferences) *bool { return &p.WubiMixedPinyin })
}

func TestPortADiagnosticLogging(t *testing.T) {
	// rust: preferences/tests.rs::diagnostic_logging_defaults_off_and_survives_a_round_trip
	defaults := DefaultPreferences()
	if defaults.DiagnosticLog.Server || defaults.DiagnosticLog.TSF {
		t.Error("logging defaults off")
	}
	// A configuration written before the field existed keeps logging off rather than starting to write a file the user never asked for.
	document := portObject(t, defaults)
	delete(document, "diagnostic_log")
	portExpectEqual(t, portMust[Preferences](t, document).DiagnosticLog, DiagnosticLogPreferences{}, "legacy")

	// The two hosts are separate processes and are enabled separately.
	preferences := DefaultPreferences()
	preferences.DiagnosticLog = DiagnosticLogPreferences{Server: true}
	restored := portRoundTrip(t, preferences)
	if !restored.DiagnosticLog.Server || restored.DiagnosticLog.TSF {
		t.Errorf("round trip %+v", restored.DiagnosticLog)
	}

	store := portStore(t)
	saved := portSave(t, store, 0, preferences)
	if !saved.Preferences.DiagnosticLog.Server {
		t.Error("saved server logging")
	}
	portExpectEqual(t, portLoad(t, store).Preferences.DiagnosticLog, saved.Preferences.DiagnosticLog, "load")
}

func TestPortACommandLineCandidatesStayOff(t *testing.T) {
	// rust: preferences/tests.rs::command_line_candidates_stay_off_until_the_user_turns_them_on
	// New installs and documents written before the switch keep it off: command line lookups hand out the user's dictionary and must not turn on with an upgrade.
	if DefaultPreferences().DiagnosticLog.CommandLineCandidates {
		t.Error("defaults off")
	}
	document := portObject(t, DefaultPreferences())
	document["diagnostic_log"] = map[string]any{"server": true, "tsf": false}
	legacy := portMust[Preferences](t, document)
	if !legacy.DiagnosticLog.Server || legacy.DiagnosticLog.CommandLineCandidates {
		t.Errorf("legacy %+v", legacy.DiagnosticLog)
	}

	store := portStore(t)
	preferences := DefaultPreferences()
	preferences.DiagnosticLog.CommandLineCandidates = true
	portSave(t, store, 0, preferences)
	loaded := portLoad(t, store).Preferences
	if !loaded.DiagnosticLog.CommandLineCandidates || loaded.DiagnosticLog.Server || loaded.DiagnosticLog.TSF {
		t.Errorf("loaded %+v", loaded.DiagnosticLog)
	}
}

func TestPortAFuzzyPinyinKeepsDisabledRules(t *testing.T) {
	// rust: preferences/tests.rs::fuzzy_pinyin_preserves_disabled_rules_and_reads_past_unknown_ids
	store := portStore(t)
	rules := FuzzyPinyinRulesOf(FuzzyZZh, FuzzyFH)
	fuzzyPinyin := FuzzyPinyinPreferences{Enabled: false, Rules: rules, Seeded: false}
	if fuzzyPinyin.ActiveRules() != 0 {
		t.Errorf("active while disabled: %b", fuzzyPinyin.ActiveRules())
	}
	configured := DefaultPreferences()
	configured.FuzzyPinyin = fuzzyPinyin
	disabled := portSave(t, store, 0, configured)
	if disabled.Preferences.FuzzyPinyin.Rules != FuzzyPinyinRulesOf(FuzzyZZh, FuzzyFH) {
		t.Errorf("saved rules %v", disabled.Preferences.FuzzyPinyin.Rules.Rules())
	}
	enabled := disabled.Preferences
	enabled.FuzzyPinyin.Enabled = true
	if got := enabled.FuzzyPinyin.ActiveRules(); got != (1<<0)|(1<<4) {
		t.Errorf("active %b", got)
	}
	enabledSnapshot := portSave(t, store, disabled.Revision, enabled)
	portExpectEqual(t, portLoad(t, store), enabledSnapshot, "load")

	invalid := portObject(t, enabledSnapshot.Preferences)
	// Rules a newer version added are dropped on reading (the store puts them back when saving, see newer_list_values_survive_a_save); a value that is not a string is still rejected.
	portSection(t, invalid, "fuzzy_pinyin")["rules"] = []any{"z-zh", "unsupported"}
	if got := portMust[Preferences](t, invalid).FuzzyPinyin.Rules; got != FuzzyPinyinRulesOf(FuzzyZZh) {
		t.Errorf("read %v", got.Rules())
	}
	portSection(t, invalid, "fuzzy_pinyin")["rules"] = []any{"z-zh", 3}
	if _, err := portFrom[Preferences](invalid); err == nil {
		t.Error("a number rule reads")
	}
}

func TestPortAFuzzyPinyinSeedsOnce(t *testing.T) {
	// rust: preferences/tests.rs::fuzzy_pinyin_first_enable_seeds_once_and_preserves_pruned_rules
	store := portStore(t)
	disabled := portSave(t, store, 0, DefaultPreferences())

	first := disabled.Preferences
	first.FuzzyPinyin.Enabled = true
	firstSnapshot := portSave(t, store, disabled.Revision, first)
	if !firstSnapshot.Preferences.FuzzyPinyin.Seeded || len(firstSnapshot.Preferences.FuzzyPinyin.Rules.Rules()) != 11 {
		t.Errorf("first enable %+v", firstSnapshot.Preferences.FuzzyPinyin)
	}

	pruned := firstSnapshot.Preferences
	pruned.FuzzyPinyin.Rules = FuzzyPinyinRulesOf(FuzzyZZh)
	prunedSnapshot := portSave(t, store, firstSnapshot.Revision, pruned)
	off := prunedSnapshot.Preferences
	off.FuzzyPinyin.Enabled = false
	offSnapshot := portSave(t, store, prunedSnapshot.Revision, off)
	again := offSnapshot.Preferences
	again.FuzzyPinyin.Enabled = true
	restored := portSave(t, store, offSnapshot.Revision, again)
	if restored.Preferences.FuzzyPinyin.Rules != FuzzyPinyinRulesOf(FuzzyZZh) {
		t.Errorf("re-enabled rules %v", restored.Preferences.FuzzyPinyin.Rules.Rules())
	}

	empty := restored.Preferences
	empty.FuzzyPinyin.Enabled = false
	empty.FuzzyPinyin.Rules = 0
	emptySnapshot := portSave(t, store, restored.Revision, empty)
	emptyEnabled := emptySnapshot.Preferences
	emptyEnabled.FuzzyPinyin.Enabled = true
	emptyEnabledSnapshot := portSave(t, store, emptySnapshot.Revision, emptyEnabled)
	if got := emptyEnabledSnapshot.Preferences.FuzzyPinyin.Rules; got != 0 {
		t.Errorf("an intentionally empty selection stays empty: %v", got.Rules())
	}
}
