//go:build android && msime_engine_static

package main

import (
	"fmt"
	"io"
	"time"

	"msime/core/engine"
	"msime/core/input"
	"msime/core/svc"
)

// configureAndroidEngine 把 Android :core 的进程唯一 Engine 接到 Go service 的窄接口。
// 输入会话仍由后续 Android IPC 切片接入，这里先覆盖 svc 的词库、脚本和离线查询边界。
func configureAndroidEngine(deps *svc.Deps, path string) (*input.Registry, error) {
	if path == "" {
		return nil, fmt.Errorf("android core engine: linked Engine path is empty")
	}
	selected, err := engine.Open(path)
	if err != nil {
		return nil, fmt.Errorf("android core engine: %w", err)
	}
	installAndroidEngine(deps, selected)
	return selected.NewInputRegistry(), nil
}

func installAndroidEngine(deps *svc.Deps, selected *engine.Engine) {
	deps.E2ECodec = selected
	deps.ScriptModuleValidator = selected
	deps.DictionaryRequestEngine = selected
	deps.DictionaryMutationEngine = selected
	deps.DictionaryLearningCountEngine = selected
	deps.EmojiCatalogEngine = &androidEngineServices{selected}
	deps.EnglishCompletionsEngine = &androidEngineServices{selected}
	deps.PronunciationEngine = &androidEngineServices{selected}
	deps.GlossBreakdownEngine = &androidEngineServices{selected}
	deps.CandidateGlossProcessor = &androidEngineServices{selected}
	deps.LearnedTranslationEngine = &androidEngineServices{selected}
	deps.DictionaryHansEngine = &androidEngineServices{selected}
	deps.WubiCodesEngine = selected
	deps.VoiceHotwordsEngine = &androidEngineServices{selected}
	deps.PersonalDictionaryEngine = &androidPersonalEngine{selected}
	deps.AcquireMaintenanceLease = func(userData, dictionaries string, timeout time.Duration) (io.Closer, error) {
		return selected.AcquireMaintenanceLease(userData, dictionaries, timeout)
	}
}

type androidEngineServices struct{ selected *engine.Engine }

func (adapter *androidEngineServices) UserDictionaryList(resources, userData, cache, dictionaries string, offset, limit uint32) ([]svc.VoiceDictionaryEntry, bool, error) {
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

type androidPersonalEngine struct{ selected *engine.Engine }

func (adapter *androidPersonalEngine) UserDictionaryList(resources, userData, cache, dictionaries string, offset, limit uint32) ([]svc.PersonalDictionaryEntry, bool, error) {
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

func (adapter *androidPersonalEngine) UserDictionaryEdit(resources, userData, cache, dictionaries string, previous, replacement *svc.PersonalDictionaryEntry, requestID string) error {
	convert := func(entry *svc.PersonalDictionaryEntry) *engine.UserDictionaryEntry {
		if entry == nil {
			return nil
		}
		return &engine.UserDictionaryEntry{Kind: entry.Kind, Key: entry.Key, Value: entry.Value, Weight: entry.Weight}
	}
	return adapter.selected.UserDictionaryEdit(resources, userData, cache, dictionaries, convert(previous), convert(replacement), requestID)
}

func (adapter *androidPersonalEngine) UserDictionaryReset(resources, userData, cache, dictionaries string) error {
	return adapter.selected.UserDictionaryReset(resources, userData, cache, dictionaries)
}

func (adapter *androidPersonalEngine) DictionaryLearningCount(resources, userData, cache, dictionaries string) (uint64, *uint64, error) {
	return adapter.selected.DictionaryLearningCount(resources, userData, cache, dictionaries)
}

func (adapter *androidPersonalEngine) DictionaryLearningHabits(resources, userData, cache, dictionaries string, stream func([]byte) bool) (uint64, error) {
	return adapter.selected.DictionaryLearningHabits(resources, userData, cache, dictionaries, stream)
}

func (adapter *androidPersonalEngine) DictionaryStateStream(resources, userData, cache, dictionaries string, stream func([]byte) bool) error {
	return adapter.selected.DictionaryStateStream(resources, userData, cache, dictionaries, stream)
}

func (adapter *androidPersonalEngine) DictionaryStateMerge(resources, userData, cache, dictionaries string, mainDictionary bool, maximumRecords uint32, stream func([]byte) int64) (string, error) {
	return adapter.selected.DictionaryStateMerge(resources, userData, cache, dictionaries, mainDictionary, maximumRecords, stream)
}

func (adapter *androidPersonalEngine) DictionaryHabitsMerge(resources, userData, cache, dictionaries string, maximumRecords uint32, stream func([]byte) int64) (string, error) {
	return adapter.selected.DictionaryHabitsMerge(resources, userData, cache, dictionaries, maximumRecords, stream)
}
