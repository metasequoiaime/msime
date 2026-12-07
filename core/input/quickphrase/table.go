// SPDX-License-Identifier: GPL-3.0-only

package quickphrase

import "strings"

const (
	ResultLimit              = 100
	TableLimit               = 8192
	KeyLimit                 = 32
	TextLimit                = 199
	SourceQuickPhrase uint32 = 5
)

// Entry 是宿主提供的快捷短语表行。
type Entry struct {
	Key  string `json:"key"`
	Text string `json:"text"`
}

// Candidate 是数据库或宿主表合并前已有的一行候选。
type Candidate struct {
	Key    string `json:"key"`
	Text   string `json:"text"`
	Weight int64  `json:"weight"`
	Source uint32 `json:"source"`
}

// UsableTable 过滤并按编码稳定排序宿主表，最多保留前 8192 个启用顺序的有效行。
func UsableTable(entries []Entry) []Entry {
	usable := make([]Entry, 0, min(len(entries), TableLimit))
	for _, entry := range entries {
		if len(usable) == TableLimit {
			break
		}
		if usableEntry(entry) {
			usable = append(usable, entry)
		}
	}
	for index := 1; index < len(usable); index++ {
		current := usable[index]
		position := index
		for position > 0 && usable[position-1].Key > current.Key {
			usable[position] = usable[position-1]
			position--
		}
		usable[position] = current
	}
	return usable
}

func usableEntry(entry Entry) bool {
	return len(entry.Key) >= 1 && len(entry.Key) <= KeyLimit && asciiLower(entry.Key) && strings.TrimSpace(entry.Text) != "" && utf16Length(entry.Text) <= TextLimit && !strings.ContainsAny(entry.Text, "\x00\x01\x02\x03\x04\x05\x06\x07\x08\x09\x0a\x0b\x0c\x0d\x0e\x0f\x10\x11\x12\x13\x14\x15\x16\x17\x18\x19\x1a\x1b\x1c\x1d\x1e\x1f\x7f")
}

// Merge 将编码以 prefix 开头的宿主短语接到已有候选后，重复文本跳过。
func Merge(prefix string, existing []Candidate, table []Entry) []Candidate {
	if prefix == "" || !asciiLower(prefix) || len(existing) >= ResultLimit || len(table) == 0 {
		return existing
	}
	result := append([]Candidate(nil), existing...)
	for _, entry := range table {
		if !strings.HasPrefix(entry.Key, prefix) {
			continue
		}
		duplicate := false
		for _, candidate := range result {
			if candidate.Text == entry.Text {
				duplicate = true
				break
			}
		}
		if duplicate {
			continue
		}
		result = append(result, Candidate{Key: entry.Key, Text: entry.Text, Source: SourceQuickPhrase})
		if len(result) == ResultLimit {
			break
		}
	}
	return result
}

func asciiLower(value string) bool {
	for _, char := range value {
		if char < 'a' || char > 'z' {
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

func min(left, right int) int {
	if left < right {
		return left
	}
	return right
}
