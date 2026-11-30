// Package importx 解析用户词典导入文本，不读写 Engine 数据库。
package importx

import (
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"

	"msime/core/base/text"
)

const (
	MaxEntries          = 1000
	ReportedFailures    = 5
	DefaultWeight       = int64(10000)
	MaxValueBytes       = 1024
	MaxQuickPhraseUTF16 = 199
)

type Kind string

const (
	KindPinyin      Kind = "pinyin"
	KindWubi        Kind = "wubi"
	KindQuickPhrase Kind = "quick_phrase"
	KindEnglish     Kind = "english"
	KindWubi98      Kind = "wubi98"
	KindCantonese   Kind = "cantonese"
	KindWubixsj     Kind = "wubixsj"
)

type Format string

const (
	FormatStandard Format = "standard"
	FormatWindows  Format = "windows"
	FormatRime     Format = "rime"
	FormatGboard   Format = "gboard"
)

type Issue string

const (
	IssueColumnCount        Issue = "column_count"
	IssueEmptyKey           Issue = "empty_key"
	IssueKeyTooLong         Issue = "key_too_long"
	IssueKeyAlphabet        Issue = "key_alphabet"
	IssuePinyin             Issue = "pinyin"
	IssueEmptyValue         Issue = "empty_value"
	IssueValueTooLong       Issue = "value_too_long"
	IssueQuickPhraseTooLong Issue = "quick_phrase_too_long"
	IssueWeight             Issue = "weight"
	IssueRejected           Issue = "rejected"
)

type Failure struct {
	Line  int   `json:"line"`
	Issue Issue `json:"issue"`
}
type Entry struct {
	Key    string `json:"key"`
	Value  string `json:"value"`
	Weight int64  `json:"weight"`
	Line   int    `json:"line"`
}
type Report struct {
	Entries       []Entry   `json:"entries"`
	Failed        int       `json:"failed"`
	FirstFailures []Failure `json:"first_failures"`
	Truncated     bool      `json:"truncated"`
	Swapped       bool      `json:"swapped"`
}

type Error string

func (e Error) Error() string { return string(e) }

const (
	ErrUnsupportedFormat Error = "dictionary import format is not supported"
	ErrEmpty             Error = "dictionary import is empty"
	ErrTooLarge          Error = "dictionary import is too large"
	ErrControlCharacters Error = "dictionary import contains unsupported control characters"
	ErrNoUsableRows      Error = "dictionary import contains no usable rows"
)

func Parse(kind Kind, format string, raw string, maxBytes int) (Report, error) {
	parsed, ok := parseFormat(format)
	if !ok {
		return Report{}, ErrUnsupportedFormat
	}
	raw = strings.TrimPrefix(raw, "\ufeff")
	if raw == "" {
		return Report{}, ErrEmpty
	}
	if len(raw) > maxBytes {
		return Report{}, ErrTooLarge
	}
	if strings.IndexFunc(raw, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' }) >= 0 {
		return Report{}, ErrControlCharacters
	}
	parsed = detectGboard(parsed, raw)
	report := ParseRows(kind, parsed, raw)
	if len(report.Entries) > 0 {
		return report, nil
	}
	if other, ok := flipped(parsed); ok {
		retry := ParseRows(kind, other, raw)
		if len(retry.Entries) > 0 {
			retry.Swapped = true
			return retry, nil
		}
	}
	return Report{}, ErrNoUsableRows
}

func ParseRows(kind Kind, format Format, raw string) Report {
	report := Report{Entries: make([]Entry, 0, min(MaxEntries, strings.Count(raw, "\n")+1)), FirstFailures: make([]Failure, 0, ReportedFailures)}
	inHeader := false
	examined := 0
	for lineNumber, line := range strings.Split(raw, "\n") {
		line = strings.TrimSuffix(line, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if format == FormatRime {
			if trimmed == "---" {
				inHeader = true
				continue
			}
			if trimmed == "..." {
				inHeader = false
				continue
			}
			if inHeader {
				continue
			}
		}
		if examined >= MaxEntries {
			report.Truncated = true
			break
		}
		examined++
		entry, issue, ok := parseRow(kind, format, line)
		if ok {
			entry.Line = lineNumber + 1
			report.Entries = append(report.Entries, entry)
			continue
		}
		report.Failed++
		if len(report.FirstFailures) < ReportedFailures {
			report.FirstFailures = append(report.FirstFailures, Failure{Line: lineNumber + 1, Issue: issue})
		}
	}
	return report
}

func parseRow(kind Kind, format Format, line string) (Entry, Issue, bool) {
	columns := strings.SplitN(line, "\t", 4)
	if (format == FormatGboard && len(columns) != 3) || (format != FormatGboard && (len(columns) < 2 || len(columns) > 3)) {
		return Entry{}, IssueColumnCount, false
	}
	word, key := strings.TrimSpace(columns[0]), strings.TrimSpace(columns[1])
	if format == FormatWindows || format == FormatGboard {
		word, key = strings.TrimSpace(columns[1]), strings.TrimSpace(columns[0])
	}
	if format == FormatRime && (kind == KindPinyin || kind == KindQuickPhrase) {
		key = normalizeRime(key, kind == KindQuickPhrase)
	} else {
		key = strings.Map(func(r rune) rune {
			if r >= 'A' && r <= 'Z' {
				return r + 32
			}
			return r
		}, key)
	}
	weight, ok := parseWeight(format, columns)
	if !ok {
		return Entry{}, IssueWeight, false
	}
	if key == "" {
		return Entry{}, IssueEmptyKey, false
	}
	if len(key) > keyLimit(kind) {
		return Entry{}, IssueKeyTooLong, false
	}
	if !keyWellFormed(kind, key, format) {
		return Entry{}, IssueKeyAlphabet, false
	}
	if word == "" {
		return Entry{}, IssueEmptyValue, false
	}
	if !text.IsBoundedText(word, MaxValueBytes) {
		return Entry{}, IssueValueTooLong, false
	}
	if kind == KindQuickPhrase && len(utf16.Encode([]rune(word))) > MaxQuickPhraseUTF16 {
		return Entry{}, IssueQuickPhraseTooLong, false
	}
	if weight < 0 {
		return Entry{}, IssueWeight, false
	}
	if weight == 0 {
		weight = 1
	}
	return Entry{Key: key, Value: word, Weight: weight}, "", true
}

func parseWeight(format Format, columns []string) (int64, bool) {
	if format == FormatGboard || len(columns) < 3 || strings.TrimSpace(columns[2]) == "" {
		return DefaultWeight, true
	}
	value := strings.TrimSpace(columns[2])
	if format == FormatRime && strings.Contains(value, "=") {
		return DefaultWeight, true
	}
	if format == FormatRime && strings.HasSuffix(value, "%") {
		percentage, err := strconv.ParseFloat(strings.TrimSuffix(value, "%"), 64)
		scaled := percentage * (float64(DefaultWeight) / 100)
		if err != nil || math.IsNaN(scaled) || math.IsInf(scaled, 0) || scaled < 0 || scaled >= float64(math.MaxInt64) {
			return 0, false
		}
		return int64(math.Round(scaled)), true
	}
	weight, err := strconv.ParseInt(value, 10, 64)
	return weight, err == nil
}

func keyLimit(kind Kind) int {
	switch kind {
	case KindPinyin, KindCantonese:
		return 256
	case KindWubi, KindWubi98, KindWubixsj:
		return 4
	case KindQuickPhrase:
		return 32
	case KindEnglish:
		return 64
	default:
		return 0
	}
}
func keyWellFormed(kind Kind, key string, format Format) bool {
	if kind == KindPinyin {
		for _, b := range []byte(key) {
			if b >= 'a' && b <= 'z' || b == '\'' || format == FormatRime && b == ' ' {
				continue
			}
			return false
		}
		return true
	}
	if kind == KindCantonese {
		return cantoneseCode(key)
	}
	if kind == KindWubi || kind == KindWubi98 || kind == KindWubixsj {
		return asciiCode(key, false) && len(key) <= 4
	}
	if kind == KindQuickPhrase {
		return asciiCode(key, false)
	}
	if kind == KindEnglish {
		for _, b := range []byte(key) {
			if b >= 'a' && b <= 'z' || b == '-' || b == '\'' {
				continue
			}
			return false
		}
		return true
	}
	return false
}
func asciiCode(value string, apostrophe bool) bool {
	for _, r := range value {
		if r >= 'a' && r <= 'z' {
			continue
		}
		if apostrophe && (r == '\'' || r == ' ') {
			continue
		}
		return false
	}
	return true
}
func cantoneseCode(value string) bool {
	hasLetter := false
	for _, r := range value {
		if r >= 'a' && r <= 'z' {
			hasLetter = true
		}
		if r >= 'a' && r <= 'z' || r >= '1' && r <= '6' || r == '\'' || r == ' ' {
			continue
		}
		return false
	}
	return hasLetter
}
func normalizeRime(value string, quick bool) string {
	var b strings.Builder
	for _, r := range strings.ToLower(value) {
		switch r {
		case 'ā', 'á', 'ǎ', 'à':
			r = 'a'
		case 'ē', 'é', 'ě', 'è', 'ê':
			r = 'e'
		case 'ī', 'í', 'ǐ', 'ì':
			r = 'i'
		case 'ō', 'ó', 'ǒ', 'ò':
			r = 'o'
		case 'ū', 'ú', 'ǔ', 'ù':
			r = 'u'
		case 'ü', 'ǖ', 'ǘ', 'ǚ', 'ǜ':
			r = 'v'
		case 'ń', 'ň', 'ǹ':
			r = 'n'
		case 'ḿ':
			r = 'm'
		case ' ', '\'':
			if quick {
				continue
			}
		}
		b.WriteRune(r)
	}
	return b.String()
}
func parseFormat(value string) (Format, bool) {
	switch Format(value) {
	case FormatStandard, FormatWindows, FormatRime, FormatGboard:
		return Format(value), true
	}
	return "", false
}

// ParseFormat maps a format name as ImportFormat::parse does (import.rs:129-137).
func ParseFormat(value string) (Format, bool) { return parseFormat(value) }

// ForText is ImportFormat::for_text (import.rs:98-127): the Gboard v1 detection run over the whole text, so a caller that splits it into batches fixes the answer once instead of letting each batch decide on its own. A leading byte-order mark is not content.
func ForText(format Format, text string) Format {
	return detectGboard(format, strings.TrimPrefix(text, "\ufeff"))
}
func detectGboard(format Format, raw string) Format {
	if format != FormatStandard && format != FormatWindows {
		return format
	}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(strings.ToLower(line), "# gboard dictionary version:") {
			if strings.TrimSpace(strings.TrimPrefix(strings.ToLower(line), "# gboard dictionary version:")) == "1" {
				return FormatGboard
			}
			return format
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		columns := strings.SplitN(line, "\t", 4)
		if len(columns) == 3 && languageHint(strings.TrimSpace(columns[2])) {
			return FormatGboard
		}
		return format
	}
	return format
}
func languageHint(value string) bool {
	parts := strings.Split(value, "-")
	if len(parts[0]) < 2 || len(parts[0]) > 3 {
		return false
	}
	for _, r := range parts[0] {
		if r < 'a' || r > 'z' {
			return false
		}
	}
	if len(parts[0]) != 2 && len(parts) == 1 {
		return false
	}
	for _, tag := range parts[1:] {
		if tag == "" || len(tag) > 8 {
			return false
		}
		for _, r := range tag {
			if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
				continue
			}
			return false
		}
	}
	return true
}
func flipped(format Format) (Format, bool) {
	if format == FormatStandard {
		return FormatWindows, true
	}
	if format == FormatWindows {
		return FormatStandard, true
	}
	return "", false
}
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
