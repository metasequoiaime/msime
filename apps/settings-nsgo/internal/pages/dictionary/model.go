package dictionary

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"msime/settings-nsgo/internal/pages/dictionary/locales"
	"msime/settings-nsgo/internal/rust"
)

// Kind is a personal dictionary of the Engine: msime_client_dictionary's entry kinds.
type Kind string

const (
	KindPinyin      Kind = "pinyin"
	KindWubi        Kind = "wubi"
	KindWubi98      Kind = "wubi98"
	KindWubiXSJ     Kind = "wubixsj"
	KindEnglish     Kind = "english"
	KindQuickPhrase Kind = "quick_phrase"
	KindCantonese   Kind = "cantonese"
)

// kinds are the personal dictionaries in the order the 词库 select lists them (localDictionaryKinds).
var kinds = []Kind{KindPinyin, KindWubi, KindWubi98, KindWubiXSJ, KindEnglish, KindQuickPhrase, KindCantonese}

// exportKinds are the personal dictionaries in the order 导出全部 writes them (personalDictionaryExportKinds).
var exportKinds = []Kind{KindPinyin, KindWubi, KindWubi98, KindWubiXSJ, KindQuickPhrase, KindEnglish, KindCantonese}

// Resource is a published, read-only language dictionary the browse action reads.
type Resource string

const (
	ResourceJapanese    Resource = "japanese"
	ResourceKoreanHanja Resource = "korean_hanja"
	ResourceCantonese   Resource = "cantonese"
	ResourceZhuyin      Resource = "zhuyin"
	ResourceStroke      Resource = "stroke"
)

// resources are the language dictionaries in the order the 词库 select lists them after the personal ones.
var resources = []Resource{ResourceJapanese, ResourceKoreanHanja, ResourceCantonese, ResourceZhuyin, ResourceStroke}

// resourceOption is a resource dictionary's value in the 词库 select. Cantonese is both a personal and a published dictionary, so resource values carry a prefix that keeps them apart.
func resourceOption(r Resource) string { return "resource:" + string(r) }

// resourceFromOption is the resource dictionary of a select value, "" for a personal one.
func resourceFromOption(value string) Resource {
	for _, r := range resources {
		if resourceOption(r) == value {
			return r
		}
	}
	return ""
}

// Format is a dictionary file format of the page: the host's import formats plus scel, which the page turns into standard text first.
type Format string

const (
	FormatStandard Format = "standard"
	FormatWindows  Format = "windows"
	FormatRime     Format = "rime"
	FormatHans     Format = "hans"
	FormatScel     Format = "scel"
)

// importOnly reports whether a format can only be imported.
func (f Format) importOnly() bool { return f == FormatHans || f == FormatScel }

// formats are the file formats offered for kind, as dictionaryFormatOptions lists them: automatic pinyin only for pinyin, and Sogou cell dictionaries only for pinyin on a host that converts them.
func formats(kind Kind, scel bool) []Format {
	out := []Format{FormatStandard, FormatWindows, FormatRime}
	if kind == KindPinyin {
		out = append(out, FormatHans)
		if scel {
			out = append(out, FormatScel)
		}
	}
	return out
}

// formatForKind keeps a format valid when the kind changes: the pinyin-only formats fall back to standard.
func formatForKind(kind Kind, f Format) Format {
	if kind != KindPinyin && f.importOnly() {
		return FormatStandard
	}
	return f
}

// fileFormat is the format of one import, inferred from the file name: .yaml and .yml are Rime, .scel a Sogou cell dictionary, anything else the chosen format. A cell dictionary renamed to something else is caught by its header (isScel).
func fileFormat(name string, chosen Format) Format {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, ".yaml"), strings.HasSuffix(lower, ".yml"):
		return FormatRime
	case strings.HasSuffix(lower, ".scel"):
		return FormatScel
	}
	return chosen
}

// Entry is one dictionary entry as msime_client_dictionary lists it.
type Entry struct {
	Kind   string `json:"kind"`
	Key    string `json:"key"`
	Value  string `json:"value"`
	Weight int64  `json:"weight"`
	Source string `json:"source,omitempty"`
}

// bundled reports whether the entry ships with the dictionary rather than being the user's own.
func (e Entry) bundled() bool { return e.Source == "bundled" }

// Failure is a request the input method has not applied yet and gave up on, with its label and reason.
type Failure struct {
	RequestID string `json:"request_id"`
	Label     string `json:"label"`
	Error     string `json:"error"`
}

// ImportResult is client-services::dictionary::import's report.
type ImportResult struct {
	Applied       int64           `json:"applied"`
	Failed        int64           `json:"failed"`
	Truncated     bool            `json:"truncated"`
	Swapped       bool            `json:"swapped"`
	FirstFailures []ImportFailure `json:"first_failures"`
}

// ImportFailure is one skipped row of an import.
type ImportFailure struct {
	Line  int64  `json:"line"`
	Issue string `json:"issue"`
}

// ScelText is dictionary_scel_text's answer: the cell dictionary's name, category, entry count and standard TSV text.
type ScelText struct {
	Name     string `json:"name"`
	Category string `json:"category"`
	Entries  int64  `json:"entries"`
	Text     string `json:"text"`
}

// UpdateStatus is the dictionary update status of the updates action.
type UpdateStatus struct {
	Enabled         bool    `json:"enabled"`
	Version         string  `json:"version"`
	Phase           string  `json:"phase"`
	CheckedAt       int64   `json:"checked_at"`
	DownloadedBytes int64   `json:"downloaded_bytes"`
	TotalBytes      int64   `json:"total_bytes"`
	Error           *string `json:"error"`
	CanRollback     bool    `json:"can_rollback"`
	PendingRestart  bool    `json:"pending_restart"`
}

// PageSize is how many entries one page shows (DICTIONARY_PAGE_SIZE).
const PageSize = 100

// MaxFileBytes is the largest dictionary file the page reads: the batched desktop import's bound (MAX_DICTIONARY_FILE_BYTES); the host's bound on the decoded text is 1.5 times it, so a file accepted here is never refused there for its size.
const MaxFileBytes = 32 << 20

// MaxScelBytes is the largest Sogou cell dictionary, client-services dictionary::scel::MAX_SCEL_BYTES.
const MaxScelBytes = 8 << 20

// MaxExportBytes keeps a whole export within what the page holds at once (MAX_DICTIONARY_EXPORT_BYTES).
const MaxExportBytes = 32 << 20

// exportPageLimit is how many rows one export request reads.
const exportPageLimit = 1000

// maxScannedRows stops a runaway paging loop, as the React export did.
const maxScannedRows = 1_000_000

// errExportLimit is an export past MaxExportBytes.
var errExportLimit = &rust.Error{Code: "dictionary_export_limit"}

// pageStatus says where a page of results stands: an empty first page and the end of the results are told apart (dictionaryPageStatus).
func pageStatus(m locales.Messages, offset, count int, hasMore bool) string {
	if count == 0 {
		if offset == 0 {
			return m.NoMatch()
		}
		return m.NoMore()
	}
	from, to := itoa(offset+1), itoa(offset+count)
	if hasMore {
		return m.PageRangeMore(from, to)
	}
	return m.PageRange(from, to)
}

func itoa(n int) string { return fmt.Sprint(n) }

// asciiLower lowercases ASCII letters alone, as asciiLowercase does.
func asciiLower(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}, s)
}

// keyMatches reports whether an entry's code starts with the query; pinyin and Cantonese codes match without their syllable separators.
func keyMatches(kind, key, query string) bool {
	if query == "" {
		return true
	}
	syllabic := kind == string(KindPinyin) || kind == string(KindCantonese)
	code := func(s string) string {
		s = asciiLower(s)
		if syllabic {
			s = strings.NewReplacer("'", "", " ", "").Replace(s)
		}
		return s
	}
	if !syllabic {
		key = strings.TrimSpace(key)
	}
	return strings.HasPrefix(code(key), code(query))
}

// entryMatches keeps a host's unfiltered answer honest: a query with non-ASCII text matches the word itself, an ASCII one the code (dictionaryEntryMatches).
func entryMatches(e Entry, query string) bool {
	for _, r := range query {
		if r > unicode.MaxASCII {
			word := strings.TrimSpace(query)
			return word != "" && strings.Contains(e.Value, word)
		}
	}
	return keyMatches(e.Kind, e.Key, query)
}

// newRequestID is a request id with the operation's prefix, as randomRequestId writes one.
func newRequestID(prefix string) string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return prefix + "-" + h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// scelMagic is the first four bytes of a cell dictionary: a version this build does not know should still reach the host, which says so, rather than be read as text.
var scelMagic = []byte{0x40, 0x15, 0x00, 0x00}

// isScel reports whether data starts like a cell dictionary; text never starts with NUL bytes, so a renamed one is still recognised.
func isScel(data []byte) bool { return bytes.HasPrefix(data, scelMagic) }

// kindTitle is a personal dictionary's name in the 词库 select.
func kindTitle(m locales.Messages, k Kind) string {
	switch k {
	case KindPinyin:
		return m.KindPinyin()
	case KindWubi:
		return m.KindWubi()
	case KindWubi98:
		return m.KindWubi98()
	case KindWubiXSJ:
		return m.KindWubiXSJ()
	case KindEnglish:
		return m.KindEnglish()
	case KindQuickPhrase:
		return m.KindQuickPhrase()
	case KindCantonese:
		return m.KindCantonese()
	}
	return string(k)
}

// kindLabel is the short name messages use for a personal dictionary (dictionaryKindLabel).
func kindLabel(m locales.Messages, k Kind) string {
	switch k {
	case KindPinyin:
		return m.LabelPinyin()
	case KindWubi:
		return m.LabelWubi()
	case KindWubi98:
		return m.LabelWubi98()
	case KindWubiXSJ:
		return m.LabelWubiXSJ()
	case KindEnglish:
		return m.LabelEnglish()
	case KindQuickPhrase:
		return m.LabelQuickPhrase()
	case KindCantonese:
		return m.LabelCantonese()
	}
	return m.LabelDictionary()
}

// resourceTitle is a language dictionary's name in the 词库 select.
func resourceTitle(m locales.Messages, r Resource) string {
	switch r {
	case ResourceJapanese:
		return m.ResourceJapanese()
	case ResourceKoreanHanja:
		return m.ResourceKoreanHanja()
	case ResourceCantonese:
		return m.ResourceCantonese()
	case ResourceZhuyin:
		return m.ResourceZhuyin()
	case ResourceStroke:
		return m.ResourceStroke()
	}
	return string(r)
}

// resourcePlaceholder is the lookup field's example for a language dictionary.
func resourcePlaceholder(m locales.Messages, r Resource) string {
	switch r {
	case ResourceJapanese:
		return m.PlaceholderJapanese()
	case ResourceKoreanHanja:
		return m.PlaceholderKoreanHanja()
	case ResourceCantonese:
		return m.PlaceholderCantonese()
	case ResourceZhuyin:
		return m.PlaceholderZhuyin()
	}
	return m.PlaceholderStroke()
}

// formatTitle is a file format's name in the format select.
func formatTitle(m locales.Messages, f Format) string {
	switch f {
	case FormatStandard:
		return m.FormatStandard()
	case FormatWindows:
		return m.FormatWindows()
	case FormatRime:
		return m.FormatRime()
	case FormatHans:
		return m.FormatHans()
	}
	return m.FormatScel()
}

// keyHint is the code rule of a kind, always shown under the entry form (dictionaryKindKeyHint).
func keyHint(m locales.Messages, k Kind) string {
	switch k {
	case KindWubi, KindWubi98, KindWubiXSJ:
		return m.HintWubi()
	case KindQuickPhrase:
		return m.HintQuickPhrase()
	case KindEnglish:
		return m.HintEnglish()
	case KindPinyin:
		return m.HintPinyin()
	case KindCantonese:
		return m.HintCantonese()
	}
	return ""
}

// codeOf is a Rust failure's code, "" for any other error.
func codeOf(err error) string {
	var e *rust.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// errorMessage words a dictionary failure by its code, fallback for any other (dictionaryErrorMessage). kind words an invalid entry by the rule its code breaks.
func errorMessage(m locales.Messages, err error, fallback string, kind Kind) string {
	switch codeOf(err) {
	case "dictionary_busy":
		return m.ErrBusy()
	case "dictionary_import_rejected":
		return m.ErrImportRejected()
	case "dictionary_too_large":
		return m.ErrTooLarge()
	case "dictionary_read_rejected":
		return m.ErrReadRejected()
	case "dictionary_export_limit":
		return m.ErrExportLimit()
	case "dictionary_bundled_readonly":
		return m.ErrBundledReadonly()
	case "dictionary_pinyin_unavailable":
		return m.ErrPinyinUnavailable()
	case "dictionary_reset_rejected":
		return m.ErrResetRejected()
	case "dictionary_unavailable":
		return m.ErrUnavailable()
	case "dictionary_invalid_entry":
		return invalidEntryMessage(m, kind)
	case "dictionary_scel_unsupported":
		return m.ErrScelUnsupported()
	case "dictionary_scel_malformed":
		return m.ErrScelMalformed()
	case "dictionary_scel_empty":
		return m.ErrScelEmpty()
	case "dictionary_scel_invalid":
		return m.ErrScelInvalid()
	case "dictionary_invalid_word":
		return m.ErrInvalidWord()
	}
	return fallback
}

func invalidEntryMessage(m locales.Messages, k Kind) string {
	switch k {
	case KindPinyin:
		return m.InvalidPinyin()
	case KindWubi, KindWubi98, KindWubiXSJ:
		return m.InvalidWubi()
	case KindQuickPhrase:
		return m.InvalidQuickPhrase()
	case KindEnglish:
		return m.InvalidEnglish()
	case KindCantonese:
		return m.InvalidCantonese()
	}
	return m.InvalidEntry()
}

// pageError is a failure the page itself raises with a sentence for the user, such as a file over the size bound.
type pageError struct{ text string }

func (e *pageError) Error() string { return e.text }

// importFailure words a failed import: a coded refusal, the page's own sentence, or the general hint (importFailureMessage).
func importFailure(m locales.Messages, label string, err error) string {
	if coded := errorMessage(m, err, "", ""); coded != "" {
		return m.ImportFailedBecause(label, coded)
	}
	var pe *pageError
	if errors.As(err, &pe) {
		return m.ImportFailedBecause(label, pe.text)
	}
	if code := codeOf(err); code != "" {
		return m.ImportFailedBecause(label, code)
	}
	return m.ImportFailed(label)
}

// describeImport is the notice after an import (describeImportResult); source is the sentence naming where the rows came from, such as a cell dictionary.
func describeImport(m locales.Messages, label string, r ImportResult, source string) string {
	var b strings.Builder
	b.WriteString(source)
	b.WriteString(m.ImportDone(label, fmt.Sprint(r.Applied)))
	if r.Failed > 0 {
		lines := make([]string, 0, len(r.FirstFailures))
		rejected := false
		for _, f := range r.FirstFailures {
			lines = append(lines, fmt.Sprint(f.Line))
			if f.Issue == "rejected" {
				rejected = true
			}
		}
		if len(lines) > 0 {
			b.WriteString(m.ImportSkippedAt(fmt.Sprint(r.Failed), strings.Join(lines, "、")))
		} else {
			b.WriteString(m.ImportSkipped(fmt.Sprint(r.Failed)))
		}
		if rejected {
			b.WriteString(m.ImportRejectedRows())
		}
	}
	if r.Truncated {
		b.WriteString(m.ImportTruncated())
	}
	if r.Swapped {
		b.WriteString(m.ImportSwapped())
	}
	return b.String()
}

// scelSource is the sentence that opens the notice of a cell dictionary import.
func scelSource(m locales.Messages, name string, entries int64) string {
	if name != "" {
		return m.ScelSourceNamed(name, fmt.Sprint(entries))
	}
	return m.ScelSource(fmt.Sprint(entries))
}

// exportName is the file name of one kind's export (dictionaryExportName).
func exportName(m locales.Messages, k Kind) string {
	switch k {
	case KindPinyin:
		return m.ExportNamePinyin()
	case KindWubi:
		return m.ExportNameWubi()
	case KindWubi98:
		return m.ExportNameWubi98()
	case KindWubiXSJ:
		return m.ExportNameWubiXSJ()
	case KindEnglish:
		return m.ExportNameEnglish()
	case KindQuickPhrase:
		return m.ExportNameQuickPhrase()
	}
	return m.ExportNameCantonese()
}

// exportPayload is one kind's export file: the host's rows with a BOM, pinyin without single characters, the column order the format names (dictionaryExportPayload).
func exportPayload(k Kind, f Format, text string) (body string, rows int, err error) {
	var kept []string
	wordColumn := 0
	if f == FormatWindows {
		wordColumn = 1
	}
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if k == KindPinyin {
			columns := strings.Split(line, "\t")
			word := ""
			if wordColumn < len(columns) {
				word = strings.TrimSpace(columns[wordColumn])
			}
			if utf8.RuneCountInString(word) <= 1 {
				continue
			}
		}
		kept = append(kept, line)
	}
	if len(kept) == 0 {
		return "", 0, nil
	}
	body = "\ufeff" + strings.Join(kept, "\n") + "\n"
	if len(body) > MaxExportBytes {
		return "", 0, errExportLimit
	}
	return body, len(kept), nil
}

// personalExportHeader opens 导出全部's file.
const personalExportHeader = "# 类别\t编码\t词条\t权重\n"

// personalExportRow is one row of 导出全部's file.
func personalExportRow(m locales.Messages, e Entry) string {
	return kindLabel(m, Kind(e.Kind)) + "\t" + e.Key + "\t" + e.Value + "\t" + fmt.Sprint(e.Weight)
}

// personalExportPayload is 导出全部's file: every user entry, grouped by kind in export order (personalDictionaryExportPayload).
func personalExportPayload(m locales.Messages, entries []Entry) (body string, rows int, err error) {
	var lines []string
	for _, k := range exportKinds {
		for _, e := range entries {
			if Kind(e.Kind) == k {
				lines = append(lines, personalExportRow(m, e))
			}
		}
	}
	body = personalExportHeader
	if len(lines) > 0 {
		body += strings.Join(lines, "\n") + "\n"
	}
	if len(body) > MaxExportBytes {
		return "", 0, errExportLimit
	}
	return body, len(lines), nil
}
