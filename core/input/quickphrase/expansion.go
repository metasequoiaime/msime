// SPDX-License-Identifier: GPL-3.0-only

// Package quickphrase 提供快捷短语模板展开规则。
package quickphrase

import "strings"

// Expansion 是展开后的文本和可选光标位置。光标位置按 UTF-8 字节计数。
type Expansion struct {
	Text       string `json:"text"`
	CursorByte *int   `json:"cursor_byte,omitempty"`
}

// Expand 展开首个未转义的 `${cursor}`，并把 `$${cursor}` 还原为字面文本。
func Expand(input string) Expansion {
	const marker = "${cursor}"
	const escaped = "$${cursor}"
	if !strings.Contains(input, marker) {
		return Expansion{Text: input}
	}
	var builder strings.Builder
	builder.Grow(len(input))
	remaining := input
	var cursor *int
	for {
		index := strings.IndexByte(remaining, '$')
		if index < 0 {
			builder.WriteString(remaining)
			break
		}
		builder.WriteString(remaining[:index])
		remaining = remaining[index:]
		switch {
		case strings.HasPrefix(remaining, escaped):
			builder.WriteString(marker)
			remaining = remaining[len(escaped):]
		case cursor == nil && strings.HasPrefix(remaining, marker):
			position := builder.Len()
			cursor = &position
			remaining = remaining[len(marker):]
		default:
			builder.WriteByte('$')
			remaining = remaining[1:]
		}
	}
	return Expansion{Text: builder.String(), CursorByte: cursor}
}
