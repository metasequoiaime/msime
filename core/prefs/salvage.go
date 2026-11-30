package prefs

import (
	"slices"

	"msime/core/base/sjson"
)

// Keeping what a document the store cannot read still holds: Preferences::salvaged_from and close_destinations_not_kept (crates/client-core/src/preferences.rs:5390-5497), Salvage and salvage_preferences (:5518-5616). Recover writes the result; the runtime read (runtime.go) and a host's copy of the preferences use it in memory only. Nothing here touches a file.

// salvageResult is Salvage (preferences.rs:5518-5528).
type salvageResult struct {
	preferences Preferences
	// kept: at least one setting of the document was kept.
	kept bool
	// notKept are the top-level keys of the document that were not kept whole (the whole section took its default, or only some of its fields were kept), sorted; "*" when nothing of the document could be used.
	notKept []string
	// unknown are the members and list elements of the document this version does not know, put back when a repair writes the result (as Save does).
	unknown []preferencesUnknownField
}

// SalvagedPreferences is Preferences::salvaged_from (preferences.rs:5390-5414): from a document the store cannot read ({"preferences": {...}}, or the preferences object itself) the settings this version accepts are kept and the rest take defaults, in memory only; notKept are the top-level keys that could not be kept whole (RuntimePreferences.NotKept). Key by key the choice is Recover's, and features whose destination was not kept are turned off (salvageCloseDestinationsNotKept); the result always passes Validate. The input runtime runs on it while the preferences cannot be read (LoadForRuntime, and a host's copy of the preferences that does not read while there is no live document). document is a tree as sjson reads any and is not modified. The one-time read migrations follow the platform the code runs on.
func SalvagedPreferences(document any, defaults Preferences) (Preferences, []string, error) {
	return salvageFrom(document, defaults, migrateThisPlatform())
}

// salvageFrom is SalvagedPreferences with the platform of the store that reads.
func salvageFrom(document any, defaults Preferences, platform migratePlatform) (Preferences, []string, error) {
	document = salvageClone(document)
	if _, ok := unknownLookup(document, "preferences"); !ok {
		document = map[string]any{"preferences": document}
	}
	migrateNewerValuesOnRead(document)
	salvage, err := salvagePreferences(document, defaults, platform)
	if err != nil {
		return Preferences{}, nil, err
	}
	preferences := salvage.preferences
	preferences.VoiceInput.RetireUnavailableASRModel()
	migrateRetireUnavailableVolcengineModels(&preferences)
	if source, ok := unknownLookup(document, "preferences"); ok {
		salvageCloseDestinationsNotKept(&preferences, source)
	}
	return preferences, salvage.notKept, nil
}

// salvageCloseDestinationsNotKept is close_destinations_not_kept (preferences.rs:5416-5497): when a setting that decides where content goes (the cloud candidate source and address, the AI provider and addresses, the voice recognition and polishing providers and addresses, the custom translation address, the proxy) is written in the document but was replaced by its default, the networked feature that uses it is turned off rather than left sending to the default destination: the user chose their own cloud candidate service, yet the salvaged switch would send what they type to the default Google; the user set a proxy, yet the salvaged mode would follow the system and bypass it. A proxy that cannot be kept whole leaves the runtime's must-use-proxy mode (ProxyModeCustomRequired) and turns off every feature that sends the user's content; an unusable address then fails building the remote client.
//
// Only for the preferences the input runtime salvages in memory: the user can see and change what the settings page's repair (Recover) writes, so it is not turned off for them there. source is the document's preferences object.
func salvageCloseDestinationsNotKept(p *Preferences, source any) {
	cloud := p.CloudCandidateProvider
	if salvageReplaced(source, cloud.Source, "cloud_candidate_provider", "source") || salvageReplaced(source, cloud.Endpoint, "cloud_candidate_provider", "endpoint") {
		p.CloudCandidates = false
	}
	ai := p.AiAssistant
	if salvageReplaced(source, ai.Provider, "ai_assistant", "provider") || salvageReplaced(source, ai.Endpoint, "ai_assistant", "endpoint") || salvageReplaced(source, ai.Endpoints, "ai_assistant", "endpoints") {
		p.AiAssistant.Enabled = false
		p.TranslationAI = false
	}
	voice := p.VoiceInput
	if salvageReplaced(source, voice.ASRProvider, "voice_input", "asr_provider") || salvageReplaced(source, voice.ASREndpoint, "voice_input", "asr_endpoint") {
		p.VoiceInput.Enabled = false
	}
	if salvageReplaced(source, voice.PolishProvider, "voice_input", "polish_provider") || salvageReplaced(source, voice.PolishEndpoint, "voice_input", "polish_endpoint") {
		p.VoiceInput.PolishEnabled = false
	}
	if salvageReplaced(source, p.CustomTranslation.Endpoint, "custom_translation", "endpoint") {
		p.CustomTranslation.Enabled = false
	}
	writtenMode, _ := salvageLookupString(source, "network", "proxy_mode")
	selectedUnreadableMode := salvageReplaced(source, p.Network.ProxyMode, "network", "proxy_mode")
	selectedUnreadableServer := writtenMode == "custom" && salvageReplaced(source, p.Network.ProxyServer, "network", "proxy_server")
	if selectedUnreadableMode || selectedUnreadableServer {
		p.Network.ProxyMode = ProxyModeCustomRequired
		// Native hosts may make network requests too; refusing to build the Rust HTTP client alone is not enough.
		p.CloudCandidates = false
		p.AiAssistant.Enabled = false
		p.TranslationAI = false
		p.TranslationAccount = false
		p.VoiceInput.Enabled = false
		p.VoiceInput.PolishEnabled = false
		p.CustomTranslation.Enabled = false
		p.TencentTmt.Enabled = false
		p.Niutrans.Enabled = false
		p.AliyunTranslation.Enabled = false
	}
}

// salvageReplaced is the replaced closure of close_destinations_not_kept (preferences.rs:5417-5431): whether the member at keys of source is written and differs from kept as serde_json::to_value writes it. A missing member may be a real omission or a damaged parent: the nearest ancestor that is there decides, and an ancestor that is not an object means the destination was lost; when even the first key is missing, the default destination was meant.
func salvageReplaced(source any, kept any, keys ...string) bool {
	if written, ok := unknownLookup(source, keys...); ok {
		encoded, err := sjson.Marshal(kept)
		if err != nil {
			return true
		}
		tree, err := preferencesExactTree(encoded)
		return err != nil || !unknownValuesEqual(tree, written)
	}
	for depth := len(keys) - 1; depth >= 0; depth-- {
		if written, ok := unknownLookup(source, keys[:depth]...); ok {
			_, object := written.(map[string]any)
			return !object
		}
	}
	return false
}

// salvageLookupString is value.pointer(keys).and_then(Value::as_str).
func salvageLookupString(value any, keys ...string) (string, bool) {
	member, ok := unknownLookup(value, keys...)
	if !ok {
		return "", false
	}
	text, ok := member.(string)
	return text, ok
}

// salvagePreferences is salvage_preferences (preferences.rs:5530-5616): on top of defaults (the store's edition's) every top-level key of the document's preferences object is kept when the result still reads and validates (AcceptablePreferences); a section rejected as a whole is retried one field at a time. Keys are tried in sorted order, as serde_json::Map without preserve_order iterates them, and each trial starts from what the earlier ones kept. The members this version does not know and the newer list values are handed over for a repair to write back. The one-time read migrations then run as a read runs them.
func salvagePreferences(document any, defaults Preferences, platform migratePlatform) (salvageResult, error) {
	nothingKept := func() salvageResult {
		return salvageResult{preferences: defaults, notKept: []string{"*"}}
	}
	encoded, err := sjson.Marshal(defaults)
	if err != nil {
		return salvageResult{}, storeJSONError(err)
	}
	tree, err := preferencesExactTree(encoded)
	if err != nil {
		return salvageResult{}, storeJSONError(err)
	}
	salvaged, ok := tree.(map[string]any)
	if !ok {
		return nothingKept(), nil
	}
	// A snapshot keeps its settings under "preferences"; a bare settings object at the root is accepted too.
	var source map[string]any
	if object, ok := salvageMember(document, "preferences").(map[string]any); ok {
		source = object
	} else if object, ok := document.(map[string]any); ok {
		source = object
	} else {
		return nothingKept(), nil
	}
	// A damaged document without the touch scheme list comes from an earlier version (this one always writes the list): the defaults drop the key too, so it reads back with the earlier default list, as it would if the document still loaded. Likewise a document without one of the one-time migration markers was written before the change it marks: the defaults drop the marker too, so the migration runs once as for an old document.
	for _, key := range []string{"touch_keyboard_schemes", "smart_punctuation_migrated", "translation_ai_migrated", "keyboard_reranker_migrated"} {
		if _, present := source[key]; !present {
			delete(salvaged, key)
		}
	}
	kept := false
	notKept := []string{}
	for _, key := range unknownSortedKeys(source) {
		value := source[key]
		candidate := salvageWith(salvaged, key, value)
		if AcceptablePreferences(candidate) {
			salvaged = candidate
			kept = true
			continue
		}
		notKept = append(notKept, key)
		fields, ok := value.(map[string]any)
		if !ok {
			continue
		}
		section, _ := salvaged[key].(map[string]any)
		section = salvageCopy(section)
		sectionKept := false
		for _, field := range unknownSortedKeys(fields) {
			trial := salvageWith(section, field, fields[field])
			if AcceptablePreferences(salvageWith(salvaged, key, trial)) {
				section = trial
				sectionKept = true
			}
		}
		if sectionKept {
			salvaged = salvageWith(salvaged, key, section)
			kept = true
		}
	}
	// Every step passed the same check, so the final object reads; the unknown members that came along are collected for an explicit repair to put back.
	preferences, unknown, err := unknownDeserializeKeeping[Preferences](salvaged, nil)
	if err != nil {
		return salvageResult{}, storeJSONError(err)
	}
	unknown = append(unknown, unknownNewerListValues(source)...)
	migrateSmartPunctuationDefault(&preferences, platform.smartPunctuationWasOffByDefault)
	migrateTranslationAISelection(&preferences, platform.translationAIWasImplicit)
	migrateKeyboardRerankerDefault(&preferences)
	return salvageResult{preferences: preferences, kept: kept, notKept: notKept, unknown: unknown}, nil
}

// salvageMember is value.get(key) on an object, nil otherwise.
func salvageMember(value any, key string) any {
	member, _ := unknownLookup(value, key)
	return member
}

// salvageWith is a shallow copy of object with key set to value; the trees under it are shared, never modified.
func salvageWith(object map[string]any, key string, value any) map[string]any {
	copied := salvageCopy(object)
	copied[key] = value
	return copied
}

// salvageCopy is a shallow copy of object; a nil object copies as an empty one.
func salvageCopy(object map[string]any) map[string]any {
	copied := make(map[string]any, len(object)+1)
	for name, member := range object {
		copied[name] = member
	}
	return copied
}

// salvageClone is a deep copy of a tree as sjson reads any, so a salvage changes nothing its caller holds.
func salvageClone(value any) any {
	switch value := value.(type) {
	case map[string]any:
		copied := make(map[string]any, len(value))
		for key, member := range value {
			copied[key] = salvageClone(member)
		}
		return copied
	case []any:
		copied := slices.Clone(value)
		for index, element := range copied {
			copied[index] = salvageClone(element)
		}
		return copied
	}
	return value
}
