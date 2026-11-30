package svc

import (
	"context"
	"strings"
	"testing"

	"msime/core/wire"
)

func TestMarkdownToHTMLRendersSafeNoticeMarkdown(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	markdownToHTMLRegister(c, &Deps{})

	raw, err := c.Call(context.Background(), "markdown_to_html", []byte(`"# 标题\n\n**粗体** 和 *斜体*\n\n- 一\n- 二"`))
	if err != nil || string(raw) != `{"ok":true,"value":"<h1>标题</h1>\n<p><strong>粗体</strong> 和 <em>斜体</em></p>\n<ul>\n<li>一</li>\n<li>二</li>\n</ul>\n"}` {
		t.Fatalf("rendered markdown = %s, err=%v", raw, err)
	}
}

func TestMarkdownToHTMLDropsUnsafeLinksAndEscapesRawHTML(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	markdownToHTMLRegister(c, &Deps{})

	for _, input := range []string{
		`"<script>alert(1)</script>"`,
		`"[点我](javascript:alert(1))"`,
		`"[点我](data:text/html,x)"`,
		`"[点我](/relative)"`,
		`"![截图](javascript:x)"`,
	} {
		raw, err := c.Call(context.Background(), "markdown_to_html", []byte(input))
		if err != nil || strings.Contains(string(raw), `<a href=`) || strings.Contains(string(raw), `<script`) || strings.Contains(string(raw), `<img`) {
			t.Fatalf("unsafe markdown %s = %s, err=%v", input, raw, err)
		}
	}

	raw, err := c.Call(context.Background(), "markdown_to_html", []byte(`"[下载](https://msime.app/download)"`))
	if err != nil || string(raw) != `{"ok":true,"value":"<p><a href=\"https://msime.app/download\">下载</a></p>\n"}` {
		t.Fatalf("safe link = %s, err=%v", raw, err)
	}
}

func TestMarkdownToHTMLValidatesBeforeRendering(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	markdownToHTMLRegister(c, &Deps{})

	for _, params := range []string{`{}`, `null`, `7`} {
		raw, err := c.Call(context.Background(), "markdown_to_html", []byte(params))
		if err != nil || !strings.Contains(string(raw), `"error":"dispatch_invalid_params"`) {
			t.Fatalf("invalid request = %s, err=%v", raw, err)
		}
	}
}

func TestMarkdownToHTMLRejectsOversizedText(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	markdownToHTMLRegister(c, &Deps{})

	text := make([]byte, markdownToHTMLRequestLimit+1)
	for index := range text {
		text[index] = 'x'
	}
	params := make([]byte, 0, len(text)+2)
	params = append(params, '"')
	params = append(params, text...)
	params = append(params, '"')
	raw, err := c.Call(context.Background(), "markdown_to_html", params)
	if err != nil || string(raw) != `{"error":"invalid text buffer","ok":false}` {
		t.Fatalf("oversized request = %s, err=%v", raw, err)
	}
}
