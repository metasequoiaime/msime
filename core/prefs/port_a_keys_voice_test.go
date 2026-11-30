package prefs

import (
	"slices"
	"strings"
	"testing"
)

// Ports of crates/client-core/src/preferences/tests.rs:1375-2420: the language switches and toggle hotkeys, the voice and AI sections, and the candidate translation and badge switches.

func TestPortACtrlSpaceDefaultsOn(t *testing.T) {
	// rust: preferences/tests.rs::ctrl_space_defaults_on_and_persists_an_explicit_disable
	store := portStore(t)
	snapshot := portLoad(t, store)
	value := portObject(t, snapshot.Preferences)
	if got := portAt(value, "keybindings", "switch_language_ctrl_space"); got != true {
		t.Errorf("default %v", got)
	}
	delete(portSection(t, value, "keybindings"), "switch_language_ctrl_space")
	legacy := portMust[Preferences](t, portClone(value))
	if got := portAt(portObject(t, legacy), "keybindings", "switch_language_ctrl_space"); got != true {
		t.Errorf("missing reads %v", got)
	}
	portSection(t, value, "keybindings")["switch_language_ctrl_space"] = false
	disabled := portMust[Preferences](t, value)
	portSave(t, store, snapshot.Revision, disabled)
	if got := portAt(portObject(t, portLoad(t, store).Preferences), "keybindings", "switch_language_ctrl_space"); got != false {
		t.Errorf("after the save %v", got)
	}
}

// portAKeybindingOptIn ports the three opt-in keybinding tests: the switch defaults off, a document without it reads off, and turning it on changes no other keybinding.
func portAKeybindingOptIn(t *testing.T, key string, on func(*KeybindingPreferences) *bool) {
	t.Helper()
	store := portStore(t)
	snapshot := portLoad(t, store)
	if *on(&snapshot.Preferences.Keybindings) {
		t.Errorf("%s defaults off", key)
	}
	// A document older than the switch has no key and reads off.
	value := portObject(t, snapshot.Preferences)
	keybindings := portSection(t, value, "keybindings")
	if removed, ok := keybindings[key]; !ok || removed != false {
		t.Errorf("%s was %v, %v", key, removed, ok)
	}
	delete(keybindings, key)
	legacy := portMust[Preferences](t, portClone(value))
	if *on(&legacy.Keybindings) {
		t.Errorf("a missing %s reads off", key)
	}
	// Turning it on leaves the other keybindings alone.
	keybindings[key] = true
	enabled := portMust[Preferences](t, value)
	portSave(t, store, snapshot.Revision, enabled)
	want := DefaultKeybindingPreferences()
	*on(&want) = true
	portExpectEqual(t, portLoad(t, store).Preferences.Keybindings, want, key)
}

func TestPortACapsLockLanguageSwitch(t *testing.T) {
	// rust: preferences/tests.rs::caps_lock_language_switch_defaults_off_and_persists_an_explicit_enable
	portAKeybindingOptIn(t, "switch_language_caps_lock", func(k *KeybindingPreferences) *bool { return &k.SwitchLanguageCapsLock })
}

func TestPortAJapaneseToggle(t *testing.T) {
	// rust: preferences/tests.rs::japanese_toggle_defaults_off_and_persists_an_explicit_enable
	portAKeybindingOptIn(t, "toggle_japanese_ctrl_shift_j", func(k *KeybindingPreferences) *bool { return &k.ToggleJapaneseCtrlShiftJ })
}

func TestPortATrilingualCycle(t *testing.T) {
	// rust: preferences/tests.rs::trilingual_cycle_defaults_off_and_persists_an_explicit_enable
	// The default follows the old Windows release's factory value; cycling is a separate switch from the language switch chords themselves.
	portAKeybindingOptIn(t, "trilingual_cycle", func(k *KeybindingPreferences) *bool { return &k.TrilingualCycle })
}

func TestPortAToggleHotkeyFactoryDefaults(t *testing.T) {
	// rust: preferences/tests.rs::toggle_hotkeys_use_the_legacy_factory_defaults
	keybindings := DefaultPreferences().Keybindings
	if keybindings.ToggleEnglishCandidates != "Ctrl+Shift+KeyE" || keybindings.ToggleFullWidth != "Ctrl+Shift+Space" || keybindings.TogglePunctuation != "Ctrl+Period" {
		t.Errorf("factory chords %q %q %q", keybindings.ToggleEnglishCandidates, keybindings.ToggleFullWidth, keybindings.TogglePunctuation)
	}
	// Factory values are not written: the document lacks the three keys, and an old document without them reads the factory values back.
	value := portObject(t, DefaultPreferences())
	object := portSection(t, value, "keybindings")
	for _, key := range []string{"toggle_english_candidates", "toggle_full_width", "toggle_punctuation"} {
		if _, ok := object[key]; ok {
			t.Errorf("%s must stay out of the default document", key)
		}
	}
	restored := portMust[Preferences](t, value)
	portExpectEqual(t, restored.Keybindings, DefaultPreferences().Keybindings, "restored")
}

func TestPortAToggleHotkeyCustomAndDisabled(t *testing.T) {
	// rust: preferences/tests.rs::toggle_hotkeys_persist_custom_chords_and_disabled_bindings
	store := portStore(t)
	snapshot := portLoad(t, store)
	preferences := snapshot.Preferences
	preferences.Keybindings.TogglePunctuation = "Ctrl+Alt+Slash"
	preferences.Keybindings.ToggleFullWidth = ""
	portSave(t, store, snapshot.Revision, preferences)
	loaded := portLoad(t, store).Preferences.Keybindings
	if chord, ok := loaded.PunctuationChord(); !ok || chord.String() != "Ctrl+Alt+Slash" {
		t.Errorf("punctuation chord %v, %v", chord, ok)
	}
	// The empty string means unbound, not back to the factory value.
	if chord, ok := loaded.FullWidthChord(); ok {
		t.Errorf("full width chord %v", chord)
	}
	if loaded.ToggleFullWidth != "" {
		t.Errorf("toggle_full_width %q", loaded.ToggleFullWidth)
	}
}

func TestPortASavingCanonicalizesToggleHotkeys(t *testing.T) {
	// rust: preferences/tests.rs::saving_canonicalizes_toggle_hotkey_spellings
	store := portStore(t)
	snapshot := portLoad(t, store)
	preferences := snapshot.Preferences
	preferences.Keybindings.TogglePunctuation = "control+alt+slash"
	// An alias spelling of the factory chord normalizes to the factory spelling and is likewise not written.
	preferences.Keybindings.ToggleEnglishCandidates = "control+shift+keye"
	saved := portSave(t, store, snapshot.Revision, preferences)
	if saved.Preferences.Keybindings.TogglePunctuation != "Ctrl+Alt+Slash" {
		t.Errorf("toggle_punctuation %q", saved.Preferences.Keybindings.TogglePunctuation)
	}
	if saved.Preferences.Keybindings.ToggleEnglishCandidates != "Ctrl+Shift+KeyE" {
		t.Errorf("toggle_english_candidates %q", saved.Preferences.Keybindings.ToggleEnglishCandidates)
	}
	keybindings := portSection(t, portObject(t, saved), "preferences", "keybindings")
	if keybindings["toggle_punctuation"] != "Ctrl+Alt+Slash" {
		t.Errorf("written toggle_punctuation %v", keybindings["toggle_punctuation"])
	}
	if _, ok := keybindings["toggle_english_candidates"]; ok {
		t.Error("the factory chord is left out")
	}
}

func TestPortAVoiceCommitModeLegacyDefault(t *testing.T) {
	// rust: preferences/tests.rs::voice_commit_mode_defaults_for_legacy_documents
	value := portObject(t, DefaultPreferences())
	delete(portSection(t, value, "voice_input"), "commit_mode")
	if got := portMust[Preferences](t, value).VoiceInput.CommitMode; got != "tsf" {
		t.Errorf("commit_mode %q", got)
	}
}

func TestPortARetiredVolcengineModels(t *testing.T) {
	// rust: preferences/tests.rs::retired_volcengine_models_read_as_their_ark_successors
	store := portStore(t)
	loadWith := func(provider, endpoint, model string) string {
		t.Helper()
		snapshot := portLoad(t, store)
		preferences := snapshot.Preferences
		preferences.VoiceInput.PolishProvider = provider
		preferences.VoiceInput.PolishEndpoint = endpoint
		preferences.VoiceInput.PolishModel = model
		preferences.AiAssistant.Provider = provider
		preferences.AiAssistant.Endpoint = endpoint
		preferences.AiAssistant.Model = model
		portSave(t, store, snapshot.Revision, preferences)
		loaded := portLoad(t, store).Preferences
		if loaded.VoiceInput.PolishModel != loaded.AiAssistant.Model {
			t.Errorf("polish %q, assistant %q", loaded.VoiceInput.PolishModel, loaded.AiAssistant.Model)
		}
		return loaded.AiAssistant.Model
	}
	const ark = "https://ark.cn-beijing.volces.com/api/v3/chat/completions"
	for _, c := range []struct{ provider, endpoint, model, want string }{
		// The old default and alternative a preset wrote, with an empty endpoint or one at Ark, become the announced successors.
		{"volcengine", ark, "doubao-seed-1.6-flash", "doubao-seed-2-0-mini-260428"},
		{"volcengine", "", " doubao-seed-1.6 ", "doubao-seed-2-0-lite-260428"},
		{"volcengine", "https://ARK.cn-shanghai.volces.com/api/v3/chat/completions", "doubao-seed-1.6-flash", "doubao-seed-2-0-mini-260428"},
		// A model the user chose, another gateway in the Volcengine slot and the same name under another service stay.
		{"volcengine", ark, "ep-20261105-synthetic", "ep-20261105-synthetic"},
		{"volcengine", "https://gateway.example/v1/chat/completions", "doubao-seed-1.6-flash", "doubao-seed-1.6-flash"},
		{"volcengine", "https://volces.com.example/v1/chat/completions", "doubao-seed-1.6", "doubao-seed-1.6"},
		{"custom", ark, "doubao-seed-1.6-flash", "doubao-seed-1.6-flash"},
	} {
		if got := loadWith(c.provider, c.endpoint, c.model); got != c.want {
			t.Errorf("%s %s %q: got %q, want %q", c.provider, c.endpoint, c.model, got, c.want)
		}
	}

	// An old model remembered in the slot after switching away from Volcengine gets the successor too when switching back.
	snapshot := portLoad(t, store)
	preferences := snapshot.Preferences
	preferences.AiAssistant.Provider = "deepseek"
	preferences.AiAssistant.Endpoint = "https://api.deepseek.com/chat/completions"
	preferences.AiAssistant.Model = "deepseek-v4-flash"
	if preferences.AiAssistant.Models == nil {
		preferences.AiAssistant.Models = map[string]string{}
	}
	preferences.AiAssistant.Models["volcengine"] = "doubao-seed-1.6"
	portSave(t, store, snapshot.Revision, preferences)
	loaded := portLoad(t, store).Preferences.AiAssistant
	if loaded.Model != "deepseek-v4-flash" || loaded.Models["volcengine"] != "doubao-seed-2-0-lite-260428" {
		t.Errorf("model %q, volcengine slot %q", loaded.Model, loaded.Models["volcengine"])
	}

	// Salvaging only the known settings of unreadable preferences gives the same result.
	salvaged, _, err := SalvagedPreferences(map[string]any{
		"voice_input":  map[string]any{"polish_provider": "volcengine", "polish_endpoint": ark, "polish_model": "doubao-seed-1.6-flash"},
		"ai_assistant": map[string]any{"provider": "volcengine", "endpoint": ark, "model": "doubao-seed-1.6"},
	}, DefaultPreferences())
	if err != nil {
		t.Fatal(err)
	}
	if salvaged.VoiceInput.PolishModel != "doubao-seed-2-0-mini-260428" || salvaged.AiAssistant.Model != "doubao-seed-2-0-lite-260428" {
		t.Errorf("salvaged polish %q, assistant %q", salvaged.VoiceInput.PolishModel, salvaged.AiAssistant.Model)
	}
}

func TestPortADoubaoAuthMode(t *testing.T) {
	// rust: preferences/tests.rs::doubao_auth_mode_defaults_and_roundtrips
	value := portObject(t, DefaultPreferences())
	delete(portSection(t, value, "voice_input"), "doubao_auth_mode")
	if got := portMust[Preferences](t, value).VoiceInput.DoubaoAuthMode; got != "api_key" {
		t.Errorf("missing reads %q", got)
	}
	explicit := DefaultPreferences()
	explicit.VoiceInput.DoubaoAuthMode = "legacy"
	if got := portMust[Preferences](t, portObject(t, explicit)).VoiceInput.DoubaoAuthMode; got != "legacy" {
		t.Errorf("round trip %q", got)
	}
}

func TestPortAAiAssistantWithoutProvider(t *testing.T) {
	// rust: preferences/tests.rs::ai_assistant_without_a_provider_key_loads_with_the_default_provider
	if DefaultAIProvider != DefaultAiAssistantPreferences().Provider {
		t.Errorf("default_ai_provider %q, default section %q", DefaultAIProvider, DefaultAiAssistantPreferences().Provider)
	}
	store := portStore(t)
	document := portObject(t, PreferencesSnapshot{FormatVersion: 1, Revision: 3, Preferences: DefaultPreferences()})
	portSection(t, document, "preferences")["ai_assistant"] = map[string]any{"enabled": true}
	portWrite(t, store.Path(), portMarshal(t, document))

	snapshot, err := store.Load()
	if err != nil {
		t.Fatalf("a section without provider still loads: %v", err)
	}
	if snapshot.Preferences.AiAssistant.Provider != "deepseek" {
		t.Errorf("provider %q", snapshot.Preferences.AiAssistant.Provider)
	}
	saved := portSave(t, store, 3, snapshot.Preferences)
	portExpectEqual(t, portLoad(t, store), saved, "load after save")
}

func TestPortAVoiceProvidersValidate(t *testing.T) {
	// rust: preferences/tests.rs::every_reachable_voice_provider_validates_and_others_are_rejected_on_save
	// Alibaba Bailian (#6017) recognizes whole sentences under the id bailian.
	if !slices.Contains(ASRProviders[:], "bailian") {
		t.Error("bailian is a recognition provider")
	}
	withASR := func(provider string) Preferences {
		p := DefaultPreferences()
		p.VoiceInput.ASRProvider = provider
		return p
	}
	for _, provider := range ASRProviders {
		portKind(t, withASR(provider).Validate(), 0, provider+" should be accepted")
	}
	for _, provider := range PolishProviders {
		p := DefaultPreferences()
		p.VoiceInput.PolishProvider = provider
		portKind(t, p.Validate(), 0, provider+" should polish")
	}
	// Saving a provider no backend implements is refused rather than stored.
	for _, rejected := range []string{"local_whisper", "cloud", "", "DOUBAO"} {
		portKind(t, withASR(rejected).Validate(), PreferencesInvalidVoiceInput, rejected+" should be rejected")
	}
	// Recognition has no DeepSeek profile even though polishing does.
	if withASR("deepseek").Validate() == nil {
		t.Error("deepseek recognition validates")
	}
}

func TestPortALocalModelPath(t *testing.T) {
	// rust: preferences/tests.rs::local_recognition_stores_an_absolute_model_path_and_refuses_anything_else
	withPath := func(path string) Preferences {
		p := DefaultPreferences()
		p.VoiceInput.ASRProvider = "local"
		p.VoiceInput.ASRModelPath = path
		return p
	}
	// A Windows path is absolute too: the Windows host saves one, and the same document is validated wherever it is read.
	for _, accepted := range []string{
		"",
		"/Users/someone/Library/Application Support/msime/voice-models/x-asr-zh-en-streaming",
		`C:\Users\someone\AppData\Roaming\msime\voice-models\sense-voice-small`,
		"D:/models/sense-voice-small",
		`\\?\C:\models\x-asr-zh-en-streaming`,
		`\\fileserver\share\models\fun-asr-nano`,
	} {
		portKind(t, withPath(accepted).Validate(), 0, accepted+" should be accepted")
	}
	// A relative path resolves against whichever process happens to read it, and a control character reaches the recognizer as a filename it cannot open.
	for _, rejected := range []string{
		"models/x-asr-zh-en-streaming",
		"~/models/x-asr-zh-en-streaming",
		"/models/x-asr\nzh-en-streaming",
		`C:models\x-asr-zh-en-streaming`,
		`\models\x-asr-zh-en-streaming`,
		"C:\\models\\x-asr\tzh-en-streaming",
	} {
		portKind(t, withPath(rejected).Validate(), PreferencesInvalidVoiceInput, rejected+" should be rejected")
	}
	if withPath(strings.Repeat("/", 4097)).Validate() == nil {
		t.Error("a path of 4097 bytes validates")
	}
}

func TestPortALocalModelMirror(t *testing.T) {
	// rust: preferences/tests.rs::local_model_mirror_is_empty_or_an_https_prefix
	withMirror := func(mirror string) Preferences {
		p := DefaultPreferences()
		p.VoiceInput.ASRModelMirror = mirror
		return p
	}
	if DefaultPreferences().VoiceInput.ASRModelMirror != "" {
		t.Error("no mirror by default")
	}
	for _, accepted := range []string{"", "https://ghproxy.example.test", "https://mirror.example.test/gh/"} {
		portKind(t, withMirror(accepted).Validate(), 0, accepted+" should be accepted")
	}
	// A plain-HTTP mirror would let anyone on the path swap the model; the checksum still catches it, but the download should not be attempted at all.
	for _, rejected := range []string{
		"http://ghproxy.example.test",
		"https://",
		"https:///path",
		"https://user:pass@mirror.example.test",
		"https://mirror.example.test?query=unexpected",
		"https://mirror.example.test/#fragment",
		"ghproxy.example.test",
		"https://mirror.example.test/\n",
		"https://mirror example.test",
	} {
		portKind(t, withMirror(rejected).Validate(), PreferencesInvalidVoiceInput, rejected+" should be rejected")
	}
	if withMirror("https://"+strings.Repeat("a", 2048)).Validate() == nil {
		t.Error("a mirror of 2056 bytes validates")
	}
	// Older documents without the field still load, with no mirror.
	legacy := portObject(t, DefaultPreferences())
	delete(portSection(t, legacy, "voice_input"), "asr_model_mirror")
	if got := portMust[Preferences](t, legacy).VoiceInput.ASRModelMirror; got != "" {
		t.Errorf("missing reads %q", got)
	}
}

func TestPortAVoicePauseSettings(t *testing.T) {
	// rust: preferences/tests.rs::voice_pause_settings_default_to_the_old_fixed_values_and_follow_the_android_bounds
	defaults := DefaultPreferences().VoiceInput
	if defaults.PauseMillis != 1500 || defaults.StopSensitivity != 50 {
		t.Errorf("defaults %d %d", defaults.PauseMillis, defaults.StopSensitivity)
	}
	document := portObject(t, DefaultPreferences())
	if portHas(document, "voice_input", "pause_millis") || portHas(document, "voice_input", "stop_sensitivity") {
		t.Error("the defaults are not written")
	}

	with := func(pauseMillis uint16, stopSensitivity uint8) Preferences {
		p := DefaultPreferences()
		p.VoiceInput.PauseMillis = pauseMillis
		p.VoiceInput.StopSensitivity = stopSensitivity
		return p
	}
	for _, c := range []struct {
		pause       uint16
		sensitivity uint8
	}{{500, 10}, {2500, 70}, {5000, 90}, {1500, 50}} {
		portKind(t, with(c.pause, c.sensitivity).Validate(), 0, "valid pause")
	}
	for _, c := range []struct {
		pause       uint16
		sensitivity uint8
	}{{0, 50}, {400, 50}, {550, 50}, {5100, 50}, {1500, 0}, {1500, 9}, {1500, 91}} {
		portKind(t, with(c.pause, c.sensitivity).Validate(), PreferencesInvalidVoicePause, "invalid pause")
	}

	// Changed values are written and read back as they are.
	document = portObject(t, with(3000, 80))
	if !portSameJSON(t, portAt(document, "voice_input", "pause_millis"), 3000) || !portSameJSON(t, portAt(document, "voice_input", "stop_sensitivity"), 80) {
		t.Errorf("written %v %v", portAt(document, "voice_input", "pause_millis"), portAt(document, "voice_input", "stop_sensitivity"))
	}
	loaded := portMust[Preferences](t, document)
	if loaded.VoiceInput.PauseMillis != 3000 || loaded.VoiceInput.StopSensitivity != 80 {
		t.Errorf("read %d %d", loaded.VoiceInput.PauseMillis, loaded.VoiceInput.StopSensitivity)
	}
}

func TestPortAVoicePunctuationMode(t *testing.T) {
	// rust: preferences/tests.rs::voice_punctuation_mode_defaults_to_auto_and_tolerates_unknown_values
	if got := DefaultPreferences().VoiceInput.PunctuationMode; got != "auto" {
		t.Errorf("default %q", got)
	}
	document := portObject(t, DefaultPreferences())
	if portHas(document, "voice_input", "punctuation_mode") {
		t.Error("auto is not written")
	}
	legacy := portCloneObject(document)
	delete(portSection(t, legacy, "voice_input"), "punctuation_mode")
	if got := portMust[Preferences](t, legacy).VoiceInput.PunctuationMode; got != "auto" {
		t.Errorf("missing reads %q", got)
	}
	for _, value := range []string{"omit_trailing", "omit_all", "space", "from_a_newer_version"} {
		document := portCloneObject(document)
		portSection(t, document, "voice_input")["punctuation_mode"] = value
		loaded := portMust[Preferences](t, document)
		if loaded.VoiceInput.PunctuationMode != value {
			t.Errorf("%s reads %q", value, loaded.VoiceInput.PunctuationMode)
		}
		portKind(t, loaded.Validate(), 0, value)
		if got := portAt(portObject(t, loaded), "voice_input", "punctuation_mode"); got != value {
			t.Errorf("%s written %v", value, got)
		}
	}
}

func TestPortASystemVoiceProvider(t *testing.T) {
	// rust: preferences/tests.rs::system_voice_provider_round_trips_without_cloud_credentials
	store := portStore(t)
	preferences := DefaultPreferences()
	preferences.VoiceInput.ASRProvider = "system"
	preferences.VoiceInput.ASREndpoint = ""
	preferences.VoiceInput.ASRModel = ""
	preferences.VoiceInput.ASRToken = ""
	saved := portSave(t, store, 0, preferences)
	loaded := portLoad(t, store)
	portExpectEqual(t, loaded, saved, "load")
	portExpectEqual(t, loaded.Preferences, preferences, "preferences")
	if loaded.Preferences.VoiceInput.ASRProvider != "system" {
		t.Errorf("provider %q", loaded.Preferences.VoiceInput.ASRProvider)
	}
}

// portAOptInSwitch ports the tests of a boolean that is off by default: a document without it reads off, and on survives a round trip.
func portAOptInSwitch(t *testing.T, key string, field func(*Preferences) *bool) {
	t.Helper()
	defaults := DefaultPreferences()
	if *field(&defaults) {
		t.Errorf("%s defaults off", key)
	}
	legacy := portObject(t, defaults)
	delete(legacy, key)
	read := portMust[Preferences](t, legacy)
	if *field(&read) {
		t.Errorf("a missing %s reads off", key)
	}
	enabled := DefaultPreferences()
	*field(&enabled) = true
	back := portRoundTrip(t, enabled)
	if !*field(&back) {
		t.Errorf("%s on round-trips", key)
	}
}

func TestPortACandidateEnglishGloss(t *testing.T) {
	// rust: preferences/tests.rs::candidate_english_gloss_is_opt_in_and_round_trips
	portAOptInSwitch(t, "candidate_english_gloss", func(p *Preferences) *bool { return &p.CandidateEnglishGloss })
}

func TestPortACandidatePronunciation(t *testing.T) {
	// rust: preferences/tests.rs::candidate_pronunciation_is_opt_in_and_round_trips
	portAOptInSwitch(t, "candidate_pronunciation", func(p *Preferences) *bool { return &p.CandidatePronunciation })
}

func TestPortACandidateTranslationDisplay(t *testing.T) {
	// rust: preferences/tests.rs::candidate_translation_display_defaults_follow_windows_factory_config
	defaults := DefaultPreferences()
	if !defaults.CandidateTranslationShowPos || defaults.CandidateTranslationSingleSense {
		t.Error("show_pos on, single_sense off")
	}
	// An old document without the two keys takes the Windows v0.11.1 factory config.
	legacy := portObject(t, defaults)
	delete(legacy, "candidate_translation_show_pos")
	delete(legacy, "candidate_translation_single_sense")
	parsed := portMust[Preferences](t, legacy)
	if !parsed.CandidateTranslationShowPos || parsed.CandidateTranslationSingleSense {
		t.Error("missing keys read the factory config")
	}
	// The user's explicit choice round-trips.
	saved := DefaultPreferences()
	saved.CandidateTranslationShowPos = false
	saved.CandidateTranslationSingleSense = true
	back := portRoundTrip(t, saved)
	if back.CandidateTranslationShowPos || !back.CandidateTranslationSingleSense {
		t.Error("the explicit choice round-trips")
	}
}

func TestPortACandidateTranslationScope(t *testing.T) {
	// rust: preferences/tests.rs::candidate_translation_scope_defaults_to_highlighted_for_new_and_legacy_documents
	defaults := DefaultPreferences()
	if defaults.CandidateTranslationScope != CandidateTranslationHighlighted {
		t.Errorf("default %v", defaults.CandidateTranslationScope)
	}
	written := portObject(t, defaults)
	if written["candidate_translation_scope"] != "highlighted" {
		t.Errorf("written %v", written["candidate_translation_scope"])
	}

	// An old document without the key (an existing user with candidate translations on) reads highlighted too.
	legacy := portCloneObject(written)
	delete(legacy, "candidate_translation_scope")
	legacy["candidate_translations"] = true
	parsed := portMust[Preferences](t, legacy)
	if !parsed.CandidateTranslations || parsed.CandidateTranslationScope != CandidateTranslationHighlighted {
		t.Errorf("legacy reads %v %v", parsed.CandidateTranslations, parsed.CandidateTranslationScope)
	}

	// An explicit all round-trips; an unknown value reads as the default rather than failing the document.
	for _, c := range []struct {
		raw  string
		want CandidateTranslationScope
	}{{"all", CandidateTranslationAll}, {"highlighted", CandidateTranslationHighlighted}, {"every_page", CandidateTranslationHighlighted}} {
		document := portCloneObject(written)
		document["candidate_translation_scope"] = c.raw
		if got := portMust[Preferences](t, document).CandidateTranslationScope; got != c.want {
			t.Errorf("%s reads %v", c.raw, got)
		}
	}
	all := DefaultPreferences()
	all.CandidateTranslationScope = CandidateTranslationAll
	if got := portRoundTrip(t, all).CandidateTranslationScope; got != CandidateTranslationAll {
		t.Errorf("all round-trips as %v", got)
	}
	// A value of the wrong type is still an error, like every other member.
	wrong := portCloneObject(written)
	wrong["candidate_translation_scope"] = 1
	if _, err := portFrom[Preferences](wrong); err == nil {
		t.Error("a number reads")
	}
}

func TestPortACandidateBadgeDefaults(t *testing.T) {
	// rust: preferences/tests.rs::candidate_badge_defaults_follow_windows_factory_config
	defaults := DefaultPreferences()
	if !defaults.CandidateFixedBadge || defaults.CandidateFixedBadgeStyle != "paperclip" || defaults.CandidateAIBadgeStyle != "robot" {
		t.Errorf("defaults %v %q %q", defaults.CandidateFixedBadge, defaults.CandidateFixedBadgeStyle, defaults.CandidateAIBadgeStyle)
	}
	// An old document without these keys takes the Windows v0.11.1 factory config.
	legacy := portObject(t, defaults)
	for _, key := range []string{"candidate_fixed_badge", "candidate_fixed_badge_style", "candidate_ai_badge_style"} {
		delete(legacy, key)
	}
	parsed := portMust[Preferences](t, legacy)
	if !parsed.CandidateFixedBadge || parsed.CandidateFixedBadgeStyle != "paperclip" || parsed.CandidateAIBadgeStyle != "robot" {
		t.Errorf("legacy reads %v %q %q", parsed.CandidateFixedBadge, parsed.CandidateFixedBadgeStyle, parsed.CandidateAIBadgeStyle)
	}
	// The user's explicit choice round-trips.
	saved := DefaultPreferences()
	saved.CandidateFixedBadge = false
	saved.CandidateFixedBadgeStyle = "dot"
	saved.CandidateAIBadgeStyle = "whale"
	back := portRoundTrip(t, saved)
	if back.CandidateFixedBadge || back.CandidateFixedBadgeStyle != "dot" || back.CandidateAIBadgeStyle != "whale" {
		t.Errorf("round trip %v %q %q", back.CandidateFixedBadge, back.CandidateFixedBadgeStyle, back.CandidateAIBadgeStyle)
	}
}

func TestPortAEnglishSuggestionsDefaultOn(t *testing.T) {
	// rust: preferences/tests.rs::english_suggestions_default_on_and_legacy_documents_preserve_it
	defaults := DefaultPreferences()
	if !defaults.EnglishSuggestions {
		t.Error("defaults on")
	}
	legacy := portObject(t, defaults)
	delete(legacy, "english_suggestions")
	if !portMust[Preferences](t, legacy).EnglishSuggestions {
		t.Error("missing reads on")
	}
	disabled := defaults
	disabled.EnglishSuggestions = false
	if portRoundTrip(t, disabled).EnglishSuggestions {
		t.Error("off round-trips")
	}
}
