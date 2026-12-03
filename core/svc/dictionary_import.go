package svc

import (
	"encoding/json"
	"strings"

	importx "msime/core/dictionary/import"
	"msime/core/wire"
)

const (
	dictionaryImportRequestLimit   = 1_200_000
	dictionaryImportResourcesLimit = 4 * 1024
)

type dictionaryImportRequest struct {
	Kind   importx.Kind `json:"kind"`
	Format string       `json:"format"`
	Text   string       `json:"text"`
}

func init() { addArea("dictionary_import", dictionaryImportRegister) }

func dictionaryImportRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{Name: "dictionary_import_entries", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}, {Name: "resources", Enc: wire.EncText}}}, func(r *Request) []byte {
		return dictionaryImportEntries(r, d)
	})
}

func dictionaryImportEntries(r *Request, d *Deps) []byte {
	args, err := DecodeRow(wire.ShapeMulti, []RowArg{{Name: "request", Kind: KindJSON}, {Name: "resources", Kind: KindText}}, r.Params)
	if err != nil {
		return InvalidParams(r.Method, err.Error())
	}
	request := args[0].([]byte)
	resources := args[1].(string)
	if len(request) > dictionaryImportRequestLimit || len(resources) > dictionaryImportResourcesLimit {
		return Err("invalid dictionary buffer", nil)
	}
	if d.DictionaryImportEntriesEngine != nil {
		answer, err := d.DictionaryImportEntriesEngine.DictionaryImportEntries(request, []byte(resources))
		if err != nil {
			return Err("engine_unavailable", nil)
		}
		return answer
	}
	var input dictionaryImportRequest
	if err := json.Unmarshal(request, &input); err != nil {
		return Err("invalid dictionary import", nil)
	}
	if d.DictionaryValidationEngine == nil && d.DictionaryHansEngine == nil {
		return Err("engine_unavailable", nil)
	}
	if strings.EqualFold(input.Format, "hans") {
		if d.DictionaryHansEngine == nil {
			return Err("engine_unavailable", nil)
		}
		value, err := d.DictionaryHansEngine.DictionaryHansEntries([]byte(input.Text), resources)
		if err != nil {
			return Err("engine_error", map[string]string{"detail": err.Error()})
		}
		var result struct {
			Entries []DictionaryValidationEntry `json:"entries"`
		}
		if err := json.Unmarshal(value, &result); err != nil || len(result.Entries) == 0 {
			return Err("dictionary import rejected", nil)
		}
		return OK(map[string]any{"applied": len(result.Entries), "failed": 0, "truncated": false, "swapped": false, "first_failures": []any{}, "entries": result.Entries})
	}
	if d.DictionaryValidationEngine == nil {
		return Err("engine_unavailable", nil)
	}
	report, err := importx.Parse(input.Kind, input.Format, input.Text, 1<<20)
	if err != nil {
		return Err(err.Error(), nil)
	}
	entries := make([]DictionaryValidationEntry, 0, len(report.Entries))
	for _, entry := range report.Entries {
		normalized, validateErr := d.DictionaryValidationEngine.UserDictionaryValidate(DictionaryValidationEntry{Kind: string(input.Kind), Key: entry.Key, Value: entry.Value, Weight: entry.Weight})
		if validateErr != nil {
			report.Failed++
			if len(report.FirstFailures) < importx.ReportedFailures {
				report.FirstFailures = append(report.FirstFailures, importx.Failure{Line: entry.Line, Issue: importx.IssueRejected})
			}
			continue
		}
		entries = append(entries, normalized)
	}
	if len(entries) == 0 {
		return Err("dictionary import rejected", nil)
	}
	return OK(map[string]any{
		"applied":        len(entries),
		"failed":         report.Failed,
		"truncated":      report.Truncated,
		"swapped":        report.Swapped,
		"first_failures": report.FirstFailures,
		"entries":        entries,
	})
}
