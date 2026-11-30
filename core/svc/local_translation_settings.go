package svc

import (
	"encoding/json"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/prefs"
	"msime/core/wire"
)

const localTranslationSettingsRequestLimit = 16 * 1024

func init() { addArea("local_translation_settings", localTranslationSettingsRegister) }

func localTranslationSettingsRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "local_translation_settings", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, localTranslationSettings)
}

func localTranslationSettings(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > localTranslationSettingsRequestLimit {
		return Err("local_translation_invalid_input", nil)
	}
	var request struct {
		sjson.DenyUnknownFields
		Directory string                          `json:"directory"`
		Update    *localTranslationSettingsUpdate `json:"update"`
	}
	if err := sjson.Unmarshal(r.Params, &request); err != nil || !pathtrust.IsAbs(request.Directory) {
		return Err("local_translation_invalid_input", nil)
	}
	if request.Update != nil && !localTranslationSettingsHasFields(r.Params, "directory", "update") {
		return Err("local_translation_invalid_input", nil)
	}
	store := prefs.NewPreferencesStore(request.Directory)
	if request.Update == nil {
		snapshot, err := store.Load()
		if err != nil {
			return Err(err.Error(), nil)
		}
		return OK(localTranslationSettingsValue(snapshot))
	}
	if !localTranslationSettingsUpdateHasFields(r.Params) {
		return Err("local_translation_invalid_input", nil)
	}
	snapshot, err := store.Load()
	if err != nil {
		return Err(err.Error(), nil)
	}
	if snapshot.Revision != request.Update.ExpectedRevision {
		return Err((&prefs.PreferencesError{Kind: prefs.PreferencesConflict}).Error(), nil)
	}
	if err := prefs.ApplyLocalTranslationSelection(&snapshot.Preferences, prefs.LocalTranslationPreferences{
		Enabled:        request.Update.Enabled,
		TargetLanguage: request.Update.TargetLanguage,
	}); err != nil {
		return Err(err.Error(), nil)
	}
	saved, err := store.Save(request.Update.ExpectedRevision, snapshot.Preferences)
	if err != nil {
		return Err(err.Error(), nil)
	}
	return OK(localTranslationSettingsValue(saved))
}

type localTranslationSettingsUpdate struct {
	sjson.DenyUnknownFields
	ExpectedRevision uint64 `json:"expected_revision"`
	Enabled          bool   `json:"enabled"`
	TargetLanguage   string `json:"target_language"`
}

func localTranslationSettingsValue(snapshot prefs.PreferencesSnapshot) map[string]any {
	return map[string]any{
		"revision":          snapshot.Revision,
		"local_translation": snapshot.Preferences.LocalTranslation,
	}
}

func localTranslationSettingsHasFields(data []byte, fields ...string) bool {
	var members map[string]json.RawMessage
	if sjson.Unmarshal(data, &members) != nil {
		return false
	}
	for _, field := range fields {
		if raw, ok := members[field]; !ok || len(raw) == 0 {
			return false
		}
	}
	return true
}

func localTranslationSettingsUpdateHasFields(data []byte) bool {
	var members map[string]json.RawMessage
	if sjson.Unmarshal(data, &members) != nil {
		return false
	}
	update, ok := members["update"]
	if !ok {
		return false
	}
	return localTranslationSettingsHasFields(update, "expected_revision", "enabled", "target_language")
}
