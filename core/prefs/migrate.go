package prefs

import (
	"runtime"
	"strings"
)

// The read migrations the store applies to every document it reads, in the order decode_document runs them (crates/client-core/src/preferences.rs:4566-4606): on the raw tree settle_newer_values_on_read (:5362-5388) and traditional_variant_read::settle (preferences/traditional_variant_read.rs), and after the document was read and validated retire_unavailable_asr_model (:1845-1852, VoiceInputPreferences.RetireUnavailableASRModel), retire_unavailable_volcengine_models (:3101-3122), settle_smart_punctuation_default (:3042-3054), settle_translation_ai_selection (:3061-3087) and settle_keyboard_reranker_default (:3090-3099). Each changes only what was read: the file keeps its bytes until the next real save, and every read until then gives the same result. The one-time ones set a marker the save keeps (saveLocked), so they run once.

// migratePlatform is what the read migrations ask of the platform: SMART_PUNCTUATION_WAS_OFF_BY_DEFAULT (macOS and Windows, preferences.rs:3040), TRANSLATION_AI_WAS_IMPLICIT (Android and iOS, :3059) and traditional_variant_read::FALLS_BACK_ON_READ (Android). A store reads with the platform it runs on; tests set the others.
type migratePlatform struct {
	smartPunctuationWasOffByDefault bool
	translationAIWasImplicit        bool
	traditionalVariantFallsBack     bool
}

// migrateThisPlatform is the migratePlatform of runtime.GOOS.
func migrateThisPlatform() migratePlatform {
	return migratePlatform{
		smartPunctuationWasOffByDefault: preferencesSmartPunctuationWasOffByDefault(),
		translationAIWasImplicit:        preferencesTranslationAIWasImplicit(),
		traditionalVariantFallsBack:     migrateTraditionalVariantFallsBackOnRead(),
	}
}

// migrateTraditionalVariantFallsBackOnRead is traditional_variant_read::FALLS_BACK_ON_READ: only Android normalizes the traditional variant when it reads a whole document.
func migrateTraditionalVariantFallsBackOnRead() bool {
	return runtime.GOOS == "android"
}

// migrateNewerValuesOnRead is settle_newer_values_on_read (preferences.rs:5362-5388): in document (the whole document as sjson reads any) a scalar a newer version may write is replaced by this version's fallback so one key does not make the whole document unreadable: an unknown wubi_profile string reads as wubi86, an unknown korean.layout as dubeolsik, an unknown cantonese.input_method as jyutping. Only for reading the disk; a submission is still checked strictly by the enums. It reports whether it changed the tree.
func migrateNewerValuesOnRead(document any) bool {
	changed := false
	settle := func(fallback string, known func(string) bool, keys ...string) {
		parent, ok := unknownLookup(document, keys[:len(keys)-1]...)
		if !ok {
			return
		}
		object, ok := parent.(map[string]any)
		if !ok {
			return
		}
		value, ok := object[keys[len(keys)-1]].(string)
		if ok && !known(value) {
			object[keys[len(keys)-1]] = fallback
			changed = true
		}
	}
	settle("wubi86", func(value string) bool {
		_, ok := ParseWubiProfile(value)
		return ok
	}, "preferences", "wubi_profile")
	settle("dubeolsik", func(value string) bool { return value == "dubeolsik" || value == "romaja" }, "preferences", "korean", "layout")
	settle("jyutping", func(value string) bool { return value == "jyutping" || value == "shuangpin" }, "preferences", "cantonese", "input_method")
	return changed
}

// migrateTraditionalVariantRead is traditional_variant_read::settle (preferences/traditional_variant_read.rs:9-25): when applies (Android), a traditional_chinese_variant member of the preferences object that is not one of s2t, s2tw and s2twp is removed, so a strict read does not reject the document and leave an older session's Taiwan variant in place; the missing variant reads as the default s2t, and the unknown value disappears at the next save. It reports whether it changed the tree.
func migrateTraditionalVariantRead(document any, applies bool) bool {
	if !applies {
		return false
	}
	node, ok := unknownLookup(document, "preferences")
	if !ok {
		return false
	}
	preferences, ok := node.(map[string]any)
	if !ok {
		return false
	}
	value, present := preferences["traditional_chinese_variant"]
	if !present {
		return false
	}
	switch value {
	case "s2t", "s2tw", "s2twp":
		return false
	}
	delete(preferences, "traditional_chinese_variant")
	return true
}

// migrateAfterRead runs the migrations of a document that was read and validated, in decode_document's order (preferences.rs:4588-4602).
func migrateAfterRead(p *Preferences, platform migratePlatform) {
	p.VoiceInput.RetireUnavailableASRModel()
	migrateRetireUnavailableVolcengineModels(p)
	migrateSmartPunctuationDefault(p, platform.smartPunctuationWasOffByDefault)
	migrateTranslationAISelection(p, platform.translationAIWasImplicit)
	migrateKeyboardRerankerDefault(p)
}

// migrateSmartPunctuationDefault is Preferences::settle_smart_punctuation_default (preferences.rs:3042-3054): a document without smart_punctuation_migrated was written before smart punctuation became on by default. Where it used to be off (wasOffByDefault: macOS and Windows) smart punctuation, the repeat-to-Chinese, after-digit and after-letter switches are turned on; space conversion is left alone. On every platform the marker is set, so a later read does not do it again and a later off stays off.
func migrateSmartPunctuationDefault(p *Preferences, wasOffByDefault bool) {
	if p.SmartPunctuationMigrated {
		return
	}
	if wasOffByDefault {
		p.SmartPunctuation = true
		p.SmartPunctuationRepeat = true
		p.SmartPunctuationDirectDigit = true
		p.SmartPunctuationDirectLetter = true
	}
	p.SmartPunctuationMigrated = true
}

// migrateTranslationAISelection is Preferences::settle_translation_ai_selection (preferences.rs:3061-3087): a document without translation_ai_migrated was written before AI translation became an explicit choice. Where it was implicit (wasImplicit: Android and iOS), a device with AI assistance on and its provider, endpoint and model filled in, no AI translation or account translation chosen, NiuTrans and custom translation off, and Tencent still on but without both usable credentials was translating candidates with AI: translation_ai is turned on and the credential-less Tencent off, as choosing AI on the settings page writes it. Tencent off means the user once chose no online translation on the old page, which stays. The token is not checked: iOS keeps it in the keychain. On every platform the marker is set.
func migrateTranslationAISelection(p *Preferences, wasImplicit bool) {
	if p.TranslationAIMigrated {
		return
	}
	tencentUnconfigured := p.TencentTmt.Enabled && !(UsableCredential(p.TencentTmt.SecretID) && UsableCredential(p.TencentTmt.SecretKey))
	ai := p.AiAssistant
	aiConfigured := strings.TrimSpace(ai.Provider) != "" && strings.TrimSpace(ai.Endpoint) != "" && strings.TrimSpace(ai.Model) != ""
	if wasImplicit && ai.Enabled && aiConfigured && !p.TranslationAI && !p.TranslationAccount && !p.Niutrans.Enabled && !p.CustomTranslation.Enabled && tencentUnconfigured {
		p.TranslationAI = true
		p.TencentTmt.Enabled = false
	}
	p.TranslationAIMigrated = true
}

// migrateKeyboardRerankerDefault is Preferences::settle_keyboard_reranker_default (preferences.rs:3090-3099): a document without keyboard_reranker_migrated was written while sentence_association.neural_keyboard defaulted off and was always written. With the word lattice on (standard or enhanced) the keystroke reranker is turned on; the lattice off is the user's explicit off and stays. Either way the marker is set, so a later choice of standard stays.
func migrateKeyboardRerankerDefault(p *Preferences) {
	if p.KeyboardRerankerMigrated {
		return
	}
	if p.SentenceAssociation.WordLattice {
		p.SentenceAssociation.NeuralKeyboard = true
	}
	p.KeyboardRerankerMigrated = true
}

// migrateRetireUnavailableVolcengineModels is Preferences::retire_unavailable_volcengine_models (preferences.rs:3101-3122): under the Volcengine Ark preset a retired model name (RetiredVolcengineModels) is replaced by its successor in the polish model, the AI assistant's current model and the model remembered in the Ark slot, each judged against its own endpoint (VolcengineSuccessorModel). Any other model is left alone; the AI model is renamed rather than cleared, because an empty model reads as unconfigured.
func migrateRetireUnavailableVolcengineModels(p *Preferences) {
	voice := &p.VoiceInput
	if voice.PolishProvider == "volcengine" {
		if successor, ok := VolcengineSuccessorModel(voice.PolishEndpoint, voice.PolishModel); ok {
			voice.PolishModel = successor
		}
	}
	ai := &p.AiAssistant
	if ai.Provider == "volcengine" {
		if successor, ok := VolcengineSuccessorModel(ai.Endpoint, ai.Model); ok {
			ai.Model = successor
		}
	}
	slotEndpoint := ai.Endpoints["volcengine"]
	if slot, ok := ai.Models["volcengine"]; ok {
		if successor, ok := VolcengineSuccessorModel(slotEndpoint, slot); ok {
			ai.Models["volcengine"] = successor
		}
	}
}
