package plugins

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

var scriptCapabilities = []string{"read_composition", "read_commit", "read_candidates", "rewrite_commit", "rerank_candidates", "annotate_candidates", "filter_candidates", "provide_commands", "insert_candidates", "persist_data"}
var scriptHooks = []string{"focus_in", "focus_out", "input", "selection_retracted", "candidate_selected", "before_commit", "commit", "composition_end", "composition_start", "composition_update", "candidates_shown", "candidates_hidden", "candidates", "command"}

func parseScriptPermissions(table map[string]any) ([]string, error) {
	value, exists := table["permissions"]
	if !exists {
		return []string{}, nil
	}
	items, ok := value.([]any)
	if !ok {
		return nil, invalid("permissions 必须是数组")
	}
	seen := map[string]bool{}
	for _, item := range items {
		name, ok := item.(string)
		if !ok {
			return nil, invalid("permissions 里的每一项都必须是字符串")
		}
		if !slices.Contains(scriptCapabilities, name) {
			return nil, invalid("permissions 里有未知的权限 " + name)
		}
		if seen[name] {
			return nil, invalid("permissions 里的 " + name + " 重复了")
		}
		seen[name] = true
	}
	ordered := make([]string, 0, len(seen))
	for _, name := range scriptCapabilities {
		if !seen[name] {
			continue
		}
		ordered = append(ordered, name)
		requires := ""
		switch name {
		case "rewrite_commit":
			requires = "read_commit"
		case "rerank_candidates", "annotate_candidates", "filter_candidates", "insert_candidates":
			requires = "read_candidates"
		}
		if requires != "" && !seen[requires] {
			return nil, invalid(fmt.Sprintf("申请 %s 必须同时申请 %s", name, requires))
		}
	}
	if seen["rewrite_commit"] && seen["read_composition"] {
		return nil, invalid("rewrite_commit 不能和 read_composition 同时申请")
	}
	if seen["persist_data"] && seen["rewrite_commit"] {
		return nil, invalid("persist_data 不能和 rewrite_commit 同时申请")
	}
	return ordered, nil
}

// 脚本文本按原 ABI 固定的 Unicode 15.1 字符表检查；VS15 和 VS16 继续允许。
func hasForbiddenScriptText(value string) bool {
	if !utf8.ValidString(value) {
		return true
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return true
		}
		for _, span := range [][2]rune{{0xad, 0xad}, {0x34f, 0x34f}, {0x600, 0x605}, {0x61c, 0x61c}, {0x6dd, 0x6dd}, {0x70f, 0x70f}, {0x890, 0x891}, {0x8e2, 0x8e2}, {0x115f, 0x1160}, {0x17b4, 0x17b5}, {0x180b, 0x180f}, {0x200b, 0x200f}, {0x2028, 0x202e}, {0x2060, 0x2064}, {0x2066, 0x206f}, {0x2800, 0x2800}, {0x3164, 0x3164}, {0xfe00, 0xfe0d}, {0xfeff, 0xfeff}, {0xffa0, 0xffa0}, {0xfff9, 0xfffb}, {0x110bd, 0x110bd}, {0x110cd, 0x110cd}, {0x13430, 0x1343f}, {0x1bca0, 0x1bca3}, {0x1d173, 0x1d17a}, {0xe0001, 0xe0001}, {0xe0020, 0xe007f}, {0xe0100, 0xe01ef}} {
			if r >= span[0] && r <= span[1] {
				return true
			}
		}
	}
	return false
}

func scriptSettingKey(key string) bool {
	if len(key) < 1 || len(key) > 32 {
		return false
	}
	for _, r := range key {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_') {
			return false
		}
	}
	return true
}

func scriptSettingTitle(value string) bool {
	count := utf8.RuneCountInString(value)
	return count >= 1 && count <= 24 && strings.TrimSpace(value) == value && !hasForbiddenScriptText(value)
}
