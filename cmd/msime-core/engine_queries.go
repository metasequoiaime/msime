//go:build !android

package main

import (
	"encoding/json"

	"msime/core/svc"
)

func (adapter *engineServices) EmojiCatalog(request []byte, resources string) (json.RawMessage, error) {
	return adapter.selected.EmojiCatalog(request, resources)
}
func (adapter *engineServices) EnglishCompletions(request []byte, resources string) (json.RawMessage, error) {
	return adapter.selected.EnglishCompletions(request, resources)
}
func (adapter *engineServices) Pronunciation(request []byte, resources string) (json.RawMessage, error) {
	return adapter.selected.Pronunciation(request, resources)
}
func (adapter *engineServices) GlossBreakdown(request []byte, resources string) (json.RawMessage, error) {
	return adapter.selected.GlossBreakdown(request, resources)
}
func (adapter *engineServices) ProcessCandidateGloss(request []byte, resources string) ([]byte, error) {
	value, err := adapter.selected.CandidateGloss(request, resources)
	if err != nil {
		return nil, err
	}
	return svc.OK(json.RawMessage(value)), nil
}
func (adapter *engineServices) LearnedTranslation(request []byte) (json.RawMessage, error) {
	return adapter.selected.LearnedTranslation(request)
}
func (adapter *engineServices) DictionaryHansEntries(request []byte, resources string) (json.RawMessage, error) {
	return adapter.selected.DictionaryHansEntries(request, resources)
}
