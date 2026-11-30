package svc

import (
	"path/filepath"

	"msime/core/prefs"
	"msime/core/providers/voice"
	"msime/core/wire"
)

const mobileVoiceConfigurationDirectoryLimit = 16 * 1024

func init() { addArea("mobile_voice_configuration", mobileVoiceConfigurationRegister) }

func mobileVoiceConfigurationRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "mobile_voice_configuration", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "directory", Enc: wire.EncText}}}, mobileVoiceConfiguration)
}

type mobileVoiceConfigurationValue struct {
	Provider        *voice.MobileVoiceProviderConfiguration `json:"provider"`
	Polish          *voice.MobileVoicePolishConfiguration   `json:"polish"`
	PunctuationMode string                                  `json:"punctuationMode"`
}

func mobileVoiceConfiguration(r *Request) []byte {
	var directory string
	if failure := r.Parse(&directory); failure != nil || len(directory) == 0 || len(directory) > mobileVoiceConfigurationDirectoryLimit || !filepath.IsAbs(directory) {
		return Err("invalid preferences directory", nil)
	}
	snapshot, err := prefs.NewPreferencesStore(directory).Load()
	if err != nil {
		return Err("preferences unavailable", nil)
	}
	provider, _ := voice.MobileVoiceProviderConfigurationFor(snapshot.Preferences)
	polish, _ := voice.MobileVoicePolishConfigurationFor(snapshot.Preferences)
	return OK(mobileVoiceConfigurationValue{
		Provider:        provider,
		Polish:          polish,
		PunctuationMode: voice.ParsePunctuationMode(snapshot.Preferences.VoiceInput.PunctuationMode).String(),
	})
}
