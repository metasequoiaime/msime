package prefs

import (
	"fmt"
	"slices"
	"testing"
)

// The salvage tests of crates/client-core/src/preferences/tests.rs: Preferences::salvaged_from closing features whose destination was not kept, and Preferences::from_submission staying strict.

// salvageTestRejected fails unless document, a preferences object, is one Load would reject.
func salvageTestRejected(t *testing.T, document map[string]any, context string) {
	t.Helper()
	if AcceptablePreferences(document) {
		t.Fatalf("%s: the document is acceptable, no salvage is exercised", context)
	}
}

// salvageTestSalvage is Preferences::salvaged_from(document, Preferences::default()) followed by validate().unwrap().
func salvageTestSalvage(t *testing.T, document any, context string) (Preferences, []string) {
	t.Helper()
	preferences, notKept, err := SalvagedPreferences(document, DefaultPreferences())
	if err != nil {
		t.Fatalf("%s: %v", context, err)
	}
	if err := preferences.Validate(); err != nil {
		t.Fatalf("%s: salvaged preferences do not validate: %v", context, err)
	}
	return preferences, notKept
}

func salvageTestSame(t *testing.T, got, want any, context string) {
	t.Helper()
	if g, w := string(storeTestCompact(t, got)), string(storeTestCompact(t, want)); g != w {
		t.Errorf("%s:\n got %s\nwant %s", context, g, w)
	}
}

func TestSalvageClosesFeaturesWhoseDestinationWasNotKept(t *testing.T) {
	// rust: preferences/tests.rs::runtime_salvage_closes_features_whose_destination_was_not_kept
	configured := DefaultPreferences()
	configured.CloudCandidates = true
	configured.CloudCandidateProvider = DefaultCloudCandidatePreferences()
	configured.CloudCandidateProvider.Source = CloudCandidateSourceCustom
	configured.CloudCandidateProvider.Endpoint = "https://private.example/q?x={query}"
	configured.Network = NetworkPreferences{ProxyMode: ProxyModeNone, ProxyServer: "127.0.0.1:7890"}
	if err := configured.Validate(); err != nil {
		t.Fatal(err)
	}
	base := storeTestTree(t, configured)
	salvage := func(value any, keys ...string) (Preferences, []string) {
		t.Helper()
		document := runtimeTestWith(base, value, keys...)
		salvageTestRejected(t, document, fmt.Sprint(keys))
		return salvageTestSalvage(t, document, fmt.Sprint(keys))
	}

	// Another setting cannot be read: the cloud candidates and the proxy are kept and stay on.
	kept, notKept := salvage("future_value", "candidate_layout")
	if !slices.Equal(notKept, []string{"candidate_layout"}) || !kept.CloudCandidates {
		t.Errorf("kept: not kept %q cloud %v", notKept, kept.CloudCandidates)
	}
	salvageTestSame(t, kept.CloudCandidateProvider, configured.CloudCandidateProvider, "kept cloud provider")
	salvageTestSame(t, kept.Network, configured.Network, "kept network")

	// The cloud source is a newer version's value: it fell back to the default Google, so the switch is off and nothing typed goes to a service the user did not choose.
	closed, _ := salvage("future_value", "cloud_candidate_provider", "source")
	if closed.CloudCandidateProvider.Source == configured.CloudCandidateProvider.Source || closed.CloudCandidates {
		t.Errorf("cloud source: source %v cloud %v", closed.CloudCandidateProvider.Source, closed.CloudCandidates)
	}

	// The proxy mode is a newer version's value and an address is set: that address is required, not the system's way around it.
	proxied, _ := salvage("future_value", "network", "proxy_mode")
	if proxied.Network.ProxyMode != ProxyModeCustomRequired || proxied.Network.ProxyServer != "127.0.0.1:7890" || proxied.CloudCandidates {
		t.Errorf("proxy: %+v cloud %v", proxied.Network, proxied.CloudCandidates)
	}

	// The AI address table and the recognition and polishing addresses cannot be read: those features are off.
	ai := salvageClone(base).(map[string]any)
	ai["ai_assistant"].(map[string]any)["enabled"] = true
	ai["ai_assistant"].(map[string]any)["endpoints"] = "future_value"
	ai["translation_ai"] = true
	voice := ai["voice_input"].(map[string]any)
	voice["enabled"] = true
	voice["asr_endpoint"] = uint64(7)
	voice["polish_enabled"] = true
	voice["polish_endpoint"] = uint64(7)
	closed, notKept = salvageTestSalvage(t, ai, "ai and voice")
	if !slices.Equal(notKept, []string{"ai_assistant", "voice_input"}) {
		t.Errorf("ai and voice: not kept %q", notKept)
	}
	if closed.AiAssistant.Enabled || closed.TranslationAI || closed.VoiceInput.Enabled || closed.VoiceInput.PolishEnabled {
		t.Errorf("ai and voice: ai %v translation %v voice %v polish %v", closed.AiAssistant.Enabled, closed.TranslationAI, closed.VoiceInput.Enabled, closed.VoiceInput.PolishEnabled)
	}
}

// salvageTestDamagedSections are the values of a destination section that is not an object (tests.rs:11169-11175).
var salvageTestDamagedSections = []any{"future-shape", nil, []any{}, uint64(7), true}

func TestSalvageClosesCloudWhenItsDestinationSectionIsNotAnObject(t *testing.T) {
	// rust: preferences/tests.rs::runtime_salvage_closes_cloud_when_its_destination_section_is_not_an_object
	configured := DefaultPreferences()
	configured.CloudCandidates = true
	configured.CloudCandidateProvider = DefaultCloudCandidatePreferences()
	configured.CloudCandidateProvider.Source = CloudCandidateSourceCustom
	configured.CloudCandidateProvider.Endpoint = "https://private.example/q?x={query}"
	configured.TranslationAI = true
	if err := configured.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, damaged := range salvageTestDamagedSections {
		context := fmt.Sprintf("%v", damaged)
		document := storeTestTree(t, configured)
		document["cloud_candidate_provider"] = damaged
		// An empty array might read as a missing member; an unrelated damage makes sure the runtime has to salvage.
		document["candidate_layout"] = "future_value"
		if _, err := storeTestFromTree(document); err == nil {
			t.Fatalf("%s: the document reads", context)
		}
		preferences, notKept := salvageTestSalvage(t, document, context)
		if !slices.Contains(notKept, "candidate_layout") {
			t.Errorf("%s: not kept %q", context, notKept)
		}
		salvageTestSame(t, preferences.CloudCandidateProvider, DefaultPreferences().CloudCandidateProvider, context)
		if preferences.CloudCandidates || !preferences.TranslationAI {
			t.Errorf("%s: cloud %v translation ai %v", context, preferences.CloudCandidates, preferences.TranslationAI)
		}
	}
}

func TestSalvageClosesAIWhenItsDestinationSectionIsNotAnObject(t *testing.T) {
	// rust: preferences/tests.rs::runtime_salvage_closes_ai_when_its_destination_section_is_not_an_object
	configured := DefaultPreferences()
	configured.CloudCandidates = true
	configured.TranslationAI = true
	configured.AiAssistant = DefaultAiAssistantPreferences()
	configured.AiAssistant.Enabled = true
	configured.AiAssistant.Endpoint = "https://private.example/ai"
	if err := configured.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, damaged := range salvageTestDamagedSections {
		context := fmt.Sprintf("%v", damaged)
		document := storeTestTree(t, configured)
		document["ai_assistant"] = damaged
		document["candidate_layout"] = "future_value"
		if _, err := storeTestFromTree(document); err == nil {
			t.Fatalf("%s: the document reads", context)
		}
		preferences, notKept := salvageTestSalvage(t, document, context)
		if !slices.Contains(notKept, "candidate_layout") {
			t.Errorf("%s: not kept %q", context, notKept)
		}
		if preferences.AiAssistant.Enabled || preferences.TranslationAI || !preferences.CloudCandidates {
			t.Errorf("%s: ai %v translation ai %v cloud %v", context, preferences.AiAssistant.Enabled, preferences.TranslationAI, preferences.CloudCandidates)
		}
	}
}

func TestSalvageKeepsFeaturesWithMissingDestinationDefaults(t *testing.T) {
	// rust: preferences/tests.rs::runtime_salvage_keeps_features_with_missing_destination_defaults
	configured := DefaultPreferences()
	configured.CloudCandidates = true
	configured.TranslationAI = true
	for _, omitted := range []bool{true, false} {
		context := fmt.Sprintf("omitted %v", omitted)
		document := storeTestTree(t, configured)
		for _, section := range []string{"cloud_candidate_provider", "ai_assistant"} {
			if omitted {
				delete(document, section)
			} else {
				document[section] = map[string]any{}
			}
		}
		expected := storeTestMustFromTree(t, document)
		if err := expected.Validate(); err != nil {
			t.Fatal(err)
		}
		// A damage elsewhere makes a real salvage; a missing section and missing fields in it both mean the default destination.
		document["candidate_layout"] = "future_value"
		preferences, notKept := salvageTestSalvage(t, document, context)
		if !slices.Equal(notKept, []string{"candidate_layout"}) || !preferences.CloudCandidates || !preferences.TranslationAI {
			t.Errorf("%s: not kept %q cloud %v translation ai %v", context, notKept, preferences.CloudCandidates, preferences.TranslationAI)
		}
		salvageTestSame(t, preferences.CloudCandidateProvider, expected.CloudCandidateProvider, context)
		salvageTestSame(t, preferences.AiAssistant, expected.AiAssistant, context)
	}
}

// salvageTestSendingSwitches are the switches tests.rs:11303-11313 turn on before the network section is damaged.
var salvageTestSendingSwitches = [][]string{
	{"cloud_candidates"},
	{"ai_assistant", "enabled"},
	{"translation_ai"},
	{"translation_account"},
	{"voice_input", "enabled"},
	{"voice_input", "polish_enabled"},
	{"custom_translation", "enabled"},
	{"tencent_tmt", "enabled"},
	{"niutrans", "enabled"},
}

func TestSalvagePreservesARequiredProxyWhenTheAddressIsUnusable(t *testing.T) {
	// rust: preferences/tests.rs::runtime_salvage_preserves_a_required_proxy_when_the_address_is_unusable
	for _, mode := range []string{"future_mode", "custom"} {
		for _, server := range []any{"socks5://127.0.0.1:7890", map[string]any{"future_address": true}} {
			context := fmt.Sprintf("%s %v", mode, server)
			document := storeTestTree(t, DefaultPreferences())
			for _, keys := range salvageTestSendingSwitches {
				document = runtimeTestWith(document, true, keys...)
			}
			document["network"] = map[string]any{"proxy_mode": mode, "proxy_server": server}
			preferences, _ := salvageTestSalvage(t, document, context)
			if preferences.CloudCandidates || preferences.AiAssistant.Enabled || preferences.TranslationAI || preferences.TranslationAccount || preferences.VoiceInput.Enabled || preferences.VoiceInput.PolishEnabled || preferences.CustomTranslation.Enabled || preferences.TencentTmt.Enabled || preferences.Niutrans.Enabled {
				t.Errorf("%s: a sending feature stayed on", context)
			}
			if preferences.Network.EffectiveMode() != ProxyModeCustomRequired {
				t.Errorf("%s: mode %v", context, preferences.Network.EffectiveMode())
			}
			if _, ok := NormalizedProxyURL(preferences.Network.ProxyServer); ok {
				t.Errorf("%s: proxy %q is usable", context, preferences.Network.ProxyServer)
			}
			restored := storeTestMustFromTree(t, storeTestTree(t, preferences))
			salvageTestSame(t, restored.Network, preferences.Network, context)
		}
	}
}

func TestSalvageUnknownProxyModeWithoutServerStaysClosed(t *testing.T) {
	// rust: preferences/tests.rs::runtime_salvage_unknown_proxy_mode_without_server_stays_closed
	for _, network := range []map[string]any{{"proxy_mode": "future_mode"}, {"proxy_mode": "future_mode", "proxy_server": ""}} {
		document := storeTestTree(t, DefaultPreferences())
		document["cloud_candidates"] = true
		document["network"] = network
		preferences, _, err := SalvagedPreferences(document, DefaultPreferences())
		if err != nil {
			t.Fatal(err)
		}
		if preferences.Network.EffectiveMode() != ProxyModeCustomRequired || preferences.CloudCandidates {
			t.Errorf("%v: mode %v cloud %v", network, preferences.Network.EffectiveMode(), preferences.CloudCandidates)
		}
	}
}

func TestSalvageNonObjectNetworkKeepsProxyConstraint(t *testing.T) {
	// rust: preferences/tests.rs::runtime_salvage_non_object_network_keeps_proxy_constraint
	damage := func(network any, present bool) Preferences {
		t.Helper()
		document := storeTestTree(t, DefaultPreferences())
		document["cloud_candidates"] = true
		document["translation_account"] = true
		document["candidate_layout"] = "future_layout"
		if present {
			document["network"] = network
		} else {
			delete(document, "network")
		}
		preferences, _, err := SalvagedPreferences(document, DefaultPreferences())
		if err != nil {
			t.Fatal(err)
		}
		return preferences
	}
	for _, network := range []any{nil, false, uint64(7), []any{}, "future_network"} {
		preferences := damage(network, true)
		if err := preferences.Validate(); err != nil {
			t.Errorf("network %v: %v", network, err)
		}
		if preferences.Network.EffectiveMode() != ProxyModeCustomRequired || preferences.CloudCandidates || preferences.TranslationAccount {
			t.Errorf("network %v: mode %v cloud %v account %v", network, preferences.Network.EffectiveMode(), preferences.CloudCandidates, preferences.TranslationAccount)
		}
	}
	for _, c := range []struct {
		network any
		present bool
	}{{nil, false}, {map[string]any{}, true}} {
		preferences := damage(c.network, c.present)
		salvageTestSame(t, preferences.Network, NetworkPreferences{}, fmt.Sprintf("network %v", c.network))
		if !preferences.CloudCandidates || !preferences.TranslationAccount {
			t.Errorf("network %v: cloud %v account %v", c.network, preferences.CloudCandidates, preferences.TranslationAccount)
		}
	}
}

func TestSalvageAKeptDefaultDestinationIsNotReplaced(t *testing.T) {
	// The comparison close_destinations_not_kept makes (serde_json::to_value(kept) against the written member) holds for every destination of the default document, empty maps included, so salvaging a document that only lost an unrelated key turns nothing off.
	document := storeTestTree(t, DefaultPreferences())
	defaults := DefaultPreferences()
	for _, c := range []struct {
		kept any
		keys []string
	}{
		{defaults.CloudCandidateProvider.Source, []string{"cloud_candidate_provider", "source"}},
		{defaults.CloudCandidateProvider.Endpoint, []string{"cloud_candidate_provider", "endpoint"}},
		{defaults.AiAssistant.Provider, []string{"ai_assistant", "provider"}},
		{defaults.AiAssistant.Endpoint, []string{"ai_assistant", "endpoint"}},
		{defaults.AiAssistant.Endpoints, []string{"ai_assistant", "endpoints"}},
		{defaults.VoiceInput.ASRProvider, []string{"voice_input", "asr_provider"}},
		{defaults.VoiceInput.ASREndpoint, []string{"voice_input", "asr_endpoint"}},
		{defaults.VoiceInput.PolishProvider, []string{"voice_input", "polish_provider"}},
		{defaults.VoiceInput.PolishEndpoint, []string{"voice_input", "polish_endpoint"}},
		{defaults.CustomTranslation.Endpoint, []string{"custom_translation", "endpoint"}},
		{defaults.Network.ProxyMode, []string{"network", "proxy_mode"}},
	} {
		if salvageReplaced(document, c.kept, c.keys...) {
			t.Errorf("%v reads as replaced", c.keys)
		}
	}
}

func TestSalvageSubmittedPreferencesAreParsedStrictly(t *testing.T) {
	// rust: preferences/tests.rs::submitted_preferences_are_parsed_strictly
	customized := DefaultPreferences()
	customized.TouchTextEditButtonOrder = TextEditButtonOrder{TextEditSelectLine, TextEditDelete, TextEditCopy, TextEditPaste, TextEditSelectAll, TextEditCut, TextEditSpace, TextEditNumberPad}
	base := storeTestTree(t, customized)
	accepted, err := PreferencesFromSubmission(base)
	if err != nil {
		t.Fatal(err)
	}
	storeTestSamePreferences(t, accepted, storeTestMustFromTree(t, base), "accepted")
	// Without an order the default order is taken, as on reading the disk.
	withoutOrder := salvageClone(base).(map[string]any)
	delete(withoutOrder, "touch_text_edit_button_order")
	if got, err := PreferencesFromSubmission(withoutOrder); err != nil || !slices.Equal(got.TouchTextEditButtonOrder, DefaultTextEditButtonOrder()) {
		t.Errorf("without order: %v %v", got.TouchTextEditButtonOrder, err)
	}
	// The retired thoughtful reply still migrates away on reading; it is not an unknown name.
	retired := runtimeTestWith(base, map[string]any{"enabled": []any{"quanpin", "thoughtful_reply"}, "selected": "thoughtful_reply"}, "touch_keyboard_schemes")
	if _, err := PreferencesFromSubmission(retired); err != nil {
		t.Errorf("retired: %v", err)
	}
	for _, c := range []struct {
		key   string
		value any
	}{
		{"touch_keyboard_schemes", map[string]any{"enabled": []any{"quanpin", "typo"}}},
		{"touch_keyboard_schemes", map[string]any{"enabled": []any{"quanpin"}, "selected": "typo"}},
		{"fuzzy_pinyin", map[string]any{"enabled": true, "rules": []any{"z-zh", "typo"}, "seeded": true}},
	} {
		submitted := runtimeTestWith(base, c.value, c.key)
		// The same content reads from the disk.
		storeTestMustFromTree(t, submitted)
		_, err := PreferencesFromSubmission(submitted)
		storeTestKind(t, err, PreferencesJSON, fmt.Sprint(c.value))
	}
}

func TestSalvageSubmittedTextEditOrdersAreStrict(t *testing.T) {
	// rust: preferences/tests.rs::text_edit_button_order_round_trips_and_restores_defaults
	// 此处验证 from_submission 部分。
	unknown := storeTestTree(t, DefaultPreferences())
	unknown["touch_text_edit_button_order"].([]any)[7] = "return"
	read := storeTestMustFromTree(t, unknown)
	if !slices.Equal(read.TouchTextEditButtonOrder, DefaultTextEditButtonOrder()) {
		t.Errorf("lenient read %v", read.TouchTextEditButtonOrder)
	}
	_, err := PreferencesFromSubmission(unknown)
	storeTestKind(t, err, PreferencesJSON, "unknown action")
	for _, order := range [][]any{
		{"copy", "copy", "paste", "select_all", "cut", "space", "number_pad", "delete"},
		{"copy", "paste", "select_all", "cut", "space", "number_pad", "delete"},
		{},
	} {
		_, err := PreferencesFromSubmission(runtimeTestWith(storeTestTree(t, DefaultPreferences()), order, "touch_text_edit_button_order"))
		storeTestKind(t, err, PreferencesInvalidTextEditButtonOrder, fmt.Sprint(order))
	}
	// A wubi profile a newer version wrote reads from the disk but is refused in a submission (wubi_profile_defaults_to_86_and_reads_unknown_values_as_86).
	_, err = PreferencesFromSubmission(runtimeTestWith(storeTestTree(t, DefaultPreferences()), "wubi2030", "wubi_profile"))
	storeTestKind(t, err, PreferencesJSON, "wubi2030")
}
