package main

import (
	"errors"
	"io"
	"time"

	"msime/core/engine"
	"msime/core/platform/linux"
	"msime/core/svc"
	msimeengine "msime/engine-go"
)

func installEngine(deps *svc.Deps, selected *engine.Engine) {
	deps.E2ECodec = selected
	deps.ScriptModuleValidator = selected
	deps.DictionaryRequestEngine = selected
	deps.DictionaryMutationEngine = selected
	deps.DictionaryLearningCountEngine = selected
	deps.EmojiCatalogEngine = &engineServices{selected}
	deps.EnglishCompletionsEngine = &engineServices{selected}
	deps.PronunciationEngine = &engineServices{selected}
	deps.GlossBreakdownEngine = &engineServices{selected}
	deps.LearnedTranslationEngine = &engineServices{selected}
	deps.DictionaryHansEngine = &engineServices{selected}
	deps.WubiCodesEngine = selected
	deps.VoiceHotwordsEngine = &engineServices{selected}
	deps.DictionaryValidationEngine = &engineServices{selected}
	deps.PersonalDictionaryEngine = &personalEngine{selected}
	deps.AcquireMaintenanceLease = func(userData, dictionaries string, timeout time.Duration) (io.Closer, error) {
		lease, err := selected.AcquireMaintenanceLease(userData, dictionaries, timeout)
		if errors.Is(err, msimeengine.StatusBusy) {
			return nil, errors.Join(linux.DataDirLeaseBusy, err)
		}
		return lease, err
	}
}

type engineServices struct{ selected *engine.Engine }

func (adapter *engineServices) UserDictionaryList(resources, userData, cache, dictionaries string, offset, limit uint32) ([]svc.VoiceDictionaryEntry, bool, error) {
	entries, more, err := adapter.selected.UserDictionaryList(resources, userData, cache, dictionaries, offset, limit)
	if err != nil {
		return nil, false, err
	}
	out := make([]svc.VoiceDictionaryEntry, len(entries))
	for i, entry := range entries {
		out[i] = svc.VoiceDictionaryEntry{Kind: entry.Kind, Key: entry.Key, Value: entry.Value, Weight: entry.Weight}
	}
	return out, more, nil
}
func (adapter *engineServices) UserDictionaryValidate(entry svc.DictionaryValidationEntry) (svc.DictionaryValidationEntry, error) {
	out, err := adapter.selected.UserDictionaryValidate(engine.UserDictionaryEntry{Kind: entry.Kind, Key: entry.Key, Value: entry.Value, Weight: entry.Weight})
	return svc.DictionaryValidationEntry{Kind: out.Kind, Key: out.Key, Value: out.Value, Weight: out.Weight}, err
}

// 个人词条和热词的结果模型不同，适配类型分别满足业务端口，不把原生库类型带进 svc。
type personalEngine struct{ selected *engine.Engine }

func (adapter *personalEngine) UserDictionaryList(resources, userData, cache, dictionaries string, offset, limit uint32) ([]svc.PersonalDictionaryEntry, bool, error) {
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
func (adapter *personalEngine) UserDictionaryEdit(resources, userData, cache, dictionaries string, previous, replacement *svc.PersonalDictionaryEntry, requestID string) error {
	convert := func(entry *svc.PersonalDictionaryEntry) *engine.UserDictionaryEntry {
		if entry == nil {
			return nil
		}
		return &engine.UserDictionaryEntry{Kind: entry.Kind, Key: entry.Key, Value: entry.Value, Weight: entry.Weight}
	}
	return adapter.selected.UserDictionaryEdit(resources, userData, cache, dictionaries, convert(previous), convert(replacement), requestID)
}
func (adapter *personalEngine) UserDictionaryReset(resources, userData, cache, dictionaries string) error {
	return adapter.selected.UserDictionaryReset(resources, userData, cache, dictionaries)
}

func (adapter *personalEngine) DictionaryLearningCount(resources, userData, cache, dictionaries string) (uint64, *uint64, error) {
	return adapter.selected.DictionaryLearningCount(resources, userData, cache, dictionaries)
}

func (adapter *personalEngine) DictionaryLearningHabits(resources, userData, cache, dictionaries string, stream func([]byte) bool) (uint64, error) {
	return adapter.selected.DictionaryLearningHabits(resources, userData, cache, dictionaries, stream)
}

func (adapter *personalEngine) DictionaryStateStream(resources, userData, cache, dictionaries string, stream func([]byte) bool) error {
	return adapter.selected.DictionaryStateStream(resources, userData, cache, dictionaries, stream)
}

func (adapter *personalEngine) DictionaryStateMerge(resources, userData, cache, dictionaries string, mainDictionary bool, maximumRecords uint32, stream func([]byte) int64) (string, error) {
	return adapter.selected.DictionaryStateMerge(resources, userData, cache, dictionaries, mainDictionary, maximumRecords, stream)
}

func (adapter *personalEngine) DictionaryHabitsMerge(resources, userData, cache, dictionaries string, maximumRecords uint32, stream func([]byte) int64) (string, error) {
	return adapter.selected.DictionaryHabitsMerge(resources, userData, cache, dictionaries, maximumRecords, stream)
}
