// Package chinese 实现 Rust 核心使用的 OpenCC 简繁转换表。
package chinese

import (
	_ "embed"
	"strings"
	"sync"
	"unicode/utf8"
)

type table struct {
	entries map[string]string
	longest int
	starts  [4]uint64
}

func parseTable(data string) table {
	value := table{entries: make(map[string]string)}
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, values, ok := strings.Cut(line, "\t")
		if !ok || key == "" {
			continue
		}
		valueText := strings.Fields(values)
		if len(valueText) == 0 {
			continue
		}
		if _, exists := value.entries[key]; exists {
			continue
		}
		value.entries[key] = valueText[0]
		count := utf8.RuneCountInString(key)
		if count > value.longest {
			value.longest = count
		}
		first := key[0]
		value.starts[first/64] |= uint64(1) << (first % 64)
	}
	return value
}

func (t table) longestPrefix(text string) (int, string, bool) {
	if text == "" || t.starts[text[0]/64]&(uint64(1)<<(text[0]%64)) == 0 {
		return 0, "", false
	}
	ends := make([]int, 0, t.longest)
	for index := range text {
		if index == 0 {
			continue
		}
		ends = append(ends, index)
		if len(ends) == t.longest {
			break
		}
	}
	if len(ends) < t.longest && len(ends) < utf8.RuneCountInString(text) {
		ends = append(ends, len(text))
	} else if len(ends) == 0 {
		ends = append(ends, len(text))
	}
	for index := len(ends) - 1; index >= 0; index-- {
		if value, ok := t.entries[text[:ends[index]]]; ok {
			return ends[index], value, true
		}
	}
	return 0, "", false
}

//go:embed data/CJK_Compatibility_Ideographs.txt
var compatibilityData string

//go:embed data/STPhrases.txt
var stPhrasesData string

//go:embed data/STPhrases_GeneratedFromRegionalPhrases.txt
var stRegionalData string

//go:embed data/STCharacters.txt
var stCharactersData string

//go:embed data/TWPhrases.txt
var twPhrasesData string

//go:embed data/TWVariantsPhrases.txt
var twVariantsPhrasesData string

//go:embed data/TWVariants.txt
var twVariantsData string

var conversionTables struct {
	once                                                sync.Once
	normalization, phrases, characters                  table
	taiwanPhrases, taiwanVariantPhrases, taiwanVariants table
}

func tables() *struct {
	once                                                sync.Once
	normalization, phrases, characters                  table
	taiwanPhrases, taiwanVariantPhrases, taiwanVariants table
} {
	conversionTables.once.Do(func() {
		conversionTables.normalization = parseTable(compatibilityData)
		conversionTables.phrases = parseTable(stPhrasesData + stRegionalData)
		conversionTables.characters = parseTable(stCharactersData)
		conversionTables.taiwanPhrases = parseTable(twPhrasesData)
		conversionTables.taiwanVariantPhrases = parseTable(twVariantsPhrasesData)
		conversionTables.taiwanVariants = parseTable(twVariantsData)
	})
	return &conversionTables
}

func unmatchedLength(text string) int {
	if length := ideographicDescriptionLength(text); length > 0 {
		return length
	}
	_, size := utf8.DecodeRuneInString(text)
	return size
}

func ideographicDescriptionLength(text string) int {
	if text == "" {
		return 0
	}
	runeValue, _ := utf8.DecodeRuneInString(text)
	if idsArity(runeValue) == 0 {
		return 0
	}
	points := 0
	return consumeIDS(text, 16, &points)
}

func idsArity(r rune) int {
	switch {
	case r == 0x2FF2 || r == 0x2FF3:
		return 3
	case r == 0x2FFE || r == 0x2FFF:
		return 1
	case r >= 0x2FF0 && r <= 0x2FFD:
		return 2
	default:
		return 0
	}
}

func consumeIDS(text string, depth int, points *int) int {
	if depth == 0 || *points >= 64 || text == "" {
		return 0
	}
	r, size := utf8.DecodeRuneInString(text)
	(*points)++
	offset := size
	for i := 0; i < idsArity(r); i++ {
		if offset >= len(text) {
			return 0
		}
		length := consumeIDS(text[offset:], depth-1, points)
		if length == 0 {
			return 0
		}
		offset += length
		(*points)++
	}
	return offset
}

func convertPass(text string, matcher func(string) (int, string, bool)) string {
	var output strings.Builder
	for index := 0; index < len(text); {
		rest := text[index:]
		if length, value, ok := matcher(rest); ok {
			output.WriteString(value)
			index += length
			continue
		}
		length := unmatchedLength(rest)
		output.WriteString(rest[:length])
		index += length
	}
	return output.String()
}

func segment(text string, matcher func(string) (int, string, bool), emit func(string)) {
	start, index := 0, 0
	for index < len(text) {
		rest := text[index:]
		if length, _, ok := matcher(rest); ok {
			if start < index {
				emit(text[start:index])
			}
			emit(rest[:length])
			index += length
			start = index
			continue
		}
		index += unmatchedLength(rest)
	}
	if start < len(text) {
		emit(text[start:])
	}
}

// SimplifiedToTraditional 使用标准 OpenCC s2t 配置转换简体中文。
func SimplifiedToTraditional(text string) string { return ConvertToTraditional(text, 0) }

// ConvertToTraditional 使用 OpenCC s2t（0）、s2tw（1）或 s2twp（2）配置。
func ConvertToTraditional(text string, variant uint32) string {
	if variant > 2 {
		return ""
	}
	t := tables()
	normalized := convertPass(text, t.normalization.longestPrefix)
	standard := func(rest string) (int, string, bool) {
		if length, value, ok := t.phrases.longestPrefix(rest); ok {
			return length, value, true
		}
		return t.characters.longestPrefix(rest)
	}
	if variant == 0 {
		return convertPass(normalized, standard)
	}
	regional := func(rest string) (int, string, bool) {
		if variant == 2 {
			if length, value, ok := t.taiwanPhrases.longestPrefix(rest); ok {
				return length, value, true
			}
		}
		if length, value, ok := t.taiwanVariantPhrases.longestPrefix(rest); ok {
			return length, value, true
		}
		return t.taiwanVariants.longestPrefix(rest)
	}
	var output strings.Builder
	var stage strings.Builder
	segment(normalized, t.phrases.longestPrefix, func(part string) {
		stage.Reset()
		stage.WriteString(convertPass(part, standard))
		output.WriteString(convertPass(stage.String(), regional))
	})
	return output.String()
}
