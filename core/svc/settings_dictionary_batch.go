package svc

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode/utf8"

	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/text"
	importx "msime/core/dictionary/import"
	"msime/core/dictionary/mutate"
)

// 这里是 crates/host-api/src/settings_dictionary.rs 的 Go 移植：设置页把整份文件按行切成不超过一个宿主请求的批次，汇总成一份报告；每个拒绝都换成设置页认识的错误码由 settings_dictionary_code 负责。

const (
	// settingsDictionaryMaxImportTextBytes 是设置页可导入的最大文件文本量（MAX_IMPORT_TEXT_BYTES，settings_dictionary.rs:14）。页面在读文件前就拒绝 32 MiB 以上的文件，这个尺寸解码后最多 48 MiB，所以被页面接受的文件不会在这里被拒。
	settingsDictionaryMaxImportTextBytes = 3 * 16 * 1024 * 1024
	// settingsDictionaryBatchRequestBytes 是一个序列化后的批次请求的上限，给宿主的 65536 字节留出余量（BATCH_REQUEST_BYTES，settings_dictionary.rs:17）。
	settingsDictionaryBatchRequestBytes = 60 * 1024
	// settingsDictionaryMaxRequestID 是宿主接受的最长请求 ID（MAX_REQUEST_ID，settings_dictionary.rs:23）。
	settingsDictionaryMaxRequestID = 120

	// settingsDictionaryTooLarge 是宿主对超出尺寸、根本不读的请求给出的原因，对应 dictionary_too_large（settings_dictionary.rs:20）。
	settingsDictionaryTooLarge = "invalid dictionary buffer"
	// settingsDictionaryInvalidRequestID 是请求 ID 过长时给出的原因（settings_dictionary.rs:24）。
	settingsDictionaryInvalidRequestID = "invalid dictionary request ID"
	// settingsDictionaryImportRejected 是宿主在请求里每一行都被 Engine 拒绝时给出的原因（settings_dictionary.rs:27）。
	settingsDictionaryImportRejected = "dictionary import rejected"
	// settingsDictionaryInvalidReport 是宿主报告无法累加时给出的原因（settings_dictionary.rs:28）。
	settingsDictionaryInvalidReport = "invalid dictionary report"
	// settingsDictionaryInvalidImport 是 hans 文件整体不可读时给出的原因（settings_dictionary.rs:144）。
	settingsDictionaryInvalidImport = "invalid dictionary import"
)

// dictionarySend 把一个序列化后的请求交给宿主，得到它的值；reason 非空即宿主拒绝的原因（settings_dictionary.rs:34 的 send）。
type dictionarySend func(request []byte) (value json.RawMessage, reason string)

// settingsDictionarySendAction 是 send_dictionary_action（settings_dictionary.rs:31-141）：除导入以外的动作、以及一个请求就装得下的导入，原样发出；更大的导入按行切批，把宿主的报告累加起来，每条失败的行号从整份文件的起点算起。
func settingsDictionarySendAction(options, action any, send dictionarySend) (any, string) {
	whole, err := sjson.Marshal(map[string]any{"options": options, "action": action})
	if err != nil {
		return nil, err.Error()
	}
	fields, isImport := settingsDictionaryImportRequest(action)
	if !isImport {
		return sendWhole(send, whole)
	}
	if len(fields.text) > settingsDictionaryMaxImportTextBytes {
		return nil, settingsDictionaryTooLarge
	}
	// 除文本以外的全部动作字段，配最长的批次 ID，这样下面的预算对每个批次都成立。
	template := make(map[string]any, len(fields.action)+2)
	for key, value := range fields.action {
		template[key] = value
	}
	template["text"] = ""
	template["request_id"] = fmt.Sprintf("%s-%d", fields.id, uint64(math.MaxUint64))
	overheadRequest, err := sjson.Marshal(map[string]any{"options": options, "action": template})
	if err != nil {
		return nil, err.Error()
	}
	budget := 0
	if len(overheadRequest) < settingsDictionaryBatchRequestBytes {
		budget = settingsDictionaryBatchRequestBytes - len(overheadRequest)
	}
	batches, ok := settingsDictionarySplitImport(fields.text, fields.format == "rime", budget)
	if !ok {
		return nil, settingsDictionaryTooLarge
	}
	if len(batches) == 1 && len(whole) <= settingsDictionaryBatchRequestBytes {
		return sendWhole(send, whole)
	}
	// 宿主只接受 120 个字符以内的 ID。为批号缩短 ID 会让两批拿到同一份回执，第二批于是什么都不写，所以没有余量的 ID 按宿主会拒绝的方式拒绝。
	if len(fmt.Sprintf("%s-%d", fields.id, len(batches))) > settingsDictionaryMaxRequestID {
		return nil, settingsDictionaryInvalidRequestID
	}

	total := settingsDictionaryTotal{failures: make([]settingsDictionaryFailure, 0, importx.ReportedFailures)}
	// 按整份文件解析出的列序决定每个批次的解析方式：宿主只在一个请求里什么都读不出来时才会试另一种列序，否则恰好只含坏行的一个批次会被单独读成另一种列序。
	kind, kindOK := settingsDictionaryKind(fields.kind)
	rowsKnown := false
	var rowsKind importx.Kind
	var rowsFormat importx.Format
	switch {
	case kindOK && fields.format != "hans":
		// 宿主会把整份文件当作一个请求拒绝的情况（不支持的格式、任何控制字符、两种列序都读不出东西），在任何部分写进去之前先拒绝整份文件。
		report, err := importx.Parse(kind, fields.format, fields.text, math.MaxInt)
		if err != nil {
			return nil, err.Error()
		}
		total.swapped = report.Swapped
		resolved := settingsDictionaryFlippedFormat(fields.format, report.Swapped)
		parsed, ok := importx.ParseFormat(resolved)
		if !ok {
			return nil, importx.ErrUnsupportedFormat.Error()
		}
		// 后续批次没有文件头、也可能只剩空行，所以 Gboard 的识别按整份文件固定下来。
		parsed = importx.ForText(parsed, fields.text)
		if parsed == importx.FormatGboard {
			resolved = "gboard"
		}
		template["format"] = resolved
		rowsKnown, rowsKind, rowsFormat = true, kind, parsed
	case kindOK:
		// hans 在宿主里是全有或全无：不依赖 Engine 就能拒绝的部分先按整份文件拒绝，后面一行坏行就不会在更早的批次已经落库之后才失败。
		if !settingsDictionaryHansTextAcceptable(fields.text) {
			return nil, settingsDictionaryInvalidImport
		}
	case true:
		// 宿主不认识的 kind：它在读任何一行之前就会拒绝，所以文件的第一块足够让它说出来。
		template["text"] = batches[0].text
		template["request_id"] = fmt.Sprintf("%s-0", fields.id)
		request, err := sjson.Marshal(map[string]any{"options": options, "action": template})
		if err != nil {
			return nil, err.Error()
		}
		return sendWhole(send, request)
	}

	refusals := make([]string, 0, len(batches))
	index := 0
	for _, batch := range batches {
		if rowsKnown {
			local := importx.ParseRows(rowsKind, rowsFormat, strings.TrimPrefix(batch.text, "\ufeff"))
			// 这一段里什么都导不进去，就没有东西要发；其中的行按宿主会报告的方式报告。
			if len(local.Entries) == 0 {
				total.failed += uint64(local.Failed)
				total.addFailures(local.FirstFailures, batch.linesBefore)
				continue
			}
		} else if batch.rows == 0 {
			continue
		}
		template["text"] = batch.text
		template["request_id"] = fmt.Sprintf("%s-%d", fields.id, index)
		index++
		request, err := sjson.Marshal(map[string]any{"options": options, "action": template})
		if err != nil {
			return nil, err.Error()
		}
		value, reason := send(request)
		switch reason {
		case "":
			if err := total.addReport(value, batch.linesBefore); err != "" {
				return nil, err
			}
		case settingsDictionaryImportRejected:
			// 这一批每一行都解析成功、又被 Engine 全部拒绝：是文件的一部分按行失败，不是文件失败。按一个请求会报告的方式点名这些行。
			total.addRefusedBatch(rowsKnown, rowsKind, rowsFormat, batch.text, batch.rows, batch.linesBefore)
			refusals = append(refusals, reason)
		default:
			// 别的原因都是关于请求或存储的，下一批也一样会遇到。
			return nil, reason
		}
	}
	// 什么都没落库、Engine 又把每一批都拒了：和单个请求一样，算整次导入失败。
	if total.applied == 0 && len(refusals) > 0 {
		return nil, refusals[0]
	}
	return total.report(), ""
}

func sendWhole(send dictionarySend, request []byte) (any, string) {
	value, reason := send(request)
	return value, reason
}

// settingsDictionaryImportFields 是导入动作里分批要用到的字段（ImportRequest::from_action，settings_dictionary.rs:167-178）。action 是对象、operation 为 import 且 kind/format/text/request_id 都在、类型也对时才算导入；其余动作原样交给宿主，由宿主按一直以来的方式拒绝。
type settingsDictionaryImportFields struct {
	action map[string]any
	kind   any
	format string
	text   string
	id     string
}

func settingsDictionaryImportRequest(action any) (settingsDictionaryImportFields, bool) {
	object, ok := action.(map[string]any)
	if !ok {
		return settingsDictionaryImportFields{}, false
	}
	if operation, _ := object["operation"].(string); operation != "import" {
		return settingsDictionaryImportFields{}, false
	}
	kind, hasKind := object["kind"]
	format, hasFormat := object["format"].(string)
	text, hasText := object["text"].(string)
	id, hasID := object["request_id"].(string)
	if !hasKind || !hasFormat || !hasText || !hasID {
		return settingsDictionaryImportFields{}, false
	}
	return settingsDictionaryImportFields{action: object, kind: kind, format: format, text: text, id: id}, true
}

// settingsDictionaryFlippedFormat 是 parse 的结果里 swapped 为真时的另一套列序（settings_dictionary.rs:74-78）。
func settingsDictionaryFlippedFormat(format string, swapped bool) string {
	if !swapped {
		return format
	}
	switch format {
	case "standard":
		return "windows"
	case "windows":
		return "standard"
	}
	return format
}

// settingsDictionaryKind 是 serde_json::from_value::<ImportKind> 的结果（import.rs:40-52）：只接受字符串类型的已知 kind。
func settingsDictionaryKind(value any) (importx.Kind, bool) {
	name, ok := value.(string)
	if !ok {
		return "", false
	}
	switch kind := importx.Kind(name); kind {
	case importx.KindPinyin, importx.KindWubi, importx.KindQuickPhrase, importx.KindEnglish,
		importx.KindWubi98, importx.KindCantonese, importx.KindWubixsj:
		return kind, true
	}
	return "", false
}

// settingsDictionaryHansTextAcceptable 是 hans_text_is_acceptable（settings_dictionary.rs:146-158）：除换行外没有控制字符，至少有一个词，每个词不超过 1024 字节且只由汉字组成。宿主自己的条数上限是按请求算的，分批会守住它。
func settingsDictionaryHansTextAcceptable(value string) bool {
	if text.HasDisallowedControlWithLineBreaks(value) {
		return false
	}
	found := false
	for _, line := range strings.Split(value, "\n") {
		word := strings.TrimSpace(line)
		if word == "" || strings.HasPrefix(word, "#") {
			continue
		}
		found = true
		if len(word) > 1024 {
			return false
		}
		for _, character := range word {
			if !mutate.IsHan(character) {
				return false
			}
		}
	}
	return found
}

// settingsDictionaryBatch 是一个请求占的那份文件（ImportBatch，settings_dictionary.rs:181-190）。
type settingsDictionaryBatch struct {
	text string
	// linesBefore 是这一批之前的文件行数，也就是宿主的行号要偏移的量。
	linesBefore int
	// rows 是宿主会读成行的行数：不是空行、不是注释、不是 Rime 头的一部分。
	rows  int
	bytes int
}

// settingsDictionarySplitImport 是 split_import（settings_dictionary.rs:195-260）：按行尾切分，每批转义进 JSON 后不超过 budget 字节、且不超过 import::MaxEntries 行。单行自己就超预算时返回 false。
//
// Rime 文件的 YAML 头（`---` 到 `...`）被换成空行而不是带着走：解析器只在看到开头的 `---` 时才跳过它，一个从头中间开始的批次会把后面的内容当成行。留下空行，后面每一行仍在自己的行号上。
func settingsDictionarySplitImport(value string, rime bool, budget int) ([]settingsDictionaryBatch, bool) {
	if budget <= 0 {
		// 请求外壳本身就可能吃掉整个预算（例如导入旁边还带着一份很大的偏好文档），这时没有批次装得下，先于下面的容量估算拒绝。
		return nil, false
	}
	firstLineStart := 0
	// 解析器在找头之前会先去掉开头的字节序标记，这里也一样。标记仍留在宿主收到的文本里，除非文件头正好开在它这一行——那时这一行随头一起被置空。
	if rime && strings.HasPrefix(value, "\ufeff") {
		firstLineStart = len("\ufeff")
	}
	batches := make([]settingsDictionaryBatch, 0, len(value)/budget+1)
	current := settingsDictionaryBatch{}
	inHeader := false
	index := 0
	for start := 0; start < len(value); index++ {
		pieceEnd := strings.IndexByte(value[start:], '\n')
		if pieceEnd < 0 {
			pieceEnd = len(value)
		} else {
			pieceEnd = start + pieceEnd + 1
		}
		piece := value[start:pieceEnd]
		start = pieceEnd
		withoutBOM := piece
		if index == 0 {
			withoutBOM = piece[firstLineStart:]
		}
		trimmed := strings.TrimSpace(withoutBOM)
		// 与共享解析器 parse_rows 相同的规则、相同的顺序。
		content := trimmed != "" && !strings.HasPrefix(trimmed, "#")
		header := false
		if rime && content {
			switch trimmed {
			case "---":
				inHeader = true
				header = true
			case "...":
				inHeader = false
				header = true
			default:
				header = inHeader
			}
		}
		row := content && !header
		if header {
			piece = "\n"
		}
		escaped := settingsDictionaryJSONEscapedLen(piece)
		if escaped > budget {
			return nil, false
		}
		if current.bytes+escaped > budget || (row && current.rows == importx.MaxEntries) {
			batches = append(batches, current)
			current = settingsDictionaryBatch{linesBefore: index}
		}
		current.text += piece
		current.bytes += escaped
		if row {
			current.rows++
		}
	}
	batches = append(batches, current)
	return batches, true
}

// settingsDictionaryJSONEscapedLen 是 json_escaped_len（settings_dictionary.rs:262-271）：serde_json 把 value 写在 JSON 字符串的引号之间时的长度。
func settingsDictionaryJSONEscapedLen(value string) int {
	length := 0
	for _, character := range value {
		switch character {
		case '"', '\\', '\b', '\f', '\n', '\r', '\t':
			length += 2
		default:
			if character <= 0x1f {
				length += 6
			} else {
				length += utf8.RuneLen(character)
			}
		}
	}
	return length
}

// settingsDictionaryFailure 是 ImportFailure（import.rs:184-189）在报告里的形态：line 先于 issue。
type settingsDictionaryFailure struct {
	Line  uint64 `json:"line"`
	Issue string `json:"issue"`
}

// settingsDictionaryTotal 累加每个批次的报告（ImportTotal，settings_dictionary.rs:273-356）。
type settingsDictionaryTotal struct {
	applied   uint64
	failed    uint64
	truncated bool
	swapped   bool
	failures  []settingsDictionaryFailure
}

func (total *settingsDictionaryTotal) addReport(value json.RawMessage, linesBefore int) string {
	report, err := serde.ParseValue(value)
	if err != nil {
		// 宿主给的报告一定可读；读不了就按 serde_json::Value::Null 处理，各项都取默认值，与 Rust 的索引语义一致。
		report = nil
	}
	object, _ := report.(map[string]any)
	applied, _ := settingsDictionaryU64(object["applied"])
	failed, _ := settingsDictionaryU64(object["failed"])
	if total.applied > math.MaxUint64-applied || total.failed > math.MaxUint64-failed {
		return settingsDictionaryInvalidReport
	}
	total.applied += applied
	total.failed += failed
	total.truncated = total.truncated || object["truncated"] == true
	total.swapped = total.swapped || object["swapped"] == true
	total.addFailures(settingsDictionaryFailures(object["first_failures"]), linesBefore)
	return ""
}

// addRefusedBatch 是 add_refused_batch（settings_dictionary.rs:311-330）：一批的行被 Engine 全部拒绝。共享解析器说明每一行怎么坏的，能读出来的行就是 Engine 拒绝的行。
func (total *settingsDictionaryTotal) addRefusedBatch(rowsKnown bool, kind importx.Kind, format importx.Format, value string, rows int, linesBefore int) {
	if !rowsKnown {
		// hans 没有可用来点名各行的解析报告；它们仍被计数。
		total.failed += uint64(rows)
		return
	}
	report := importx.ParseRows(kind, format, strings.TrimPrefix(value, "\ufeff"))
	refused := make([]importx.Failure, 0, len(report.Entries))
	for _, entry := range report.Entries {
		refused = append(refused, importx.Failure{Line: entry.Line, Issue: importx.IssueRejected})
	}
	total.failed += uint64(report.Failed + len(refused))
	report.FirstFailures = append(report.FirstFailures, refused...)
	total.addFailures(report.FirstFailures, linesBefore)
}

// addFailures 是 add_failures（settings_dictionary.rs:332-343）：行号 0 表示宿主放不出位置的行，保持不偏移。
func (total *settingsDictionaryTotal) addFailures(failures []importx.Failure, linesBefore int) {
	for _, failure := range failures {
		line := uint64(0)
		if failure.Line != 0 {
			line = uint64(failure.Line) + uint64(linesBefore)
		}
		issue := string(failure.Issue)
		if !settingsDictionaryIssueKnown(issue) {
			continue
		}
		total.failures = append(total.failures, settingsDictionaryFailure{Line: line, Issue: issue})
	}
}

// report 是 into_report（settings_dictionary.rs:345-355）：按行号排序，只留前 REPORTED_FAILURES 条；键序与 serde_json 的 map 一致。
func (total settingsDictionaryTotal) report() any {
	sort.SliceStable(total.failures, func(i, j int) bool { return total.failures[i].Line < total.failures[j].Line })
	if len(total.failures) > importx.ReportedFailures {
		total.failures = total.failures[:importx.ReportedFailures]
	}
	return map[string]any{
		"applied":        total.applied,
		"failed":         total.failed,
		"truncated":      total.truncated,
		"swapped":        total.swapped,
		"first_failures": total.failures,
	}
}

// settingsDictionaryU64 是 serde_json::Value::as_u64：只有能装进 u64 的非负整数才算。
func settingsDictionaryU64(value any) (uint64, bool) {
	number, ok := value.(uint64)
	return number, ok
}

// settingsDictionaryFailures 是 serde_json::from_value::<Vec<ImportFailure>>(report["first_failures"]).unwrap_or_default()：任何一项读不出来就整份丢掉。
func settingsDictionaryFailures(value any) []importx.Failure {
	list, ok := value.([]any)
	if !ok {
		return nil
	}
	failures := make([]importx.Failure, 0, len(list))
	for _, item := range list {
		object, ok := item.(map[string]any)
		if !ok {
			return nil
		}
		line, ok := settingsDictionaryU64(object["line"])
		if !ok || line > math.MaxInt {
			return nil
		}
		issue, ok := object["issue"].(string)
		if !ok || !settingsDictionaryIssueKnown(issue) {
			return nil
		}
		failures = append(failures, importx.Failure{Line: int(line), Issue: importx.Issue(issue)})
	}
	return failures
}

// settingsDictionaryIssueKnown 是 ImportIssue 的 serde 名字集合（import.rs:168-182）。
func settingsDictionaryIssueKnown(issue string) bool {
	switch importx.Issue(issue) {
	case importx.IssueColumnCount, importx.IssueEmptyKey, importx.IssueKeyTooLong, importx.IssueKeyAlphabet,
		importx.IssuePinyin, importx.IssueEmptyValue, importx.IssueValueTooLong, importx.IssueQuickPhraseTooLong,
		importx.IssueWeight, importx.IssueRejected:
		return true
	}
	return false
}

// settingsDictionaryErrorCode 是 error_code（settings_dictionary.rs:404-434）：保留宿主给出的原因，而不是把每种失败都压成 storage。
func settingsDictionaryErrorCode(reason string) string {
	switch reason {
	case "dictionary maintenance busy":
		return "dictionary_busy"
	// 宿主 64 KiB 以上的请求；桌面端分批导入只会因为文件超出自己的上限、或单行长得任何请求都装不下而给出它。共享解析器自己的「dictionary import is too large」故意不映射：只有 Android 才会在一份请求里遇到它，那里的上限是 64 KiB 而不是这条消息说的 32 MB。
	case "invalid dictionary buffer":
		return "dictionary_too_large"
	case "dictionary import rejected":
		return "dictionary_import_rejected"
	case "dictionary read rejected":
		return "dictionary_read_rejected"
	case "dictionary pinyin unavailable":
		return "dictionary_pinyin_unavailable"
	case "dictionary access unavailable":
		return "dictionary_unavailable"
	case "learned-data reset rejected":
		return "dictionary_reset_rejected"
	case "bundled dictionary entry is read-only":
		return "dictionary_bundled_readonly"
	}
	// 宿主在条目被拒时追加它违反了哪条规则。页面按词库类型措辞，所以词或权重被拒不能和编码被拒共用一个错误码，否则会把用户叫去修一个本来就合法的编码。
	const invalidEntry = "invalid dictionary entry"
	if reason == invalidEntry {
		return "dictionary_invalid_entry"
	}
	rest, ok := strings.CutPrefix(reason, invalidEntry)
	if !ok {
		return "storage"
	}
	rule, ok := strings.CutPrefix(rest, ": ")
	if !ok {
		return "storage"
	}
	if settingsDictionaryRuleIsAboutWord(rule) {
		return "dictionary_invalid_word"
	}
	return "dictionary_invalid_entry"
}

// settingsDictionaryRuleIsAboutWord 是 invalid_entry_rule_is_about_word（settings_dictionary.rs:429-434）：拒绝的原因点名的是词或权重，而不是编码。
func settingsDictionaryRuleIsAboutWord(rule string) bool {
	return strings.HasPrefix(rule, "word ") ||
		strings.HasPrefix(rule, "weight ") ||
		rule == "Weight must be between 1 and 100000000" ||
		rule == "The word contains an unsupported control character"
}
