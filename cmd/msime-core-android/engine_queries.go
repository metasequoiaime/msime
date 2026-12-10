//go:build android && msime_engine_static

package main

import (
	"encoding/json"

	"msime/core/svc"
)

func (adapter *androidEngineServices) EmojiCatalog(request []byte, resources string) (json.RawMessage, error) {
	return adapter.selected.EmojiCatalog(request, resources)
}

func (adapter *androidEngineServices) EnglishCompletions(request []byte, resources string) (json.RawMessage, error) {
	return adapter.selected.EnglishCompletions(request, resources)
}

func (adapter *androidEngineServices) Pronunciation(request []byte, resources string) (json.RawMessage, error) {
	return adapter.selected.Pronunciation(request, resources)
}

func (adapter *androidEngineServices) GlossBreakdown(request []byte, resources string) (json.RawMessage, error) {
	return adapter.selected.GlossBreakdown(request, resources)
}

func (adapter *androidEngineServices) ProcessCandidateGloss(request []byte, resources string) ([]byte, error) {
	value, err := adapter.selected.CandidateGloss(request, resources)
	if err != nil {
		return nil, err
	}
	return svc.OK(json.RawMessage(value)), nil
}

func (adapter *androidEngineServices) LearnedTranslation(request []byte) (json.RawMessage, error) {
	return adapter.selected.LearnedTranslation(request)
}

func (adapter *androidEngineServices) DictionaryHansEntries(request []byte, resources string) (json.RawMessage, error) {
	return adapter.selected.DictionaryHansEntries(request, resources)
}
