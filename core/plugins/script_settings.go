package plugins

import (
	"fmt"
	"math"
	"strconv"
	"unicode/utf8"

	"msime/core/base/text"
)

type ScriptSetting map[string]any
type ScriptSettingOption struct {
	Value string `json:"value"`
	Title string `json:"title"`
}

func parseScriptSettings(script map[string]any) ([]ScriptSetting, error) {
	raw, exists := script["settings"]
	if !exists {
		return nil, nil
	}
	count, ok := scriptArrayCount(raw)
	if !ok {
		return nil, invalid("script.settings 必须是表的数组（[[script.settings]]）")
	}
	if count < 1 || count > 16 {
		return nil, invalid("script.settings 要有 1 到 16 项")
	}
	settings := make([]ScriptSetting, 0, count)
	seen := map[string]bool{}
	for i := 0; i < count; i++ {
		row, ok := scriptArrayRow(raw, i)
		if !ok {
			return nil, invalid("script.settings 里的每一项都必须是一个表")
		}
		key, ok := row["key"].(string)
		if !ok {
			return nil, invalid("script.settings 的每一项都需要字符串 key")
		}
		if !scriptSettingKey(key) {
			return nil, invalid(fmt.Sprintf("设置项 %s 的 key 必须是 1 到 32 个小写字母、数字或下划线", key))
		}
		if seen[key] {
			return nil, invalid("设置项 " + key + " 重复了")
		}
		kind, ok := row["type"].(string)
		if !ok {
			return nil, invalid("设置项 " + key + " 需要字符串 type")
		}
		allowed := []string{"key", "title", "description", "type", "default"}
		switch kind {
		case "bool":
		case "choice":
			allowed = append(allowed, "options")
		case "number":
			allowed = append(allowed, "min", "max")
		case "text":
			allowed = append(allowed, "max_length")
		default:
			return nil, invalid("设置项 " + key + " 的 type 只能是 bool、choice、number 或 text")
		}
		if err := onlyKeys(row, allowed, "设置项 "+key); err != nil {
			return nil, err
		}
		title, ok := row["title"].(string)
		if !ok {
			return nil, invalid("设置项 " + key + " 需要字符串 title")
		}
		if !scriptSettingTitle(title) {
			return nil, invalid("设置项 " + key + " 的标题必须是 1 到 24 个字符，首尾不是空白，不含不可见的字符")
		}
		setting := ScriptSetting{"key": key, "title": title, "type": kind}
		if value, exists := row["description"]; exists {
			description, ok := value.(string)
			if !ok || utf8.RuneCountInString(description) > 120 || hasForbiddenScriptText(description) {
				return nil, invalid("设置项 " + key + " 的 description 必须是不超过 120 个字符的字符串，不含不可见的字符")
			}
			setting["description"] = description
		}
		value, exists := row["default"]
		if !exists {
			return nil, invalid("设置项 " + key + " 需要 default")
		}
		if err := parseScriptSettingKind(setting, row, value); err != nil {
			return nil, err
		}
		seen[key] = true
		settings = append(settings, setting)
	}
	return settings, nil
}

func parseScriptSettingKind(setting ScriptSetting, row map[string]any, value any) error {
	key, kind := setting["key"].(string), setting["type"].(string)
	switch kind {
	case "bool":
		if _, ok := value.(bool); !ok {
			return invalid("设置项 " + key + " 的 default 必须是 true 或 false")
		}
	case "choice":
		raw := row["options"]
		count, ok := scriptArrayCount(raw)
		if !ok {
			return invalid("设置项 " + key + " 需要 options 数组")
		}
		if count < 2 || count > 16 {
			return invalid("设置项 " + key + " 的 options 要有 2 到 16 个选项")
		}
		options := make([]ScriptSettingOption, 0, count)
		seen := map[string]bool{}
		for i := 0; i < count; i++ {
			option, ok := scriptArrayRow(raw, i)
			if !ok {
				return invalid("设置项 " + key + " 的每个选项都必须是一个表")
			}
			if err := onlyKeys(option, []string{"value", "title"}, "设置项 "+key+" 的选项"); err != nil {
				return err
			}
			name, nameOK := option["value"].(string)
			title, titleOK := option["title"].(string)
			if !nameOK || !titleOK {
				return invalid("设置项 " + key + " 的每个选项都需要字符串 value 和 title")
			}
			if !scriptSettingKey(name) {
				return invalid(fmt.Sprintf("设置项 %s 的选项 %s 必须是 1 到 32 个小写字母、数字或下划线", key, name))
			}
			if seen[name] {
				return invalid(fmt.Sprintf("设置项 %s 的选项 %s 重复了", key, name))
			}
			if !scriptSettingTitle(title) {
				return invalid(fmt.Sprintf("设置项 %s 的选项 %s 的标题必须是 1 到 24 个字符，首尾不是空白，不含不可见的字符", key, name))
			}
			seen[name] = true
			options = append(options, ScriptSettingOption{Value: name, Title: title})
		}
		chosen, ok := value.(string)
		if !ok || !seen[chosen] {
			return invalid("设置项 " + key + " 的 default 必须是其中一个选项的 value")
		}
		setting["options"] = options
	case "number":
		for _, name := range []string{"min", "max", "default"} {
			v := row[name]
			number, ok := v.(int64)
			if !ok || number < math.MinInt32 || number > math.MaxInt32 {
				return invalid(fmt.Sprintf("设置项 %s 的 %s 必须是 i32 范围内的整数", key, name))
			}
			setting[name] = number
		}
		if setting["min"].(int64) > setting["default"].(int64) || setting["default"].(int64) > setting["max"].(int64) {
			return invalid("设置项 " + key + " 要满足 min <= default <= max")
		}
	case "text":
		limit, ok := row["max_length"].(int64)
		if !ok || limit < 1 || limit > 256 {
			return invalid("设置项 " + key + " 的 max_length 必须是 1 到 256 之间的整数")
		}
		v, ok := value.(string)
		if !ok || !validScriptSettingText(v, int(limit)) {
			return invalid("设置项 " + key + " 的 default 必须是不超过 max_length 个 UTF-16 码元的字符串，不含不可见的字符")
		}
		setting["max_length"] = limit
	}
	setting["default"] = value
	return nil
}

func validScriptSettingText(value string, maximum int) bool {
	return text.IsBoundedUTF16(value, maximum) && !hasForbiddenScriptText(value)
}

// Accepts 保留 JSON 整数与浮点数的区别；不合规的存储值不会覆盖清单默认值。
func (s ScriptSetting) Accepts(value any) bool {
	switch s["type"] {
	case "bool":
		_, ok := value.(bool)
		return ok
	case "choice":
		v, ok := value.(string)
		if !ok {
			return false
		}
		for _, option := range s["options"].([]ScriptSettingOption) {
			if option.Value == v {
				return true
			}
		}
	case "number":
		var n int64
		switch v := value.(type) {
		case int64:
			n = v
		case uint64:
			if v > math.MaxInt64 {
				return false
			}
			n = int64(v)
		default:
			return false
		}
		return n >= s["min"].(int64) && n <= s["max"].(int64)
	case "text":
		v, ok := value.(string)
		return ok && validScriptSettingText(v, int(s["max_length"].(int64)))
	}
	return false
}

func (s ScriptSetting) Value(stored any) any {
	if s.Accepts(stored) {
		return stored
	}
	return s["default"]
}
func (s ScriptSetting) ABIText(stored any) string {
	switch value := s.Value(stored).(type) {
	case bool:
		if value {
			return "1"
		}
		return "0"
	case string:
		return value
	case int64:
		return strconv.FormatInt(value, 10)
	case uint64:
		return strconv.FormatUint(value, 10)
	}
	return ""
}

func ScriptSettingValues(settings []ScriptSetting, stored map[string]any) []string {
	values := make([]string, 0, len(settings))
	for _, setting := range settings {
		values = append(values, setting.ABIText(stored[setting["key"].(string)]))
	}
	return values
}
