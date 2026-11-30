package expression

import (
	"net/url"
	"regexp"
	"strings"
)

// Punctuation is the effective state of the punctuation controls: the document's values over client-core's defaults, never written back by reading (punctuationControlState).
type Punctuation struct {
	Chinese        bool
	Lock           string
	Smart          bool
	SmartRepeat    bool
	SmartSpace     bool
	SmartDigit     bool
	SmartLetter    bool
	Paired         bool
	CapsLock       bool
	Quote          string
	Bracket        string
	CommaBackslash bool
	CommaSlash     bool
}

// PunctuationOf reads the punctuation members of the preferences document.
func PunctuationOf(get func(path string) any) Punctuation {
	b := func(path string, def bool) bool {
		if v, ok := get(path).(bool); ok {
			return v
		}
		return def
	}
	s := func(path, def string) string {
		if v, ok := get(path).(string); ok {
			return v
		}
		return def
	}
	p := Punctuation{
		Chinese: b("chinese_punctuation", true), Lock: s("punctuation_lock", "follow"),
		// Smart punctuation, its repeat conversion and both direct outputs default on everywhere (client-core smart_punctuation_default); the space conversion off.
		Smart: b("smart_punctuation", true), SmartRepeat: b("smart_punctuation_repeat", true), SmartSpace: b("smart_punctuation_space_convert", false),
		SmartDigit: b("smart_punctuation_direct_digit", true), SmartLetter: b("smart_punctuation_direct_letter", true),
		Paired: b("paired_punctuation", true), CapsLock: b("caps_lock_ascii_punctuation", false),
		Quote: s("quote_style", "curly"), Bracket: s("bracket_style", "solid"),
		CommaSlash: b("enumeration_comma_slash", false),
	}
	// At least one enumeration comma key, as client-core's punctuation_marks reads it: both off shows as \ on.
	p.CommaBackslash = b("enumeration_comma_backslash", true) || !p.CommaSlash
	return p
}

// The four choices of the 标点 select, from chinese_punctuation and punctuation_lock together.
const (
	ModeChinese       = "chinese"
	ModeEnglish       = "english"
	ModeAlwaysChinese = "always_chinese"
	ModeAlwaysEnglish = "always_english"
)

// Mode is the 标点 select's value: a lock first, since a locked host ignores chinese_punctuation.
func (p Punctuation) Mode() string {
	switch p.Lock {
	case "chinese":
		return ModeAlwaysChinese
	case "english":
		return ModeAlwaysEnglish
	}
	if p.Chinese {
		return ModeChinese
	}
	return ModeEnglish
}

// ModePatch is what choosing mode writes. The first two set the starting punctuation and lift the lock; the 始终 two set only the lock and leave chinese_punctuation, which syncs to the cloud while the lock does not, so choosing a lock here never changes another device's starting punctuation.
func ModePatch(mode string) map[string]any {
	switch mode {
	case ModeChinese:
		return map[string]any{"chinese_punctuation": true, "punctuation_lock": "follow"}
	case ModeEnglish:
		return map[string]any{"chinese_punctuation": false, "punctuation_lock": "follow"}
	case ModeAlwaysChinese:
		return map[string]any{"punctuation_lock": "chinese"}
	case ModeAlwaysEnglish:
		return map[string]any{"punctuation_lock": "english"}
	}
	return nil
}

// SmartPatch is what switching smart punctuation writes: both direct outputs follow it, being the halves that make it act (client-core punctuation::route).
func SmartPatch(on bool) map[string]any {
	return map[string]any{"smart_punctuation": on, "smart_punctuation_direct_digit": on, "smart_punctuation_direct_letter": on}
}

// CommaPatch writes both enumeration comma keys as shown with key changed, so a hand-edited document with both off never loses the key it shows as on.
func (p Punctuation) CommaPatch(key string, on bool) map[string]any {
	patch := map[string]any{"enumeration_comma_backslash": p.CommaBackslash, "enumeration_comma_slash": p.CommaSlash}
	patch[key] = on
	return patch
}

// Translation services (TranslationProvider).
const (
	ServiceNone     = "none"
	ServiceTencent  = "tencent"
	ServiceNiuTrans = "niutrans"
	ServiceCustom   = "custom"
	ServiceAccount  = "account"
	ServiceAI       = "ai"
)

// Translation is the translation members of the preferences the page reads, with the React page's defaults (translation-defaults.ts).
type Translation struct {
	Candidates     bool
	EnglishGloss   bool
	Target         string
	Secondary      string
	Account        bool
	AI             bool
	LocalEnabled   bool
	LocalTarget    string
	CustomEnabled  bool
	CustomEndpoint string
	CustomKey      string
	TencentEnabled bool
	TencentID      string
	TencentKey     string
	TencentRegion  string
	NiuEnabled     bool
	NiuAppID       string
	NiuKey         string
}

// TranslationOf reads the document.
func TranslationOf(get func(path string) any) Translation {
	b := func(path string, def bool) bool {
		if v, ok := get(path).(bool); ok {
			return v
		}
		return def
	}
	s := func(path, def string) string {
		if v, ok := get(path).(string); ok {
			return v
		}
		return def
	}
	return Translation{
		Candidates: b("candidate_translations", true), EnglishGloss: b("candidate_english_gloss", false),
		Target: s("translation_target_language", "en"), Secondary: s("translation_secondary_language", ""),
		Account: b("translation_account", false), AI: b("translation_ai", false),
		LocalEnabled: b("local_translation.enabled", false), LocalTarget: s("local_translation.target_language", "en"),
		CustomEnabled: b("custom_translation.enabled", false), CustomEndpoint: s("custom_translation.endpoint", ""), CustomKey: s("custom_translation.api_key", ""),
		TencentEnabled: b("tencent_tmt.enabled", true), TencentID: s("tencent_tmt.secret_id", ""), TencentKey: s("tencent_tmt.secret_key", ""),
		TencentRegion: s("tencent_tmt.region", "ap-guangzhou"),
		NiuEnabled:    b("niutrans.enabled", false), NiuAppID: s("niutrans.app_id", ""), NiuKey: s("niutrans.apikey", ""),
	}
}

// GlossLanguagesEnabled reports whether some gloss source is on, which the language rows apply to.
func (t Translation) GlossLanguagesEnabled(englishGlossAvailable bool) bool {
	return t.Candidates || (englishGlossAvailable && t.EnglishGloss)
}

// SecretConfigured reports whether a Tencent secret is usable: set and not a placeholder (tencentSecretConfigured).
func SecretConfigured(value string) bool {
	v := strings.TrimSpace(value)
	if v == "" || (strings.HasPrefix(v, "<") && strings.HasSuffix(v, ">")) {
		return false
	}
	return !strings.HasPrefix(v, "FAKESECRET_")
}

// TencentConfigured reports whether both Tencent secrets are usable.
func (t Translation) TencentConfigured() bool {
	return SecretConfigured(t.TencentID) && SecretConfigured(t.TencentKey)
}

// Host is what the service derivation needs of the host.
type Host struct {
	MacOS, Windows, Linux, Harmony bool
	// AIGeneration is HostCapabilities.ai_generation: a host without it does not know the AI service.
	AIGeneration bool
}

// StoredService is the service the document selects, as host-api's selected_translation_services reads it: Tencent's default enabled without usable secrets is no choice, so it does not hide the account.
func (t Translation) StoredService(h Host) string {
	switch {
	case (h.MacOS || h.Linux || h.Windows) && t.Account && !t.NiuEnabled && !t.CustomEnabled && !(t.TencentEnabled && t.TencentConfigured()):
		return ServiceAccount
	case t.NiuEnabled:
		return ServiceNiuTrans
	case t.CustomEnabled:
		return ServiceCustom
	case t.TencentEnabled:
		return ServiceTencent
	case t.AI && h.AIGeneration:
		return ServiceAI
	}
	return ServiceNone
}

// Service is the service shown. On macOS, Windows and HarmonyOS a Tencent selection without usable secrets is never queried, so it shows as none unless the user chose Tencent in this window, which shows its credential fields. Linux keeps its secrets in the provider's own file, so an empty document secret means nothing there.
func (t Translation) Service(h Host, tencentChosen bool) string {
	stored := t.StoredService(h)
	if (h.MacOS || h.Windows || h.Harmony) && stored == ServiceTencent && !t.TencentConfigured() && !tencentChosen {
		return ServiceNone
	}
	return stored
}

// ServicePatch is what choosing service writes: each service's enabled flag, the account and AI selections (off unless chosen, which the document's defaults are) and, when the document has the embedded offline model's settings, that model off.
func ServicePatch(service string, local bool) map[string]any {
	patch := map[string]any{
		"custom_translation.enabled": service == ServiceCustom,
		"tencent_tmt.enabled":        service == ServiceTencent,
		"niutrans.enabled":           service == ServiceNiuTrans,
		"translation_account":        service == ServiceAccount,
		"translation_ai":             service == ServiceAI,
	}
	if local {
		patch["local_translation.enabled"] = false
	}
	return patch
}

// The offline fallbacks of the none service (TranslationOfflineFallback): macOS has its dictionaries and the system's on-device translation, Windows, Linux and HarmonyOS their dictionaries; the phones say 关闭.
const (
	FallbackNone       = ""
	FallbackSystem     = "system"
	FallbackDictionary = "dictionary"
)

// OfflineFallback is the host's fallback.
func (h Host) OfflineFallback() string {
	switch {
	case h.MacOS:
		return FallbackSystem
	case h.Windows || h.Linux || h.Harmony:
		return FallbackDictionary
	}
	return FallbackNone
}

// Languages are the target languages in their order (translation-language-helpers.ts).
var Languages = []string{"en", "fr", "ja", "es", "ru", "de", "ko"}

// MobileLanguages leave Russian out: the touch keyboards have no Russian glosses; a saved Russian target stays listed.
var MobileLanguages = []string{"en", "fr", "ja", "es", "de", "ko"}

// ReadingLanguages are the gloss languages with a reading table besides English (msime_engine::host::PHONETIC_LANGUAGES).
var ReadingLanguages = map[string]bool{"fr": true, "ja": true, "es": true, "ru": true, "de": true, "ko": true}

// ScopeOf reads candidate_translation_scope: anything but all is the highlighted candidate, as the Rust deserialization reads an absent or unknown value.
func ScopeOf(v any) string {
	if s, _ := v.(string); s == "all" {
		return "all"
	}
	return "highlighted"
}

// Tencent credential issues (tencentCredentialIssue).
const (
	IssueNone = iota
	IssueTooLong
	IssueSecretID
	IssueSecretKey
	IssueRegionTooLong
	IssueRegion
)

var (
	secretIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	regionPattern   = regexp.MustCompile(`^[A-Za-z0-9-]+$`)
)

// TencentIssue checks the Tencent credentials as the page does before a save.
func TencentIssue(secretID, secretKey, region string) int {
	switch {
	case len(secretID) > 4096 || len(secretKey) > 4096:
		return IssueTooLong
	case secretID != "" && !secretIDPattern.MatchString(secretID):
		return IssueSecretID
	case hasControl(secretKey):
		return IssueSecretKey
	case len(region) > 64:
		return IssueRegionTooLong
	case region != "" && !regionPattern.MatchString(region):
		return IssueRegion
	}
	return IssueNone
}

func hasControl(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

// deepLHosts are DeepL's official API hosts (client-core translation::is_deepl_api_endpoint, checked against shared/contracts/custom-translation/cases.json).
var deepLHosts = map[string]bool{"api.deepl.com": true, "api-free.deepl.com": true}

// IsDeepL reports whether endpoint is DeepL's official API: https on the default port at one of its two hosts, for which the shared layer speaks DeepL's format.
func IsDeepL(endpoint string) bool {
	u, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || u.Scheme != "https" || u.Port() != "" {
		return false
	}
	return deepLHosts[strings.ToLower(u.Hostname())]
}

// DeepLKeyMissing reports a DeepL endpoint without its Auth Key: the shared layer then builds no request, so the page says so instead of saving to silence.
func DeepLKeyMissing(endpoint, key string) bool {
	return IsDeepL(endpoint) && strings.TrimSpace(key) == ""
}
