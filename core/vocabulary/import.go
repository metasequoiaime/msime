package vocabulary

import (
	"errors"
	"strings"
	"unicode/utf8"

	"msime/core/base/text"
)

const (
	MaxImportBytes = 8 * 1024 * 1024
	MaxImportRows  = MaxEntries
	importFailures = 5
)

// ImportIssue 是一行导入数据被跳过的原因。
type ImportIssue string

const (
	ImportColumnCount    ImportIssue = "column_count"
	ImportEmptyWord      ImportIssue = "empty_word"
	ImportWordTooLong    ImportIssue = "word_too_long"
	ImportControl        ImportIssue = "control_character"
	ImportEmptyMeaning   ImportIssue = "empty_meaning"
	ImportMeaningTooLong ImportIssue = "meaning_too_long"
	ImportPhoneticLong   ImportIssue = "phonetic_too_long"
	ImportDuplicate      ImportIssue = "duplicate"
)

// ImportFailure 是一条不回显原文的导入错误。
type ImportFailure struct {
	Line  int         `json:"line"`
	Issue ImportIssue `json:"issue"`
}

// ImportReport 是词表导入的统计结果。
type ImportReport struct {
	Entries       []Entry         `json:"entries"`
	Failed        int             `json:"failed"`
	FirstFailures []ImportFailure `json:"firstFailures"`
	Truncated     bool            `json:"truncated"`
}

var (
	ErrImportEmpty        = errors.New("wordbook import is empty")
	ErrImportTooLarge     = errors.New("wordbook import is too large")
	ErrImportControl      = errors.New("wordbook import contains unsupported control characters")
	ErrImportNoUsableRows = errors.New("wordbook import contains no usable rows")
)

// ParseWordbookImport parses the CSV/TXT format used by vocabulary_review.import.
func ParseWordbookImport(input string, maximum int) (ImportReport, error) {
	input = strings.TrimPrefix(input, "\ufeff")
	if input == "" {
		return ImportReport{}, ErrImportEmpty
	}
	if len(input) > maximum {
		return ImportReport{}, ErrImportTooLarge
	}
	if !utf8.ValidString(input) {
		return ImportReport{}, ErrImportControl
	}
	if text.HasDisallowedControl(input) {
		return ImportReport{}, ErrImportControl
	}
	delimiter := ','
	for _, line := range strings.Split(input, "\n") {
		line = strings.TrimSuffix(line, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		parsed := splitImportColumns(line, ',', false)
		if strings.Contains(line, "\t") && (parsed.UnquotedTab || len(parsed.Columns) == 1) {
			delimiter = '\t'
		}
		break
	}
	report := ImportReport{Entries: make([]Entry, 0), FirstFailures: make([]ImportFailure, 0, importFailures)}
	seen := make(map[string]struct{})
	examined := 0
	quotedContinuation := false
	for lineNumber, line := range strings.Split(input, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if quotedContinuation {
			quotedContinuation = splitImportColumns(line, ',', true).UnclosedQuote
			continue
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if examined >= MaxImportRows {
			report.Truncated = true
			break
		}
		examined++
		parsed := splitImportColumns(line, delimiter, false)
		if parsed.UnclosedQuote {
			recordImportFailure(&report, lineNumber+1, ImportColumnCount)
			quotedContinuation = true
			continue
		}
		entry, issue, ok := parseImportRow(parsed.Columns)
		if !ok {
			recordImportFailure(&report, lineNumber+1, issue)
			continue
		}
		if _, duplicate := seen[entry.Word]; duplicate {
			recordImportFailure(&report, lineNumber+1, ImportDuplicate)
			continue
		}
		seen[entry.Word] = struct{}{}
		report.Entries = append(report.Entries, entry)
	}
	if len(report.Entries) == 0 {
		return ImportReport{}, ErrImportNoUsableRows
	}
	return report, nil
}

func parseImportRow(columns []string) (Entry, ImportIssue, bool) {
	if len(columns) != 2 && len(columns) != 3 {
		return Entry{}, ImportColumnCount, false
	}
	entry := Entry{Word: strings.TrimSpace(columns[0]), Meaning: strings.TrimSpace(columns[len(columns)-1])}
	if len(columns) == 3 {
		entry.Phonetic = strings.TrimSpace(columns[1])
	}
	if entry.Word == "" {
		return Entry{}, ImportEmptyWord, false
	}
	if utf8.RuneCountInString(entry.Word) > MaxWordChars {
		return Entry{}, ImportWordTooLong, false
	}
	if entry.Meaning == "" {
		return Entry{}, ImportEmptyMeaning, false
	}
	if utf8.RuneCountInString(entry.Meaning) > MaxMeaningChars {
		return Entry{}, ImportMeaningTooLong, false
	}
	if utf8.RuneCountInString(entry.Phonetic) > MaxPhoneticChars {
		return Entry{}, ImportPhoneticLong, false
	}
	if !entry.IsValid() {
		return Entry{}, ImportControl, false
	}
	return entry, "", true
}

func recordImportFailure(report *ImportReport, line int, issue ImportIssue) {
	report.Failed++
	if len(report.FirstFailures) < importFailures {
		report.FirstFailures = append(report.FirstFailures, ImportFailure{Line: line, Issue: issue})
	}
}

type importColumns struct {
	Columns       []string
	UnclosedQuote bool
	UnquotedTab   bool
}

func splitImportColumns(line string, delimiter rune, quoted bool) importColumns {
	if delimiter == '\t' {
		return importColumns{Columns: strings.SplitN(line, "\t", 4), UnquotedTab: strings.ContainsRune(line, '\t')}
	}
	columns := make([]string, 0, 4)
	current := strings.Builder{}
	fieldStarted := quoted
	unquotedTab := false
	runes := []rune(line)
	for index := 0; index < len(runes); index++ {
		character := runes[index]
		unquotedTab = unquotedTab || (character == '\t' && !quoted)
		switch {
		case character == '"' && quoted:
			if index+1 < len(runes) && runes[index+1] == '"' {
				index++
				if len(columns) < 4 {
					current.WriteRune('"')
				}
			} else {
				quoted = false
			}
		case character == '"' && !fieldStarted:
			current.Reset()
			quoted = true
			fieldStarted = true
		case character == delimiter && !quoted:
			if len(columns) < 4 {
				columns = append(columns, current.String())
				current.Reset()
			}
			fieldStarted = false
		default:
			if len(columns) < 4 {
				current.WriteRune(character)
			}
			if !isImportWhitespace(character) {
				fieldStarted = true
			}
		}
	}
	if len(columns) < 4 {
		columns = append(columns, current.String())
	}
	return importColumns{Columns: columns, UnclosedQuote: quoted, UnquotedTab: unquotedTab}
}

func isImportWhitespace(value rune) bool {
	return value == ' ' || value == '\t' || value == '\n' || value == '\r' || value == '\v' || value == '\f'
}
