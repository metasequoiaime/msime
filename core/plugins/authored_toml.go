package plugins

import (
	"fmt"
	"strings"
)

// quoteAuthoredTOML 保持锁定 Rust TOML 写出器的引号选择，避免 256 KiB 边界随转义变化。
// 这里只写编辑器的字符串值，键名、数组和表结构均由固定模型决定。
func quoteAuthoredTOML(value string) string {
	single, double, singleRun, doubleRun := 0, 0, 0, 0
	controls, backslash, newline := false, false, false
	for i := 0; i < len(value); i++ {
		c := value[i]
		if c == '\'' {
			singleRun++
		} else {
			singleRun = 0
		}
		if c == '"' {
			doubleRun++
		} else {
			doubleRun = 0
		}
		single, double = max(single, singleRun), max(double, doubleRun)
		controls = controls || (c < 32 && c != '\t' && c != '\n') || c == 127
		backslash = backslash || c == '\\'
		newline = newline || c == '\n'
	}
	multiline, literal := false, false
	switch {
	case !controls && !backslash && double == 0 && !newline:
	case !controls && single == 0 && !newline:
		literal = true
	case !controls && !backslash && double <= 2:
		multiline = true
	case !controls && single <= 2:
		multiline, literal = true, true
	default:
		multiline = newline
	}
	delimiter := "\""
	if literal {
		delimiter = "'"
	}
	if multiline {
		delimiter = strings.Repeat(delimiter, 3)
	}
	var result strings.Builder
	result.WriteString(delimiter)
	if multiline && newline {
		result.WriteByte('\n')
	}
	if literal {
		result.WriteString(value)
	} else {
		quotes := 0
		for i := 0; i < len(value); i++ {
			c := value[i]
			if c == '"' {
				quotes++
			} else {
				quotes = 0
			}
			switch c {
			case '"':
				if !multiline || quotes == 3 {
					result.WriteString(`\"`)
					quotes = 0
				} else {
					result.WriteByte(c)
				}
			case '\\':
				result.WriteString(`\\`)
			case '\b':
				result.WriteString(`\b`)
			case '\t':
				result.WriteString(`\t`)
			case '\f':
				result.WriteString(`\f`)
			case '\r':
				result.WriteString(`\r`)
			case '\n':
				if multiline {
					result.WriteByte(c)
				} else {
					result.WriteString(`\n`)
				}
			default:
				if c < 32 || c == 127 {
					fmt.Fprintf(&result, `\u%04X`, c)
				} else {
					result.WriteByte(c)
				}
			}
		}
	}
	result.WriteString(delimiter)
	return result.String()
}
