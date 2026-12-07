// SPDX-License-Identifier: GPL-3.0-only

package command

import (
	"msime/core/input/datetime"
)

const (
	ResultLimit     = 18
	SourceGenerated = uint32(8)
)

type Result struct {
	Text   string
	Code   string
	Source uint32
}

// Query 返回 Go 能独立生成的 `/` 内置日期时间和翻译候选。用户命令表和插件候选由底层会话继续维护。
func Query(code string, now datetime.LocalDateTime, table []CommandTableEntry) []Result {
	if code == "" {
		return nil
	}
	if trigger, text, ok := TranslationSource(code, table); ok {
		return []Result{{Text: text, Code: trigger, Source: SourceGenerated}}
	}
	if tablePrefix(code, table) {
		return nil
	}
	for _, aliases := range builtinGroups {
		if contains(aliases, code) {
			return datetimeResults(code, now, datetime.ResultLimit)
		}
	}
	for _, aliases := range builtinGroups {
		for _, alias := range aliases {
			if len(alias) > len(code) && len(code) > 0 && alias[:len(code)] == code {
				return datetimeResults(alias, now, 1)
			}
		}
	}
	return nil
}

var builtinGroups = [][]string{
	{"rq", "riqi", "date"},
	{"sj", "shijian", "time"},
	{"xq", "xingqi", "week"},
	{"nl", "nongli", "yinli"},
	{"jidu"},
	{"tianshu"},
	{"daojishi"},
	{"zhou"},
	{"shengxiao", "shu"},
}

func datetimeResults(code string, now datetime.LocalDateTime, limit int) []Result {
	rows, ok := datetime.Query(code, now, limit)
	if !ok {
		return nil
	}
	results := make([]Result, len(rows))
	for index, row := range rows {
		results[index] = Result{Text: row.Text, Code: code, Source: SourceGenerated}
	}
	return results
}

func tablePrefix(code string, table []CommandTableEntry) bool {
	for _, entry := range table {
		if len(entry.Trigger) >= len(code) && entry.Trigger[:len(code)] == code {
			return true
		}
	}
	return false
}

func contains(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}
