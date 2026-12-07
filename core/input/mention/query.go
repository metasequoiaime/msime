// SPDX-License-Identifier: GPL-3.0-only

// Package mention 提供 @ 模式的本机名单查询。
package mention

import "strings"

const (
	ResultLimit     = 18
	SourceGenerated = uint32(8)
	KeyLimit        = 64
	TextLimit       = 199
)

type Entry struct {
	Text string `json:"text"`
	Key  string `json:"key"`
}

type Result struct {
	Text       string
	Code       string
	Source     uint32
	Annotation string
}

// UsableTable 按引擎规则过滤名单，保留首次出现的文本。
func UsableTable(entries []Entry) []Entry {
	result := make([]Entry, 0, len(entries))
	for _, entry := range entries {
		if len(result) == 1000 || !usable(entry) {
			continue
		}
		duplicate := false
		for _, previous := range result {
			if previous.Text == entry.Text {
				duplicate = true
				break
			}
		}
		if !duplicate {
			result = append(result, entry)
		}
	}
	return result
}

// Query 按完整拼音或首字母匹配名单。地点目录由宿主另行保留时返回空结果，调用方应继续委托底层会话。
func Query(code string, entries []Entry) []Result {
	return QueryWithPlaces(code, entries, false)
}

// QueryWithPlaces 按名单优先、内置地名随后生成 @ 模式候选。
func QueryWithPlaces(code string, entries []Entry, withPlaces bool) []Result {
	exact := make([]Entry, 0, ResultLimit)
	prefix := make([]Entry, 0, ResultLimit)
	for _, entry := range entries {
		if match(entry, code, true) && len(exact) < ResultLimit {
			exact = append(exact, entry)
		} else if len(prefix) < ResultLimit && match(entry, code, false) {
			prefix = append(prefix, entry)
		}
	}
	rows := append(exact, prefix...)
	if len(rows) > ResultLimit {
		rows = rows[:ResultLimit]
	}
	result := make([]Result, len(rows))
	for index, entry := range rows {
		result[index] = Result{Text: entry.Text, Code: entry.Key, Source: SourceGenerated}
	}
	if withPlaces && code != "" && len(result) < ResultLimit {
		existing := make(map[string]struct{}, len(result))
		for _, entry := range result {
			existing[entry.Text] = struct{}{}
		}
		result = append(result, loadPlaces().query(code, existing, ResultLimit-len(result))...)
	}
	return result
}

func usable(entry Entry) bool {
	if strings.TrimSpace(entry.Text) == "" || utf16Length(entry.Text) > TextLimit || len(entry.Key) > KeyLimit {
		return false
	}
	if entry.Key == "" {
		return true
	}
	for _, syllable := range strings.Split(entry.Key, "'") {
		if syllable == "" || !asciiLower(syllable) {
			return false
		}
	}
	return true
}

func match(entry Entry, code string, exact bool) bool {
	if entry.Key == "" {
		return matchBytes(strings.ToLower(entry.Text), code, exact)
	}
	letters := strings.ReplaceAll(entry.Key, "'", "")
	initials := make([]byte, 0, strings.Count(entry.Key, "'")+1)
	for _, syllable := range strings.Split(entry.Key, "'") {
		initials = append(initials, syllable[0])
	}
	return matchBytes(letters, code, exact) || matchBytes(string(initials), code, exact)
}

func matchBytes(value, code string, exact bool) bool {
	if exact {
		return value == code
	}
	return code == "" || strings.HasPrefix(value, code)
}

func asciiLower(value string) bool {
	for index := 0; index < len(value); index++ {
		if value[index] < 'a' || value[index] > 'z' {
			return false
		}
	}
	return true
}

func utf16Length(value string) int {
	count := 0
	for _, char := range value {
		if char > 0xffff {
			count += 2
		} else {
			count++
		}
	}
	return count
}
