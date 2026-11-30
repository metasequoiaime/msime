package query

import (
	"strconv"
	"strings"
)

type Paths struct {
	Resources, UserData, Cache, Dictionaries  string
	EnabledSchemes                            []string
	Japanese, Cantonese, Zhuyin, Stroke, Wubi string
}

// Engine 打开一个请求拥有的共享读取租约。Go 业务不接触 Engine 数据库。
type Engine interface{ OpenDictionaryReader(Paths) (Reader, error) }

type Reader interface {
	Read(ReadRequest) (RawPage, error)
	Close() error
}

type ReadRequest struct {
	Operation      string
	Kind           string
	Query          string
	Offset, Limit  uint64
	IncludeLearned bool
}

type RawEntry struct {
	Kind, Key, Value string
	Weight           int64
	// 导出原语不提供来源；此字段只在其他读取类型中使用。
	UserInserted bool
}

type RawPage struct {
	Entries            []RawEntry
	HasMore, Available bool
}

// Entry 的字段顺序保持 Host API Value 的键序，完整信封可逐字节对照。
type Entry struct {
	Key    string `json:"key"`
	Kind   string `json:"kind"`
	Source string `json:"source"`
	Value  string `json:"value"`
	Weight int64  `json:"weight"`
}

type Page struct {
	Entries []Entry `json:"entries"`
	HasMore bool    `json:"has_more"`
}

type BrowsePage struct {
	Available bool    `json:"available"`
	Entries   []Entry `json:"entries"`
	HasMore   bool    `json:"has_more"`
}

type ExportPage struct {
	HasMore bool   `json:"has_more"`
	Text    string `json:"text"`
}

type ListAction struct {
	Kind, Query   string
	Offset, Limit uint64
	UserOnly      bool
}

func PersonalKind(kind string) bool {
	switch kind {
	case "pinyin", "wubi", "quick_phrase", "english", "wubi98", "cantonese", "wubixsj":
		return true
	}
	return false
}

func ResourceKind(kind string) bool {
	switch kind {
	case "japanese", "cantonese", "zhuyin", "stroke", "korean_hanja":
		return true
	}
	return false
}

func convert(raw RawPage, personal bool) (Page, error) {
	page := Page{Entries: make([]Entry, 0, len(raw.Entries)), HasMore: raw.HasMore}
	for _, row := range raw.Entries {
		entry, err := convertEntry(row, personal)
		if err != nil {
			return Page{}, err
		}
		page.Entries = append(page.Entries, entry)
	}
	return page, nil
}

func convertEntry(row RawEntry, personal bool) (Entry, error) {
	if !PersonalKind(row.Kind) {
		return Entry{}, ErrKind
	}
	source := "bundled"
	if personal || row.UserInserted {
		source = "user"
	}
	return Entry{Key: row.Key, Kind: row.Kind, Source: source, Value: row.Value, Weight: row.Weight}, nil
}

func List(engine Engine, paths Paths, action ListAction) (Page, error) {
	reader, err := engine.OpenDictionaryReader(paths)
	if err != nil {
		return Page{}, err
	}
	defer reader.Close()
	if action.Limit == 0 || action.Limit > 1000 || len(action.Query) > 256 {
		return Page{}, ErrPage
	}
	request := ReadRequest{Operation: "personal", Kind: action.Kind, Offset: action.Offset, Limit: action.Limit}
	if action.Kind != "" && !action.UserOnly && action.Kind != "cantonese" && (action.Kind == "quick_phrase" || namesCode(action.Kind, action.Query)) {
		request.Operation, request.Query = "table", strings.TrimSpace(action.Query)
		page, err := reader.Read(request)
		if err != nil {
			return Page{}, err
		}
		return convert(page, false)
	}
	if action.Query == "" {
		page, err := reader.Read(request)
		if err != nil {
			return Page{}, err
		}
		return convert(page, true)
	}
	// 原口径先扫整库再筛选；达到预算且还有数据时保留“可能有更多”。
	const chunk, budget = 500, 20_000
	page := Page{Entries: make([]Entry, 0, int(action.Limit))}
	var scanned, skipped uint64
	for {
		raw, err := reader.Read(ReadRequest{Operation: "personal", Offset: scanned, Limit: chunk})
		if err != nil {
			return Page{}, err
		}
		for _, row := range raw.Entries {
			entry, err := convertEntry(row, true)
			if err != nil {
				return Page{}, err
			}
			if !matches(entry, action.Kind, action.Query) {
				continue
			}
			if uint64(len(page.Entries)) >= action.Limit {
				page.HasMore = true
				break
			}
			if skipped < action.Offset {
				skipped++
				continue
			}
			page.Entries = append(page.Entries, entry)
		}
		scanned += uint64(len(raw.Entries))
		if page.HasMore || len(raw.Entries) == 0 || !raw.HasMore {
			break
		}
		if scanned >= budget {
			page.HasMore = true
			break
		}
	}
	return page, nil
}

func Browse(engine Engine, paths Paths, kind, prefix string, offset, limit uint64) (BrowsePage, error) {
	if err := ValidateBrowse(prefix, offset, limit); err != nil {
		return BrowsePage{}, err
	}
	reader, err := engine.OpenDictionaryReader(paths)
	if err != nil {
		return BrowsePage{}, err
	}
	defer reader.Close()
	operation := "table"
	if ResourceKind(kind) {
		operation = "resource"
	}
	raw, err := reader.Read(ReadRequest{Operation: operation, Kind: kind, Query: strings.TrimSpace(prefix), Offset: offset, Limit: limit})
	if err != nil {
		return BrowsePage{}, err
	}
	if operation == "table" {
		page, err := convert(raw, false)
		return BrowsePage{Available: true, Entries: page.Entries, HasMore: page.HasMore}, err
	}
	entries := make([]Entry, 0, len(raw.Entries))
	for _, row := range raw.Entries {
		entries = append(entries, Entry{Key: row.Key, Kind: kind, Source: "bundled", Value: row.Value, Weight: row.Weight})
	}
	return BrowsePage{Available: raw.Available, Entries: entries, HasMore: raw.HasMore}, nil
}

func Export(engine Engine, paths Paths, kind, format string, offset, limit uint64) (ExportPage, error) {
	if err := ValidateExport(format, offset, limit); err != nil {
		return ExportPage{}, err
	}
	reader, err := engine.OpenDictionaryReader(paths)
	if err != nil {
		return ExportPage{}, err
	}
	defer reader.Close()
	raw, err := reader.Read(ReadRequest{Operation: "export", Kind: kind, Offset: offset, Limit: limit})
	if err != nil {
		return ExportPage{}, err
	}
	var output strings.Builder
	for _, entry := range raw.Entries {
		first, second := entry.Value, entry.Key
		if format == "windows" {
			first, second = second, first
		}
		output.WriteString(first)
		output.WriteByte('\t')
		output.WriteString(second)
		output.WriteByte('\t')
		output.WriteString(strconv.FormatInt(entry.Weight, 10))
		output.WriteByte('\n')
	}
	return ExportPage{HasMore: raw.HasMore, Text: output.String()}, nil
}

// ValidateBrowse 在申请租约前检查浏览页，不复制一份宿主规则。
func ValidateBrowse(prefix string, offset, limit uint64) error {
	if limit == 0 || limit > 1000 || offset > 1_000_000 || len(prefix) > 256 {
		return ErrPage
	}
	return nil
}

// ValidateExport 在申请租约前检查格式与分页，错误保持原 Host API 文本。
func ValidateExport(format string, offset, limit uint64) error {
	if (format != "standard" && format != "windows") || offset > 1_000_000 || limit == 0 || limit > 1000 {
		return ErrExport
	}
	return nil
}

func namesCode(kind, prefix string) bool {
	for i := 0; i < len(prefix); i++ {
		b := prefix[i]
		// u8::is_ascii_whitespace 不包含垂直制表符。
		if b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f' || kind == "pinyin" && b == '\'' {
			continue
		}
		return true
	}
	return false
}

func matches(entry Entry, kind, prefix string) bool {
	if kind != "" && kind != entry.Kind {
		return false
	}
	for i := 0; i < len(prefix); i++ {
		if prefix[i] >= 128 {
			word := strings.TrimSpace(prefix)
			return word != "" && strings.Contains(entry.Value, word)
		}
	}
	if prefix == "" {
		return true
	}
	key := entry.Key
	if entry.Kind == "pinyin" || entry.Kind == "cantonese" {
		position := 0
		for i := 0; i < len(prefix); i++ {
			wanted := prefix[i]
			if wanted == '\'' || wanted == ' ' {
				continue
			}
			for position < len(key) && (key[position] == '\'' || key[position] == ' ') {
				position++
			}
			if position == len(key) || asciiLower(key[position]) != asciiLower(wanted) {
				return false
			}
			position++
		}
		return true
	}
	key = strings.TrimSpace(key)
	if len(key) < len(prefix) {
		return false
	}
	for i := 0; i < len(prefix); i++ {
		if asciiLower(key[i]) != asciiLower(prefix[i]) {
			return false
		}
	}
	return true
}

func asciiLower(b byte) byte {
	if b >= 'A' && b <= 'Z' {
		return b + 'a' - 'A'
	}
	return b
}
