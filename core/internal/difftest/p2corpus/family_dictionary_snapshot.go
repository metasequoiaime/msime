package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
)

// 词库快照与输入习惯家庭：`dictionary` 里只在 `preferences` 目录下读写文件的四项操作（inspect_snapshot、queue_learning_merge、inspect_habits、queue_habits_merge）。种子里的快照带齐五类记录（用户词与配对的 overlay、学习调权、删除、固定位置、选词计数），输入习惯带齐五种能和不能写进日志的记录，所以成功路径覆盖逐行校验、条数统计、校验和，以及排到 `preferences` 下的两份待合并文件；损坏的种子覆盖校验和、条数、footer 之后的内容、记录之间顺序、种类限制和每行长度，形状错误的种子覆盖选项、过滤与每个被拒绝的动作。

const (
	dictionarySnapshotFile = "shared/learning-snapshot.ndjson"
	dictionaryHabitsFile   = "shared/learning-habits.ndjson"
	// 不带末尾换行的那份快照和输入习惯文件，用来分清两个读取器对最后一行的处理。
	dictionarySnapshotNoFinalNewlineFile = "shared/learning-snapshot-no-final-newline.ndjson"
	dictionaryHabitsNoFinalNewlineFile   = "shared/learning-habits-no-final-newline.ndjson"
	// 排之前就已经在 `preferences` 下的两份文件，用来核对条数为零时什么也不覆盖。
	dictionaryPendingLearningFile = "state/pending-learning-merge.ndjson"
	dictionaryPendingHabitsFile   = "state/pending-habits-merge.ndjson"
)

func init() {
	register(family{
		name:    "dictionary_snapshot",
		goos:    []string{"darwin"},
		methods: func(string) []string { return []string{"dictionary"} },
		sessions: func(string) []spec {
			return []spec{
				{setup: dictionarySnapshotSeed(dictionarySnapshotFullFile, dictionaryHabitsFullFile), run: dictionarySnapshotCalls},
				{setup: dictionarySnapshotSeed(dictionarySnapshotUserOnlyFile, dictionaryHabitsEmptyFile), run: dictionarySnapshotNothingQueued},
				{setup: dictionarySnapshotSeed(dictionarySnapshotNoFinalNewline, dictionaryHabitsNoFinalNewline), run: dictionarySnapshotFinalLines},
				{run: dictionarySnapshotMissing},
				{setup: dictionarySnapshotSeed(dictionarySnapshotBrokenFiles()...), run: dictionarySnapshotBrokenCalls},
				{setup: dictionarySnapshotSeed(dictionaryHabitsBrokenFiles()...), run: dictionaryHabitsBrokenCalls},
				{setup: dictionarySnapshotSeed(dictionarySnapshotStalePending), run: dictionarySnapshotShapes},
			}
		},
	})
}

// dictionaryPreferences 是一份完整偏好，`dictionary` 的 HostOptions 要求它；用发布过的 macOS 文档，与设置页读到的同一份。
var dictionaryPreferences = dictionarySnapshotPreferences()

func dictionarySnapshotPreferences() map[string]any {
	document, err := prefsDocument("macos-v0.55.0")
	if err != nil {
		panic(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(document, &doc); err != nil {
		panic(err)
	}
	preferences, ok := doc["preferences"].(map[string]any)
	if !ok {
		panic("p2corpus: macos-v0.55.0 has no preferences object")
	}
	return preferences
}

// dictionarySnapshotOptions 是一份能通过解析和校验的 HostOptions；preferences_directory 由 preferencesDirectory 决定，其余调用方按需改。
func dictionarySnapshotOptions(s *session, preferencesDirectory any) map[string]any {
	return map[string]any{
		"api_version":           1,
		"resources":             s.path("resources"),
		"user_data":             s.path("user"),
		"cache":                 s.path("cache"),
		"dictionaries":          s.path("dictionaries"),
		"preferences":           dictionaryPreferences,
		"preferences_directory": preferencesDirectory,
	}
}

// dictionarySnapshotRequest 是 `dictionary` 方法的一份请求。
func dictionarySnapshotRequest(options, action map[string]any) map[string]any {
	return map[string]any{"options": options, "action": action}
}

// dictionarySnapshotAction 只带 source 的四种动作之一。
func dictionarySnapshotAction(operation, source string) map[string]any {
	return map[string]any{"operation": operation, "source": source}
}

// dictionarySnapshotDocument 按 Rust 写出的格式造一份快照：header、每条记录一行、footer（条数是 header 加记录，校验和是前面所有字节，含每行的换行）。
func dictionarySnapshotDocument(revision int64, records []map[string]any) []byte {
	body := dictionarySnapshotBody(revision, records)
	return append(append(body, dictionaryFooter(body, 1+len(records))...), '\n')
}

// dictionarySnapshotBody 是快照的 header 和记录行，每条一行、各带换行。
func dictionarySnapshotBody(revision int64, records []map[string]any) []byte {
	body := []byte{}
	line := func(v map[string]any) {
		data, err := json.Marshal(v)
		if err != nil {
			panic(err)
		}
		body = append(body, data...)
		body = append(body, '\n')
	}
	line(map[string]any{"type": "header", "format": "msime-dictionary-snapshot", "version": 1, "revision": revision})
	for _, record := range records {
		line(record)
	}
	return body
}

// dictionaryFooter 是快照 footer 行（不含换行）：条数由调用方给，校验和是前面所有字节的 SHA-256。
func dictionaryFooter(body []byte, records int) []byte {
	digest := sha256.Sum256(body)
	data, err := json.Marshal(map[string]any{"type": "footer", "records": uint64(records), "sha256": hex.EncodeToString(digest[:])})
	if err != nil {
		panic(err)
	}
	return data
}

// dictionaryHabitsDocument 按 Rust 写出的格式造一份输入习惯文件：header、每条习惯一行、footer。
func dictionaryHabitsDocument(records []map[string]any) []byte {
	body := dictionaryHabitsBody(records)
	return append(append(body, dictionaryHabitsFooter(body, len(records))...), '\n')
}

// dictionaryHabitsBody 是输入习惯文件的 header 和记录行。
func dictionaryHabitsBody(records []map[string]any) []byte {
	body := []byte{}
	line := func(v map[string]any) {
		data, err := json.Marshal(v)
		if err != nil {
			panic(err)
		}
		body = append(body, data...)
		body = append(body, '\n')
	}
	line(map[string]any{"type": "header", "format": "msime-learning-habits", "version": 1})
	for _, record := range records {
		line(record)
	}
	return body
}

// dictionaryHabitsFooter 是输入习惯文件的 footer 行（不含换行）。
func dictionaryHabitsFooter(body []byte, records int) []byte {
	digest := sha256.Sum256(body)
	data, err := json.Marshal(map[string]any{"type": "footer", "records": uint64(records), "sha256": hex.EncodeToString(digest[:])})
	if err != nil {
		panic(err)
	}
	return data
}

// dictionaryLearningEntry 是一条 `entry` 和与它配对的 `overlay`：用户自己的词，权重相同，两条都不算输入记录。
func dictionaryLearningEntry(code, word string) []map[string]any {
	data := map[string]any{
		"id": "11111111-1111-4111-8111-111111111111", "kind": "pinyin",
		"code": code, "word": word, "weight": 10, "revision": 3, "updated_at": "2026-11-23T00:00:00Z",
	}
	overlay := map[string]any{"id": "11111111-1111-4111-8111-111111111112"}
	for _, key := range []string{"kind", "code", "word", "weight", "revision", "updated_at"} {
		overlay[key] = data[key]
	}
	overlay["user_inserted"] = true
	return []map[string]any{
		{"type": "entry", "data": data},
		{"type": "overlay", "deleted": false, "data": overlay},
	}
}

// dictionaryLearningOverlay 是一条学习调权和一条删除记录：前者 `user_inserted:false`，后者 `deleted:true`。
func dictionaryLearningOverlay() []map[string]any {
	learned := map[string]any{
		"id": "22222222-2222-4222-8222-222222222221", "kind": "pinyin",
		"code": "hao", "word": "好", "weight": 5, "revision": 3, "updated_at": "2026-11-23T00:00:00Z",
		"user_inserted": false,
	}
	deleted := map[string]any{
		"id": "22222222-2222-4222-8222-222222222222", "kind": "pinyin",
		"code": "shi", "word": "是", "weight": 0, "revision": 3, "updated_at": "2026-11-23T00:00:00Z",
	}
	return []map[string]any{
		{"type": "overlay", "deleted": false, "data": learned},
		{"type": "overlay", "deleted": true, "data": deleted},
	}
}

// dictionarySnapshotFullRecords 是完整快照的记录，顺序按种类的先后（entry、overlay、position、selection），校验要求不能倒回去。
func dictionarySnapshotFullRecords() []map[string]any {
	records := dictionaryLearningEntry("ni'hao", "你好")
	records = append(records, dictionaryLearningOverlay()...)
	records = append(records,
		map[string]any{"type": "position", "data": map[string]any{"context": "ab", "code": "ni", "word": "你", "position": 2}},
		map[string]any{"type": "selection", "data": map[string]any{"context": "ab", "code": "ni", "word": "你", "count": 3}},
	)
	return records
}

// dictionaryHabitsFullRecords 是完整输入习惯，覆盖每一种 `parse_habit` 认的记录：整句联想的 bigram/trigram、选词对、拼写纠错、自动纠错抑制、置顶。
func dictionaryHabitsFullRecords() []map[string]any {
	return []map[string]any{
		{"type": "bigram", "previous": "你", "word": "好", "count": 2},
		{"type": "trigram", "earlier": "很", "previous": "你", "word": "好", "count": 2},
		{"type": "pick", "previous_code": "ni", "previous_word": "你", "code": "hao", "word": "好", "count": 3, "updated_at": 1700000000},
		{"type": "typo", "typed": "nihap", "intended": "nihao", "accepted": 4, "updated_at": 1700000000},
		{"type": "suppression", "input": "nihao", "commits": 5, "updated_at": 1700000000},
		{"type": "pin", "context": "abc", "word": "你好", "updated_at": 1700000000},
	}
}

// dictionarySnapshotSeed 写种子文件；rel 是文件路径，content 是它的内容。
func dictionarySnapshotSeed(files ...dictionarySnapshotSeedFile) func(*sandbox) error {
	return func(sb *sandbox) error {
		if err := sb.mkdir("state", 0o700); err != nil {
			return err
		}
		if err := sb.mkdir("shared", 0o700); err != nil {
			return err
		}
		for _, file := range files {
			if err := sb.write(file.rel, file.content, file.mode); err != nil {
				return err
			}
		}
		return nil
	}
}

// dictionarySnapshotSeedFile 是一份种子文件。
type dictionarySnapshotSeedFile struct {
	rel     string
	content []byte
	mode    os.FileMode
}

func dictionarySnapshotSeedOf(rel string, content []byte, mode os.FileMode) dictionarySnapshotSeedFile {
	return dictionarySnapshotSeedFile{rel: rel, content: content, mode: mode}
}

var (
	dictionarySnapshotFullFile       = dictionarySnapshotSeedOf(dictionarySnapshotFile, dictionarySnapshotDocument(42, dictionarySnapshotFullRecords()), 0o600)
	dictionarySnapshotUserOnlyFile   = dictionarySnapshotSeedOf(dictionarySnapshotUserOnlyPath, dictionarySnapshotDocument(11, dictionaryLearningEntry("ni'hao", "你好")), 0o600)
	dictionaryHabitsFullFile         = dictionarySnapshotSeedOf(dictionaryHabitsFile, dictionaryHabitsDocument(dictionaryHabitsFullRecords()), 0o600)
	dictionaryHabitsEmptyFile        = dictionarySnapshotSeedOf(dictionaryHabitsEmptyPath, dictionaryHabitsDocument(nil), 0o600)
	dictionarySnapshotStalePending   = dictionarySnapshotSeedOf(dictionaryPendingLearningFile, []byte("stale\n"), 0o600)
	dictionarySnapshotNoFinalNewline = dictionarySnapshotSeedOf(dictionarySnapshotNoFinalNewlineFile, bytesTrimNewline(dictionarySnapshotDocument(42, dictionarySnapshotFullRecords())), 0o600)
	dictionaryHabitsNoFinalNewline   = dictionarySnapshotSeedOf(dictionaryHabitsNoFinalNewlineFile, bytesTrimNewline(dictionaryHabitsDocument(dictionaryHabitsFullRecords())), 0o600)
)

const (
	dictionarySnapshotUserOnlyPath = "shared/learning-snapshot-user-only.ndjson"
	dictionaryHabitsEmptyPath      = "shared/learning-habits-empty.ndjson"
)

// dictionarySnapshotCalls 是成功路径：先校验两遍快照与习惯，再各排一次，最后再排一次覆盖已经排下的文件。
func dictionarySnapshotCalls(s *session) {
	options := dictionarySnapshotOptions(s, s.path("state"))
	for _, operation := range []string{"inspect_snapshot", "queue_learning_merge"} {
		s.call("dictionary", dictionarySnapshotRequest(options, dictionarySnapshotAction(operation, s.path(dictionarySnapshotFile))))
	}
	s.call("dictionary", dictionarySnapshotRequest(options, dictionarySnapshotAction("inspect_snapshot", s.path(dictionarySnapshotFile))))
	for _, operation := range []string{"inspect_habits", "queue_habits_merge"} {
		s.call("dictionary", dictionarySnapshotRequest(options, dictionarySnapshotAction(operation, s.path(dictionaryHabitsFile))))
	}
	s.call("dictionary", dictionarySnapshotRequest(options, dictionarySnapshotAction("inspect_habits", s.path(dictionaryHabitsFile))))
	// 再排一次，覆盖刚写下的那份待合并文件。
	s.call("dictionary", dictionarySnapshotRequest(options, dictionarySnapshotAction("queue_learning_merge", s.path(dictionarySnapshotFile))))
	s.call("dictionary", dictionarySnapshotRequest(options, dictionarySnapshotAction("queue_habits_merge", s.path(dictionaryHabitsFile))))
}

// dictionarySnapshotNothingQueued 是条数为零的两份文件：用户自己的一条词，以及只有 header 和 footer 的输入习惯；都不排任何文件。
func dictionarySnapshotNothingQueued(s *session) {
	options := dictionarySnapshotOptions(s, s.path("state"))
	s.call("dictionary", dictionarySnapshotRequest(options, dictionarySnapshotAction("inspect_snapshot", s.path(dictionarySnapshotUserOnlyPath))))
	s.call("dictionary", dictionarySnapshotRequest(options, dictionarySnapshotAction("queue_learning_merge", s.path(dictionarySnapshotUserOnlyPath))))
	s.call("dictionary", dictionarySnapshotRequest(options, dictionarySnapshotAction("inspect_habits", s.path(dictionaryHabitsEmptyPath))))
	s.call("dictionary", dictionarySnapshotRequest(options, dictionarySnapshotAction("queue_habits_merge", s.path(dictionaryHabitsEmptyPath))))
}

// dictionarySnapshotFinalLines 让两个读取器都对最后一行不带换行的文件表态：快照接受，输入习惯拒绝。
func dictionarySnapshotFinalLines(s *session) {
	options := dictionarySnapshotOptions(s, s.path("state"))
	s.call("dictionary", dictionarySnapshotRequest(options, dictionarySnapshotAction("inspect_snapshot", s.path(dictionarySnapshotNoFinalNewlineFile))))
	s.call("dictionary", dictionarySnapshotRequest(options, dictionarySnapshotAction("queue_learning_merge", s.path(dictionarySnapshotNoFinalNewlineFile))))
	s.call("dictionary", dictionarySnapshotRequest(options, dictionarySnapshotAction("inspect_habits", s.path(dictionaryHabitsNoFinalNewlineFile))))
	s.call("dictionary", dictionarySnapshotRequest(options, dictionarySnapshotAction("queue_habits_merge", s.path(dictionaryHabitsNoFinalNewlineFile))))
}

// dictionarySnapshotMissing 是两个文件都不存在时四种动作的答复。
func dictionarySnapshotMissing(s *session) {
	options := dictionarySnapshotOptions(s, s.path("state"))
	for _, operation := range []string{"inspect_snapshot", "queue_learning_merge", "inspect_habits", "queue_habits_merge"} {
		rel := dictionarySnapshotFile
		if strings.Contains(operation, "habits") {
			rel = dictionaryHabitsFile
		}
		s.call("dictionary", dictionarySnapshotRequest(options, dictionarySnapshotAction(operation, s.path(rel))))
	}
}

// dictionarySnapshotBrokenFiles 是各种坏快照：校验和、条数、footer 之后的内容、记录倒序、没有配对 overlay 的词、超过一行的长度、空行和以 `\r` 结尾的行。
func dictionarySnapshotBrokenFiles() []dictionarySnapshotSeedFile {
	join := func(parts ...[]byte) []byte {
		body := []byte{}
		for _, part := range parts {
			body = append(body, part...)
		}
		return body
	}
	object := func(v map[string]any) []byte {
		data, err := json.Marshal(v)
		if err != nil {
			panic(err)
		}
		return data
	}
	entry := dictionaryLearningEntry("ni'hao", "你好")
	good := dictionarySnapshotDocument(42, entry)
	badChecksum := join(
		dictionarySnapshotBody(7, nil),
		object(map[string]any{"type": "footer", "records": 2, "sha256": strings.Repeat("0", 64)}),
		[]byte("\n"),
	)
	wrongRecordsBody := dictionarySnapshotBody(7, entry)
	wrongRecords := join(wrongRecordsBody, dictionaryFooter(wrongRecordsBody, 3), []byte("\n"))
	afterFooter := join(good, object(map[string]any{"type": "selection", "data": map[string]any{"context": "ab", "code": "ni", "word": "你", "count": 1}}), []byte("\n"))
	headerLine := dictionarySnapshotBody(7, nil)
	reversedBody := join(dictionarySnapshotBody(7, dictionaryLearningOverlay()), dictionarySnapshotBody(7, entry)[len(headerLine):])
	reversed := join(reversedBody, dictionaryFooter(reversedBody, 3), []byte("\n"))
	unpairedBody := dictionarySnapshotBody(7, entry[:1])
	unpaired := join(unpairedBody, dictionaryFooter(unpairedBody, 2), []byte("\n"))
	crLine := join(headerLine[:len(headerLine)-1], []byte("\r\n"))
	longLine := join(headerLine, []byte(strings.Repeat("a", 65_537)))
	return []dictionarySnapshotSeedFile{
		dictionarySnapshotSeedOf("shared/broken/bad-checksum.ndjson", badChecksum, 0o600),
		dictionarySnapshotSeedOf("shared/broken/bad-records.ndjson", wrongRecords, 0o600),
		dictionarySnapshotSeedOf("shared/broken/after-footer.ndjson", afterFooter, 0o600),
		dictionarySnapshotSeedOf("shared/broken/reversed.ndjson", reversed, 0o600),
		dictionarySnapshotSeedOf("shared/broken/unpaired.ndjson", unpaired, 0o600),
		dictionarySnapshotSeedOf("shared/broken/empty-line.ndjson", join(headerLine, []byte("\n")), 0o600),
		dictionarySnapshotSeedOf("shared/broken/cr-line.ndjson", crLine, 0o600),
		dictionarySnapshotSeedOf("shared/broken/long-line.ndjson", longLine, 0o600),
	}
}

// dictionarySnapshotBrokenCalls 对每份坏快照都先校验再排，两种情况都报同一个错。
func dictionarySnapshotBrokenCalls(s *session) {
	options := dictionarySnapshotOptions(s, s.path("state"))
	for _, file := range dictionarySnapshotBrokenFiles() {
		for _, operation := range []string{"inspect_snapshot", "queue_learning_merge"} {
			s.call("dictionary", dictionarySnapshotRequest(options, dictionarySnapshotAction(operation, s.path(file.rel))))
		}
	}
	// 记录下来但没被任何一行引用的目录，确保种子确实落在磁盘上。
	s.call("dictionary", dictionarySnapshotRequest(options, dictionarySnapshotAction("inspect_snapshot", s.path("shared"))))
}

// dictionaryHabitsBrokenFiles 是坏输入习惯：header 不对、条数不对、footer 之后有内容、记录类型不认识、带大写的 typed、超长行、空行和以 `\r` 结尾的行。
func dictionaryHabitsBrokenFiles() []dictionarySnapshotSeedFile {
	join := func(parts ...[]byte) []byte {
		body := []byte{}
		for _, part := range parts {
			body = append(body, part...)
		}
		return body
	}
	object := func(v map[string]any) []byte {
		data, err := json.Marshal(v)
		if err != nil {
			panic(err)
		}
		return data
	}
	headerLine := dictionaryHabitsBody(nil)
	typoBody := dictionaryHabitsBody([]map[string]any{
		{"type": "typo", "typed": "nihap", "intended": "nihao", "accepted": 4, "updated_at": 1700000000},
	})
	upperBody := dictionaryHabitsBody([]map[string]any{
		{"type": "typo", "typed": "Nihoa", "intended": "nihao", "accepted": 4, "updated_at": 1700000000},
	})
	valid := dictionaryHabitsDocument(dictionaryHabitsFullRecords())
	return []dictionarySnapshotSeedFile{
		dictionarySnapshotSeedOf("shared/broken-habits/bad-header.ndjson", []byte("{\"format\":\"msime-learning-habits\",\"type\":\"header\",\"version\":2}\n"), 0o600),
		dictionarySnapshotSeedOf("shared/broken-habits/bad-records.ndjson", join(typoBody, dictionaryHabitsFooter(typoBody, 0), []byte("\n")), 0o600),
		dictionarySnapshotSeedOf("shared/broken-habits/after-footer.ndjson", join(valid, object(map[string]any{"type": "pin", "context": "abc", "word": "你好", "updated_at": 1700000000}), []byte("\n")), 0o600),
		dictionarySnapshotSeedOf("shared/broken-habits/unknown-type.ndjson", join(headerLine, object(map[string]any{"type": "unknown"}), []byte("\n")), 0o600),
		dictionarySnapshotSeedOf("shared/broken-habits/uppercase-typo.ndjson", join(upperBody, dictionaryHabitsFooter(upperBody, 1), []byte("\n")), 0o600),
		dictionarySnapshotSeedOf("shared/broken-habits/empty-line.ndjson", join(headerLine, []byte("\n")), 0o600),
		dictionarySnapshotSeedOf("shared/broken-habits/cr-line.ndjson", join(headerLine, []byte("\r\n")), 0o600),
		dictionarySnapshotSeedOf("shared/broken-habits/long-line.ndjson", join(headerLine, []byte(strings.Repeat("a", 256*1024))), 0o600),
	}
}

// dictionaryHabitsBrokenCalls 对每份坏输入习惯都先校验再排。
func dictionaryHabitsBrokenCalls(s *session) {
	options := dictionarySnapshotOptions(s, s.path("state"))
	for _, file := range dictionaryHabitsBrokenFiles() {
		for _, operation := range []string{"inspect_habits", "queue_habits_merge"} {
			s.call("dictionary", dictionarySnapshotRequest(options, dictionarySnapshotAction(operation, s.path(file.rel))))
		}
	}
}

// dictionarySnapshotShapes 是解析、版本、偏好、目录过滤和动作形状被拒绝的每一处，另加一个相对路径的 source。排之前 `preferences` 下已经有一份待合并文件，条数为零的那次不该把它改掉。
func dictionarySnapshotShapes(s *session) {
	options := dictionarySnapshotOptions(s, s.path("state"))
	action := dictionarySnapshotAction("inspect_snapshot", s.path(dictionarySnapshotFile))
	// 请求本身的形状：不是对象、多一个成员、少一个成员。
	for _, request := range []any{7, true, "request", []any{}, map[string]any{"options": options}, map[string]any{"options": options, "action": action, "extra": 1}} {
		s.call("dictionary", request)
	}
	s.invalid("dictionary")
	// 选项的形状与版本：多成员、缺偏好、api_version 不是 1。
	unknown := dictionarySnapshotOptions(s, s.path("state"))
	unknown["extra"] = 1
	s.call("dictionary", dictionarySnapshotRequest(unknown, action))
	missing := dictionarySnapshotOptions(s, s.path("state"))
	delete(missing, "preferences")
	s.call("dictionary", dictionarySnapshotRequest(missing, action))
	for _, version := range []any{0, 2, "1"} {
		versioned := dictionarySnapshotOptions(s, s.path("state"))
		versioned["api_version"] = version
		s.call("dictionary", dictionarySnapshotRequest(versioned, action))
	}
	invalid := dictionarySnapshotOptions(s, s.path("state"))
	preferences := map[string]any{}
	for key, value := range dictionaryPreferences {
		preferences[key] = value
	}
	preferences["clipboard_history_limit"] = 7
	invalid["preferences"] = preferences
	s.call("dictionary", dictionarySnapshotRequest(invalid, action))
	// 动作的形状：多成员、缺 source、不认识的 operation、四种动作每种多给一个成员。
	shapes := []map[string]any{
		{"operation": "inspect_snapshot", "source": s.path(dictionarySnapshotFile), "extra": 1},
		{"operation": "inspect_snapshot"},
		{"operation": "nope", "source": s.path(dictionarySnapshotFile)},
		{"operation": "queue_learning_merge", "source": s.path(dictionarySnapshotFile), "extra": 1},
		{"operation": "inspect_habits", "source": s.path(dictionaryHabitsFile), "extra": 1},
		{"operation": "queue_habits_merge", "source": s.path(dictionaryHabitsFile), "extra": 1},
	}
	for _, shape := range shapes {
		s.call("dictionary", dictionarySnapshotRequest(options, shape))
	}
	// 相对 source 与相对 preferences_directory。
	for _, operation := range []string{"inspect_snapshot", "inspect_habits"} {
		rel := dictionarySnapshotFile
		if strings.Contains(operation, "habits") {
			rel = dictionaryHabitsFile
		}
		s.call("dictionary", dictionarySnapshotRequest(options, dictionarySnapshotAction(operation, rel)))
	}
	for _, operation := range []string{"queue_learning_merge", "queue_habits_merge"} {
		for _, directory := range []any{nil, "state", 12} {
			queued := dictionarySnapshotOptions(s, directory)
			s.call("dictionary", dictionarySnapshotRequest(queued, dictionarySnapshotAction(operation, s.path(dictionarySnapshotFile))))
		}
	}
}

// bytesTrimNewline 去掉最后一个换行符，给最后一行不带换行的种子用。
func bytesTrimNewline(data []byte) []byte {
	if len(data) > 0 && data[len(data)-1] == '\n' {
		return data[:len(data)-1]
	}
	return data
}
