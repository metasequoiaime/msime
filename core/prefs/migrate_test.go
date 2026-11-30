package prefs

import (
	"strconv"
	"testing"
)

// The read migration tests of crates/client-core/src/preferences/tests.rs: smart punctuation, the AI translation choice and the keyboard reranker, each as the migration itself and through the store (read once, the file untouched until the next real save, the marker kept by the save). The Rust store tests run with the platform they are built for; these run each platform's branch through PreferencesStore.platform.

// migrateTestDelete removes a member that must hold want, as assert_eq!(map.remove(key), Some(want)) does.
func migrateTestDelete(t *testing.T, object map[string]any, key string, want any) {
	t.Helper()
	value, ok := object[key]
	if !ok || value != want {
		t.Fatalf("%s is %v (present %v), want %v", key, value, ok, want)
	}
	delete(object, key)
}

// migrateTestSmartPunctuationLegacyDocument is smart_punctuation_legacy_document: a document from before the default changed, the smart punctuation family stored false and no marker.
func migrateTestSmartPunctuationLegacyDocument(t *testing.T) map[string]any {
	t.Helper()
	legacy := storeTestTree(t, DefaultPreferencesSnapshot())
	preferences := storeTestObject(t, legacy, "preferences")
	for _, key := range []string{"smart_punctuation", "smart_punctuation_repeat", "smart_punctuation_direct_digit", "smart_punctuation_direct_letter", "smart_punctuation_space_convert"} {
		preferences[key] = false
	}
	migrateTestDelete(t, preferences, "smart_punctuation_migrated", true)
	return legacy
}

func TestMigrateSmartPunctuationDefaultsOnEverywhere(t *testing.T) {
	// rust: preferences/tests.rs::smart_punctuation_defaults_on_everywhere
	defaults := DefaultPreferences()
	if !defaults.SmartPunctuation || !defaults.SmartPunctuationRepeat || !defaults.SmartPunctuationDirectDigit || !defaults.SmartPunctuationDirectLetter || defaults.SmartPunctuationSpaceConvert {
		t.Errorf("defaults %+v", defaults)
	}
	// A new document carries the marker from the start, so a later off is not taken for the old default.
	if !defaults.SmartPunctuationMigrated {
		t.Error("the default has no marker")
	}
	store := NewPreferencesStore(t.TempDir())
	legacy := storeTestTree(t, DefaultPreferencesSnapshot())
	preferences := storeTestObject(t, legacy, "preferences")
	migrateTestDelete(t, preferences, "smart_punctuation", true)
	migrateTestDelete(t, preferences, "smart_punctuation_repeat", true)
	storeTestWrite(t, store.Path(), storeTestCompact(t, legacy))
	loaded := storeTestLoad(t, store).Preferences
	if !loaded.SmartPunctuation || !loaded.SmartPunctuationRepeat {
		t.Error("missing keys did not read as on")
	}
	// A document that states the opposite keeps stating it.
	stored := storeTestTree(t, DefaultPreferencesSnapshot())
	preferences = storeTestObject(t, stored, "preferences")
	preferences["smart_punctuation"] = false
	preferences["smart_punctuation_repeat"] = false
	storeTestWrite(t, store.Path(), storeTestCompact(t, stored))
	loaded = storeTestLoad(t, store).Preferences
	if loaded.SmartPunctuation || loaded.SmartPunctuationRepeat {
		t.Error("an explicit off was turned on")
	}
}

func TestMigrateSmartPunctuationSettleFlipsOnlyWhereTheOldDefaultWasOff(t *testing.T) {
	// rust: preferences/tests.rs::smart_punctuation_settle_flips_only_where_the_old_default_was_off
	legacy := storeTestMustFromTree(t, storeTestObject(t, migrateTestSmartPunctuationLegacyDocument(t), "preferences"))
	if legacy.SmartPunctuationMigrated {
		t.Fatal("the legacy document has the marker")
	}
	desktop := legacy
	migrateSmartPunctuationDefault(&desktop, true)
	if !desktop.SmartPunctuation || !desktop.SmartPunctuationRepeat || !desktop.SmartPunctuationDirectDigit || !desktop.SmartPunctuationDirectLetter || desktop.SmartPunctuationSpaceConvert || !desktop.SmartPunctuationMigrated {
		t.Errorf("desktop %+v", desktop)
	}
	// Turned off afterwards, another pass does not turn it on.
	desktop.SmartPunctuation = false
	migrateSmartPunctuationDefault(&desktop, true)
	if desktop.SmartPunctuation {
		t.Error("a later off was turned on again")
	}
	other := legacy
	migrateSmartPunctuationDefault(&other, false)
	if other.SmartPunctuation || other.SmartPunctuationRepeat || other.SmartPunctuationDirectDigit || other.SmartPunctuationDirectLetter || !other.SmartPunctuationMigrated {
		t.Errorf("other %+v", other)
	}
}

func TestMigrateSmartPunctuationMigrationRunsOnceAndALaterOffSticks(t *testing.T) {
	// rust: preferences/tests.rs::smart_punctuation_migration_runs_once_and_a_later_off_sticks
	for _, flipped := range []bool{false, true} {
		context := "was off by default " + strconv.FormatBool(flipped)
		store := NewPreferencesStore(t.TempDir())
		store.platform.smartPunctuationWasOffByDefault = flipped
		legacy := migrateTestSmartPunctuationLegacyDocument(t)
		legacy["revision"] = uint64(3)
		data := storeTestCompact(t, legacy)
		storeTestWrite(t, store.Path(), data)

		loaded := storeTestLoad(t, store)
		p := loaded.Preferences
		if loaded.Revision != 3 || p.SmartPunctuation != flipped || p.SmartPunctuationRepeat != flipped || p.SmartPunctuationDirectDigit != flipped || p.SmartPunctuationDirectLetter != flipped || p.SmartPunctuationSpaceConvert || !p.SmartPunctuationMigrated {
			t.Errorf("%s: read %+v", context, p)
		}
		// Reading writes nothing: two reads agree and the file is unchanged.
		storeTestSameSnapshot(t, storeTestLoad(t, store), loaded, context)
		if string(storeTestRead(t, store.Path())) != string(data) {
			t.Errorf("%s: the file changed on reading", context)
		}

		// A writer without the marker (JSON built in the old shape) still gets it saved, or the next read would turn the off back on.
		off := storeTestTree(t, loaded.Preferences)
		off["smart_punctuation"] = false
		// The sub-switch changes too, so the save really writes rather than returning unchanged.
		off["smart_punctuation_repeat"] = !flipped
		migrateTestDelete(t, off, "smart_punctuation_migrated", true)
		offPreferences := storeTestMustFromTree(t, off)
		if offPreferences.SmartPunctuationMigrated {
			t.Fatalf("%s: the writer has the marker", context)
		}
		saved := storeTestSave(t, store, 3, offPreferences)
		if !saved.Preferences.SmartPunctuationMigrated {
			t.Errorf("%s: the save dropped the marker", context)
		}
		onDisk := storeTestParse(t, storeTestRead(t, store.Path()))
		if storeTestMember(onDisk, "preferences", "smart_punctuation_migrated") != true {
			t.Errorf("%s: the marker is not on disk", context)
		}
		reloaded := storeTestLoad(t, store)
		storeTestSameSnapshot(t, reloaded, saved, context)
		if reloaded.Preferences.SmartPunctuation || reloaded.Preferences.SmartPunctuationRepeat != !flipped || reloaded.Preferences.SmartPunctuationDirectDigit != flipped {
			t.Errorf("%s: reloaded %+v", context, reloaded.Preferences)
		}

		// Restoring the defaults turns it back on, the marker still there.
		restored := storeTestRestoreDefaults(t, store, saved.Revision)
		if !restored.Preferences.SmartPunctuation || !restored.Preferences.SmartPunctuationMigrated {
			t.Errorf("%s: restored %+v", context, restored.Preferences)
		}
	}
}

func TestMigrateSmartPunctuationTurnedOffOnAFreshProfileStaysOff(t *testing.T) {
	// rust: preferences/tests.rs::smart_punctuation_turned_off_on_a_fresh_profile_stays_off
	store := NewPreferencesStore(t.TempDir())
	first, err := store.WriteFirstDocument()
	if err != nil {
		t.Fatal(err)
	}
	if !first.Preferences.SmartPunctuation || !first.Preferences.SmartPunctuationMigrated {
		t.Errorf("first %+v", first.Preferences)
	}
	off := first.Preferences
	off.SmartPunctuation = false
	off.SmartPunctuationRepeat = false
	saved := storeTestSave(t, store, first.Revision, off)
	reloaded := storeTestLoad(t, store)
	storeTestSameSnapshot(t, reloaded, saved, "reload")
	if reloaded.Preferences.SmartPunctuation || reloaded.Preferences.SmartPunctuationRepeat {
		t.Error("the off did not stick")
	}
}

// migrateTestImplicitAITranslationLegacyDocument is implicit_ai_translation_legacy_document: a phone's document from before AI translation became an explicit choice, AI assistance on and configured, no translation service chosen (Tencent the default on without credentials), no translation_ai and no marker.
func migrateTestImplicitAITranslationLegacyDocument(t *testing.T) map[string]any {
	t.Helper()
	legacy := storeTestTree(t, DefaultPreferencesSnapshot())
	preferences := storeTestObject(t, legacy, "preferences")
	preferences["ai_assistant"] = map[string]any{"enabled": true, "provider": "deepseek", "endpoint": "https://api.deepseek.com/chat/completions", "model": "deepseek-v4-flash"}
	preferences["tencent_tmt"] = map[string]any{"enabled": true, "secret_id": "", "secret_key": ""}
	delete(preferences, "translation_ai")
	migrateTestDelete(t, preferences, "translation_ai_migrated", true)
	return legacy
}

func TestMigrateANewDocumentCarriesTheTranslationAIMarker(t *testing.T) {
	// rust: preferences/tests.rs::a_new_document_carries_the_translation_ai_marker
	defaults := DefaultPreferences()
	if !defaults.TranslationAIMigrated || defaults.TranslationAI {
		t.Errorf("defaults %v %v", defaults.TranslationAIMigrated, defaults.TranslationAI)
	}
	enabled := defaults
	enabled.AiAssistant.Enabled = true
	migrateTranslationAISelection(&enabled, true)
	if enabled.TranslationAI {
		t.Error("a new document was taken for implicit AI translation")
	}
}

func TestMigrateTranslationAISettleSelectsAIOnlyWhereItWasImplicit(t *testing.T) {
	// rust: preferences/tests.rs::translation_ai_settle_selects_ai_only_where_it_was_implicit
	legacyTree := storeTestObject(t, migrateTestImplicitAITranslationLegacyDocument(t), "preferences")
	legacy := storeTestMustFromTree(t, legacyTree)
	if legacy.TranslationAIMigrated {
		t.Fatal("the legacy document has the marker")
	}
	mobile := storeTestMustFromTree(t, legacyTree)
	migrateTranslationAISelection(&mobile, true)
	if !mobile.TranslationAI || mobile.TencentTmt.Enabled || !mobile.TranslationAIMigrated {
		t.Errorf("mobile %v %v %v", mobile.TranslationAI, mobile.TencentTmt.Enabled, mobile.TranslationAIMigrated)
	}
	mobile.TranslationAI = false
	migrateTranslationAISelection(&mobile, true)
	if mobile.TranslationAI {
		t.Error("a later choice was undone")
	}
	other := storeTestMustFromTree(t, legacyTree)
	migrateTranslationAISelection(&other, false)
	if other.TranslationAI || !other.TencentTmt.Enabled || !other.TranslationAIMigrated {
		t.Errorf("other %v %v %v", other.TranslationAI, other.TencentTmt.Enabled, other.TranslationAIMigrated)
	}

	// Where phones did not use AI translation, or the user explicitly wanted no online translation, the migration only sets the marker.
	unchanged := []struct {
		name   string
		change func(*Preferences)
	}{
		{"AI assistant off", func(p *Preferences) { p.AiAssistant.Enabled = false }},
		{"AI provider missing", func(p *Preferences) { p.AiAssistant.Provider = "" }},
		{"AI endpoint missing", func(p *Preferences) { p.AiAssistant.Endpoint = "  " }},
		{"AI model missing", func(p *Preferences) { p.AiAssistant.Model = "" }},
		{"online translation explicitly off", func(p *Preferences) { p.TencentTmt.Enabled = false }},
		{"account chosen", func(p *Preferences) { p.TranslationAccount = true }},
		{"NiuTrans chosen", func(p *Preferences) { p.Niutrans.Enabled = true }},
		{"custom chosen", func(p *Preferences) { p.CustomTranslation.Enabled = true }},
		{"usable Tencent", func(p *Preferences) {
			p.TencentTmt.SecretID = "AKIDsynthetic"
			p.TencentTmt.SecretKey = "synthetic"
		}},
	}
	for _, c := range unchanged {
		preferences := storeTestMustFromTree(t, legacyTree)
		c.change(&preferences)
		tencent := preferences.TencentTmt.Enabled
		migrateTranslationAISelection(&preferences, true)
		if preferences.TranslationAI || preferences.TencentTmt.Enabled != tencent || !preferences.TranslationAIMigrated {
			t.Errorf("%s: %v %v %v", c.name, preferences.TranslationAI, preferences.TencentTmt.Enabled, preferences.TranslationAIMigrated)
		}
	}
}

func TestMigrateTranslationAIMigrationRunsOnceAndALaterChoiceSticks(t *testing.T) {
	// rust: preferences/tests.rs::translation_ai_migration_runs_once_and_a_later_choice_sticks
	for _, selected := range []bool{false, true} {
		context := "was implicit " + strconv.FormatBool(selected)
		store := NewPreferencesStore(t.TempDir())
		store.platform.translationAIWasImplicit = selected
		legacy := migrateTestImplicitAITranslationLegacyDocument(t)
		legacy["revision"] = uint64(3)
		data := storeTestCompact(t, legacy)
		storeTestWrite(t, store.Path(), data)

		loaded := storeTestLoad(t, store)
		if loaded.Revision != 3 || loaded.Preferences.TranslationAI != selected || loaded.Preferences.TencentTmt.Enabled != !selected || !loaded.Preferences.TranslationAIMigrated {
			t.Errorf("%s: read %v %v %v", context, loaded.Preferences.TranslationAI, loaded.Preferences.TencentTmt.Enabled, loaded.Preferences.TranslationAIMigrated)
		}
		storeTestSameSnapshot(t, storeTestLoad(t, store), loaded, context)
		if string(storeTestRead(t, store.Path())) != string(data) {
			t.Errorf("%s: the file changed on reading", context)
		}

		// A writer without the marker still gets it saved, or the next read would select AI again.
		none := storeTestTree(t, loaded.Preferences)
		delete(none, "translation_ai")
		storeTestObject(t, none, "tencent_tmt")["enabled"] = false
		none["candidate_translation_single_sense"] = true
		migrateTestDelete(t, none, "translation_ai_migrated", true)
		nonePreferences := storeTestMustFromTree(t, none)
		if nonePreferences.TranslationAIMigrated {
			t.Fatalf("%s: the writer has the marker", context)
		}
		saved := storeTestSave(t, store, 3, nonePreferences)
		if !saved.Preferences.TranslationAIMigrated {
			t.Errorf("%s: the save dropped the marker", context)
		}
		onDisk := storeTestParse(t, storeTestRead(t, store.Path()))
		if storeTestMember(onDisk, "preferences", "translation_ai_migrated") != true {
			t.Errorf("%s: the marker is not on disk", context)
		}
		reloaded := storeTestLoad(t, store)
		storeTestSameSnapshot(t, reloaded, saved, context)
		if reloaded.Preferences.TranslationAI {
			t.Errorf("%s: AI translation selected again", context)
		}
	}
}

// migrateTestKeyboardRerankerLegacyDocument is keyboard_reranker_legacy_document: a document from before the default became enhanced, neural_keyboard stored as the old default false and no marker.
func migrateTestKeyboardRerankerLegacyDocument(t *testing.T) map[string]any {
	t.Helper()
	legacy := map[string]any{"format_version": uint64(1), "revision": uint64(0), "preferences": storeTestTree(t, DefaultPreferences())}
	preferences := storeTestObject(t, legacy, "preferences")
	storeTestObject(t, preferences, "sentence_association")["neural_keyboard"] = false
	migrateTestDelete(t, preferences, "keyboard_reranker_migrated", true)
	return legacy
}

func TestMigrateKeyboardRerankerSettleTurnsOnStandardButKeepsOff(t *testing.T) {
	// rust: preferences/tests.rs::keyboard_reranker_settle_turns_on_standard_but_keeps_off
	tree := storeTestObject(t, migrateTestKeyboardRerankerLegacyDocument(t), "preferences")
	legacy := storeTestMustFromTree(t, tree)
	if legacy.KeyboardRerankerMigrated || legacy.SentenceAssociation.NeuralKeyboard {
		t.Fatal("the legacy document is not legacy")
	}
	standard := legacy
	migrateKeyboardRerankerDefault(&standard)
	if !standard.SentenceAssociation.NeuralKeyboard || !standard.KeyboardRerankerMigrated {
		t.Errorf("standard %+v", standard.SentenceAssociation)
	}
	standard.SentenceAssociation.NeuralKeyboard = false
	migrateKeyboardRerankerDefault(&standard)
	if standard.SentenceAssociation.NeuralKeyboard {
		t.Error("a later standard was undone")
	}
	off := legacy
	off.SentenceAssociation.WordLattice = false
	migrateKeyboardRerankerDefault(&off)
	if off.SentenceAssociation.NeuralKeyboard || off.SentenceAssociation.WordLattice || !off.KeyboardRerankerMigrated {
		t.Errorf("off %+v", off.SentenceAssociation)
	}
	enhanced := legacy
	enhanced.SentenceAssociation.NeuralKeyboard = true
	migrateKeyboardRerankerDefault(&enhanced)
	if !enhanced.SentenceAssociation.NeuralKeyboard {
		t.Error("enhanced was turned off")
	}
}

func TestMigrateReleasedDocumentsReadAsEnhanced(t *testing.T) {
	// rust: preferences/tests.rs::released_documents_read_as_enhanced
	for _, release := range storeTestReleasedDocuments(t) {
		store := NewPreferencesStore(t.TempDir())
		storeTestWrite(t, store.Path(), release.document)
		loaded := storeTestLoad(t, store)
		if !loaded.Preferences.SentenceAssociation.NeuralKeyboard || !loaded.Preferences.KeyboardRerankerMigrated {
			t.Errorf("%s: not enhanced", release.name)
		}
		if string(storeTestRead(t, store.Path())) != string(release.document) {
			t.Errorf("%s: the file changed on reading", release.name)
		}
	}
}

func TestMigrateKeyboardRerankerMigrationRunsOnceAndAnExplicitStandardSticks(t *testing.T) {
	// rust: preferences/tests.rs::keyboard_reranker_migration_runs_once_and_an_explicit_standard_sticks
	store := NewPreferencesStore(t.TempDir())
	legacy := migrateTestKeyboardRerankerLegacyDocument(t)
	legacy["revision"] = uint64(3)
	data := storeTestCompact(t, legacy)
	storeTestWrite(t, store.Path(), data)

	loaded := storeTestLoad(t, store)
	if loaded.Revision != 3 || !loaded.Preferences.SentenceAssociation.NeuralKeyboard || !loaded.Preferences.KeyboardRerankerMigrated {
		t.Errorf("read %d %+v", loaded.Revision, loaded.Preferences.SentenceAssociation)
	}
	storeTestSameSnapshot(t, storeTestLoad(t, store), loaded, "second read")
	if string(storeTestRead(t, store.Path())) != string(data) {
		t.Error("the file changed on reading")
	}

	standard := storeTestTree(t, loaded.Preferences)
	storeTestObject(t, standard, "sentence_association")["neural_keyboard"] = false
	migrateTestDelete(t, standard, "keyboard_reranker_migrated", true)
	standardPreferences := storeTestMustFromTree(t, standard)
	if standardPreferences.KeyboardRerankerMigrated {
		t.Fatal("the writer has the marker")
	}
	saved := storeTestSave(t, store, 3, standardPreferences)
	if !saved.Preferences.KeyboardRerankerMigrated {
		t.Error("the save dropped the marker")
	}
	onDisk := storeTestParse(t, storeTestRead(t, store.Path()))
	if storeTestMember(onDisk, "preferences", "keyboard_reranker_migrated") != true || storeTestMember(onDisk, "preferences", "sentence_association", "neural_keyboard") != false {
		t.Errorf("on disk %s", storeTestRead(t, store.Path()))
	}
	reloaded := storeTestLoad(t, store)
	storeTestSameSnapshot(t, reloaded, saved, "reload")
	if reloaded.Preferences.SentenceAssociation.NeuralKeyboard {
		t.Error("standard did not stick")
	}
	restored := storeTestSave(t, store, saved.Revision, DefaultPreferences())
	if !restored.Preferences.SentenceAssociation.NeuralKeyboard {
		t.Error("the defaults are not enhanced")
	}
}

func TestMigrateNewerValuesOnReadSettlesOnlyUnknownStrings(t *testing.T) {
	// settle_newer_values_on_read (preferences.rs:5362-5388) on the tree: unknown strings take the fallback, known strings and values that are not strings stay for the strict read to judge.
	document := storeTestParse(t, []byte(`{"preferences": {"wubi_profile": "wubi2030", "korean": {"layout": "future"}, "cantonese": {"input_method": "shuangpin"}}}`))
	if !migrateNewerValuesOnRead(document) {
		t.Error("no change reported")
	}
	storeTestSameTree(t, document, storeTestParse(t, []byte(`{"preferences": {"wubi_profile": "wubi86", "korean": {"layout": "dubeolsik"}, "cantonese": {"input_method": "shuangpin"}}}`)), "settled")
	kept := storeTestParse(t, []byte(`{"preferences": {"wubi_profile": 7, "korean": "romaja", "cantonese": {"input_method": "jyutping"}}}`))
	if migrateNewerValuesOnRead(kept) {
		t.Error("a change reported")
	}
	storeTestSameTree(t, kept, storeTestParse(t, []byte(`{"preferences": {"wubi_profile": 7, "korean": "romaja", "cantonese": {"input_method": "jyutping"}}}`)), "kept")
}

func TestMigrateTraditionalVariantReadRemovesOnlyUnknownVariantsWhereItApplies(t *testing.T) {
	// traditional_variant_read::settle (preferences/traditional_variant_read.rs:9-25).
	for _, c := range []struct {
		value   string
		applies bool
		removed bool
	}{
		{`"s2t"`, true, false}, {`"s2tw"`, true, false}, {`"s2twp"`, true, false},
		{`"s2hk"`, true, true}, {`1`, true, true}, {`null`, true, true},
		{`"s2hk"`, false, false},
	} {
		document := storeTestParse(t, []byte(`{"preferences": {"traditional_chinese_variant": `+c.value+`}}`))
		changed := migrateTraditionalVariantRead(document, c.applies)
		_, present := storeTestObject(t, document, "preferences")["traditional_chinese_variant"]
		if changed != c.removed || present == c.removed {
			t.Errorf("%s applies %v: changed %v, present %v", c.value, c.applies, changed, present)
		}
	}
}

func TestMigrateRetireUnavailableVolcengineModels(t *testing.T) {
	// retire_unavailable_volcengine_models (preferences.rs:3101-3122): the polish model, the AI model and the Ark slot, each against its own endpoint.
	p := DefaultPreferences()
	p.VoiceInput.PolishProvider = "volcengine"
	p.VoiceInput.PolishEndpoint = ""
	p.VoiceInput.PolishModel = "doubao-seed-1.6-flash"
	p.AiAssistant.Provider = "volcengine"
	p.AiAssistant.Endpoint = ""
	p.AiAssistant.Model = "doubao-seed-1.6"
	p.AiAssistant.Models = map[string]string{"volcengine": "doubao-seed-1.6-flash"}
	p.AiAssistant.Endpoints = map[string]string{"volcengine": "https://gateway.example.test/v1"}
	migrateRetireUnavailableVolcengineModels(&p)
	if p.VoiceInput.PolishModel != "doubao-seed-2-0-mini-260428" || p.AiAssistant.Model != "doubao-seed-2-0-lite-260428" {
		t.Errorf("models %q %q", p.VoiceInput.PolishModel, p.AiAssistant.Model)
	}
	// The slot's own endpoint is another gateway, which may really serve the name.
	if p.AiAssistant.Models["volcengine"] != "doubao-seed-1.6-flash" {
		t.Errorf("slot %q", p.AiAssistant.Models["volcengine"])
	}
	p.AiAssistant.Endpoints["volcengine"] = "https://ark.cn-beijing.volces.com/api/v3"
	migrateRetireUnavailableVolcengineModels(&p)
	if p.AiAssistant.Models["volcengine"] != "doubao-seed-2-0-mini-260428" {
		t.Errorf("slot %q", p.AiAssistant.Models["volcengine"])
	}
}
