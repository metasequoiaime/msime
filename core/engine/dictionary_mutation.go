package engine

import (
	"errors"

	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/dictionary/mutate"
	"msime/core/dictionary/query"
	msimeengine "msime/engine-go"
)

func dictionaryBindingPaths(paths query.Paths) msimeengine.DictionaryReadPaths {
	return msimeengine.DictionaryReadPaths{DictionaryRequestPaths: msimeengine.DictionaryRequestPaths{Resources: paths.Resources, UserData: paths.UserData, Cache: paths.Cache, Dictionaries: paths.Dictionaries, EnabledSchemes: paths.EnabledSchemes}, JapaneseDictionary: paths.Japanese, CantoneseDictionary: paths.Cantonese, ZhuyinDictionary: paths.Zhuyin, StrokeDictionary: paths.Stroke, WubiDictionary: paths.Wubi}
}

func (engine *Engine) dictionaryEntryCall(request any, output any) error {
	encoded, err := sjson.Marshal(request)
	if err != nil {
		return mutate.ErrEdit
	}
	raw, err := engine.library.DictionaryEntryPrimitive(encoded)
	if err != nil {
		return mutate.ErrEdit
	}
	if serde.Parse(raw, output) != nil {
		return mutate.ErrEdit
	}
	return nil
}

func (engine *Engine) ValidateDictionaryEntry(entry mutate.Entry, previous bool) (mutate.Entry, error) {
	var result struct {
		_     serde.Serde `serde:"Validated,deny_unknown_fields"`
		Entry *struct {
			_      serde.Serde `serde:"Entry,deny_unknown_fields"`
			Kind   string      `serde:"kind"`
			Key    string      `serde:"key"`
			Value  string      `serde:"value"`
			Weight int64       `serde:"weight"`
		} `serde:"entry"`
		Problem *string `serde:"problem"`
	}
	if err := engine.dictionaryEntryCall(map[string]any{"operation": "validate", "entry": entry, "previous": previous}, &result); err != nil {
		return mutate.Entry{}, err
	}
	if result.Problem != nil {
		switch *result.Problem {
		case "Weight must be between 1 and 100000000", "A valid, bounded UTF-8 word and input code are required", "The word contains an unsupported control character", "Use complete pinyin syllables separated by apostrophes or spaces", "Each character must have one pinyin syllable (maximum 64)", "Wubi codes contain one to four letters", "Quick-phrase codes contain one to 32 letters or digits", "English codes contain letters, hyphens and apostrophes", "Use Jyutping syllables separated by spaces or apostrophes", "Each character must have one Jyutping syllable (maximum 64)":
			return mutate.Entry{}, mutate.Invalid(*result.Problem)
		default:
			return mutate.Entry{}, mutate.ErrEdit
		}
	}
	if result.Entry == nil {
		return mutate.Entry{}, mutate.ErrEdit
	}
	v := result.Entry
	return mutate.Entry{Kind: v.Kind, Key: v.Key, Value: v.Value, Weight: v.Weight}, nil
}

func (engine *Engine) NormalizeDictionaryPinyin(key string, syllables uint32) (string, error) {
	var result string
	err := engine.dictionaryEntryCall(map[string]any{"operation": "normalize", "key": key, "syllables": syllables}, &result)
	return result, err
}

func (engine *Engine) DictionaryPronunciation(paths query.Paths, word string) (string, error) {
	var result string
	err := engine.dictionaryEntryCall(map[string]any{"operation": "pronunciation", "paths": dictionaryBindingPaths(paths), "word": word}, &result)
	return result, err
}

type dictionaryWriter struct{ raw *msimeengine.DictionaryWriter }

func (engine *Engine) OpenDictionaryWriter(paths query.Paths) (mutate.Writer, error) {
	w, err := engine.library.OpenDictionaryWriter(dictionaryBindingPaths(paths))
	if err != nil {
		if errors.Is(err, msimeengine.StatusBusy) {
			return nil, mutate.ErrBusy
		}
		return nil, mutate.ErrAccess
	}
	return &dictionaryWriter{raw: w}, nil
}

func (w *dictionaryWriter) call(request any, output any) error {
	encoded, err := sjson.Marshal(request)
	if err != nil {
		return mutate.ErrEdit
	}
	raw, err := w.raw.Apply(encoded)
	if err != nil {
		return mutate.ErrEdit
	}
	if serde.Parse(raw, output) != nil {
		return mutate.ErrEdit
	}
	return nil
}

func (w *dictionaryWriter) Edit(edit mutate.Edit) error {
	var applied bool
	err := w.call(map[string]any{"operation": "edit", "edit": edit}, &applied)
	if err == nil && !applied {
		return mutate.ErrEdit
	}
	return err
}
func (w *dictionaryWriter) Bundled(previous mutate.Entry, weight *int64, id string) error {
	var applied bool
	err := w.call(map[string]any{"operation": "bundled", "previous": previous, "weight": weight, "request_id": id}, &applied)
	if err == nil && !applied {
		return mutate.ErrEdit
	}
	return err
}
func (w *dictionaryWriter) Batch(edits []mutate.Edit) ([]bool, error) {
	var results []bool
	if err := w.call(map[string]any{"operation": "batch", "edits": edits}, &results); err != nil {
		return nil, err
	}
	if len(results) != len(edits) {
		return nil, mutate.ErrEdit
	}
	return results, nil
}
func (w *dictionaryWriter) Reset() error {
	var applied bool
	err := w.call(map[string]any{"operation": "reset"}, &applied)
	if err == nil && !applied {
		return mutate.ErrReset
	}
	return err
}
func (w *dictionaryWriter) Close() error { return w.raw.Close() }
