package voice

import (
	"testing"

	"msime/core/prefs"
)

func TestMobileVoiceProviderConfigurationResolvesLocalAndNetworkFields(t *testing.T) {
	preferences := prefs.DefaultPreferences()
	preferences.VoiceInput.ASRProvider = "local"
	preferences.VoiceInput.ASRModelPath = t.TempDir()
	local, ok := MobileVoiceProviderConfigurationFor(preferences)
	if !ok || local.Provider != "local" || local.RequestFormat != "local" || local.ModelPath != preferences.VoiceInput.ASRModelPath {
		t.Fatalf("local configuration = %+v, ok=%v", local, ok)
	}

	preferences.VoiceInput.ASRProvider = "openai"
	preferences.VoiceInput.ASRModelPath = ""
	preferences.VoiceInput.ASRToken = "synthetic-token"
	preferences.VoiceInput.ASREndpoint = ""
	preferences.VoiceInput.ASRModel = ""
	network, ok := MobileVoiceProviderConfigurationFor(preferences)
	if !ok || network.Provider != "openai" || network.Endpoint != "https://api.openai.com/v1/audio/transcriptions" || network.Model != "whisper-1" || network.Token != "synthetic-token" {
		t.Fatalf("network configuration = %+v, ok=%v", network, ok)
	}
}

func TestMobileVoicePolishConfigurationResolvesDefaults(t *testing.T) {
	preferences := prefs.DefaultPreferences()
	preferences.VoiceInput.PolishText = true
	preferences.VoiceInput.PolishProvider = "openai"
	preferences.VoiceInput.PolishEndpoint = ""
	preferences.VoiceInput.PolishModel = ""
	preferences.VoiceInput.PolishToken = "synthetic-token"
	polish, ok := MobileVoicePolishConfigurationFor(preferences)
	if !ok || polish.Endpoint != "https://api.openai.com/v1/chat/completions" || polish.Model != "gpt-4o-mini" || polish.Token != "synthetic-token" {
		t.Fatalf("polish configuration = %+v, ok=%v", polish, ok)
	}
}

func TestCredentialTestConfigResolvesSavedVoiceFields(t *testing.T) {
	preferences := prefs.DefaultPreferences()
	preferences.VoiceInput.ASRProvider = "openai"
	preferences.VoiceInput.ASREndpoint = ""
	preferences.VoiceInput.ASRModel = ""
	preferences.VoiceInput.ASRToken = ""
	preferences.VoiceInput.ASRTokens = map[string]string{"openai": "synthetic-key"}
	asr, ok := CredentialTestConfig(preferences, ProviderServiceASR)
	if !ok || asr["endpoint"] != "https://api.openai.com/v1/audio/transcriptions" || asr["model"] != "whisper-1" || asr["token"] != "synthetic-key" {
		t.Fatalf("asr = %#v, ok=%v", asr, ok)
	}

	preferences.VoiceInput.ASRProvider = "doubao"
	preferences.VoiceInput.DoubaoAuthMode = "legacy"
	preferences.VoiceInput.ASRAppKey = " app "
	doubao, ok := CredentialTestConfig(preferences, ProviderServiceASR)
	if !ok || doubao["auth_mode"] != "legacy" || doubao["app_id"] != "app" || doubao["resource_id"] != "volc.seedasr.sauc.duration" {
		t.Fatalf("doubao = %#v, ok=%v", doubao, ok)
	}

	for _, provider := range []string{"system", "local", "unknown"} {
		preferences.VoiceInput.ASRProvider = provider
		if _, ok := CredentialTestConfig(preferences, ProviderServiceASR); ok {
			t.Fatalf("provider %s unexpectedly resolved", provider)
		}
	}
}
