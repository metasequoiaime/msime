// SPDX-License-Identifier: GPL-3.0-only

// Package command 提供 `/` 指令模式的无状态规则。
package command

import "strings"

const ExtendedArgumentSymbols = ".+-*/%()=,"

var BuiltinTriggers = []string{"rq", "riqi", "date", "sj", "shijian", "time", "xq", "xingqi", "week", "nl", "nongli", "yinli", "jidu", "tianshu", "daojishi", "zhou", "shengxiao", "shu", "translate", "fanyi", "fy"}

var BuiltinTitles = []string{"日期", "时间", "星期", "农历", "季度", "天数", "倒计时", "周", "生肖", "翻译"}

type CommandTableEntry struct {
	Trigger  string `json:"trigger"`
	Title    string `json:"title"`
	Template string `json:"template"`
}

type PluginCommand struct {
	Trigger  string `json:"trigger"`
	Title    string `json:"title"`
	Extended bool   `json:"extended"`
}

// TranslationSource 返回完整翻译触发词和英文正文。指令表前缀优先于翻译触发词。
func TranslationSource(code string, table []CommandTableEntry) (trigger, text string, ok bool) {
	for _, entry := range table {
		if strings.HasPrefix(entry.Trigger, code) {
			return "", "", false
		}
	}
	triggers := []string{"translate", "fanyi", "fy"}
	for _, candidate := range triggers {
		if !strings.HasPrefix(code, candidate) {
			continue
		}
		rest := code[len(candidate):]
		if !validLowerOrApostrophe(rest) {
			return "", "", false
		}
		text = joinWords(rest)
		if text == "" {
			return "", "", false
		}
		return candidate, text, true
	}
	return "", "", false
}

// TakesWordSeparator 判断翻译模式中撇号是否仍是单词分隔符。
func TakesWordSeparator(code string) bool {
	for _, trigger := range []string{"translate", "fanyi", "fy"} {
		if len(code) > len(trigger) && strings.HasPrefix(code, trigger) && code[len(code)-1] >= 'a' && code[len(code)-1] <= 'z' {
			return true
		}
	}
	return false
}

// ValidPluginArgument 判断插件触发词后的参数。
func ValidPluginArgument(argument string, extended bool) bool {
	for index := 0; index < len(argument); index++ {
		value := argument[index]
		if value >= 'a' && value <= 'z' {
			continue
		}
		if !extended || !ExtendedArgumentSymbol(value) {
			return false
		}
	}
	return true
}

func ExtendedArgumentSymbol(value byte) bool {
	return value >= '0' && value <= '9' || strings.ContainsRune(ExtendedArgumentSymbols, rune(value))
}

// ExtendedTriggerTyped 判断是否已经输入某条 extended 插件指令的触发词。
func ExtendedTriggerTyped(code string, plugins []PluginCommand) bool {
	for _, plugin := range plugins {
		if plugin.Extended && strings.HasPrefix(code, plugin.Trigger) {
			return true
		}
	}
	return false
}

// UsablePluginCommands 按引擎规则过滤插件指令，保留原顺序。
func UsablePluginCommands(table []CommandTableEntry, plugins []PluginCommand) []PluginCommand {
	usable := make([]PluginCommand, 0, len(plugins))
	for _, plugin := range plugins {
		if !validPluginTrigger(plugin.Trigger) || !validPluginTitle(plugin.Title) || overlapsBuiltin(plugin.Trigger) || overlapsTable(plugin.Trigger, table) || overlapsPlugin(plugin.Trigger, usable) {
			continue
		}
		usable = append(usable, plugin)
	}
	return usable
}

// PluginCommandSource 返回插件触发词和参数。
func PluginCommandSource(code string, plugins []PluginCommand) (trigger, argument string, ok bool) {
	for _, plugin := range plugins {
		if strings.HasPrefix(code, plugin.Trigger) {
			argument = code[len(plugin.Trigger):]
			if ValidPluginArgument(argument, plugin.Extended) {
				return plugin.Trigger, argument, true
			}
			return "", "", false
		}
	}
	return "", "", false
}

func joinWords(rest string) string {
	var builder strings.Builder
	separator := false
	for index := 0; index < len(rest); index++ {
		if rest[index] == '\'' {
			separator = builder.Len() != 0
			continue
		}
		if separator {
			builder.WriteByte(' ')
			separator = false
		}
		builder.WriteByte(rest[index])
	}
	return builder.String()
}

func validLowerOrApostrophe(value string) bool {
	for index := 0; index < len(value); index++ {
		if (value[index] < 'a' || value[index] > 'z') && value[index] != '\'' {
			return false
		}
	}
	return true
}

func validPluginTrigger(value string) bool {
	if len(value) < 2 || len(value) > 16 {
		return false
	}
	for index := 0; index < len(value); index++ {
		if value[index] < 'a' || value[index] > 'z' {
			return false
		}
	}
	return true
}

func validPluginTitle(value string) bool {
	return len([]rune(value)) >= 1 && len([]rune(value)) <= 8 && strings.TrimSpace(value) == value && !strings.ContainsAny(value, "\x00\x01\x02\x03\x04\x05\x06\x07\x08\x09\x0a\x0b\x0c\x0d\x0e\x0f\x10\x11\x12\x13\x14\x15\x16\x17\x18\x19\x1a\x1b\x1c\x1d\x1e\x1f\x7f")
}

func overlapsBuiltin(trigger string) bool {
	for _, builtin := range BuiltinTriggers {
		if overlap(trigger, builtin) {
			return true
		}
	}
	return false
}

func overlapsTable(trigger string, table []CommandTableEntry) bool {
	for _, entry := range table {
		if overlap(trigger, entry.Trigger) {
			return true
		}
	}
	return false
}

func overlapsPlugin(trigger string, plugins []PluginCommand) bool {
	for _, plugin := range plugins {
		if overlap(trigger, plugin.Trigger) {
			return true
		}
	}
	return false
}

func overlap(left, right string) bool {
	return strings.HasPrefix(left, right) || strings.HasPrefix(right, left)
}
