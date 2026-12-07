// Package dictionary 提供个人词条的共享校验与规范化。
package dictionary

import (
	"errors"
	"strings"

	"msime/core/shuangpin"
)

const (
	maxEntryWeight           = int64(100_000_000)
	maxEntryKeyBytes         = 512
	maxEntryValueBytes       = 4096
	maxPinyinSyllables       = 64
	maxJyutpingSyllableBytes = 8
)

var (
	ErrWeightOutOfRange       = errors.New("Weight must be between 1 and 100000000")
	ErrUnboundedEntry         = errors.New("A valid, bounded UTF-8 word and input code are required")
	ErrControlCharacter       = errors.New("The word contains an unsupported control character")
	ErrIncompletePinyin       = errors.New("Use complete pinyin syllables separated by apostrophes or spaces")
	ErrPinyinCount            = errors.New("Each character must have one pinyin syllable (maximum 64)")
	ErrInvalidWubiCode        = errors.New("Wubi codes contain one to four letters")
	ErrInvalidQuickPhraseCode = errors.New("Quick-phrase codes contain one to 32 letters or digits")
	ErrInvalidEnglishCode     = errors.New("English codes contain letters, hyphens and apostrophes")
	ErrInvalidCantoneseCode   = errors.New("Use Jyutping syllables separated by spaces or apostrophes")
	ErrCantoneseCount         = errors.New("Each character must have one Jyutping syllable (maximum 64)")
)

// Entry 是个人词库接受的词条。
type Entry struct {
	Kind   string
	Key    string
	Value  string
	Weight int64
}

// Validate 规范化并校验一条新个人词条。返回值不修改调用方传入的字符串。
func Validate(entry Entry) (Entry, error) {
	return validate(entry, 1, maxEntryWeight)
}

func validate(entry Entry, minimumWeight, maximumWeight int64) (Entry, error) {
	if entry.Weight < minimumWeight || entry.Weight > maximumWeight {
		return Entry{}, ErrWeightOutOfRange
	}
	if entry.Key == "" || len(entry.Key) > maxEntryKeyBytes || entry.Value == "" || len(entry.Value) > maxEntryValueBytes || !utf8Valid(entry.Key) || !utf8Valid(entry.Value) {
		return Entry{}, ErrUnboundedEntry
	}
	quick := entry.Kind == "quick_phrase"
	for _, value := range []byte(entry.Value) {
		if (value < 32 && !(quick && (value == '\n' || value == '\t'))) || value == 127 {
			return Entry{}, ErrControlCharacter
		}
	}
	key := asciiLowercase(entry.Key)
	switch entry.Kind {
	case "pinyin":
		var err error
		key, err = normalizePinyin(key)
		if err != nil {
			return Entry{}, err
		}
		if count := strings.Count(key, "'") + 1; count > maxPinyinSyllables || count != utf8RuneCount(entry.Value) {
			return Entry{}, ErrPinyinCount
		}
	case "wubi", "wubi98", "wubixsj":
		if len(key) > 4 || !asciiLower(key) {
			return Entry{}, ErrInvalidWubiCode
		}
	case "quick_phrase":
		if len(key) > 32 || !asciiLowerOrDigit(key) {
			return Entry{}, ErrInvalidQuickPhraseCode
		}
	case "english":
		if len(key) > 64 || !asciiLowerHyphenApostrophe(key) {
			return Entry{}, ErrInvalidEnglishCode
		}
	case "cantonese":
		var err error
		key, err = normalizeCantonese(key)
		if err != nil {
			return Entry{}, err
		}
		if count := strings.Count(key, " ") + 1; count > maxPinyinSyllables || count != utf8RuneCount(entry.Value) {
			return Entry{}, ErrCantoneseCount
		}
	default:
		return Entry{}, ErrUnboundedEntry
	}
	entry.Key = key
	return entry, nil
}

func normalizePinyin(key string) (string, error) {
	key = strings.ReplaceAll(key, " ", "'")
	parts := strings.Split(key, "'")
	for _, part := range parts {
		if !shuangpin.IsIntactSyllable(part) {
			return "", ErrIncompletePinyin
		}
	}
	return key, nil
}

func normalizeCantonese(key string) (string, error) {
	parts := strings.FieldsFunc(key, func(value rune) bool { return value == ' ' || value == '\'' })
	if len(parts) == 0 {
		return "", ErrInvalidCantoneseCode
	}
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if last := part[len(part)-1]; last >= '1' && last <= '6' {
			part = part[:len(part)-1]
		}
		if len(part) == 0 || len(part) > maxJyutpingSyllableBytes || !asciiLower(part) {
			return "", ErrInvalidCantoneseCode
		}
		result = append(result, part)
	}
	return strings.Join(result, " "), nil
}

func asciiLower(value string) bool {
	if value == "" {
		return false
	}
	for _, character := range []byte(value) {
		if character < 'a' || character > 'z' {
			return false
		}
	}
	return true
}

func asciiLowercase(value string) string {
	return strings.Map(func(character rune) rune {
		if character >= 'A' && character <= 'Z' {
			return character + ('a' - 'A')
		}
		return character
	}, value)
}

func asciiLowerOrDigit(value string) bool {
	if value == "" {
		return false
	}
	for _, character := range []byte(value) {
		if (character < 'a' || character > 'z') && (character < '0' || character > '9') {
			return false
		}
	}
	return true
}

func asciiLowerHyphenApostrophe(value string) bool {
	if value == "" {
		return false
	}
	for _, character := range []byte(value) {
		if (character < 'a' || character > 'z') && character != '-' && character != '\'' {
			return false
		}
	}
	return true
}

func utf8Valid(value string) bool    { return strings.ToValidUTF8(value, "") == value }
func utf8RuneCount(value string) int { return len([]rune(value)) }
