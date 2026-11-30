package svc

import (
	cryptorand "crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"runtime"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/rivo/uniseg"

	"msime/core/base/sjson"
)

const (
	typingStatisticsMaxCount          = uint64(9_000_000_000_000_000)
	typingStatisticsMaxCommitBytes    = 40_000
	typingStatisticsMaxCommitScalars  = 10_000
	typingStatisticsActiveGapLimitMs  = uint64(10_000)
	typingStatisticsMaxActiveMsPerDay = uint64(24 * 60 * 60 * 1000)
	typingStatisticsMaxPendingCommits = 1024
	typingStatisticsFlushIntervalMs   = uint64(30_000)
)

var typingStatisticsSources = map[string]struct{}{
	"quanpin": {}, "nineKey": {}, "fourteenKey": {}, "eighteenKey": {},
	"shuangpin": {}, "ziranma": {}, "microsoft": {}, "shoudao": {},
	"smart_abc": {}, "wubi": {}, "japanese": {}, "korean": {},
	"cantonese": {}, "zhuyin": {}, "vietnamese": {}, "tibetan": {},
	"stroke": {}, "handwriting": {}, "english": {}, "local": {},
	"ai": {}, "reply": {}, "voice": {}, "unknown": {},
}

type typingStatisticsRecordActionError struct{ code string }

func (e typingStatisticsRecordActionError) Error() string { return e.code }

func typingStatisticsRecordErrorCode(err error) string {
	var actionErr typingStatisticsRecordActionError
	if errors.As(err, &actionErr) {
		return actionErr.code
	}
	return "storage"
}

type typingStatisticsPendingAddition struct {
	Characters map[string]uint64
	Sources    map[string]uint64
}

type typingStatisticsPendingCommit struct {
	Addition typingStatisticsPendingAddition
	Count    uint64
	Day      string
	Hour     *uint8
	NowMs    uint64
}

type typingStatisticsPendingEntry struct {
	Enabled    bool
	SinceMs    uint64
	Total      uint64
	Generation uint64
	Commits    []typingStatisticsPendingCommit
}

var typingStatisticsPending = struct {
	mu      sync.Mutex
	entries map[string]typingStatisticsPendingEntry
}{entries: map[string]typingStatisticsPendingEntry{}}

func typingStatisticsActionHasFields(action []byte, names ...string) bool {
	var members map[string]json.RawMessage
	if err := sjson.Unmarshal(action, &members); err != nil {
		return false
	}
	for _, name := range names {
		if _, ok := members[name]; !ok {
			return false
		}
	}
	return true
}

func typingStatisticsValidSource(source string) bool {
	_, ok := typingStatisticsSources[source]
	return ok
}

func typingStatisticsNowMs() uint64 {
	now := time.Now()
	if now.Before(time.Unix(0, 0)) {
		return 0
	}
	return uint64(now.UnixNano() / int64(time.Millisecond))
}

func typingStatisticsNewGeneration(previous uint64) uint64 {
	var bytes [8]byte
	if _, err := cryptorand.Read(bytes[:]); err == nil {
		value := binary.LittleEndian.Uint64(bytes[:])
		if value != 0 && value != previous {
			return value
		}
	}
	if previous == ^uint64(0) {
		return 1
	}
	return previous + 1
}

func typingStatisticsPendingDue(entry typingStatisticsPendingEntry, nowMs uint64) bool {
	if len(entry.Commits) >= typingStatisticsMaxPendingCommits {
		return true
	}
	if nowMs >= entry.SinceMs {
		return nowMs-entry.SinceMs >= typingStatisticsFlushIntervalMs
	}
	return entry.SinceMs-nowMs >= typingStatisticsFlushIntervalMs
}

func typingStatisticsRecord(directory, text, source, day string, hour *uint8) (uint64, uint64, error) {
	if len(text) > typingStatisticsMaxCommitBytes || utf8.RuneCountInString(text) > typingStatisticsMaxCommitScalars {
		return 0, 0, typingStatisticsRecordActionError{code: "typing statistics commit is too large"}
	}
	addition, count := typingStatisticsBuildAddition(text, source)
	nowMs := typingStatisticsNowMs()

	typingStatisticsPending.mu.Lock()
	defer typingStatisticsPending.mu.Unlock()
	entry, ok := typingStatisticsPending.entries[directory]
	if ok && !entry.Enabled && typingStatisticsPendingDue(entry, nowMs) {
		delete(typingStatisticsPending.entries, directory)
		ok = false
	}
	if !ok {
		document, _, _, err := typingStatisticsWithLockRaw(directory, nil)
		if err != nil {
			return 0, 0, err
		}
		entry = typingStatisticsPendingEntry{
			Enabled:    typingStatisticsBool(document["enabled"]),
			SinceMs:    nowMs,
			Total:      typingStatisticsNumber(document["total"]),
			Generation: typingStatisticsNumber(document["generation"]),
		}
	}
	if !entry.Enabled || count == 0 {
		typingStatisticsPending.entries[directory] = entry
		return 0, entry.Total, nil
	}
	if entry.Total > typingStatisticsMaxCount-count {
		return 0, entry.Total, typingStatisticsRecordActionError{code: "typing statistics count exhausted"}
	}
	entry.Total += count
	entry.Commits = append(entry.Commits, typingStatisticsPendingCommit{
		Addition: addition,
		Count:    count,
		Day:      day,
		Hour:     hour,
		NowMs:    nowMs,
	})
	if !typingStatisticsPendingDue(entry, nowMs) {
		typingStatisticsPending.entries[directory] = entry
		return count, entry.Total, nil
	}
	commits := entry.Commits
	delete(typingStatisticsPending.entries, directory)
	document, err := typingStatisticsWritePendingRaw(directory, commits, entry.Generation)
	if err != nil {
		return 0, 0, err
	}
	if !typingStatisticsBool(document["enabled"]) {
		return 0, typingStatisticsNumber(document["total"]), nil
	}
	return count, typingStatisticsNumber(document["total"]), nil
}

func typingStatisticsFlushPending(directory string) error {
	typingStatisticsPending.mu.Lock()
	defer typingStatisticsPending.mu.Unlock()
	entry, ok := typingStatisticsPending.entries[directory]
	if !ok {
		return nil
	}
	delete(typingStatisticsPending.entries, directory)
	if len(entry.Commits) == 0 {
		return nil
	}
	_, err := typingStatisticsWritePendingRaw(directory, entry.Commits, entry.Generation)
	return err
}

func typingStatisticsWritePendingRaw(directory string, commits []typingStatisticsPendingCommit, generation uint64) (map[string]any, error) {
	var mutationError error
	document, _, _, err := typingStatisticsWithLockRaw(directory, func(document map[string]any) bool {
		if !typingStatisticsBool(document["enabled"]) || typingStatisticsNumber(document["generation"]) != generation {
			return false
		}
		for _, commit := range commits {
			if err := typingStatisticsApplyPendingCommit(document, commit); err != nil {
				mutationError = err
				return false
			}
		}
		return true
	})
	if err != nil {
		return nil, err
	}
	if mutationError != nil {
		return nil, mutationError
	}
	return document, nil
}

func typingStatisticsBuildAddition(text, source string) (typingStatisticsPendingAddition, uint64) {
	addition := typingStatisticsPendingAddition{
		Characters: map[string]uint64{},
		Sources:    map[string]uint64{},
	}
	graphemes := uniseg.NewGraphemes(text)
	var count uint64
	for graphemes.Next() {
		grapheme := graphemes.Str()
		allWhitespace := true
		for _, r := range grapheme {
			if !unicode.IsSpace(r) {
				allWhitespace = false
				break
			}
		}
		if allWhitespace {
			continue
		}
		addition.Characters[typingStatisticsClassifyGrapheme(grapheme)]++
		addition.Sources[source]++
		count++
	}
	return addition, count
}

func typingStatisticsClassifyGrapheme(grapheme string) string {
	var first rune
	for _, r := range grapheme {
		first = r
		break
	}
	if first == 0 && grapheme == "" {
		return "symbol"
	}
	code := uint32(first)
	if typingStatisticsIsHan(code) {
		return "han"
	}
	for _, r := range grapheme {
		value := uint32(r)
		if value >= 0x1f000 && value <= 0x1faff || value >= 0x2600 && value <= 0x27bf || value == 0x20e3 || value == 0xfe0f {
			return "emoji"
		}
	}
	if unicode.IsDigit(first) {
		return "number"
	}
	if unicode.IsLetter(first) {
		if typingStatisticsIsLatin(code) {
			return "latin"
		}
		return "otherLetter"
	}
	if unicode.IsPunct(first) {
		return "punctuation"
	}
	return "symbol"
}

func typingStatisticsIsHan(code uint32) bool {
	return code >= 0x3400 && code <= 0x4dbf || code >= 0x4e00 && code <= 0x9fff || code >= 0xf900 && code <= 0xfaff || code >= 0x20000 && code <= 0x323af
}

func typingStatisticsIsLatin(code uint32) bool {
	return code >= 0x41 && code <= 0x5a || code >= 0x61 && code <= 0x7a || code >= 0xc0 && code <= 0x24f || code >= 0x1e00 && code <= 0x1eff || code >= 0xab30 && code <= 0xab6f || code >= 0xff21 && code <= 0xff3a || code >= 0xff41 && code <= 0xff5a
}

func typingStatisticsApplyPendingCommit(document map[string]any, commit typingStatisticsPendingCommit) error {
	total := typingStatisticsNumber(document["total"])
	if total > typingStatisticsMaxCount-commit.Count {
		return typingStatisticsRecordActionError{code: "typing statistics count exhausted"}
	}
	document["total"] = total + commit.Count
	if err := typingStatisticsIncrementObject(document, "days", commit.Day, commit.Count); err != nil {
		return err
	}
	detail := typingStatisticsObject(document, "detail")
	characters := typingStatisticsObject(detail, "characters")
	sources := typingStatisticsObject(detail, "sources")
	for key, count := range commit.Addition.Characters {
		if err := typingStatisticsIncrementMap(characters, key, count); err != nil {
			return err
		}
	}
	for key, count := range commit.Addition.Sources {
		if err := typingStatisticsIncrementMap(sources, key, count); err != nil {
			return err
		}
	}
	dailyDetails := typingStatisticsObject(document, "dailyDetails")
	dailyDetail := typingStatisticsObject(dailyDetails, commit.Day)
	dailyCharacters := typingStatisticsObject(dailyDetail, "characters")
	dailySources := typingStatisticsObject(dailyDetail, "sources")
	for key, count := range commit.Addition.Characters {
		if err := typingStatisticsIncrementMap(dailyCharacters, key, count); err != nil {
			return err
		}
	}
	for key, count := range commit.Addition.Sources {
		if err := typingStatisticsIncrementMap(dailySources, key, count); err != nil {
			return err
		}
	}

	lastCommit := typingStatisticsNumber(document["lastCommitMs"])
	active := typingStatisticsActiveGap(lastCommit, commit.NowMs)
	if active > 0 {
		if err := typingStatisticsIncrementObjectClamped(document, "dailyActiveMs", commit.Day, active, typingStatisticsMaxActiveMsPerDay); err != nil {
			return err
		}
	}
	if runtime.GOOS == "android" {
		typingStatisticsApplyRun(document, commit.Day, active, commit.Count)
	}
	if commit.NowMs > lastCommit {
		document["lastCommitMs"] = commit.NowMs
	}
	if commit.Hour != nil && *commit.Hour < 24 {
		dailyHours := typingStatisticsObject(document, "dailyHours")
		hours := typingStatisticsHours(dailyHours[commit.Day])
		if err := typingStatisticsIncrementSlice(hours, int(*commit.Hour), commit.Count); err != nil {
			return err
		}
		dailyHours[commit.Day] = hours
	}
	if typingStatisticsString(document["lastPrunedDay"]) != commit.Day {
		retention := typingStatisticsString(document["retention"])
		typingStatisticsApplyRetention(document, retention, commit.Day)
	}
	return nil
}

func typingStatisticsActiveGap(previous, now uint64) uint64 {
	if previous == 0 || now <= previous || now-previous > typingStatisticsActiveGapLimitMs {
		return 0
	}
	return now - previous
}

func typingStatisticsApplyRun(document map[string]any, day string, active, count uint64) {
	current := typingStatisticsObject(document, "currentRun")
	characters := typingStatisticsNumber(current["characters"])
	if active > 0 && characters > 0 {
		if characters > typingStatisticsMaxCount-count {
			characters = typingStatisticsMaxCount
		} else {
			characters += count
		}
	} else {
		characters = count
		current["day"] = day
	}
	current["characters"] = characters
	longest := typingStatisticsObject(document, "longestRun")
	if characters > typingStatisticsNumber(longest["characters"]) {
		longest["characters"] = characters
		longest["day"] = typingStatisticsString(current["day"])
	}
}

func typingStatisticsObject(parent map[string]any, key string) map[string]any {
	if object, ok := parent[key].(map[string]any); ok {
		return object
	}
	object := map[string]any{}
	parent[key] = object
	return object
}

func typingStatisticsIncrementObject(document map[string]any, field, key string, amount uint64) error {
	return typingStatisticsIncrementMap(typingStatisticsObject(document, field), key, amount)
}

func typingStatisticsIncrementObjectClamped(document map[string]any, field, key string, amount, limit uint64) error {
	values := typingStatisticsObject(document, field)
	before := typingStatisticsNumber(values[key])
	if before >= limit || amount > limit-before {
		values[key] = limit
		return nil
	}
	values[key] = before + amount
	return nil
}

func typingStatisticsIncrementMap(values map[string]any, key string, amount uint64) error {
	before := typingStatisticsNumber(values[key])
	if before > typingStatisticsMaxCount-amount {
		return typingStatisticsRecordActionError{code: "typing statistics count exhausted"}
	}
	values[key] = before + amount
	return nil
}

func typingStatisticsIncrementSlice(values []any, index int, amount uint64) error {
	if index < 0 || index >= len(values) {
		return nil
	}
	before := typingStatisticsNumber(values[index])
	if before > typingStatisticsMaxCount-amount {
		return typingStatisticsRecordActionError{code: "typing statistics count exhausted"}
	}
	values[index] = before + amount
	return nil
}

func typingStatisticsHours(value any) []any {
	hours, ok := value.([]any)
	if !ok {
		hours = make([]any, 24)
	}
	if len(hours) != 24 {
		resized := make([]any, 24)
		copy(resized, hours)
		hours = resized
	}
	for index, value := range hours {
		if value == nil {
			hours[index] = uint64(0)
		}
	}
	return hours
}

func typingStatisticsBool(value any) bool {
	result, _ := value.(bool)
	return result
}

func typingStatisticsString(value any) string {
	result, _ := value.(string)
	return result
}
