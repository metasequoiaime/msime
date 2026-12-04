// 输入习惯文件（本地备份，`crates/host-api/src/dictionary_snapshot/habits.rs`）：词库快照格式装不下的整句联想、选词对、拼写纠错、自动纠错抑制和置顶这几张学习表另存成一份 NDJSON，第一行是 header，末行是带条数和校验和的 footer，中间每行一条输入习惯。这里只做校验和条数统计并把文件排进待合并队列，合并仍由 Rust 的 Engine 完成。
package snapshot

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
)

// HabitsFormat 是输入习惯文件的 header 里的 `format`。
const HabitsFormat = "msime-learning-habits"

const (
	habitsVersion = 1
	// maxHabitsLineBytes 是一行最多多少字节（不含 `\n`）：最长的一行是三元组的三个词，每个至多 4096 字节，JSON 转义后可能再长几倍。Rust 读取时按 MAX_HABITS_LINE_BYTES + 1 字节截断，见 nextHabitsLine。
	maxHabitsLineBytes = 256 * 1024
	// MaxHabitsBytes 是整个文件的上限；整句联想最多 20 万行，远到不了。
	MaxHabitsBytes uint64 = 256 * 1024 * 1024
	// maxHabitRecords 与词库状态的记录上限相同。
	maxHabitRecords = 500_000
	// 编码、上下文的上限和词的上限，与词库状态相同。
	maxHabitKeyBytes   = 512
	maxHabitValueBytes = 4_096
	// maxSyllableLength 是拼写纠错里一个音节最多几个字母（`zhuang`）。
	maxSyllableLength = 6
	// maxSuppressedInputLength 是自动纠错抑制的输入上限。
	maxSuppressedInputLength = 64
	// maxTypoStateCount 是纠错计数和抑制计数在日志里的上限。
	maxTypoStateCount = 1_000
)

// 待合并的输入习惯与认领、重试的文件名（`HABITS_FILES`）；输入记录的那几个见 DiscardPendingLearning 里的清单。
const (
	HabitsPendingName  = "pending-habits-merge.ndjson"
	HabitsClaimedName  = "pending-habits-merge.claimed.ndjson"
	HabitsAttemptsName = "pending-habits-merge.attempts"
)

var (
	errHabitsPath        = errors.New("invalid habits path")
	errHabitsUnavailable = errors.New("habits file unavailable")
	errHabitsFile        = errors.New("invalid habits file")
	errHabitsDocument    = errors.New("invalid habits document")
)

// ExportHabitsFromEngine 写出 Engine 提供的输入习惯 JSON 行，并保留本地备份格式的校验和与原子替换契约。
func ExportHabitsFromEngine(destination string, stream func(func([]byte) bool) (uint64, error)) (map[string]any, error) {
	if !pathtrust.IsAbs(destination) {
		return nil, errHabitsPath
	}
	header := []byte(`{"type":"header","format":"` + HabitsFormat + `","version":1}` + "\n")
	body := make([]byte, 0, len(header))
	body = append(body, header...)
	records := 0
	invalid := false
	skipped, err := stream(func(line []byte) bool {
		if len(line) == 0 || len(line) > maxHabitsLineBytes || !habitStorable(line) || records >= maxHabitRecords {
			invalid = true
			return false
		}
		body = append(body, line...)
		body = append(body, '\n')
		records++
		return true
	})
	if err != nil {
		return nil, errHabitsUnavailable
	}
	if invalid {
		return nil, errHabitsDocument
	}
	digest := sha256.Sum256(body)
	footer := `{"type":"footer","records":` + strconv.Itoa(records) + `,"sha256":"` + hex.EncodeToString(digest[:]) + `"}` + "\n"
	body = append(body, footer...)
	if _, err := inspectHabitsReader(bytes.NewReader(body)); err != nil {
		return nil, err
	}
	if err := storage.ReplacePrivateFile(destination, body); err != nil {
		return nil, errHabitsUnavailable
	}
	return map[string]any{"path": destination, "habits": records, "skipped": skipped}, nil
}

// InspectHabits 完整读一遍 `source`（绝对路径），校验格式、条数和校验和，返回输入习惯的条数。只读，对应 `inspect_learning_habits`。
func InspectHabits(source string) (int, error) {
	if !pathtrust.IsAbs(source) {
		return 0, errHabitsPath
	}
	if err := storage.RejectSymlink(source); err != nil {
		return 0, errSnapshotUnavailable
	}
	file, err := storage.OpenPrivateFile(source)
	if err != nil {
		return 0, errHabitsUnavailable
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return 0, errHabitsUnavailable
	}
	if uint64(info.Size()) > MaxHabitsBytes {
		return 0, errHabitsFile
	}
	return inspectHabitsReader(file)
}

// LearningHabitLines 校验并返回输入习惯记录行。
func LearningHabitLines(source string) ([][]byte, error) {
	if _, err := InspectHabits(source); err != nil {
		return nil, err
	}
	file, err := storage.OpenPrivateFile(source)
	if err != nil {
		return nil, errHabitsUnavailable
	}
	defer file.Close()
	reader := bufio.NewReader(file)
	lines := make([][]byte, 0)
	for {
		line, ok, err := nextHabitsLine(reader)
		if err != nil {
			return nil, err
		}
		if !ok {
			break
		}
		if habitStorable(line) {
			lines = append(lines, append([]byte(nil), line...))
		}
	}
	return lines, nil
}

// inspectHabitsReader 按 HabitsReader 的规则读完整个文件：header、若干条能写进日志的输入习惯，以及核对条数和校验和的 footer。任何一行读不出来、footer 缺失或对不上都是 `invalid habits document`。
func inspectHabitsReader(input io.Reader) (int, error) {
	reader := bufio.NewReader(input)
	digest := sha256.New()
	records := 0
	header := false
	footer := false
	for {
		line, ok, err := nextHabitsLine(reader)
		if err != nil {
			return 0, err
		}
		if !ok {
			if header && footer {
				return records, nil
			}
			return 0, errHabitsDocument
		}
		if footer {
			// footer 之后不能再有任何内容，空行也算。
			return 0, errHabitsDocument
		}
		if !header {
			if !habitsHeaderLine(line) {
				return 0, errHabitsDocument
			}
			header = true
			digest.Write(line)
			digest.Write([]byte{'\n'})
			continue
		}
		if habitStorable(line) {
			records++
			if records > maxHabitRecords {
				return 0, errHabitsDocument
			}
			digest.Write(line)
			digest.Write([]byte{'\n'})
			continue
		}
		if !habitsFooterLine(line, records, hex.EncodeToString(digest.Sum(nil))) {
			return 0, errHabitsDocument
		}
		footer = true
	}
}

// nextHabitsLine 给出一行（不含 `\n`）。读到文件尾返回 ok=false；最后一行没有 `\n`、空行、以 `\r` 结尾以及超过 maxHabitsLineBytes 都是坏文件（`HabitsReader::read_line`）。
func nextHabitsLine(reader *bufio.Reader) ([]byte, bool, error) {
	raw, err := reader.ReadBytes('\n')
	if len(raw) == 0 {
		if err == nil || errors.Is(err, io.EOF) {
			return nil, false, nil
		}
		return nil, false, errHabitsUnavailable
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, false, errHabitsUnavailable
	}
	// Rust 只读 MAX + 1 字节就停：新行符落在这一截之后时弹掉的不是它。
	if len(raw) > maxHabitsLineBytes+1 {
		return nil, false, errHabitsDocument
	}
	if raw[len(raw)-1] != '\n' {
		return nil, false, errHabitsDocument
	}
	line := raw[:len(raw)-1]
	if len(line) == 0 || line[len(line)-1] == '\r' {
		return nil, false, errHabitsDocument
	}
	return line, true, nil
}

// habitsHeaderLine 是 header 行：恰好 `type`、`format`、`version` 三个成员，type 为 header，format 为本文件的格式，version 为 1。
func habitsHeaderLine(line []byte) bool {
	object, ok := strictObject(line)
	if !ok || len(object) != 3 {
		return false
	}
	if value, _ := object["type"].(string); value != "header" {
		return false
	}
	if value, _ := object["format"].(string); value != HabitsFormat {
		return false
	}
	version, ok := intValueOK(object["version"])
	return ok && version == habitsVersion
}

// habitsFooterLine 是 footer 行：恰好 `type`、`records`、`sha256` 三个成员，条数是记录数，校验和是 header 与前面所有输入习惯的字节（含每行的 `\n`）的 SHA-256。
func habitsFooterLine(line []byte, records int, checksum string) bool {
	object, ok := strictObject(line)
	if !ok || len(object) != 3 {
		return false
	}
	if value, _ := object["type"].(string); value != "footer" {
		return false
	}
	value, ok := nonNegativeInt(object["records"])
	if !ok || value != int64(records) {
		return false
	}
	digest, _ := object["sha256"].(string)
	return digest == checksum
}

// strictObject 是 `parse_strict_object`：一行必须是一个 JSON 对象。词库快照和输入习惯的每一行都只有一层对象，字段类型另行校验。
func strictObject(line []byte) (map[string]any, bool) {
	var object map[string]any
	if sjson.Unmarshal(line, &object) != nil || object == nil {
		return nil, false
	}
	return object, true
}

// habitStorable 是 `parse_habit` 的反面：字段必须恰好是那几个、类型正确，并且这条记录能写进日志（`habit_is_storable`）。
func habitStorable(line []byte) bool {
	object, ok := strictObject(line)
	if !ok {
		return false
	}
	kind, _ := object["type"].(string)
	keys := func(expected ...string) bool {
		if len(object) != len(expected)+1 {
			return false
		}
		for _, key := range expected {
			if _, exists := object[key]; !exists {
				return false
			}
		}
		return true
	}
	text := func(name string) (string, bool) {
		value, ok := object[name].(string)
		return value, ok
	}
	number := func(name string) (int64, bool) {
		return intValueOK(object[name])
	}
	bounded := func(value string, maximum int) bool {
		return value != "" && len(value) <= maximum && !strings.ContainsRune(value, 0)
	}
	key := func(value string) bool { return bounded(value, maxHabitKeyBytes) }
	value := func(text string) bool { return bounded(text, maxHabitValueBytes) }
	letters := func(value string, maximum int) bool {
		if value == "" || len(value) > maximum {
			return false
		}
		for _, letter := range []byte(value) {
			if letter < 'a' || letter > 'z' {
				return false
			}
		}
		return true
	}
	time := func(updatedAt int64) bool { return updatedAt >= 0 }
	count := func(number int64) bool { return number >= 1 }
	boundedCount := func(number int64) bool { return number >= 1 && number <= maxTypoStateCount }
	switch kind {
	case "bigram":
		if !keys("previous", "word", "count") {
			return false
		}
		previous, previousOK := text("previous")
		word, wordOK := text("word")
		countValue, countOK := number("count")
		return previousOK && wordOK && countOK && value(previous) && value(word) && count(countValue)
	case "trigram":
		if !keys("earlier", "previous", "word", "count") {
			return false
		}
		earlier, earlierOK := text("earlier")
		previous, previousOK := text("previous")
		word, wordOK := text("word")
		countValue, countOK := number("count")
		return earlierOK && previousOK && wordOK && countOK && value(earlier) && value(previous) && value(word) && count(countValue)
	case "pick":
		if !keys("previous_code", "previous_word", "code", "word", "count", "updated_at") {
			return false
		}
		previousCode, previousCodeOK := text("previous_code")
		previousWord, previousWordOK := text("previous_word")
		code, codeOK := text("code")
		word, wordOK := text("word")
		countValue, countOK := number("count")
		updated, updatedOK := number("updated_at")
		return previousCodeOK && previousWordOK && codeOK && wordOK && countOK && updatedOK &&
			key(previousCode) && value(previousWord) && key(code) && value(word) && count(countValue) && time(updated)
	case "typo":
		if !keys("typed", "intended", "accepted", "updated_at") {
			return false
		}
		typed, typedOK := text("typed")
		intended, intendedOK := text("intended")
		accepted, acceptedOK := number("accepted")
		updated, updatedOK := number("updated_at")
		return typedOK && intendedOK && acceptedOK && updatedOK &&
			letters(typed, maxSyllableLength) && letters(intended, maxSyllableLength) && typed != intended &&
			boundedCount(accepted) && time(updated)
	case "suppression":
		if !keys("input", "commits", "updated_at") {
			return false
		}
		input, inputOK := text("input")
		commits, commitsOK := number("commits")
		updated, updatedOK := number("updated_at")
		return inputOK && commitsOK && updatedOK &&
			letters(input, maxSuppressedInputLength) && boundedCount(commits) && time(updated)
	case "pin":
		if !keys("context", "word", "updated_at") {
			return false
		}
		context, contextOK := text("context")
		word, wordOK := text("word")
		updated, updatedOK := number("updated_at")
		return contextOK && wordOK && updatedOK && key(context) && value(word) && time(updated)
	}
	return false
}

// QueueHabitsMerge 把 `source`（本地备份里的输入习惯文件）校验后原样复制成 `preferences` 下待合并的文件，键盘收起后空闲时由 Rust 的合并处理（`queue_habits_merge`）。还没被认领的一份会被替换。返回 `{queued, habits}`：文件里一条也没有时 `queued` 为假，什么也不写。
func QueueHabitsMerge(preferencesDirectory, source string) (map[string]any, error) {
	if !pathtrust.IsAbs(preferencesDirectory) || !pathtrust.IsAbs(source) {
		return nil, errHabitsPath
	}
	if err := storage.RejectSymlink(source); err != nil {
		return nil, errSnapshotUnavailable
	}
	file, err := storage.OpenPrivateFile(source)
	if err != nil {
		return nil, errHabitsUnavailable
	}
	content, err := io.ReadAll(io.LimitReader(file, int64(MaxHabitsBytes)+1))
	file.Close()
	if err != nil {
		return nil, errHabitsUnavailable
	}
	if uint64(len(content)) > MaxHabitsBytes {
		return nil, errHabitsFile
	}
	habits, err := inspectHabitsReader(bytes.NewReader(content))
	if err != nil {
		return nil, err
	}
	if habits > 0 {
		if err := storage.ReplacePrivateFile(filepath.Join(preferencesDirectory, HabitsPendingName), content); err != nil {
			return nil, errHabitsUnavailable
		}
	}
	return map[string]any{"queued": habits > 0, "habits": habits}, nil
}
