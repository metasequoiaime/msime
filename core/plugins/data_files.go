package plugins

import (
	"bytes"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"msime/core/base/text"
	"msime/core/vocabulary/bookdata"
)

const (
	MaxHelpcodeBytes   = 1024 * 1024
	MaxWordbookBytes   = 4 * 1024 * 1024
	WordbookPrefix     = "pack-"
	MaxWordbookIDChars = bookdata.MaxIDChars - len(WordbookPrefix)
)

type HelpcodeEntry struct {
	Character string `json:"character"`
	Code      string `json:"code"`
}

type dataFile struct {
	name, extension string
	maximum         int
}

func dataText(name string, data []byte) (string, error) {
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	if !utf8.Valid(data) {
		return "", fmt.Errorf("%s 不是 UTF-8 编码", name)
	}
	return string(data), nil
}

// ParseHelpcodeTable 同时供文本导入和完整插件包校验使用，保留原始行号。
func ParseHelpcodeTable(name string, data []byte) ([]HelpcodeEntry, error) {
	if len(data) > MaxHelpcodeBytes {
		return nil, fmt.Errorf("%s 超过 1 MiB", name)
	}
	value, err := dataText(name, data)
	if err != nil {
		return nil, err
	}
	entries := []HelpcodeEntry{}
	seen := map[rune]int{}
	for number, line := range strings.Split(value, "\n") {
		number++
		line = strings.TrimSuffix(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		character, code, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("%s 第 %d 行不是「字=码」", name, number)
		}
		scalar, size := utf8.DecodeRuneInString(character)
		if size == 0 || size != len(character) {
			return nil, fmt.Errorf("%s 第 %d 行等号左边必须恰好是一个字", name, number)
		}
		if scalar < utf8.RuneSelf || unicode.IsSpace(scalar) || unicode.IsControl(scalar) {
			return nil, fmt.Errorf("%s 第 %d 行的字不能是 ASCII、空白或控制字符", name, number)
		}
		if len(code) < 1 || len(code) > 2 || !text.IsASCIILowercase(code) {
			return nil, fmt.Errorf("%s 第 %d 行的码必须是 1 到 2 个小写字母", name, number)
		}
		if first, exists := seen[scalar]; exists {
			return nil, fmt.Errorf("%s 里「%s」出现了不止一次（第 %d 行和第 %d 行）", name, character, first, number)
		}
		seen[scalar] = number
		entries = append(entries, HelpcodeEntry{Character: strings.Clone(character), Code: strings.Clone(code)})
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("%s 里没有任何辅助码", name)
	}
	return entries, nil
}

func checkWordbookIdentity(id, name string) error {
	if !bookdata.IDIsWellFormed(id) || len(id) > MaxWordbookIDChars {
		return invalid(fmt.Sprintf("单词本的 id 只能由小写字母、数字和 - 组成，首尾不能是 -，且不超过 %d 个字符", MaxWordbookIDChars))
	}
	if utf8.RuneCountInString(name) > bookdata.MaxNameChars {
		return invalid(fmt.Sprintf("单词本的 name 不能超过 %d 个字符", bookdata.MaxNameChars))
	}
	return nil
}

func parseWordbookEntries(name string, data []byte) ([]bookdata.Entry, error) {
	value, err := dataText(name, data)
	if err != nil {
		return nil, invalid(err.Error())
	}
	entries := []bookdata.Entry{}
	seen := map[string]bool{}
	for number, line := range strings.Split(value, "\n") {
		number++
		line = strings.TrimSuffix(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		columns := strings.Split(line, "\t")
		var entry bookdata.Entry
		switch len(columns) {
		case 2:
			entry.Word, entry.Meaning = columns[0], columns[1]
		case 3:
			entry.Word, entry.Phonetic, entry.Meaning = columns[0], columns[1], columns[2]
		default:
			return nil, invalid(fmt.Sprintf("%s 第 %d 行必须是「单词\\t释义」或「单词\\t音标\\t释义」", name, number))
		}
		if !entry.IsValid() {
			return nil, invalid(fmt.Sprintf("%s 第 %d 行的单词或释义为空，或者某一列太长、含有控制字符", name, number))
		}
		if seen[entry.Word] {
			return nil, invalid(fmt.Sprintf("%s 里「%s」出现了不止一次", name, entry.Word))
		}
		if len(entries) == bookdata.MaxEntries {
			return nil, invalid(fmt.Sprintf("%s 的单词数超过 %d", name, bookdata.MaxEntries))
		}
		seen[entry.Word] = true
		entries = append(entries, entry)
	}
	if len(entries) == 0 {
		return nil, invalid(fmt.Sprintf("%s 里没有任何单词", name))
	}
	return entries, nil
}

func parseDataManifest(table map[string]any, kind Kind) (map[string]any, error) {
	sectionName, field, label := "helpcode", "table", "辅助码表"
	if kind == Wordbook {
		if err := checkWordbookIdentity(stringValue(table["id"]), stringValue(table["name"])); err != nil {
			return nil, err
		}
		sectionName, field, label = "wordbook", "file", "单词本"
	}
	section, ok := table[sectionName].(map[string]any)
	if !ok {
		return nil, invalid(label + "缺少 " + sectionName + " 表")
	}
	if err := onlyKeys(section, []string{field}, sectionName); err != nil {
		return nil, err
	}
	name, ok := section[field].(string)
	if !ok {
		return nil, invalid(sectionName + "." + field + " 必须是字符串")
	}
	if !validFileName(name) {
		return nil, invalid(fmt.Sprintf("%s.%s 的文件名 %s 无效", sectionName, field, name))
	}
	return map[string]any{field: name}, nil
}

func packageDataFiles(kind Kind, content map[string]any) []dataFile {
	switch kind {
	case Script:
		files := []dataFile{{name: content["module"].(string), extension: "wasm", maximum: MaxScriptModuleBytes}}
		if names, ok := content["data"].([]string); ok {
			for _, name := range names {
				files = append(files, dataFile{name: name, extension: "bin", maximum: MaxScriptDataBytes})
			}
		}
		return files
	case Helpcode:
		return []dataFile{{name: content["table"].(string), extension: "txt", maximum: MaxHelpcodeBytes}}
	case Wordbook:
		return []dataFile{{name: content["file"].(string), extension: "tsv", maximum: MaxWordbookBytes}}
	default:
		return nil
	}
}

func readPackageData(pack *Package) error {
	switch pack.Kind {
	case Script:
		return ErrNeedsNative
	case Helpcode:
		name := pack.Summary["table"].(string)
		entries, err := ParseHelpcodeTable(name, pack.Files[name])
		if err != nil {
			return invalid(err.Error())
		}
		pack.Summary["entries"] = len(entries)
		preview := make([]HelpcodeEntry, min(8, len(entries)))
		copy(preview, entries)
		pack.Summary["preview"] = preview
	case Wordbook:
		name := pack.Summary["file"].(string)
		entries, err := parseWordbookEntries(name, pack.Files[name])
		if err != nil {
			return err
		}
		pack.WordbookEntries = entries
		pack.Summary["word_count"] = len(entries)
		first := make([]string, 0, min(5, len(entries)))
		for _, entry := range entries[:min(5, len(entries))] {
			first = append(first, strings.Clone(entry.Word))
		}
		pack.Summary["first_words"] = first
	}
	return nil
}
