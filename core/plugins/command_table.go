package plugins

import (
	"fmt"
	"strings"
	"time"

	"msime/core/base/text"
)

const maxCommandRows = 256

type CommandRow struct {
	Trigger  string `json:"trigger"`
	Title    string `json:"title"`
	Template string `json:"template"`
}

func parseCommandTable(table map[string]any) (map[string]any, error) {
	var items []any
	switch raw := table["commands"].(type) {
	case []any:
		items = raw
	case []map[string]any:
		items = make([]any, len(raw))
		for i, row := range raw {
			items[i] = row
		}
	default:
		return nil, invalid("指令表缺少 commands")
	}
	if len(items) == 0 || len(items) > maxCommandRows {
		return nil, invalid("指令表的指令条数不在允许范围内")
	}
	commands := make([]CommandRow, 0, len(items))
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		row, ok := item.(map[string]any)
		if !ok {
			return nil, invalid("每条指令都必须是一个表")
		}
		if err := onlyKeys(row, []string{"trigger", "title", "template"}, "a command"); err != nil {
			return nil, err
		}
		fields := [3]string{}
		for i, key := range []string{"trigger", "title", "template"} {
			value, ok := row[key].(string)
			if !ok {
				return nil, invalid("每条指令都需要 " + key)
			}
			fields[i] = value
		}
		command := CommandRow{Trigger: fields[0], Title: fields[1], Template: fields[2]}
		if err := validateCommand(command); err != nil {
			return nil, err
		}
		if seen[command.Trigger] {
			return nil, invalid(fmt.Sprintf("指令 %s 重复了", command.Trigger))
		}
		seen[command.Trigger] = true
		commands = append(commands, command)
	}
	return map[string]any{"commands": commands}, nil
}

func validateCommand(command CommandRow) error {
	trigger := command.Trigger
	if len(trigger) == 0 || len(trigger) > 32 || !text.IsASCIILowercase(trigger) {
		return invalid(fmt.Sprintf("指令 %s 必须是 1 到 32 个小写字母", trigger))
	}
	if strings.TrimSpace(command.Title) == "" || !text.IsBoundedText(command.Title, 48) {
		return invalid(fmt.Sprintf("指令 %s 的标题为空或太长", trigger))
	}
	if strings.TrimSpace(command.Template) == "" || !text.IsBoundedUTF16(command.Template, 199) {
		return invalid(fmt.Sprintf("指令 %s 的模板为空或太长", trigger))
	}
	if text.HasDisallowedControlWithAllowed(command.Template, nil) {
		return invalid(fmt.Sprintf("指令 %s 的模板含有换行、制表符等控制字符", trigger))
	}
	expanded, ok := longestCommandExpansion(command.Template)
	if !ok {
		return invalid(fmt.Sprintf("指令 %s 的模板有不认识的占位符", trigger))
	}
	if text.HasDisallowedControlWithAllowed(expanded, nil) {
		return invalid(fmt.Sprintf("指令 %s 的模板含有换行、制表符等控制字符", trigger))
	}
	if !text.IsBoundedUTF16(expanded, 199) {
		return invalid(fmt.Sprintf("指令 %s 的模板展开后太长", trigger))
	}
	return nil
}

// 与 Rust 校验器相同，选九月英文长名和十二月无补齐数字月份中较宽的一次。
func longestCommandExpansion(template string) (string, bool) {
	september, ok := expandCommandAt(template, time.Date(2026, time.September, 30, 23, 59, 59, 0, time.UTC))
	if !ok {
		return "", false
	}
	december, ok := expandCommandAt(template, time.Date(2026, time.December, 30, 23, 59, 59, 0, time.UTC))
	if !ok {
		return "", false
	}
	units := func(value string) int {
		total := 0
		for _, r := range value {
			total++
			if r > 0xffff {
				total++
			}
		}
		return total
	}
	if units(december) > units(september) {
		return december, true
	}
	return september, true
}

func expandCommandAt(template string, instant time.Time) (string, bool) {
	var output strings.Builder
	for {
		open := strings.IndexAny(template, "{}")
		if open < 0 {
			output.WriteString(template)
			return output.String(), true
		}
		if template[open] == '}' {
			return "", false
		}
		output.WriteString(template[:open])
		after := template[open+1:]
		close := strings.IndexAny(after, "{}")
		if close < 0 || after[close] == '{' {
			return "", false
		}
		placeholder := after[:close]
		template = after[close+1:]
		if placeholder == "weekday" {
			output.WriteString("星期三")
			continue
		}
		kind, format, _ := strings.Cut(placeholder, ":")
		if kind != "date" && kind != "time" {
			return "", false
		}
		if format == "" {
			format = "%Y-%m-%d"
			if kind == "time" {
				format = "%H:%M"
			}
		}
		value, ok := formatCommandDateTime(format, instant)
		if !ok {
			return "", false
		}
		output.WriteString(value)
	}
}
