package prefs

import (
	"strings"

	"msime/core/base/weburl"
)

// The credentials of a preferences document and the diagnostic snapshot that hides them: Preferences::credential_slots and redacted_for_diagnostics (preferences.rs:3737-3860), REDACTED, CredentialSlot, is_sensitive_key, DIAGNOSTIC_ENDPOINTS, diagnostic_endpoint and redact_sensitive_keys (:5732-5792).

// Redacted is REDACTED (preferences.rs:5732-5733), the value a credential is replaced with in a diagnostic snapshot, as the server's check requires.
const Redacted = "<redacted>"

// CredentialSlot is CredentialSlot (preferences.rs:5735-5739): one credential field of a Preferences, a text field or a map of one text per provider. Exactly one of Text and Map is set; both point into the Preferences CredentialSlots was called on.
type CredentialSlot struct {
	Path string
	Text *string
	Map  *map[string]string
}

// CredentialSlots is Preferences::credential_slots (preferences.rs:3737-3809): every service credential (tokens, keys, application ids) by its path in the document. Restoring defaults keeps exactly these, the diagnostic snapshot replaces them with Redacted, and the tests check by field name that a new credential-like field is listed here.
func (p *Preferences) CredentialSlots() [17]CredentialSlot {
	text := func(path string, field *string) CredentialSlot { return CredentialSlot{Path: path, Text: field} }
	table := func(path string, field *map[string]string) CredentialSlot {
		return CredentialSlot{Path: path, Map: field}
	}
	return [17]CredentialSlot{
		text("voice_input.asr_app_key", &p.VoiceInput.ASRAppKey),
		text("voice_input.asr_token", &p.VoiceInput.ASRToken),
		table("voice_input.asr_tokens", &p.VoiceInput.ASRTokens),
		text("voice_input.polish_token", &p.VoiceInput.PolishToken),
		table("voice_input.polish_tokens", &p.VoiceInput.PolishTokens),
		text("ai_assistant.token", &p.AiAssistant.Token),
		table("ai_assistant.tokens", &p.AiAssistant.Tokens),
		text("custom_translation.api_key", &p.CustomTranslation.APIKey),
		text("tencent_tmt.secret_id", &p.TencentTmt.SecretID),
		text("tencent_tmt.secret_key", &p.TencentTmt.SecretKey),
		text("aliyun_translation.access_key_id", &p.AliyunTranslation.AccessKeyID),
		text("aliyun_translation.access_key_secret", &p.AliyunTranslation.AccessKeySecret),
		text("niutrans.app_id", &p.Niutrans.AppID),
		text("niutrans.apikey", &p.Niutrans.APIKey),
		text("cloud_clipboard_relay.token", &p.CloudClipboardRelay.Token),
		text("cloud_clipboard_webdav.password", &p.CloudClipboardWebDav.Password),
		text("dictionary_sync_webdav.password", &p.DictionarySyncWebDav.Password),
	}
}

// IsSensitiveKey is is_sensitive_key (preferences.rs:5741-5749): the member names the server (POST /v1/users/me/diagnostics) requires to be Redacted, (?i)token|secret|password|api_key|key$.
func IsSensitiveKey(name string) bool {
	name = preferencesASCIILower(name)
	return strings.Contains(name, "token") || strings.Contains(name, "secret") || strings.Contains(name, "password") || strings.Contains(name, "api_key") || strings.HasSuffix(name, "key")
}

// preferencesASCIILower is str::to_ascii_lowercase: only A-Z change.
func preferencesASCIILower(value string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}, value)
}

// preferencesDiagnosticEndpoints is DIAGNOSTIC_ENDPOINTS (preferences.rs:5751-5760): the service addresses a user can fill in, as paths of the snapshot.
var preferencesDiagnosticEndpoints = [7][]string{
	{"voice_input", "asr_endpoint"},
	{"voice_input", "polish_endpoint"},
	{"ai_assistant", "endpoint"},
	{"custom_translation", "endpoint"},
	{"cloud_clipboard_relay", "url"},
	{"cloud_clipboard_webdav", "url"},
	{"dictionary_sync_webdav", "url"},
}

// preferencesDiagnosticEndpoint is diagnostic_endpoint (preferences.rs:5762-5776): the address without user information, query and fragment; empty stays empty, and an address that does not parse becomes Redacted, since there is no telling where a secret hides in it.
func preferencesDiagnosticEndpoint(endpoint string) string {
	if endpoint == "" {
		return ""
	}
	url, err := weburl.Parse(endpoint)
	if err != nil {
		return Redacted
	}
	// Both setters fail only for a URL that cannot carry user information, which then has none to strip.
	url.SetUsername("")
	url.SetPassword("")
	url.SetQuery("", false)
	url.SetFragment("", false)
	return url.String()
}

// preferencesRedactSensitiveKeys is redact_sensitive_keys (preferences.rs:5778-5792): every member whose name IsSensitiveKey, at any depth, becomes Redacted.
func preferencesRedactSensitiveKeys(value any) {
	switch node := value.(type) {
	case map[string]any:
		for key, child := range node {
			if IsSensitiveKey(key) {
				node[key] = Redacted
			} else {
				preferencesRedactSensitiveKeys(child)
			}
		}
	case []any:
		for _, item := range node {
			preferencesRedactSensitiveKeys(item)
		}
	}
}

// RedactedForDiagnostics is Preferences::redacted_for_diagnostics (preferences.rs:3811-3860): the document as a tree (key-sorted when written, as a serde_json::Value is) with every CredentialSlots field that the document holds replaced by Redacted, usage_reporting_consent removed (the consent identity stays on the device), the whole cloud_candidate_provider replaced (its address, headers and templates may carry tokens under any name), both WebDAV usernames replaced (often a sign-in e-mail), every member whose name IsSensitiveKey replaced, and the user-filled service addresses stripped of user information, query and fragment. The result is nil when the document does not encode, where Rust gets Value::Null.
func (p Preferences) RedactedForDiagnostics() any {
	encoded, err := p.MarshalJSON()
	if err != nil {
		return nil
	}
	tree, err := preferencesExactTree(encoded)
	if err != nil {
		return nil
	}
	document := tree.(map[string]any)
	delete(document, "usage_reporting_consent")
	for _, slot := range p.CredentialSlots() {
		segments := strings.Split(slot.Path, ".")
		cursor := document
		for i, segment := range segments {
			if i == len(segments)-1 {
				if _, ok := cursor[segment]; ok {
					cursor[segment] = Redacted
				}
				break
			}
			next, ok := cursor[segment].(map[string]any)
			if !ok {
				break
			}
			cursor = next
		}
	}
	document["cloud_candidate_provider"] = Redacted
	for _, section := range []string{"cloud_clipboard_webdav", "dictionary_sync_webdav"} {
		if webdav, ok := document[section].(map[string]any); ok {
			if _, ok := webdav["username"]; ok {
				webdav["username"] = Redacted
			}
		}
	}
	preferencesRedactSensitiveKeys(document)
	for _, path := range preferencesDiagnosticEndpoints {
		section, ok := document[path[0]].(map[string]any)
		if !ok {
			continue
		}
		if endpoint, ok := section[path[1]].(string); ok {
			section[path[1]] = preferencesDiagnosticEndpoint(endpoint)
		}
	}
	return document
}
