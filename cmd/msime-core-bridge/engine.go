package main

import (
	"encoding/json"
	"errors"
	"io"
	"time"

	"msime/core/account"
	"msime/core/engine"
	"msime/core/platform/linux"
	"msime/core/svc"
	msimeengine "msime/engine-go"
)

const engineEnvLibrary = "MSIME_ENGINE_LIB"

type engineProviders struct {
	e2eCodec             account.E2ECodec
	scriptValidator      svc.ScriptModuleValidator
	wubiCodesEngine      svc.WubiCodesEngine
	emojiCatalogEngine   svc.EmojiCatalogEngine
	englishCompletions   svc.EnglishCompletionsEngine
	pronunciationEngine  svc.PronunciationEngine
	glossBreakdownEngine svc.GlossBreakdownEngine
	learnedTranslation   svc.LearnedTranslationEngine
	dictionaryValidation svc.DictionaryValidationEngine
	dictionaryHansEngine svc.DictionaryHansEngine
	voiceHotwords        svc.VoiceHotwordsEngine
	dictionaryRequest    svc.DictionaryRequestEngine
	dictionaryMutation   svc.DictionaryMutationEngine
	maintenance          func(string, string, time.Duration) (io.Closer, error)
}

// 只有启动环境显式指定的库才会加载；显式空值或无效路径同样是启动失败，不猜测其他库路径。
func engineOpen(lookupEnv func(string) (string, bool)) (engineProviders, error) {
	path, set := lookupEnv(engineEnvLibrary)
	if !set {
		return engineProviders{}, nil
	}
	selected, err := engine.Open(path)
	if err != nil {
		return engineProviders{}, err
	}
	return engineProviders{
		e2eCodec:             selected,
		scriptValidator:      selected,
		wubiCodesEngine:      selected,
		emojiCatalogEngine:   &engineEmojiCatalog{selected: selected},
		englishCompletions:   &engineEnglishCompletions{selected: selected},
		pronunciationEngine:  &enginePronunciation{selected: selected},
		glossBreakdownEngine: &engineGlossBreakdown{selected: selected},
		learnedTranslation:   &engineLearnedTranslation{selected: selected},
		dictionaryValidation: &engineDictionaryValidation{selected: selected},
		dictionaryHansEngine: &engineDictionaryHans{selected: selected},
		voiceHotwords:        &engineVoiceHotwords{selected: selected},
		dictionaryRequest:    selected,
		dictionaryMutation:   selected,
		maintenance: func(userData, dictionaries string, timeout time.Duration) (io.Closer, error) {
			lease, err := selected.AcquireMaintenanceLease(userData, dictionaries, timeout)
			if err != nil {
				if errors.Is(err, msimeengine.StatusBusy) {
					return nil, errors.Join(linux.DataDirLeaseBusy, err)
				}
				return nil, err
			}
			return lease, nil
		},
	}, nil
}

type engineEmojiCatalog struct{ selected *engine.Engine }

func (adapter *engineEmojiCatalog) EmojiCatalog(request []byte, resources string) (json.RawMessage, error) {
	return adapter.selected.EmojiCatalog(json.RawMessage(request), resources)
}

type engineEnglishCompletions struct{ selected *engine.Engine }

func (adapter *engineEnglishCompletions) EnglishCompletions(request []byte, resources string) (json.RawMessage, error) {
	return adapter.selected.EnglishCompletions(json.RawMessage(request), resources)
}

type enginePronunciation struct{ selected *engine.Engine }

func (adapter *enginePronunciation) Pronunciation(request []byte, resources string) (json.RawMessage, error) {
	return adapter.selected.Pronunciation(json.RawMessage(request), resources)
}

type engineGlossBreakdown struct{ selected *engine.Engine }

func (adapter *engineGlossBreakdown) GlossBreakdown(request []byte, resources string) (json.RawMessage, error) {
	return adapter.selected.GlossBreakdown(json.RawMessage(request), resources)
}

type engineLearnedTranslation struct{ selected *engine.Engine }

func (adapter *engineLearnedTranslation) LearnedTranslation(request []byte) (json.RawMessage, error) {
	return adapter.selected.LearnedTranslation(json.RawMessage(request))
}

type engineDictionaryValidation struct{ selected *engine.Engine }

func (adapter *engineDictionaryValidation) UserDictionaryValidate(entry svc.DictionaryValidationEntry) (svc.DictionaryValidationEntry, error) {
	out, err := adapter.selected.UserDictionaryValidate(engine.UserDictionaryEntry{Kind: entry.Kind, Key: entry.Key, Value: entry.Value, Weight: entry.Weight})
	return svc.DictionaryValidationEntry{Kind: out.Kind, Key: out.Key, Value: out.Value, Weight: out.Weight}, err
}

type engineDictionaryHans struct{ selected *engine.Engine }

func (adapter *engineDictionaryHans) DictionaryHansEntries(text []byte, resources string) (json.RawMessage, error) {
	return adapter.selected.DictionaryHansEntries(json.RawMessage(text), resources)
}

type engineVoiceHotwords struct{ selected *engine.Engine }

func (adapter *engineVoiceHotwords) UserDictionaryList(resources, userData, cache, dictionaries string, offset, limit uint32) ([]svc.VoiceDictionaryEntry, bool, error) {
	entries, more, err := adapter.selected.UserDictionaryList(resources, userData, cache, dictionaries, offset, limit)
	if err != nil {
		return nil, false, err
	}
	result := make([]svc.VoiceDictionaryEntry, len(entries))
	for i, entry := range entries {
		result[i] = svc.VoiceDictionaryEntry{Kind: entry.Kind, Key: entry.Key, Value: entry.Value, Weight: entry.Weight}
	}
	return result, more, nil
}
