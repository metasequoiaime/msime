// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"sort"
	"strings"
	"unicode"
)

var pronunciationLanguages = []string{"en", "fr", "ja", "es", "ru", "de", "ko"}

func pronunciationLanguage(language string) bool {
	for _, known := range pronunciationLanguages {
		if known == language {
			return true
		}
	}
	return false
}

func languageIndex(language string) int {
	for index, known := range pronunciationLanguages {
		if known == language {
			return index
		}
	}
	return -1
}

func uniqueStrings(values []string) []string {
	values = append([]string(nil), values...)
	sort.Strings(values)
	result := make([]string, 0, len(values))
	for _, value := range values {
		if len(result) == 0 || result[len(result)-1] != value {
			result = append(result, value)
		}
	}
	return result
}

func pronunciationParts(text string) (string, bool) {
	first := text
	if index := strings.IndexFunc(first, func(r rune) bool {
		return strings.ContainsRune(";；,，、/?？", r)
	}); index >= 0 {
		first = first[:index]
	}
	var plain strings.Builder
	depth := 0
	for _, r := range first {
		switch r {
		case '(', '（':
			depth++
		case ')', '）':
			if depth == 0 {
				return "", false
			}
			depth--
		case '\u0000':
			return "", false
		default:
			if depth == 0 {
				plain.WriteRune(r)
			}
		}
	}
	if depth != 0 {
		return "", false
	}
	return strings.Join(strings.Fields(plain.String()), " "), true
}

func pronunciationTerm(text, language string) string {
	if language == "en" {
		return ""
	}
	term, ok := pronunciationParts(text)
	if !ok || term == "" || len([]rune(term)) > 40 {
		return ""
	}
	return term
}

func pronunciationEnglishWords(text string) []string {
	plain, ok := pronunciationParts(text)
	if !ok {
		return nil
	}
	words := strings.Fields(strings.ToLower(plain))
	if len(words) > 1 && (words[0] == "to" || words[0] == "a" || words[0] == "an" || words[0] == "the") {
		words = words[1:]
	}
	if len(words) == 0 || len(words) > 4 {
		return nil
	}
	for _, word := range words {
		if len(word) == 0 || len(word) > 40 || !asciiLetter(word[0]) || !asciiLetter(word[len(word)-1]) {
			return nil
		}
		for _, r := range word {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '-' || r == '\'') {
				return nil
			}
		}
	}
	return words
}

func asciiLetter(value byte) bool {
	return value >= 'a' && value <= 'z' || value >= 'A' && value <= 'Z'
}

func pronunciationItemReading(item pronunciationItem, known map[string]string) string {
	if item.Language == "en" {
		words := pronunciationEnglishWords(item.Text)
		if len(words) == 0 {
			return ""
		}
		parts := make([]string, len(words))
		for index, word := range words {
			reading := known[word]
			if reading == "" {
				return ""
			}
			parts[index] = reading
		}
		return "/" + strings.Join(parts, " ") + "/"
	}
	term := pronunciationTerm(item.Text, item.Language)
	if term == "" {
		return ""
	}
	if reading := known[term]; reading != "" {
		return reading
	}
	return known[strings.ToLower(term)]
}

func hasPronunciationControl(text string) bool {
	for _, r := range text {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}
