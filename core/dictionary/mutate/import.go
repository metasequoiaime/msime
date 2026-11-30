package mutate

import (
	"sort"
	"strconv"
	"strings"

	"msime/core/base/text"
	importx "msime/core/dictionary/import"
	"msime/core/dictionary/query"
)

type ImportResult struct {
	Applied       int             `json:"applied"`
	Failed        int             `json:"failed"`
	FirstFailures []ImportFailure `json:"first_failures"`
	Swapped       bool            `json:"swapped"`
	Truncated     bool            `json:"truncated"`
}

// ImportFailure 保持 Host API 先投影为 Value 后的键序。
type ImportFailure struct {
	Issue importx.Issue `json:"issue"`
	Line  int           `json:"line"`
}

func Import(engine Engine, paths query.Paths, kind, format, raw, id string) (ImportResult, error) {
	if err := RequireKind(paths, kind); err != nil {
		return ImportResult{}, err
	}
	if engine == nil {
		return ImportResult{}, ErrEngine
	}
	report := importx.Report{FirstFailures: []importx.Failure{}}
	entries := []Entry{}
	if format == "hans" {
		if kind != "pinyin" || raw == "" || len(raw) > 1<<20 || text.HasDisallowedControlWithLineBreaks(raw) {
			return ImportResult{}, Error("invalid dictionary import")
		}
		for _, line := range strings.Split(raw, "\n") {
			word := strings.TrimSpace(line)
			if word == "" || strings.HasPrefix(word, "#") {
				continue
			}
			if len(entries) >= 1000 || len(word) > 1024 {
				return ImportResult{}, Error("invalid dictionary import")
			}
			for _, r := range word {
				if !IsHan(r) {
					return ImportResult{}, Error("invalid dictionary import")
				}
			}
			key, err := engine.DictionaryPronunciation(paths, word)
			if err != nil {
				return ImportResult{}, err
			}
			if key == "" || len(key) > 256 {
				return ImportResult{}, Error("dictionary pinyin unavailable")
			}
			entries = append(entries, Entry{Kind: kind, Key: key, Value: word, Weight: 10000})
		}
		if len(entries) == 0 {
			return ImportResult{}, Error("invalid dictionary import")
		}
	} else {
		parsed, err := importx.Parse(importx.Kind(kind), format, raw, 1<<20)
		if err != nil {
			return ImportResult{}, Error(err.Error())
		}
		report = parsed
		usable := make([]importx.Entry, 0, len(report.Entries))
		for _, row := range report.Entries {
			if kind == "pinyin" {
				key, err := NormalizePinyin(engine, row.Key, row.Value)
				if err != nil {
					return ImportResult{}, err
				}
				if key == "" {
					report.Failed++
					if len(report.FirstFailures) < 5 {
						report.FirstFailures = append(report.FirstFailures, importx.Failure{Line: row.Line, Issue: importx.IssuePinyin})
					}
					continue
				}
				row.Key = key
			}
			usable = append(usable, row)
			entries = append(entries, Entry{Kind: kind, Key: row.Key, Value: row.Value, Weight: row.Weight})
		}
		report.Entries = usable
	}
	if !text.IsBoundedASCIIIdentifier(id, 120) {
		return ImportResult{}, Error("invalid dictionary request ID")
	}
	writer, err := engine.OpenDictionaryWriter(paths)
	if err != nil {
		return ImportResult{}, err
	}
	defer writer.Close()
	applied := 0
	rejected := []int{}
	for start := 0; start < len(entries); start += 128 {
		end := min(start+128, len(entries))
		edits := make([]Edit, 0, end-start)
		for i := start; i < end; i++ {
			edits = append(edits, Edit{Replacement: &entries[i], RequestID: id + "-" + strconv.Itoa(i)})
		}
		outcomes, batchErr := writer.Batch(edits)
		if batchErr != nil {
			outcomes = make([]bool, len(edits))
			for i, edit := range edits {
				outcomes[i] = writer.Edit(edit) == nil
			}
		}
		if len(outcomes) != len(edits) {
			return ImportResult{}, ErrEdit
		}
		for i, ok := range outcomes {
			if ok {
				applied++
				continue
			}
			line := 0
			if start+i < len(report.Entries) {
				line = report.Entries[start+i].Line
			}
			rejected = append(rejected, line)
		}
	}
	if applied == 0 && len(rejected) > 0 {
		return ImportResult{}, Error("dictionary import rejected")
	}
	report.Failed += len(rejected)
	for _, line := range rejected {
		report.FirstFailures = append(report.FirstFailures, importx.Failure{Line: line, Issue: importx.IssueRejected})
		sort.SliceStable(report.FirstFailures, func(i, j int) bool { return report.FirstFailures[i].Line < report.FirstFailures[j].Line })
		if len(report.FirstFailures) > 5 {
			report.FirstFailures = report.FirstFailures[:5]
		}
	}
	failures := make([]ImportFailure, 0, len(report.FirstFailures))
	for _, failure := range report.FirstFailures {
		failures = append(failures, ImportFailure{Issue: failure.Issue, Line: failure.Line})
	}
	return ImportResult{Applied: applied, Failed: report.Failed, FirstFailures: failures, Swapped: report.Swapped, Truncated: report.Truncated}, nil
}
