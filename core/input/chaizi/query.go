// SPDX-License-Identifier: GPL-3.0-only

// Package chaizi 提供固定拆字表的全拼查询。
package chaizi

import (
	_ "embed"
	"sort"
	"strings"
)

const (
	ResultLimit     = 36
	SourceGenerated = uint32(8)
)

// 表来源于 kfcd/chaizi、Unihan 和 OpenCC，许可证和改动说明见 resources/licenses/kfcd-chaizi-CC-BY-3.0.txt。
//
//go:embed chaizi.tsv
var keyTable string

//go:embed chaizi_chars.tsv
var charTable string

type Result struct {
	Text   string `json:"text"`
	Pinyin string `json:"pinyin"`
	Weight int    `json:"weight"`
	Source uint32 `json:"source"`
}

type charInfo struct {
	rank        int
	traditional string
}

type hit struct {
	missing     int
	rank        int
	character   string
	traditional string
	key         string
}

var chars = loadChars()

func loadChars() map[string]charInfo {
	result := make(map[string]charInfo)
	for _, line := range strings.Split(strings.TrimSpace(charTable), "\n") {
		fields := strings.SplitN(line, "\t", 4)
		if len(fields) < 3 {
			continue
		}
		rank := 0
		for _, value := range fields[1] {
			rank = rank*10 + int(value-'0')
		}
		traditional := ""
		if len(fields) == 4 {
			traditional = fields[3]
		}
		result[fields[0]] = charInfo{rank: rank, traditional: traditional}
	}
	return result
}

// Query 查询全拼拆字码。traditionalOutput 为真时按繁体字形去重。
func Query(code string, traditionalOutput bool) []Result {
	if code == "" || !validCode(code) {
		return nil
	}
	queryLetters, separators := splitQuery(code)
	if queryLetters == "" {
		return nil
	}
	hits := make([]hit, 0)
	for _, line := range strings.Split(strings.TrimSpace(keyTable), "\n") {
		fields := strings.SplitN(line, "\t", 2)
		if len(fields) != 2 {
			continue
		}
		key, characters := fields[0], fields[1]
		letters, ends := keyLettersAndEnds(key)
		relation := comparePrefix(letters, queryLetters)
		if relation < 0 {
			continue
		}
		if relation > 0 {
			continue
		}
		validSeparators := true
		for _, separator := range separators {
			if !containsInt(ends, separator) {
				validSeparators = false
				break
			}
		}
		if !validSeparators {
			continue
		}
		missing := 0
		if len(letters) != len(queryLetters) {
			complete := 0
			for _, end := range ends {
				if end <= len(queryLetters) {
					complete++
				}
			}
			if len(ends) < 2 || complete < 2 {
				continue
			}
			missing = len(ends) - complete
		}
		for _, character := range characters {
			text := string(character)
			info, ok := chars[text]
			if !ok {
				continue
			}
			hits = append(hits, hit{missing: missing, rank: info.rank, character: text, traditional: info.traditional, key: key})
		}
	}
	sort.SliceStable(hits, func(left, right int) bool {
		if hits[left].missing != hits[right].missing {
			return hits[left].missing < hits[right].missing
		}
		return hits[left].rank < hits[right].rank
	})
	rows := make([]hit, 0, ResultLimit)
	for _, current := range hits {
		if len(rows) == ResultLimit {
			break
		}
		shown := current.character
		if traditionalOutput && current.traditional != "" {
			shown = current.traditional
		}
		duplicate := false
		for _, previous := range rows {
			previousShown := previous.character
			if traditionalOutput && previous.traditional != "" {
				previousShown = previous.traditional
			}
			if previous.character == current.character || traditionalOutput && previousShown == shown {
				duplicate = true
				break
			}
		}
		if !duplicate {
			rows = append(rows, current)
		}
	}
	result := make([]Result, len(rows))
	for index, row := range rows {
		result[index] = Result{Text: row.character, Pinyin: row.key, Weight: len(rows) - index, Source: SourceGenerated}
	}
	return result
}

func validCode(code string) bool {
	for _, value := range code {
		if value != '\'' && (value < 'a' || value > 'z') {
			return false
		}
	}
	return true
}

func splitQuery(code string) (string, []int) {
	var letters strings.Builder
	separators := make([]int, 0, strings.Count(code, "'"))
	for _, value := range code {
		if value == '\'' {
			if letters.Len() > 0 {
				separators = append(separators, letters.Len())
			}
			continue
		}
		letters.WriteRune(value)
	}
	return letters.String(), separators
}

func keyLettersAndEnds(key string) (string, []int) {
	var letters strings.Builder
	ends := make([]int, 0, strings.Count(key, "'")+1)
	for _, value := range strings.Split(key, "'") {
		letters.WriteString(value)
		ends = append(ends, letters.Len())
	}
	return letters.String(), ends
}

// comparePrefix 返回 -1 表示键短于查询串，0 表示键以查询串开头，1 表示首个不同字母排序在后面。
func comparePrefix(key, query string) int {
	if len(key) < len(query) {
		return -1
	}
	if strings.HasPrefix(key, query) {
		return 0
	}
	if key > query {
		return 1
	}
	return -1
}

func containsInt(values []int, wanted int) bool {
	return sort.SearchInts(values, wanted) < len(values) && values[sort.SearchInts(values, wanted)] == wanted
}
