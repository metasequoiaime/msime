package svc

import (
	"msime/core/markdown"
	"msime/core/wire"
)

const markdownToHTMLRequestLimit = 256 * 1024

func init() { addArea("markdown_to_html", markdownToHTMLRegister) }

func markdownToHTMLRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "markdown_to_html",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "text", Enc: wire.EncText}},
	}, func(r *Request) []byte { return markdownToHTML(r) })
}

// markdownToHTML 在 Go 核心中渲染公告正文，保留与 Rust 入口相同的边界和安全链接规则。
func markdownToHTML(r *Request) []byte {
	if len(r.Params) == 0 {
		return InvalidParams(r.Method, "params are not JSON: unexpected end of JSON input")
	}
	args, err := DecodeRow(wire.ShapeBuf, []RowArg{{Name: "text", Kind: KindText}}, r.Params)
	if err != nil {
		return InvalidParams(r.Method, err.Error())
	}
	if len(args[0].(string)) > markdownToHTMLRequestLimit {
		return Err("invalid text buffer", nil)
	}
	return OK(markdown.Render(args[0].(string)))
}
