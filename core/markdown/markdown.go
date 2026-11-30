// Package markdown 渲染公告使用的受限安全 Markdown 方言。
// 原始 HTML 会保留为文本，只接受网页和邮件链接，图片会转成链接，富文本视图不会加载远程内容。
package markdown

import (
	"strings"
)

// Render 将公告 Markdown 转为 HTML，支持的 CommonMark 结构保持 Rust 渲染器的标签和换行形状。
func Render(source string) string {
	lines := strings.Split(strings.ReplaceAll(source, "\r\n", "\n"), "\n")
	var out strings.Builder
	for i := 0; i < len(lines); {
		if strings.TrimSpace(lines[i]) == "" {
			i++
			continue
		}
		if level, text, ok := markdownHeading(lines[i]); ok {
			out.WriteString("<h")
			out.WriteByte(byte('0' + level))
			out.WriteString(">")
			out.WriteString(renderInline(text))
			out.WriteString("</h")
			out.WriteByte(byte('0' + level))
			out.WriteString(">\n")
			i++
			continue
		}
		if marker, ok := markdownListMarker(lines[i]); ok {
			out.WriteString(marker.open)
			for i < len(lines) {
				itemMarker, itemOK := markdownListMarker(lines[i])
				if !itemOK || itemMarker.ordered != marker.ordered {
					break
				}
				out.WriteString("<li>")
				out.WriteString(renderInline(itemMarker.text))
				out.WriteString("</li>\n")
				i++
			}
			out.WriteString(marker.close)
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(lines[i]), ">") {
			out.WriteString("<blockquote>\n")
			for i < len(lines) {
				line := strings.TrimSpace(lines[i])
				if !strings.HasPrefix(line, ">") {
					break
				}
				line = strings.TrimPrefix(line, ">")
				line = strings.TrimPrefix(line, " ")
				out.WriteString("<p>")
				out.WriteString(renderInline(line))
				out.WriteString("</p>\n")
				i++
			}
			out.WriteString("</blockquote>\n")
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "```") {
			out.WriteString("<pre><code>")
			i++
			for i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), "```") {
				out.WriteString(escapeText(lines[i]))
				out.WriteByte('\n')
				i++
			}
			if i < len(lines) {
				i++
			}
			out.WriteString("</code></pre>\n")
			continue
		}

		var paragraph []string
		for i < len(lines) && strings.TrimSpace(lines[i]) != "" {
			if len(paragraph) > 0 {
				if _, _, ok := markdownHeading(lines[i]); ok {
					break
				}
				if _, ok := markdownListMarker(lines[i]); ok {
					break
				}
			}
			paragraph = append(paragraph, lines[i])
			i++
		}
		out.WriteString("<p>")
		for index, line := range paragraph {
			if index > 0 {
				out.WriteByte('\n')
			}
			out.WriteString(renderInline(line))
		}
		out.WriteString("</p>\n")
	}
	return out.String()
}

type listMarker struct {
	open, close string
	ordered     bool
	text        string
}

func markdownHeading(line string) (int, string, bool) {
	trimmed := strings.TrimSpace(line)
	level := 0
	for level < len(trimmed) && trimmed[level] == '#' {
		level++
	}
	if level == 0 || level > 6 || len(trimmed) <= level || trimmed[level] != ' ' {
		return 0, "", false
	}
	return level, strings.TrimSpace(trimmed[level+1:]), true
}

func markdownListMarker(line string) (listMarker, bool) {
	trimmed := strings.TrimSpace(line)
	if len(trimmed) >= 2 && (trimmed[0] == '-' || trimmed[0] == '*' || trimmed[0] == '+') && trimmed[1] == ' ' {
		return listMarker{open: "<ul>\n", close: "</ul>\n", text: strings.TrimSpace(trimmed[2:])}, true
	}
	dot := strings.IndexByte(trimmed, '.')
	if dot > 0 && dot < 10 && dot+1 < len(trimmed) && strings.TrimSpace(trimmed[dot+1:]) != "" {
		for _, r := range trimmed[:dot] {
			if r < '0' || r > '9' {
				return listMarker{}, false
			}
		}
		if trimmed[dot+1] == ' ' {
			return listMarker{open: "<ol>\n", close: "</ol>\n", ordered: true, text: strings.TrimSpace(trimmed[dot+2:])}, true
		}
	}
	return listMarker{}, false
}

func renderInline(value string) string {
	var out strings.Builder
	for index := 0; index < len(value); {
		switch {
		case strings.HasPrefix(value[index:], "!["):
			if consumed, destination, ok := markdownLink(value[index+2:]); ok {
				labelEnd := strings.IndexByte(value[index+2:], ']')
				label := value[index+2 : index+2+labelEnd]
				if safeURL(destination) {
					out.WriteString(`<a href="`)
					out.WriteString(escapeAttribute(destination))
					out.WriteString(`">`)
					out.WriteString(renderInline(label))
					out.WriteString("</a>")
				} else {
					out.WriteString(renderInline(label))
				}
				index += 2 + consumed
				continue
			}
		case strings.HasPrefix(value[index:], "["):
			if consumed, destination, ok := markdownLink(value[index+1:]); ok {
				labelEnd := strings.IndexByte(value[index+1:], ']')
				label := value[index+1 : index+1+labelEnd]
				if safeURL(destination) {
					out.WriteString(`<a href="`)
					out.WriteString(escapeAttribute(destination))
					out.WriteString(`">`)
					out.WriteString(renderInline(label))
					out.WriteString("</a>")
				} else {
					out.WriteString(renderInline(label))
				}
				index += 1 + consumed
				continue
			}
		case strings.HasPrefix(value[index:], "**") || strings.HasPrefix(value[index:], "__"):
			marker := value[index : index+2]
			if end := strings.Index(value[index+2:], marker); end > 0 {
				out.WriteString("<strong>")
				out.WriteString(renderInline(value[index+2 : index+2+end]))
				out.WriteString("</strong>")
				index += end + 4
				continue
			}
		case strings.HasPrefix(value[index:], "~~"):
			if end := strings.Index(value[index+2:], "~~"); end > 0 {
				out.WriteString("<del>")
				out.WriteString(renderInline(value[index+2 : index+2+end]))
				out.WriteString("</del>")
				index += end + 4
				continue
			}
		case value[index] == '*' || value[index] == '_':
			marker := value[index]
			if end := strings.IndexByte(value[index+1:], marker); end > 0 {
				out.WriteString("<em>")
				out.WriteString(renderInline(value[index+1 : index+1+end]))
				out.WriteString("</em>")
				index += end + 2
				continue
			}
		case value[index] == '`':
			if end := strings.IndexByte(value[index+1:], '`'); end > 0 {
				out.WriteString("<code>")
				out.WriteString(escapeText(value[index+1 : index+1+end]))
				out.WriteString("</code>")
				index += end + 2
				continue
			}
		}
		out.WriteString(escapeText(value[index : index+1]))
		index++
	}
	return out.String()
}

func markdownLink(value string) (int, string, bool) {
	closeLabel := strings.IndexByte(value, ']')
	if closeLabel < 0 || closeLabel+1 >= len(value) || value[closeLabel+1] != '(' {
		return 0, "", false
	}
	closeDestination := strings.LastIndexByte(value[closeLabel+2:], ')')
	if closeDestination < 0 {
		return 0, "", false
	}
	destination := strings.TrimSpace(value[closeLabel+2 : closeLabel+2+closeDestination])
	if space := strings.IndexAny(destination, " \t\""); space >= 0 {
		destination = destination[:space]
	}
	return closeLabel + 2 + closeDestination + 1, destination, true
}

func safeURL(value string) bool {
	value = strings.TrimSpace(value)
	colon := strings.IndexByte(value, ':')
	if colon <= 0 {
		return false
	}
	scheme := strings.ToLower(value[:colon])
	rest := value[colon+1:]
	switch scheme {
	case "http", "https":
		return strings.HasPrefix(rest, "//") && len(rest) > 2
	case "mailto":
		return rest != ""
	default:
		return false
	}
}

func escapeText(value string) string {
	value = strings.ReplaceAll(value, "&", "&amp;")
	value = strings.ReplaceAll(value, "<", "&lt;")
	value = strings.ReplaceAll(value, ">", "&gt;")
	value = strings.ReplaceAll(value, `"`, "&quot;")
	return value
}

func escapeAttribute(value string) string { return escapeText(value) }
