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
	e2eCodec                 account.E2ECodec
	scriptValidator          svc.ScriptModuleValidator
	wubiCodesEngine          svc.WubiCodesEngine
	emojiCatalogEngine       svc.EmojiCatalogEngine
	englishCompletions       svc.EnglishCompletionsEngine
	pronunciationEngine      svc.PronunciationEngine
	glossBreakdownEngine     svc.GlossBreakdownEngine
	learnedTranslation       svc.LearnedTranslationEngine
	dictionaryValidation     svc.DictionaryValidationEngine
	personalDictionary       svc.PersonalDictionaryEngine
	handwritingEngine        svc.HandwritingEngine
	snapshotVersion          svc.SnapshotVersionReader
	dictionaryHansEngine     svc.DictionaryHansEngine
	voiceHotwords            svc.VoiceHotwordsEngine
	dictionaryRequest        svc.DictionaryRequestEngine
	dictionaryMutation       svc.DictionaryMutationEngine
	dictionaryLearningCount  svc.DictionaryLearningCountEngine
	dictionaryLearningHabits svc.DictionaryLearningHabitsEngine
	dictionaryStateStream    svc.DictionaryStateStreamEngine
	dictionaryStateMerge     svc.DictionaryStateMergeEngine
	dictionaryHabitsMerge    svc.DictionaryHabitsMergeEngine
	maintenance              func(string, string, time.Duration) (io.Closer, error)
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
		e2eCodec:                 selected,
		scriptValidator:          selected,
		wubiCodesEngine:          selected,
		emojiCatalogEngine:       &engineEmojiCatalog{selected: selected},
		englishCompletions:       &engineEnglishCompletions{selected: selected},
		pronunciationEngine:      &enginePronunciation{selected: selected},
		glossBreakdownEngine:     &engineGlossBreakdown{selected: selected},
		learnedTranslation:       &engineLearnedTranslation{selected: selected},
		dictionaryValidation:     &engineDictionaryValidation{selected: selected},
		personalDictionary:       &enginePersonalDictionary{selected: selected},
		handwritingEngine:        &engineHandwriting{selected: selected},
		snapshotVersion:          &engineSnapshotVersion{selected: selected},
		dictionaryHansEngine:     &engineDictionaryHans{selected: selected},
		voiceHotwords:            &engineVoiceHotwords{selected: selected},
		dictionaryRequest:        selected,
		dictionaryMutation:       selected,
		dictionaryLearningCount:  selected,
		dictionaryLearningHabits: selected,
		dictionaryStateStream:    selected,
		dictionaryStateMerge:     selected,
		dictionaryHabitsMerge:    selected,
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

type enginePersonalDictionary struct{ selected *engine.Engine }

func (adapter *enginePersonalDictionary) UserDictionaryList(resources, userData, cache, dictionaries string, offset, limit uint32) ([]svc.PersonalDictionaryEntry, bool, error) {
	entries, more, err := adapter.selected.UserDictionaryList(resources, userData, cache, dictionaries, offset, limit)
	if err != nil {
		return nil, false, err
	}
	out := make([]svc.PersonalDictionaryEntry, len(entries))
	for i, entry := range entries {
		out[i] = svc.PersonalDictionaryEntry{Kind: entry.Kind, Key: entry.Key, Value: entry.Value, Weight: entry.Weight}
	}
	return out, more, nil
}

func (adapter *enginePersonalDictionary) UserDictionaryEdit(resources, userData, cache, dictionaries string, previous, replacement *svc.PersonalDictionaryEntry, requestID string) error {
	convert := func(entry *svc.PersonalDictionaryEntry) *engine.UserDictionaryEntry {
		if entry == nil {
			return nil
		}
		return &engine.UserDictionaryEntry{Kind: entry.Kind, Key: entry.Key, Value: entry.Value, Weight: entry.Weight}
	}
	return adapter.selected.UserDictionaryEdit(resources, userData, cache, dictionaries, convert(previous), convert(replacement), requestID)
}

func (adapter *enginePersonalDictionary) UserDictionaryReset(resources, userData, cache, dictionaries string) error {
	return adapter.selected.UserDictionaryReset(resources, userData, cache, dictionaries)
}

func (adapter *enginePersonalDictionary) DictionaryLearningCount(resources, userData, cache, dictionaries string) (uint64, *uint64, error) {
	return adapter.selected.DictionaryLearningCount(resources, userData, cache, dictionaries)
}

func (adapter *enginePersonalDictionary) DictionaryLearningHabits(resources, userData, cache, dictionaries string, stream func([]byte) bool) (uint64, error) {
	return adapter.selected.DictionaryLearningHabits(resources, userData, cache, dictionaries, stream)
}

func (adapter *enginePersonalDictionary) DictionaryStateStream(resources, userData, cache, dictionaries string, stream func([]byte) bool) error {
	return adapter.selected.DictionaryStateStream(resources, userData, cache, dictionaries, stream)
}

func (adapter *enginePersonalDictionary) DictionaryStateMerge(resources, userData, cache, dictionaries string, mainDictionary bool, maximumRecords uint32, stream func([]byte) int64) (string, error) {
	return adapter.selected.DictionaryStateMerge(resources, userData, cache, dictionaries, mainDictionary, maximumRecords, stream)
}

func (adapter *enginePersonalDictionary) DictionaryHabitsMerge(resources, userData, cache, dictionaries string, maximumRecords uint32, stream func([]byte) int64) (string, error) {
	return adapter.selected.DictionaryHabitsMerge(resources, userData, cache, dictionaries, maximumRecords, stream)
}

type engineHandwriting struct{ selected *engine.Engine }

func (adapter *engineHandwriting) HandwritingLocal(model string, strokes [][]svc.HandwritingPoint) ([]string, error) {
	converted := make([][]engine.HandwritingPoint, len(strokes))
	for i, stroke := range strokes {
		converted[i] = make([]engine.HandwritingPoint, len(stroke))
		for j, point := range stroke {
			converted[i][j] = engine.HandwritingPoint{X: point.X, Y: point.Y}
		}
	}
	return adapter.selected.HandwritingLocal(model, converted)
}

type engineSnapshotVersion struct{ selected *engine.Engine }

func (adapter *engineSnapshotVersion) PreviewLocalVersion(options []byte) (string, error) {
	paths, err := svc.SnapshotVersionPaths(options)
	if err != nil {
		return "", err
	}
	return adapter.selected.ReadSnapshotLocalVersion(paths)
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
