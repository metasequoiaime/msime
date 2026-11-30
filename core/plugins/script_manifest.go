package plugins

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

const MaxScriptModuleBytes = 256 * 1024
const MaxScriptDataBytes = 4 * 1024 * 1024
const MaxScriptDataTotal = 8 * 1024 * 1024
const DefaultScriptMemoryPages = 16

func parseScript(table map[string]any) (map[string]any, error) {
	permissions, err := parseScriptPermissions(table)
	if err != nil {
		return nil, err
	}
	script, ok := table["script"].(map[string]any)
	if !ok {
		return nil, invalid("脚本插件缺少 script 表")
	}
	if err := onlyKeys(script, []string{"abi", "module", "hooks", "memory_pages", "commands", "settings", "data"}, "script"); err != nil {
		return nil, err
	}
	if abi, ok := script["abi"].(int64); !ok || abi != 1 {
		return nil, invalid("script.abi 只能是 1")
	}
	module, ok := script["module"].(string)
	if !ok {
		return nil, invalid("script.module 必须是字符串")
	}
	if !validFileName(module) {
		return nil, invalid("script.module 的文件名 " + module + " 无效")
	}
	items, ok := script["hooks"].([]any)
	if !ok {
		return nil, invalid("script.hooks 必须是数组")
	}
	if len(items) == 0 {
		return nil, invalid("script.hooks 至少要有一个钩子")
	}
	seen := map[string]bool{}
	for _, item := range items {
		name, ok := item.(string)
		if !ok {
			return nil, invalid("script.hooks 里的每一项都必须是字符串")
		}
		if !slices.Contains(scriptHooks, name) {
			return nil, invalid("script.hooks 里有未知的钩子 " + name)
		}
		if seen[name] {
			return nil, invalid("script.hooks 里的 " + name + " 重复了")
		}
		seen[name] = true
	}
	hooks := make([]string, 0, len(seen))
	for _, name := range scriptHooks {
		if seen[name] {
			hooks = append(hooks, name)
		}
	}
	commands, err := parseScriptCommands(script)
	if err != nil {
		return nil, err
	}
	settings, err := parseScriptSettings(script)
	if err != nil {
		return nil, err
	}
	data, err := parseScriptData(script, module)
	if err != nil {
		return nil, err
	}
	hasCommands, provided, commandHook := len(commands) > 0, slices.Contains(permissions, "provide_commands"), seen["command"]
	switch {
	case hasCommands && !provided:
		return nil, invalid("声明了 script.commands 就必须申请 provide_commands")
	case hasCommands && !commandHook:
		return nil, invalid("声明了 script.commands 就必须声明 command 钩子")
	case !hasCommands && provided:
		return nil, invalid("申请了 provide_commands 就必须在 script.commands 里声明指令")
	case !hasCommands && commandHook:
		return nil, invalid("声明了 command 钩子就必须在 script.commands 里声明指令")
	}
	memory := int64(DefaultScriptMemoryPages)
	if value, exists := script["memory_pages"]; exists {
		var ok bool
		memory, ok = value.(int64)
		if !ok || memory < 1 || memory > 64 {
			return nil, invalid("script.memory_pages 必须是 1 到 64 之间的整数")
		}
	}
	content := map[string]any{"abi": int32(1), "module": module, "hooks": hooks, "permissions": permissions, "memory_pages": uint32(memory), "content_hash": ""}
	if len(commands) > 0 {
		content["commands"] = commands
	}
	if len(settings) > 0 {
		content["settings"] = settings
	}
	if len(data) > 0 {
		content["data"] = data
	}
	return content, nil
}

func parseScriptCommands(script map[string]any) ([]map[string]any, error) {
	raw, exists := script["commands"]
	if !exists {
		return nil, nil
	}
	count, ok := scriptArrayCount(raw)
	if !ok {
		return nil, invalid("script.commands 必须是表的数组（[[script.commands]]）")
	}
	if count < 1 || count > 4 {
		return nil, invalid("script.commands 要有 1 到 4 条指令")
	}
	commands := make([]map[string]any, 0, count)
	for i := 0; i < count; i++ {
		row, ok := scriptArrayRow(raw, i)
		if !ok {
			return nil, invalid("script.commands 里的每一条都必须是一个表")
		}
		if err := onlyKeys(row, []string{"trigger", "title", "arguments"}, "script.commands"); err != nil {
			return nil, err
		}
		trigger, ok := row["trigger"].(string)
		if !ok {
			return nil, invalid("script.commands 的每一条都需要字符串 trigger")
		}
		title, ok := row["title"].(string)
		if !ok {
			return nil, invalid("script.commands 的每一条都需要字符串 title")
		}
		arguments := "letters"
		if value, exists := row["arguments"]; exists {
			arguments, _ = value.(string)
			if arguments != "letters" && arguments != "extended" {
				return nil, invalid(fmt.Sprintf("指令 %s 的 arguments 只能是 \"letters\" 或 \"extended\"", trigger))
			}
		}
		if len(trigger) < 2 || len(trigger) > 16 || strings.IndexFunc(trigger, func(r rune) bool { return r < 'a' || r > 'z' }) >= 0 {
			return nil, invalid(fmt.Sprintf("指令触发词 %s 必须是 2 到 16 个小写字母", trigger))
		}
		for _, builtin := range builtinScriptCommandTriggers {
			if scriptTriggersOverlap(trigger, builtin) {
				return nil, invalid(fmt.Sprintf("指令触发词 %s 和内置指令 /%s 相同或互为前缀", trigger, builtin))
			}
		}
		for _, earlier := range commands {
			other := earlier["trigger"].(string)
			if scriptTriggersOverlap(trigger, other) {
				if trigger == other {
					return nil, invalid("指令触发词 " + trigger + " 重复了")
				}
				return nil, invalid(fmt.Sprintf("指令触发词 %s 和 %s 互为前缀", trigger, other))
			}
		}
		if count := utf8.RuneCountInString(title); count < 1 || count > 8 {
			return nil, invalid("指令 " + trigger + " 的标题必须是 1 到 8 个字符")
		}
		if hasForbiddenScriptText(title) {
			return nil, invalid("指令 " + trigger + " 的标题含有不允许的字符")
		}
		if strings.TrimSpace(title) != title {
			return nil, invalid("指令 " + trigger + " 的标题首尾不能是空白")
		}
		if slices.Contains([]string{"日期", "时间", "星期", "农历", "季度", "天数", "倒计时", "周", "生肖", "翻译"}, title) {
			return nil, invalid(fmt.Sprintf("指令 %s 的标题不能和内置指令的标题「%s」相同", trigger, title))
		}
		command := map[string]any{"trigger": trigger, "title": title}
		if arguments != "letters" {
			command["arguments"] = arguments
		}
		commands = append(commands, command)
	}
	return commands, nil
}

func scriptTriggersOverlap(a, b string) bool {
	return strings.HasPrefix(a, b) || strings.HasPrefix(b, a)
}
func scriptArrayCount(value any) (int, bool) {
	switch value := value.(type) {
	case []any:
		return len(value), true
	case []map[string]any:
		return len(value), true
	}
	return 0, false
}
func scriptArrayRow(value any, index int) (map[string]any, bool) {
	switch value := value.(type) {
	case []any:
		row, ok := value[index].(map[string]any)
		return row, ok
	case []map[string]any:
		return value[index], true
	}
	return nil, false
}

func parseScriptData(script map[string]any, module string) ([]string, error) {
	raw, exists := script["data"]
	if !exists {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, invalid("script.data 必须是数组")
	}
	if len(items) < 1 || len(items) > 4 {
		return nil, invalid("script.data 要有 1 到 4 个文件")
	}
	data := make([]string, 0, len(items))
	for _, item := range items {
		name, ok := item.(string)
		if !ok {
			return nil, invalid("script.data 里的每一项都必须是字符串")
		}
		if !validFileName(name) {
			return nil, invalid("script.data 的文件名 " + name + " 无效")
		}
		if name == module || slices.Contains(data, name) {
			return nil, invalid("script.data 里的 " + name + " 重复了")
		}
		data = append(data, name)
	}
	return data, nil
}

// ScriptContentHash 保留原有域、长度小端编码和清单顺序，不把说明或用户设置值纳入哈希。
func ScriptContentHash(manifest, module []byte, data [][]byte) string {
	hash := sha256.New()
	hash.Write([]byte("msime-script\x00"))
	parts := [][]byte{manifest, module}
	parts = append(parts, data...)
	for _, part := range parts {
		var size [8]byte
		binary.LittleEndian.PutUint64(size[:], uint64(len(part)))
		hash.Write(size[:])
		hash.Write(part)
	}
	return hex.EncodeToString(hash.Sum(nil))
}
