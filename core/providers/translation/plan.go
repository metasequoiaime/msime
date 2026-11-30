package translation

import (
	"strings"

	"msime/core/base/serde"
	"msime/core/base/text"
)

const TranslationSourceLimit = 256

// SupportedTranslationLanguage reports whether a provider language code is shared by all cloud translators.
func SupportedTranslationLanguage(value string) bool {
	switch value {
	case "zh", "en", "fr", "ja", "es", "ru", "de", "ko":
		return true
	default:
		return false
	}
}

// SupportedTranslationPair 判断翻译对的两端是否都是各服务商共用的语言代码。
func SupportedTranslationPair(source, target string) bool {
	return SupportedTranslationLanguage(source) && SupportedTranslationLanguage(target)
}

// ValidTranslationSourceText is the common candidate text boundary.
func ValidTranslationSourceText(value string) bool {
	return value != "" && text.IsBoundedChars(value, TranslationSourceLimit)
}

func cloudTranslatableEnglish(value string) bool {
	hasLetter := false
	for _, character := range value {
		if character >= 'A' && character <= 'Z' || character >= 'a' && character <= 'z' {
			hasLetter = true
			continue
		}
		if character != ' ' && character != '-' && character != '\'' {
			return false
		}
	}
	return hasLetter
}

func cloudTranslatableChinese(value string) bool {
	hasHan := false
	for _, character := range value {
		if character == '\u200d' || character == '\ufe0e' || character == '\ufe0f' || character == '\u20e3' || character >= 0x2600 && character <= 0x27bf || character >= 0x1f000 && character <= 0x1faff || character >= 0x1f1e6 && character <= 0x1f1ff {
			return false
		}
		hasHan = hasHan || character >= 0x3400 && character <= 0x4dbf || character >= 0x4e00 && character <= 0x9fff || character >= 0xf900 && character <= 0xfaff || character >= 0x20000 && character <= 0x2ceaf || character == 0x3007
	}
	return hasHan
}

// TranslationPlanCandidate is one visible candidate eligible for custom translation.
type TranslationPlanCandidate struct {
	_      serde.Serde `serde:"Candidate,deny_unknown_fields"`
	Text   string      `serde:"text" json:"text"`
	Source uint8       `serde:"source" json:"source"`
}

// TranslationPlanItem is the request item sent to a translation provider.
type TranslationPlanItem struct {
	Text           string `json:"text"`
	Key            string `json:"key"`
	SourceLanguage string `json:"source_language"`
	TargetLanguage string `json:"target_language"`
}

// CustomTranslationPlan filters and de-duplicates visible candidates.
func CustomTranslationPlan(target string, candidates []TranslationPlanCandidate) ([]TranslationPlanItem, bool) {
	if len(candidates) > 10 || target == "zh" || !SupportedTranslationLanguage(target) {
		return nil, false
	}
	result := make([]TranslationPlanItem, 0, len(candidates))
	seen := make(map[string]struct{}, len(candidates))
	for _, candidate := range candidates {
		if !(candidate.Source <= 5 || candidate.Source == 8 || candidate.Source == 9 || candidate.Source == 11) || !ValidTranslationSourceText(candidate.Text) {
			continue
		}
		var item TranslationPlanItem
		switch {
		case cloudTranslatableEnglish(candidate.Text):
			item = TranslationPlanItem{Text: candidate.Text, Key: strings.ToLower(candidate.Text), SourceLanguage: "en", TargetLanguage: "zh"}
		case cloudTranslatableChinese(candidate.Text):
			item = TranslationPlanItem{Text: candidate.Text, Key: candidate.Text, SourceLanguage: "zh", TargetLanguage: target}
		default:
			continue
		}
		key := item.Text + "\x00" + item.Key + "\x00" + item.SourceLanguage + "\x00" + item.TargetLanguage
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result, true
}
