package collections

import (
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	importx "msime/core/dictionary/import"
	"msime/core/dictionary/scel"
	"uuid"
)

const maxImportTextBytes = 16 << 20

// Import 导入标准、Windows 或 Rime 文本到命名词库。汉字逐行导入仍由宿主依赖处理（读音取自 Engine）。
// id 是 nil 时新建集合，非 nil 时报出的 id 必须能解析（Rust 的 `Option` 区分「没有 id」和「给了空 id」）。
func Import(preferencesDirectory string, id *string, name, kind, format, text string) (View, error) {
	if !pathtrust.IsAbs(preferencesDirectory) || !validKind(kind) {
		return View{}, ErrInvalid
	}
	storageFormat, parseFormat, ok := importFormat(format)
	if !ok {
		return View{}, ErrUnsupportedFormat
	}
	return importText(preferencesDirectory, id, name, kind, storageFormat, parseFormat, text, true)
}

// ImportHans 导入 Engine 根据汉字生成的拼音词条。文本解析已经在 Engine 完成，
// 这里仍复用集合导入的状态校验、去重、容量和 outbox 事务，并把来源格式记录为 hans。
func ImportHans(preferencesDirectory string, id *string, name string, words []Word) (View, error) {
	if !pathtrust.IsAbs(preferencesDirectory) || len(words) == 0 {
		return View{}, ErrInvalid
	}
	var text strings.Builder
	for _, word := range words {
		if word.Kind != "pinyin" || word.Key == "" || word.Value == "" || word.Weight < 0 || strings.ContainsAny(word.Key+word.Value, "\t\r\n") {
			return View{}, ErrInvalid
		}
		text.WriteString(word.Value)
		text.WriteByte('\t')
		text.WriteString(word.Key)
		text.WriteByte('\t')
		text.WriteString(strconv.FormatInt(word.Weight, 10))
		text.WriteByte('\n')
	}
	return importText(preferencesDirectory, id, name, "pinyin", "hans", importx.FormatStandard, text.String(), false)
}

// ImportSCEL 导入一份搜狗细胞词库：先解出标准 TSV 文本，再按 `scel` 来源入库。细胞词库转出的列序是确定的，不换列重读。
func ImportSCEL(preferencesDirectory string, id *string, name, kind string, bytes []byte) (View, error) {
	if !pathtrust.IsAbs(preferencesDirectory) || !validKind(kind) || kind != "pinyin" {
		return View{}, ErrInvalid
	}
	converted, err := scel.Decode(bytes)
	if err != nil {
		return View{}, scelImportError(err)
	}
	return importText(preferencesDirectory, id, name, kind, "scel", importx.FormatStandard, converted.Text, false)
}

// scelImportError 把细胞词库解析器的错误码换成集合导入的错误码，与 Rust `scel_error` 的映射相同。
func scelImportError(err error) error {
	code, ok := err.(scel.ErrorCode)
	if !ok {
		return ErrStorage
	}
	switch code {
	case scel.Unsupported:
		return ErrUnsupportedFormat
	case scel.TooLarge:
		return ErrImportTooLarge
	case scel.Empty:
		return ErrImportEmpty
	case scel.Malformed:
		return ErrImportMalformed
	default:
		return ErrInvalid
	}
}

// importText 是文本导入的共享部分（`Import` 与 `ImportSCEL`）。`flip` 为假时不换列重读，细胞词库转出的文本就属于这种。
// 顺序照 Rust `import_text`：先看 id 与名称，再取锁读状态并按集合核对，最后才检查文本；这样无效请求不会先建出集合目录。
func importText(preferencesDirectory string, id *string, name, kind, storageFormat string, parseFormat importx.Format, text string, flip bool) (View, error) {
	var target *uuid.UUID
	if id != nil {
		parsed, err := parseCollectionID(*id)
		if err != nil {
			return View{}, err
		}
		target = &parsed
	} else if !validName(name) {
		return View{}, ErrInvalidName
	}

	directory := filepath.Join(preferencesDirectory, DirectoryName)
	okDirectory, err := storage.CreateDirectoryAndCheck(directory)
	if err != nil || !okDirectory {
		return View{}, ErrStorage
	}
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return View{}, ErrStorage
	}
	defer private.Close()
	lockFile, err := private.OpenLockFile("index.json.lock")
	if err != nil {
		return View{}, ErrStorage
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return View{}, ErrStorage
	}
	locked := true
	defer func() {
		if locked {
			_ = lock.Release()
		}
	}()

	index, files, err := readFlushCollections(private)
	if err != nil {
		return View{}, err
	}
	outbox, err := readOutboxFile(private)
	if err != nil {
		return View{}, err
	}

	var existing map[string]struct{}
	if target != nil {
		position := collectionPosition(index, *target)
		if position < 0 {
			return View{}, ErrNotFound
		}
		if index.Collections[position].Kind != kind {
			return View{}, ErrInvalid
		}
		existing = wordIdentities(files[*target].Entries)
	} else {
		if len(index.Collections) >= maxCollections {
			return View{}, ErrLimit
		}
		existing = map[string]struct{}{}
	}

	// 文本的检查在状态读完之后，与 Rust `parse_import` 相同。
	text = strings.TrimPrefix(text, "\ufeff")
	if text == "" {
		return View{}, ErrImportEmpty
	}
	if len(text) > maxImportTextBytes {
		return View{}, ErrImportTooLarge
	}
	if strings.IndexFunc(text, func(r rune) bool {
		return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t'
	}) >= 0 {
		return View{}, ErrImportControl
	}
	// 与 Rust 的 `ImportFormat::for_text` 一样按整份文本判断 Gboard；细胞词库转出的文本列序已经确定，不判断。
	if storageFormat != "scel" {
		parseFormat = importx.ForText(parseFormat, text)
	}

	words, report, err := parseImportText(kind, parseFormat, text, existing, maxCollectionEntries-len(existing), flip)
	if err != nil {
		return View{}, err
	}
	if target == nil && len(words) == 0 {
		return View{}, ErrImportNoUsable
	}

	if target == nil {
		id := uuid.New()
		item := metadata{ID: id, Name: name, Kind: kind, Source: source{Type: "import", Format: storageFormat}, Enabled: true}
		file := collectionFile{ID: id, Kind: kind, Entries: append([]word(nil), words...)}
		item.EntryCount = len(file.Entries)
		index.Collections = append(index.Collections, item)
		files[id] = file
		// 与 Rust `append` 一样：新词已经出现在另一个已启用集合里时不再排进待发送队列，个人词库里本来就有它。
		elsewhere := enabledIdentities(index, files, id)
		for _, entry := range words {
			if _, held := elsewhere[wordIdentity(entry)]; !held {
				queueOutboxOperation(outbox, outboxOperation{Op: "add", Collection: id, Word: entry})
			}
		}
	} else {
		position := collectionPosition(index, *target)
		item := index.Collections[position]
		file := files[*target]
		elsewhere := enabledIdentities(index, files, *target)
		for _, entry := range words {
			identity := wordIdentity(entry)
			if item.Enabled {
				if _, held := elsewhere[identity]; !held {
					queueOutboxOperation(outbox, outboxOperation{Op: "add", Collection: *target, Word: entry})
				}
			}
			file.Entries = append(file.Entries, entry)
		}
		item.EntryCount = len(file.Entries)
		index.Collections[position] = item
		files[*target] = file
	}

	for id, file := range files {
		if id == uuid.Nil() {
			continue
		}
		data, marshalErr := sjson.Marshal(file)
		if marshalErr != nil || len(data) > maxCollectionBytes {
			return View{}, ErrStorage
		}
		if err := private.WriteFile(id.String()+".json", data); err != nil {
			return View{}, ErrStorage
		}
	}
	indexData, err := sjson.Marshal(index)
	if err != nil || len(indexData) > maxIndexBytes {
		return View{}, ErrStorage
	}
	if err := private.WriteFile("index.json", indexData); err != nil {
		return View{}, ErrStorage
	}
	if err := writeOutbox(private, outbox); err != nil {
		return View{}, err
	}
	locked = false
	_ = lock.Release()

	view, flushErr := Flush(preferencesDirectory)
	if flushErr != nil {
		if !errors.Is(flushErr, ErrPersonalBusy) && !errors.Is(flushErr, ErrPersonalFailed) {
			return View{}, flushErr
		}
		view, err = Load(preferencesDirectory)
		if err != nil {
			return View{}, err
		}
	}
	view.Import = &report
	view.Sent = nil
	return view, nil
}

func importFormat(format string) (string, importx.Format, bool) {
	// 与 Rust 的 `parse_import` 一样按原样比较：宿主传 `SCEL`、`TXT` 这类大写形式时不属于任何格式，交回 Rust 给出同一个答复。
	switch format {
	case "txt":
		return "standard", importx.FormatStandard, true
	case "standard":
		return "standard", importx.FormatStandard, true
	case "windows":
		return "windows", importx.FormatWindows, true
	case "rime":
		return "rime", importx.FormatRime, true
	case "gboard":
		return "gboard", importx.FormatGboard, true
	default:
		return "", "", false
	}
}

func parseImportText(kind string, format importx.Format, text string, existing map[string]struct{}, room int, flip bool) ([]word, ImportReport, error) {
	parse := func(requested importx.Format) ([]word, ImportReport) {
		words := make([]word, 0, room)
		report := ImportReport{FirstFailures: make([]importx.Failure, 0, importx.ReportedFailures)}
		seen := make(map[string]struct{}, room)
		inHeader := false
		for lineNumber, line := range strings.Split(text, "\n") {
			trimmed := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
			if requested == importx.FormatRime {
				if trimmed == "---" {
					inHeader = true
					continue
				}
				if trimmed == "..." {
					inHeader = false
					continue
				}
				if inHeader {
					continue
				}
			}
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			parsed := importx.ParseRows(importKind(kind), requested, line)
			report.Failed += parsed.Failed
			for _, failure := range parsed.FirstFailures {
				if len(report.FirstFailures) < importx.ReportedFailures {
					failure.Line = lineNumber + 1
					report.FirstFailures = append(report.FirstFailures, failure)
				}
			}
			for _, entry := range parsed.Entries {
				item := word{Kind: kind, Key: entry.Key, Value: entry.Value, Weight: entry.Weight}
				if !validNewWord(item) {
					report.Failed++
					if len(report.FirstFailures) < importx.ReportedFailures {
						report.FirstFailures = append(report.FirstFailures, importx.Failure{Line: lineNumber + 1, Issue: importx.IssueRejected})
					}
					continue
				}
				identity := wordIdentity(item)
				if _, present := existing[identity]; present {
					report.Duplicates++
					continue
				}
				if _, duplicate := seen[identity]; duplicate {
					report.Duplicates++
					continue
				}
				seen[identity] = struct{}{}
				if len(words) >= room {
					report.Truncated = true
					return words, report
				}
				words = append(words, item)
			}
		}
		report.Imported = len(words)
		return words, report
	}

	words, report := parse(format)
	usable := len(words) > 0 || report.Duplicates > 0 || report.Truncated
	if usable {
		return words, report, nil
	}
	if flip && (format == importx.FormatStandard || format == importx.FormatWindows) {
		other := importx.FormatWindows
		if format == importx.FormatWindows {
			other = importx.FormatStandard
		}
		retryWords, retryReport := parse(other)
		if len(retryWords) > 0 || retryReport.Duplicates > 0 || retryReport.Truncated {
			retryReport.Swapped = true
			return retryWords, retryReport, nil
		}
	}
	if report.Failed == 0 {
		return nil, ImportReport{}, ErrImportNoUsable
	}
	return words, report, nil
}

func importKind(kind string) importx.Kind {
	if kind == "quickPhrase" {
		return importx.KindQuickPhrase
	}
	return importx.Kind(kind)
}

func wordIdentities(entries []word) map[string]struct{} {
	identities := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		identities[wordIdentity(entry)] = struct{}{}
	}
	return identities
}

func enabledIdentities(index indexFile, files map[uuid.UUID]collectionFile, except uuid.UUID) map[string]struct{} {
	identities := make(map[string]struct{})
	for _, item := range index.Collections {
		if !item.Enabled || item.ID == except {
			continue
		}
		for _, entry := range files[item.ID].Entries {
			identities[wordIdentity(entry)] = struct{}{}
		}
	}
	return identities
}

func queueOutboxOperation(outbox *outboxFile, operation outboxOperation) {
	identity := wordIdentity(operation.Word)
	for position, existing := range outbox.Operations {
		if wordIdentity(existing.Word) != identity {
			continue
		}
		if existing.Op == operation.Op {
			outbox.Operations[position] = operation
		} else {
			outbox.Operations = append(outbox.Operations[:position], outbox.Operations[position+1:]...)
		}
		return
	}
	outbox.Operations = append(outbox.Operations, operation)
}
