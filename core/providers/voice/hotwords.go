package voice

import (
	"bufio"
	_ "embed"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"msime/core/base/serde"
)

// Hotword 是用户词条及其按字拆分的无声调拼音。
type Hotword struct {
	_      serde.Serde `serde:"Hotword"`
	Text   string      `json:"text" serde:"text"`
	Pinyin string      `json:"pinyin" serde:"pinyin"`
}

//go:embed pinyin-data.txt
var voicePinyinData string

var (
	voicePinyinOnce sync.Once
	voicePinyinMap  map[rune][]string
)

func voicePinyinReadings(r rune) []string {
	voicePinyinOnce.Do(func() {
		voicePinyinMap = make(map[rune][]string)
		scanner := bufio.NewScanner(strings.NewReader(voicePinyinData))
		for scanner.Scan() {
			line := strings.TrimSpace(strings.SplitN(scanner.Text(), "#", 2)[0])
			code, values, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			value, err := strconv.ParseUint(strings.TrimPrefix(strings.TrimSpace(code), "U+"), 16, 32)
			if err != nil || value > utf8.MaxRune {
				continue
			}
			var readings []string
			for _, reading := range strings.Split(values, ",") {
				if normalized, ok := voiceHotwordNormalizeSyllable(strings.TrimSpace(reading)); ok {
					readings = append(readings, normalized)
				}
			}
			if len(readings) > 0 {
				voicePinyinMap[rune(value)] = readings
			}
		}
	})
	return voicePinyinMap[r]
}

func VoiceHotwordCorrect(text string, hotwords []Hotword) string {
	type prepared struct {
		word []rune
		keys []string
	}
	preparedWords := make([]prepared, 0, len(hotwords))
	for _, hotword := range hotwords {
		word := []rune(hotword.Text)
		syllables, ok := voiceHotwordNormalizedSyllables(hotword.Pinyin)
		if !ok || len(word) < 2 || len(syllables) != len(word) || !voiceHotwordAllHan(word) {
			continue
		}
		keys := make([]string, len(syllables))
		for i, syllable := range syllables {
			keys[i] = voiceHotwordFuzzy(syllable)
		}
		preparedWords = append(preparedWords, prepared{word: word, keys: keys})
	}
	if len(preparedWords) == 0 {
		return text
	}
	for i := 1; i < len(preparedWords); i++ {
		for j := i; j > 0 && len(preparedWords[j].word) > len(preparedWords[j-1].word); j-- {
			preparedWords[j], preparedWords[j-1] = preparedWords[j-1], preparedWords[j]
		}
	}
	characters := []rune(text)
	sounds := make([][]string, len(characters))
	for i, character := range characters {
		if !voiceHotwordIsHan(character) {
			continue
		}
		for _, reading := range voicePinyinReadings(character) {
			sounds[i] = append(sounds[i], voiceHotwordFuzzy(reading))
		}
	}
	var output strings.Builder
	output.Grow(len(text))
	for index := 0; index < len(characters); {
		matchedHotword := false
		if len(sounds[index]) > 0 {
			for _, candidate := range preparedWords {
				end := index + len(candidate.word)
				if end > len(characters) {
					continue
				}
				matches := true
				for offset, key := range candidate.keys {
					if !voiceHotwordContains(sounds[index+offset], key) {
						matches = false
						break
					}
				}
				if !matches {
					continue
				}
				replacement := candidate.word
				for _, exact := range preparedWords {
					if string(exact.word) == string(characters[index:end]) {
						replacement = exact.word
						break
					}
				}
				output.WriteString(string(replacement))
				index = end
				matchedHotword = true
				break
			}
		}
		if matchedHotword {
			continue
		}
		output.WriteRune(characters[index])
		index++
	}
	return output.String()
}

// VoiceHotwordsFromEntries 按引擎返回顺序筛选并规范化用户词库行。调用方在传入前按权重排序。
func VoiceHotwordsFromEntries(entries []Hotword, limit int) []Hotword {
	seen := make(map[string]struct{}, limit)
	result := make([]Hotword, 0, limit)
	for _, entry := range entries {
		if len(result) >= limit {
			break
		}
		text := strings.TrimSpace(entry.Text)
		characters := []rune(text)
		if len(characters) < 2 || !voiceHotwordAllHan(characters) {
			continue
		}
		syllables, ok := voiceHotwordNormalizedSyllables(entry.Pinyin)
		if !ok || len(syllables) != len(characters) {
			syllables = make([]string, len(characters))
			for i, character := range characters {
				readings := voicePinyinReadings(character)
				if len(readings) == 0 {
					ok = false
					break
				}
				syllables[i] = readings[0]
			}
			if !ok {
				continue
			}
		}
		if _, exists := seen[text]; exists {
			continue
		}
		seen[text] = struct{}{}
		result = append(result, Hotword{Text: text, Pinyin: strings.Join(syllables, " ")})
	}
	return result
}

func voiceHotwordNormalizedSyllables(value string) ([]string, bool) {
	var syllables []string
	var current strings.Builder
	flush := func() bool {
		if current.Len() == 0 {
			return true
		}
		normalized, ok := voiceHotwordNormalizeSyllable(current.String())
		if !ok {
			return false
		}
		syllables = append(syllables, normalized)
		current.Reset()
		return true
	}
	characters := []rune(value)
	for index := 0; index < len(characters); index++ {
		character := characters[index]
		switch {
		case character == '\'' || character == '-' || unicode.IsSpace(character) || character >= '0' && character <= '9':
			if !flush() {
				return nil, false
			}
		case character == 'u' && index+1 < len(characters) && characters[index+1] == ':':
			current.WriteRune('ü')
			index++
		case unicode.IsLetter(character):
			current.WriteRune(character)
		default:
			return nil, false
		}
	}
	if !flush() || len(syllables) == 0 {
		return nil, false
	}
	return syllables, true
}

func voiceHotwordNormalizeSyllable(value string) (string, bool) {
	value = strings.ToLower(value)
	value = strings.ReplaceAll(value, "u:", "ü")
	var out strings.Builder
	for _, character := range value {
		switch character {
		case 'a', 'b', 'c', 'd', 'e', 'f', 'g', 'h', 'i', 'j', 'k', 'l', 'm', 'n', 'o', 'p', 'q', 'r', 's', 't', 'u', 'w', 'x', 'y', 'z':
			out.WriteRune(character)
		case 'ü', 'ǖ', 'ǘ', 'ǚ', 'ǜ':
			out.WriteRune('v')
		case 'ā', 'á', 'ǎ', 'à':
			out.WriteRune('a')
		case 'ē', 'é', 'ě', 'è':
			out.WriteRune('e')
		case 'ī', 'í', 'ǐ', 'ì':
			out.WriteRune('i')
		case 'ō', 'ó', 'ǒ', 'ò':
			out.WriteRune('o')
		case 'ū', 'ú', 'ǔ', 'ù':
			out.WriteRune('u')
		default:
			// Rust 会丢弃既不是 ASCII 字母也不是声调字符的输入。
		}
	}
	return out.String(), out.Len() > 0
}

func voiceHotwordFuzzy(value string) string {
	initial, rest := "", value
	for _, pair := range []struct{ prefix, replacement string }{{"zh", "z"}, {"ch", "c"}, {"sh", "s"}} {
		if strings.HasPrefix(rest, pair.prefix) {
			initial, rest = pair.replacement, strings.TrimPrefix(rest, pair.prefix)
			break
		}
	}
	if initial == "" && strings.HasPrefix(rest, "n") && len(rest) > 1 && !strings.HasPrefix(rest, "ng") {
		initial, rest = "l", strings.TrimPrefix(rest, "n")
	}
	for _, pair := range []struct{ suffix, replacement string }{{"ang", "an"}, {"eng", "en"}, {"ing", "in"}} {
		if strings.HasSuffix(rest, pair.suffix) {
			rest = strings.TrimSuffix(rest, pair.suffix) + pair.replacement
			break
		}
	}
	return initial + rest
}

func voiceHotwordIsHan(r rune) bool {
	return r >= 0x3400 && r <= 0x4DBF || r >= 0x4E00 && r <= 0x9FFF || r >= 0xF900 && r <= 0xFAFF || r >= 0x20000 && r <= 0x2A6DF || r >= 0x2A700 && r <= 0x2EBEF || r >= 0x30000 && r <= 0x3134F
}

func voiceHotwordAllHan(value []rune) bool {
	for _, character := range value {
		if !voiceHotwordIsHan(character) {
			return false
		}
	}
	return true
}

func voiceHotwordContains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
