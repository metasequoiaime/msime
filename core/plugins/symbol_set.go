package plugins

import (
	"fmt"
	"strings"

	"msime/core/base/text"
)

// SymbolGroup 同时用于插件摘要和原生符号面板。
type SymbolGroup struct {
	Tab      string   `json:"tab"`
	Title    string   `json:"title"`
	Keywords string   `json:"keywords"`
	Items    []string `json:"items"`
}

func parseSymbolSet(table map[string]any) (map[string]any, error) {
	raw, exists := table["groups"]
	if !exists {
		return nil, invalid("符号集缺少 groups")
	}
	count := -1
	switch rows := raw.(type) {
	case []any:
		count = len(rows)
	case []map[string]any:
		count = len(rows)
	}
	if count < 0 {
		return nil, invalid("符号集缺少 groups")
	}
	if count < 1 || count > 32 {
		return nil, invalid("符号集必须有 1 到 32 组")
	}
	rows, ok := tableRows(raw)
	if !ok {
		return nil, invalid("每组符号都必须是一个表")
	}
	groups := make([]SymbolGroup, 0, len(rows))
	titles := map[[2]string]bool{}
	total := 0
	for index, row := range rows {
		number := index + 1
		if err := onlyKeys(row, []string{"tab", "title", "keywords", "items"}, "a symbol group"); err != nil {
			return nil, err
		}
		tab := stringValue(row["tab"])
		if tab != "symbols" && tab != "kaomoji" {
			return nil, invalid(fmt.Sprintf("第 %d 组的 tab 只能是 symbols 或 kaomoji", number))
		}
		title, ok := row["title"].(string)
		if !ok {
			return nil, invalid(fmt.Sprintf("第 %d 组需要字符串 title", number))
		}
		if strings.TrimSpace(title) == "" || !text.IsBoundedText(title, 48) {
			return nil, invalid(fmt.Sprintf("第 %d 组的 title 为空、超过 48 字节或含有控制字符", number))
		}
		pair := [2]string{tab, title}
		if titles[pair] {
			return nil, invalid(fmt.Sprintf("第 %d 组的 title「%s」与同一标签页的另一组重复了", number, title))
		}
		titles[pair] = true
		keywords := ""
		if raw, exists := row["keywords"]; exists {
			keywords, ok = raw.(string)
			if !ok {
				return nil, invalid(fmt.Sprintf("第 %d 组的 keywords 必须是字符串", number))
			}
			if strings.TrimSpace(keywords) == "" || !text.IsBoundedText(keywords, 256) {
				return nil, invalid(fmt.Sprintf("第 %d 组的 keywords 为空、超过 256 字节或含有控制字符", number))
			}
		}
		values, ok := row["items"].([]any)
		if !ok {
			return nil, invalid(fmt.Sprintf("第 %d 组需要 items", number))
		}
		if len(values) < 1 || len(values) > 512 {
			return nil, invalid(fmt.Sprintf("第 %d 组必须有 1 到 512 项", number))
		}
		total += len(values)
		if total > 2048 {
			return nil, invalid("符号集合计超过 2048 项")
		}
		items := make([]string, 0, len(values))
		seen := map[string]bool{}
		for _, raw := range values {
			item, ok := raw.(string)
			if !ok {
				return nil, invalid(fmt.Sprintf("第 %d 组的每一项都必须是字符串", number))
			}
			if strings.TrimSpace(item) == "" || !text.IsBoundedUTF16(item, 64) || text.HasDisallowedControlWithAllowed(item, nil) {
				return nil, invalid(fmt.Sprintf("第 %d 组有一项为空、超过 64 个 UTF-16 单元或含有控制字符", number))
			}
			if seen[item] {
				return nil, invalid(fmt.Sprintf("第 %d 组里「%s」重复了", number, item))
			}
			seen[item] = true
			items = append(items, item)
		}
		groups = append(groups, SymbolGroup{Tab: tab, Title: title, Keywords: keywords, Items: items})
	}
	return map[string]any{"groups": groups}, nil
}
