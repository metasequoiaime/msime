package mutate

import (
	"errors"
	"strings"
	"testing"

	"msime/core/dictionary/query"
)

type fixture struct {
	opens, closes int
	openErr       error
	validations   []bool
	edits         []Edit
	batches       [][]Edit
	batchErr      bool
	normalize     func(string, uint32) (string, error)
}

func (f *fixture) ValidateDictionaryEntry(e Entry, p bool) (Entry, error) {
	f.validations = append(f.validations, p)
	return e, nil
}
func (f *fixture) NormalizeDictionaryPinyin(k string, n uint32) (string, error) {
	if f.normalize != nil {
		return f.normalize(k, n)
	}
	return k, nil
}
func (f *fixture) DictionaryPronunciation(query.Paths, string) (string, error) { return "ni'hao", nil }
func (f *fixture) OpenDictionaryWriter(query.Paths) (Writer, error) {
	f.opens++
	if f.openErr != nil {
		return nil, f.openErr
	}
	return f, nil
}
func (f *fixture) Edit(e Edit) error {
	f.edits = append(f.edits, e)
	if e.Replacement != nil && e.Replacement.Value == "合成拒绝" {
		return ErrEdit
	}
	return nil
}
func (f *fixture) Bundled(e Entry, w *int64, id string) error {
	f.edits = append(f.edits, Edit{Previous: &e, RequestID: id})
	return nil
}
func (f *fixture) Batch(e []Edit) ([]bool, error) {
	f.batches = append(f.batches, e)
	if f.batchErr {
		return nil, ErrEdit
	}
	result := make([]bool, len(e))
	for i := range e {
		result[i] = true
	}
	return result, nil
}
func (f *fixture) Reset() error { return nil }
func (f *fixture) Close() error { f.closes++; return nil }

var full = query.Paths{EnabledSchemes: []string{"quanpin", "wubi"}}

func TestApplyNormalizesOnlyReplacementAndHoldsOneWriter(t *testing.T) {
	f := &fixture{normalize: func(k string, n uint32) (string, error) {
		if k != "nihao" || n != 2 {
			t.Fatal(k, n)
		}
		return "ni'hao", nil
	}}
	old := &Row{Entry: Entry{Kind: "pinyin", Key: "NI HAO", Value: "你好", Weight: 0}}
	newRow := &Row{Entry: Entry{Kind: "pinyin", Key: "NIHAO", Value: "你好", Weight: -1}}
	if err := Apply(f, full, old, newRow, "synthetic"); err != nil {
		t.Fatal(err)
	}
	if f.opens != 1 || f.closes != 1 || len(f.edits) != 1 || len(f.validations) != 2 || !f.validations[0] || f.validations[1] {
		t.Fatal(f)
	}
	if f.edits[0].Previous.Key != "ni hao" || f.edits[0].Previous.Weight != 0 || f.edits[0].Replacement.Key != "ni'hao" || f.edits[0].Replacement.Weight != 1 {
		t.Fatal(f.edits[0])
	}
}

func TestBundledAndPersonalErrorsKeepTheirLeaseOrder(t *testing.T) {
	row := &Row{Entry: Entry{Kind: "english", Key: "synthetic", Value: "synthetic", Weight: 1}, Source: "bundled"}
	f := &fixture{openErr: ErrBusy}
	if err := Apply(f, full, row, nil, ""); !errors.Is(err, ErrBusy) || f.opens != 1 {
		t.Fatal(err, f.opens)
	}
	f = &fixture{openErr: ErrBusy}
	row.Source = "user"
	if err := Apply(f, full, row, nil, ""); err == nil || err.Error() != "dictionary request id required" || f.opens != 0 {
		t.Fatal(err, f.opens)
	}
	row.Source = "bundled"
	changed := *row
	changed.Key = "changed"
	f = &fixture{}
	if err := Apply(f, full, row, &changed, "id"); !errors.Is(err, ErrReadOnly) || f.opens != 0 {
		t.Fatal(err, f.opens)
	}
	f = &fixture{}
	row.Source = "user"
	row.Kind = "wubi"
	row.Key = "ab"
	if err := Apply(f, query.Paths{EnabledSchemes: []string{"japanese"}}, row, nil, "id"); !errors.Is(err, ErrNoChinese) || len(f.validations) != 0 || f.opens != 0 {
		t.Fatal(err, f)
	}
}

func TestImportBatchesWithinOneMaintenanceWindow(t *testing.T) {
	f := &fixture{}
	result, err := Import(f, full, "quick_phrase", "standard", strings.Repeat("合成\tab\t7\n", 130), "synthetic")
	if err != nil || result.Applied != 130 || result.Failed != 0 || f.opens != 1 || f.closes != 1 || len(f.batches) != 2 || len(f.batches[0]) != 128 || len(f.batches[1]) != 2 {
		t.Fatal(result, err, f)
	}
	if f.batches[0][127].RequestID != "synthetic-127" || f.batches[1][0].RequestID != "synthetic-128" {
		t.Fatal(f.batches)
	}
}

func TestImportRollsBackBatchThenRetriesAndOrdersFailures(t *testing.T) {
	f := &fixture{batchErr: true}
	result, err := Import(f, full, "quick_phrase", "standard", "合成拒绝\tab\n坏行\n合成成功\tcd\n", "synthetic")
	if err != nil || result.Applied != 1 || result.Failed != 2 || len(f.batches) != 1 || len(f.edits) != 2 || f.opens != 1 || f.closes != 1 || len(result.FirstFailures) != 2 || result.FirstFailures[0].Line != 1 || result.FirstFailures[1].Line != 2 {
		t.Fatal(result, err, f)
	}
	f = &fixture{openErr: ErrBusy}
	if _, err := Import(f, full, "english", "standard", "synthetic\tsynthetic\n", "bad id"); err == nil || err.Error() != "invalid dictionary request ID" || f.opens != 0 {
		t.Fatal(err, f.opens)
	}
}
