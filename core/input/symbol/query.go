// SPDX-License-Identifier: GPL-3.0-only

// Package symbol 提供符号模式的固定表查询。
package symbol

import (
	_ "embed"
	"strconv"
	"strings"
)

const (
	ResultLimit = 200
	SourceEmoji = uint32(6)
)

//go:embed symbol_groups.tsv
var groupTable string

//go:embed latex_symbols.tsv
var latexTable string

//go:embed symbol_candidates.tsv
var nameTable string

type Result struct {
	Text   string `json:"text"`
	Weight int    `json:"weight"`
	Source uint32 `json:"source"`
}

type group struct{ code, symbols string }

type entry struct {
	name, pinyin, symbols string
	latin                 bool
}

var groups = parseGroups(groupTable)
var latex = parseLatex(latexTable)
var names = parseNames(nameTable)

func parseGroups(text string) []group {
	result := make([]group, 0)
	for _, line := range strings.Split(text, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) == 3 {
			result = append(result, group{code: fields[0], symbols: fields[2]})
		}
	}
	return result
}

func parseLatex(text string) map[string][]string {
	result := make(map[string][]string)
	for _, line := range strings.Split(text, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.SplitN(line, "\t", 2)
		if len(fields) != 2 || !strings.HasPrefix(fields[1], "U+") {
			continue
		}
		point, err := strconv.ParseInt(fields[1][2:], 16, 32)
		if err != nil {
			continue
		}
		code := ""
		for _, char := range fields[0] {
			if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') {
				code += string(char | 32)
			}
		}
		if len(code) < 2 {
			continue
		}
		result[code] = append(result[code], string(rune(point)))
	}
	return result
}

func parseNames(text string) []entry {
	result := make([]entry, 0)
	for _, line := range strings.Split(text, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.SplitN(line, "\t", 3)
		if len(fields) != 3 {
			continue
		}
		result = append(result, entry{name: fields[0], pinyin: fields[1], symbols: fields[2], latin: fields[1] == "-"})
	}
	return result
}

// Query 查询符号模式的整串或分组前缀。
func Query(code string) []Result {
	code = strings.ToLower(code)
	if code == "" || !asciiLetters(code) {
		return nil
	}
	rows := make([]string, 0)
	push := func(value string) {
		if len(rows) >= ResultLimit {
			return
		}
		for _, known := range rows {
			if known == value {
				return
			}
		}
		rows = append(rows, value)
	}
	for _, known := range names {
		if known.latin && known.name == code {
			for _, value := range strings.Split(known.symbols, " ") {
				push(value)
			}
		}
	}
	for _, value := range latex[code] {
		push(value)
	}
	exact := false
	for _, known := range groups {
		if known.code == code {
			exact = true
			break
		}
	}
	for _, known := range groups {
		if (exact && known.code == code) || (!exact && strings.HasPrefix(known.code, code)) {
			for _, value := range strings.Split(known.symbols, " ") {
				push(value)
			}
		}
	}
	for _, known := range names {
		if known.latin || known.name != code {
			continue
		}
		for _, value := range strings.Split(known.symbols, " ") {
			push(value)
		}
	}
	result := make([]Result, len(rows))
	for index, value := range rows {
		result[index] = Result{Text: value, Source: SourceEmoji}
	}
	return result
}

func asciiLetters(value string) bool {
	for _, char := range value {
		if char < 'a' || char > 'z' {
			return false
		}
	}
	return true
}
