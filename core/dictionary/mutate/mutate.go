package mutate

import (
	"errors"
	"strings"

	"msime/core/base/text"
	"msime/core/dictionary/query"
)

type Entry struct {
	Kind   string `json:"kind"`
	Key    string `json:"key"`
	Value  string `json:"value"`
	Weight int64  `json:"weight"`
}
type Row struct {
	Entry
	Source string
}
type Edit struct {
	Previous    *Entry `json:"previous"`
	Replacement *Entry `json:"replacement"`
	RequestID   string `json:"request_id"`
}
type Engine interface {
	ValidateDictionaryEntry(Entry, bool) (Entry, error)
	NormalizeDictionaryPinyin(string, uint32) (string, error)
	DictionaryPronunciation(query.Paths, string) (string, error)
	OpenDictionaryWriter(query.Paths) (Writer, error)
}
type Writer interface {
	Edit(Edit) error
	Bundled(Entry, *int64, string) error
	Batch([]Edit) ([]bool, error)
	Reset() error
	Close() error
}
type Error string

func (e Error) Error() string { return string(e) }

const (
	ErrAccess    Error = "dictionary access unavailable"
	ErrBusy      Error = "dictionary maintenance busy"
	ErrEdit      Error = "dictionary edit rejected"
	ErrReset     Error = "learned-data reset rejected"
	ErrEngine    Error = "engine_unavailable"
	ErrNoChinese Error = "this edition of the input method has no Chinese dictionary; only English words can be edited"
	ErrReadOnly  Error = "bundled dictionary entry is read-only"
)

func Invalid(reason string) error { return Error("invalid dictionary entry: " + reason) }
func FoldASCII(value string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + 32
		}
		return r
	}, value)
}
func IsHan(r rune) bool {
	return r >= 0x3400 && r <= 0x4dbf || r >= 0x4e00 && r <= 0x9fff || r >= 0xf900 && r <= 0xfaff || r >= 0x20000 && r <= 0x2fa1f
}

func RequireKind(paths query.Paths, kind string) error {
	if kind == "english" || kind == "cantonese" {
		return nil
	}
	for _, scheme := range paths.EnabledSchemes {
		if scheme == "quanpin" || scheme == "shuangpin" || scheme == "wubi" {
			return nil
		}
	}
	return ErrNoChinese
}

func hostValidate(entry Entry, previous bool) error {
	limit := 512
	switch entry.Kind {
	case "wubi", "wubi98", "wubixsj":
		limit = 4
	case "quick_phrase":
		limit = 32
	case "english":
		limit = 64
	}
	if entry.Key == "" || len(entry.Key) > limit {
		return Invalid("code is empty or too long")
	}
	valid := true
	hasLetter := false
	for _, b := range []byte(entry.Key) {
		letter := b >= 'a' && b <= 'z'
		hasLetter = hasLetter || letter
		allowed := letter
		switch entry.Kind {
		case "pinyin":
			allowed = allowed || b == '\'' || b == ' '
		case "english":
			allowed = letter || b >= 'A' && b <= 'Z' || b == '-' || b == '\''
		case "cantonese":
			allowed = allowed || b == '\'' || b == ' ' || b >= '1' && b <= '6'
		case "quick_phrase":
			allowed = allowed || b >= '0' && b <= '9'
		}
		valid = valid && allowed
	}
	if entry.Kind == "cantonese" && !hasLetter {
		valid = false
	}
	if !valid {
		return Invalid("code contains characters this dictionary does not accept")
	}
	if entry.Value == "" || len(entry.Value) > 4096 {
		return Invalid("word is empty or too long")
	}
	var allowed []rune
	if entry.Kind == "quick_phrase" {
		allowed = []rune{'\n', '\t'}
	}
	if text.HasDisallowedControlWithAllowed(entry.Value, allowed) {
		return Invalid("word contains a control character")
	}
	if entry.Weight < 0 || !previous && (entry.Weight < 1 || entry.Weight > 100_000_000) {
		return Invalid("weight is outside 1 to 100000000")
	}
	return nil
}

func NormalizePinyin(engine Engine, key, word string) (string, error) {
	var count uint32
	for _, r := range word {
		if IsHan(r) {
			count++
		}
	}
	if count < 1 || count > 128 {
		return "", nil
	}
	return engine.NormalizeDictionaryPinyin(key, count)
}

func Replacement(engine Engine, entry Entry) (Entry, error) {
	entry.Key = FoldASCII(entry.Key)
	entry.Weight = max(entry.Weight, 1)
	if err := hostValidate(entry, false); err != nil {
		return Entry{}, err
	}
	if entry.Kind == "quick_phrase" {
		for _, b := range []byte(entry.Key) {
			if b < 'a' || b > 'z' {
				return Entry{}, Invalid("code contains characters this dictionary does not accept")
			}
		}
	}
	if entry.Kind == "pinyin" {
		key, err := NormalizePinyin(engine, entry.Key, entry.Value)
		if err != nil {
			return Entry{}, err
		}
		if key != "" {
			entry.Key = key
		}
	}
	return entry, nil
}

func Apply(engine Engine, paths query.Paths, previous, replacement *Row, requestID string) error {
	if previous != nil && previous.Source == "bundled" {
		var weight *int64
		if replacement != nil {
			if replacement.Kind != previous.Kind || replacement.Key != previous.Key || replacement.Value != previous.Value {
				return ErrReadOnly
			}
			v := max(replacement.Weight, 1)
			if v > 100_000_000 {
				return Invalid("weight is outside 1 to 100000000")
			}
			weight = &v
		}
		if err := RequireKind(paths, previous.Kind); err != nil {
			return err
		}
		if engine == nil {
			return ErrEngine
		}
		writer, err := engine.OpenDictionaryWriter(paths)
		if err != nil {
			return err
		}
		defer writer.Close()
		if requestID == "" {
			return Error("dictionary request id required")
		}
		if err := writer.Bundled(previous.Entry, weight, requestID); err != nil {
			return ErrEdit
		}
		return nil
	}
	if replacement != nil && replacement.Source == "bundled" {
		return ErrReadOnly
	}
	var old, newEntry *Entry
	if previous != nil {
		v := previous.Entry
		v.Key = FoldASCII(v.Key)
		if err := hostValidate(v, true); err != nil {
			return err
		}
		old = &v
	}
	if replacement != nil {
		if engine == nil {
			return ErrEngine
		}
		v, err := Replacement(engine, replacement.Entry)
		if err != nil {
			return err
		}
		newEntry = &v
	}
	for _, entry := range []*Entry{old, newEntry} {
		if entry != nil {
			if err := RequireKind(paths, entry.Kind); err != nil {
				return err
			}
		}
	}
	if engine == nil {
		return ErrEngine
	}
	for i, entry := range []*Entry{old, newEntry} {
		if entry != nil {
			if _, err := engine.ValidateDictionaryEntry(*entry, i == 0); err != nil {
				return err
			}
		}
	}
	if requestID == "" {
		return Error("dictionary request id required")
	}
	writer, err := engine.OpenDictionaryWriter(paths)
	if err != nil {
		return err
	}
	defer writer.Close()
	if err := writer.Edit(Edit{Previous: old, Replacement: newEntry, RequestID: requestID}); err != nil {
		return ErrEdit
	}
	return nil
}

// SafeError 只允许业务自己产生的封闭错误与 Engine 固定校验原因。
func SafeError(err error) string {
	var problem Error
	if errors.As(err, &problem) {
		return string(problem)
	}
	return string(ErrEdit)
}
