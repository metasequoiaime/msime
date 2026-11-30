// Package userwords implements the two-sandbox personal-word mirror.
package userwords

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"msime/core/base/filelock"
	"msime/core/base/storage"
)

const (
	Format              = "msime-user-words"
	Version             = 1
	MaxEntries          = 100000
	MaxTombstones       = 20000
	MaxFileBytes        = 32 * 1024 * 1024
	HeldDeletionMinimum = 50
	DefaultMaxChanges   = 128
	MaxChanges          = 4096
	ApplyBatch          = 128
	MaxPathBytes        = 4096
	MinHLC              = 1 << 10
	MaxHLC              = (1 << 53) - 1
)

var (
	ErrBusy        = errors.New("user_words_busy")
	ErrStorage     = errors.New("user_words_storage")
	ErrUnavailable = errors.New("user_words_unavailable")
	ErrTooLarge    = errors.New("user_words_too_large")
	ErrInvalid     = errors.New("invalid_user_words_mirror")
)

type Side string

const (
	Settings Side = "settings"
	Keyboard Side = "keyboard"
)

type WordKey struct {
	Kind string `json:"-"`
	Code string `json:"-"`
	Word string `json:"-"`
}

func (k WordKey) less(other WordKey) bool {
	if k.Kind != other.Kind {
		return k.Kind < other.Kind
	}
	if k.Code != other.Code {
		return k.Code < other.Code
	}
	return k.Word < other.Word
}

func Canonical(kind, code, word string) (WordKey, bool) {
	if kind == "" || word == "" || len(code) == 0 || len(code) > 512 || len(word) > 4096 || strings.IndexByte(word, 0x7f) >= 0 {
		return WordKey{}, false
	}
	for _, r := range word {
		if r < 0x20 && !(kind == "quick" && (r == '\n' || r == '\t')) {
			return WordKey{}, false
		}
	}
	originalCode := code
	code = strings.ToLower(code)
	if kind == "pinyin" {
		code = strings.ReplaceAll(code, " ", "'")
	}
	if code != originalCode {
		return WordKey{}, false
	}
	if code == "" || !validCode(kind, code) {
		return WordKey{}, false
	}
	return WordKey{Kind: kind, Code: code, Word: word}, true
}

func validCode(kind, code string) bool {
	letters := func(s string) bool {
		for _, r := range s {
			if r < 'a' || r > 'z' {
				return false
			}
		}
		return true
	}
	switch kind {
	case "pinyin":
		for _, part := range strings.Split(code, "'") {
			if part == "" || !letters(part) {
				return false
			}
		}
		return true
	case "cantonese":
		for _, part := range strings.Split(code, " ") {
			if len(part) < 1 || len(part) > 8 || !letters(part) {
				return false
			}
		}
		return true
	case "wubi", "wubi98", "wubixsj":
		return len(code) <= 4 && letters(code)
	case "quick":
		if len(code) > 32 {
			return false
		}
		for _, r := range code {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
				return false
			}
		}
		return true
	case "english":
		if len(code) > 64 {
			return false
		}
		for _, r := range code {
			if !(r >= 'a' && r <= 'z' || r == '-' || r == '\'') {
				return false
			}
		}
		return true
	default:
		return false
	}
}

type Register struct {
	Stamp           uint64
	Exists, Applied bool
}
type State struct {
	Clock     uint64
	Merged    uint64
	Registers map[WordKey]Register
}
type Publication struct {
	Publisher        Side
	Revision, Merged uint64
	Entries          map[WordKey]Register
}

type Change struct {
	Key       WordKey
	Weight    int64
	Add       bool
	RequestID string
}
type Outcome int

const (
	Applied Outcome = iota
	Rejected
)

type Local interface {
	Words() (map[WordKey]int64, error)
	Apply([]Change) ([]Outcome, error)
	Release()
}

type Report struct {
	Captured, Applied, Rejected, Deferred, HeldDeletions, Words int
	Theirs                                                      string
	Published                                                   bool
}

func tick(clock *uint64, now uint64) (uint64, bool) {
	physical := min(now, MaxHLC>>10) << 10
	next := *clock + 1
	if next < physical {
		next = physical
	}
	if next > MaxHLC {
		return 0, false
	}
	*clock = next
	return next, true
}

func capture(state *State, words map[WordKey]int64, now uint64, hold bool) (int, int, error) {
	present, removed := 0, make([]WordKey, 0)
	for key, register := range state.Registers {
		if register.Exists && register.Applied {
			present++
			if _, ok := words[key]; !ok {
				removed = append(removed, key)
			}
		}
	}
	hold = hold && len(removed) >= HeldDeletionMinimum && len(removed)*2 >= present
	captured := 0
	sort.Slice(removed, func(i, j int) bool { return removed[i].less(removed[j]) })
	for _, key := range removed {
		register := state.Registers[key]
		if hold {
			register.Applied = false
		} else {
			stamp, ok := tick(&state.Clock, now)
			if !ok {
				return captured, 0, ErrStorage
			}
			register = Register{Stamp: stamp}
			captured++
		}
		state.Registers[key] = register
	}
	for key, register := range state.Registers {
		if !register.Exists && register.Applied {
			if _, ok := words[key]; !ok {
				register.Applied = false
				state.Registers[key] = register
			}
		}
	}
	wordKeys := slices.Collect(maps.Keys(words))
	sort.Slice(wordKeys, func(i, j int) bool { return wordKeys[i].less(wordKeys[j]) })
	for _, key := range wordKeys {
		register, ok := state.Registers[key]
		if ok && register.Exists {
			register.Applied = true
			state.Registers[key] = register
			continue
		}
		if ok && register.Applied {
			continue
		}
		stamp, valid := tick(&state.Clock, now)
		if !valid {
			return captured, 0, ErrStorage
		}
		state.Registers[key] = Register{Stamp: stamp, Exists: true, Applied: true}
		captured++
	}
	if hold {
		return captured, len(removed), nil
	}
	return captured, 0, nil
}

func newer(stamp uint64, exists bool, own *Register) bool {
	return own == nil || stamp > own.Stamp || (stamp == own.Stamp && exists && !own.Exists)
}

func requestID(key WordKey, add bool, stamp uint64) string {
	h := sha256.New()
	for _, value := range []string{"msime-user-words-v1-apply", key.Kind, key.Code, key.Word, map[bool]string{true: "add", false: "delete"}[add], fmt.Sprint(stamp)} {
		h.Write([]byte(value))
		h.Write([]byte{0})
	}
	return "umirror-" + hex.EncodeToString(h.Sum(nil)[:16])
}

func merge(state *State, local Local, words map[WordKey]int64, theirs Publication, maxChanges int, report *Report) error {
	if theirs.Revision > state.Clock {
		state.Clock = theirs.Revision
	}
	type pending struct {
		key      WordKey
		register Register
	}
	items := make([]pending, 0)
	for key, register := range theirs.Entries {
		own, ok := state.Registers[key]
		if ok && !newer(register.Stamp, register.Exists, &own) {
			continue
		}
		_, present := words[key]
		if register.Exists == present {
			register.Applied = present
			state.Registers[key] = register
		} else {
			items = append(items, pending{key, register})
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].key.less(items[j].key) })
	done := 0
	for start := 0; start < len(items) && done < maxChanges; start += ApplyBatch {
		end := start + ApplyBatch
		if end > len(items) {
			end = len(items)
		}
		if end > start+maxChanges-done {
			end = start + maxChanges - done
		}
		changes := make([]Change, end-start)
		for i := range changes {
			item := items[start+i]
			changes[i] = Change{Key: item.key, Weight: words[item.key], Add: item.register.Exists, RequestID: requestID(item.key, item.register.Exists, item.register.Stamp)}
		}
		outcomes, err := local.Apply(changes)
		if err != nil {
			local.Release()
			report.Deferred = len(items) - done
			if errors.Is(err, ErrBusy) {
				return nil
			}
			return err
		}
		if len(outcomes) != len(changes) {
			local.Release()
			return ErrUnavailable
		}
		for i, outcome := range outcomes {
			item := items[start+i]
			applied := item.register.Exists
			if outcome == Applied {
				report.Applied++
			} else {
				report.Rejected++
				_, applied = words[item.key]
			}
			item.register.Applied = applied
			state.Registers[item.key] = item.register
		}
		done += len(changes)
	}
	local.Release()
	report.Deferred = len(items) - done
	if report.Deferred == 0 {
		state.Merged = theirs.Revision
	}
	if report.Deferred > 0 {
		return nil
	}
	return nil
}

func collect(state *State, theirs *Publication) {
	if theirs != nil {
		for key, register := range state.Registers {
			if !register.Exists && !register.Applied && register.Stamp <= theirs.Merged {
				delete(state.Registers, key)
			}
		}
	}
	if len(state.Registers) <= MaxTombstones {
		return
	}
	tombstones := make([]struct {
		key   WordKey
		stamp uint64
	}, 0)
	for key, register := range state.Registers {
		if !register.Exists && !register.Applied {
			tombstones = append(tombstones, struct {
				key   WordKey
				stamp uint64
			}{key, register.Stamp})
		}
	}
	if len(tombstones) <= MaxTombstones {
		return
	}
	sort.Slice(tombstones, func(i, j int) bool {
		if tombstones[i].stamp != tombstones[j].stamp {
			return tombstones[i].stamp < tombstones[j].stamp
		}
		return tombstones[i].key.less(tombstones[j].key)
	})
	for _, tombstone := range tombstones[:len(tombstones)-MaxTombstones] {
		delete(state.Registers, tombstone.key)
	}
}

func run(side Side, state *State, local Local, theirs *Publication, maxChanges int, now uint64) (Report, error) {
	report := Report{}
	words, err := local.Words()
	if err != nil {
		return report, ErrUnavailable
	}
	report.Captured, report.HeldDeletions, err = capture(state, words, now, side == Keyboard)
	if err != nil {
		return report, err
	}
	var mergeErr error
	if theirs != nil {
		mergeErr = merge(state, local, words, *theirs, maxChanges, &report)
	}
	collect(state, theirs)
	for _, register := range state.Registers {
		if register.Exists {
			report.Words++
		}
	}
	if len(state.Registers) > MaxEntries {
		return report, ErrTooLarge
	}
	return report, mergeErr
}

type request struct {
	Operation  string          `json:"operation"`
	Side       Side            `json:"side"`
	Options    json.RawMessage `json:"options"`
	Directory  string          `json:"directory"`
	Theirs     string          `json:"theirs"`
	Publish    string          `json:"publish"`
	MaxChanges int             `json:"max_changes"`
}
type Paths struct{ Resources, UserData, Cache, Dictionaries string }

func ParsePaths(raw json.RawMessage) (Paths, error) {
	var v struct {
		APIVersion   int    `json:"api_version"`
		Resources    string `json:"resources"`
		UserData     string `json:"user_data"`
		Cache        string `json:"cache"`
		Dictionaries string `json:"dictionaries"`
	}
	if json.Unmarshal(raw, &v) != nil || v.APIVersion != 1 || !validPath(v.Resources) || !validPath(v.UserData) || !validPath(v.Cache) || !validPath(v.Dictionaries) {
		return Paths{}, ErrInvalid
	}
	return Paths{v.Resources, v.UserData, v.Cache, v.Dictionaries}, nil
}

func readFile(path string) ([]byte, error) {
	file, err := storage.OpenPrivateFile(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.Size() > MaxFileBytes {
		return nil, ErrTooLarge
	}
	data := make([]byte, info.Size())
	_, err = io.ReadFull(file, data)
	return data, err
}

func encodeEntries(state State) [][]any {
	keys := make([]WordKey, 0, len(state.Registers))
	for key := range state.Registers {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i].less(keys[j]) })
	result := make([][]any, 0, len(keys))
	for _, key := range keys {
		r := state.Registers[key]
		result = append(result, []any{key.Kind, key.Code, key.Word, r.Stamp, r.Exists, r.Applied})
	}
	return result
}
func encodeState(state State) ([]byte, error) {
	return json.Marshal(struct {
		Format  string  `json:"format"`
		Version int     `json:"version"`
		Clock   uint64  `json:"clock"`
		Merged  uint64  `json:"merged"`
		Entries [][]any `json:"entries"`
	}{Format, Version, state.Clock, state.Merged, encodeEntries(state)})
}
func encodePublication(p Publication) ([]byte, error) {
	keys := make([]WordKey, 0, len(p.Entries))
	for key := range p.Entries {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i].less(keys[j]) })
	entries := make([][]any, 0, len(keys))
	for _, key := range keys {
		r := p.Entries[key]
		entries = append(entries, []any{key.Kind, key.Code, key.Word, r.Stamp, r.Exists})
	}
	return json.Marshal(struct {
		Format    string  `json:"format"`
		Version   int     `json:"version"`
		Publisher Side    `json:"publisher"`
		Revision  uint64  `json:"revision"`
		Merged    uint64  `json:"merged"`
		Entries   [][]any `json:"entries"`
	}{Format, Version, p.Publisher, p.Revision, p.Merged, entries})
}

func decodeEntries(raw []json.RawMessage, publication bool) (map[WordKey]Register, bool) {
	result := make(map[WordKey]Register, len(raw))
	for _, item := range raw {
		var fields []json.RawMessage
		if json.Unmarshal(item, &fields) != nil || len(fields) != (5+boolInt(!publication)) {
			return nil, false
		}
		var kind, code, word string
		var stamp uint64
		var exists, applied bool
		if json.Unmarshal(fields[0], &kind) != nil || json.Unmarshal(fields[1], &code) != nil || json.Unmarshal(fields[2], &word) != nil || json.Unmarshal(fields[3], &stamp) != nil || stamp < MinHLC || stamp > MaxHLC || json.Unmarshal(fields[4], &exists) != nil {
			return nil, false
		}
		if !publication {
			if json.Unmarshal(fields[5], &applied) != nil {
				return nil, false
			}
		}
		key, ok := Canonical(kind, code, word)
		if !ok {
			return nil, false
		}
		if _, existsAlready := result[key]; existsAlready {
			return nil, false
		}
		result[key] = Register{Stamp: stamp, Exists: exists, Applied: applied}
	}
	return result, true
}
func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
func decodeState(data []byte) (State, bool) {
	var file struct {
		Format  string            `json:"format"`
		Version int               `json:"version"`
		Clock   uint64            `json:"clock"`
		Merged  uint64            `json:"merged"`
		Entries []json.RawMessage `json:"entries"`
	}
	if json.Unmarshal(data, &file) != nil || file.Format != Format || file.Version != Version || file.Clock > MaxHLC || len(file.Entries) > MaxEntries {
		return State{}, false
	}
	registers, ok := decodeEntries(file.Entries, false)
	if !ok {
		return State{}, false
	}
	for _, register := range registers {
		if register.Stamp > file.Clock {
			file.Clock = register.Stamp
		}
	}
	return State{Clock: file.Clock, Merged: file.Merged, Registers: registers}, true
}
func decodePublication(data []byte) (Publication, bool) {
	var file struct {
		Format    string            `json:"format"`
		Version   int               `json:"version"`
		Publisher Side              `json:"publisher"`
		Revision  uint64            `json:"revision"`
		Merged    uint64            `json:"merged"`
		Entries   []json.RawMessage `json:"entries"`
	}
	if json.Unmarshal(data, &file) != nil || file.Format != Format || file.Version != Version || file.Revision > MaxHLC || (file.Publisher != Settings && file.Publisher != Keyboard) || len(file.Entries) > MaxEntries {
		return Publication{}, false
	}
	registers, ok := decodeEntries(file.Entries, true)
	if !ok {
		return Publication{}, false
	}
	for _, r := range registers {
		if r.Stamp > file.Revision {
			return Publication{}, false
		}
	}
	return Publication{Publisher: file.Publisher, Revision: file.Revision, Merged: file.Merged, Entries: registers}, true
}

func validPath(path string) bool {
	return path != "" && len(path) <= MaxPathBytes && filepath.IsAbs(path)
}

type Runner struct {
	Local Local
	Now   func() time.Time
}

func (runner Runner) Execute(raw []byte) (Report, error) {
	var req request
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&req) != nil || (req.Operation != "sync" && req.Operation != "publish") || (req.Side != Settings && req.Side != Keyboard) || !validPath(req.Directory) || (req.Theirs != "" && !validPath(req.Theirs)) || (req.Publish != "" && !validPath(req.Publish)) || (req.Theirs != "" && req.Theirs == req.Publish) {
		return Report{}, ErrInvalid
	}
	var trailing any
	if decoder.Decode(&trailing) != io.EOF {
		return Report{}, ErrInvalid
	}
	if _, err := ParsePaths(req.Options); err != nil {
		return Report{}, ErrInvalid
	}
	if req.MaxChanges == 0 {
		req.MaxChanges = DefaultMaxChanges
	}
	if req.MaxChanges < 1 || req.MaxChanges > MaxChanges {
		return Report{}, ErrInvalid
	}
	if req.Operation == "publish" {
		req.Theirs = ""
	}
	if ok, err := storage.CreateDirectoryAndCheck(req.Directory); err != nil || !ok {
		return Report{}, ErrStorage
	}
	lockFile, err := storage.OpenPrivateLockFile(filepath.Join(req.Directory, "user-words.lock"))
	if err != nil {
		return Report{}, ErrStorage
	}
	guard, err := filelock.TryExclusive(lockFile)
	if err != nil {
		return Report{}, ErrStorage
	}
	if guard == nil {
		return Report{}, ErrBusy
	}
	defer guard.Release()
	state := State{Registers: make(map[WordKey]Register)}
	if data, err := readFile(filepath.Join(req.Directory, "user-words-state.json")); err == nil {
		if decoded, ok := decodeState(data); ok {
			state = decoded
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return Report{}, ErrStorage
	}
	var theirs *Publication
	label := "absent"
	if req.Operation == "sync" && req.Theirs != "" {
		data, err := readFile(req.Theirs)
		if err == nil {
			if decoded, ok := decodePublication(data); ok && decoded.Publisher != req.Side {
				theirs = &decoded
				label = "read"
			} else {
				label = "unreadable"
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			label = "unreadable"
		}
	}
	now := time.Now()
	if runner.Now != nil {
		now = runner.Now()
	}
	nowMillis := now.UnixMilli()
	if nowMillis < 0 {
		nowMillis = 0
	}
	report, err := run(req.Side, &state, runner.Local, theirs, req.MaxChanges, uint64(nowMillis))
	report.Theirs = label
	if err != nil && !(errors.Is(err, ErrBusy)) {
		if report.Applied+report.Rejected == 0 {
			return report, err
		}
	}
	data, encErr := encodeState(state)
	if encErr != nil || len(data) > MaxFileBytes {
		return report, ErrTooLarge
	}
	if err := storage.ReplacePrivateFile(filepath.Join(req.Directory, "user-words-state.json"), data); err != nil {
		return report, ErrStorage
	}
	if err != nil {
		return report, err
	}
	if req.Publish != "" {
		if ok, err := storage.CreateDirectoryAndCheck(filepath.Dir(req.Publish)); err != nil || !ok {
			return report, ErrStorage
		}
		pub := Publication{Publisher: req.Side, Revision: state.Clock, Merged: state.Merged, Entries: make(map[WordKey]Register, len(state.Registers))}
		for key, r := range state.Registers {
			pub.Entries[key] = Register{Stamp: r.Stamp, Exists: r.Exists}
		}
		data, err := encodePublication(pub)
		if err != nil || len(data) > MaxFileBytes {
			return report, ErrTooLarge
		}
		if err := storage.ReplacePrivateFileWithMode(req.Publish, data, 0640); err != nil {
			return report, ErrStorage
		}
		report.Published = true
	}
	return report, nil
}
