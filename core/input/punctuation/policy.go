// SPDX-License-Identifier: GPL-3.0-only

// Package punctuation 实现输入会话使用的中文标点状态机。
package punctuation

// QuoteMarks 选择交替引号的字形。
type QuoteMarks uint8

const (
	QuoteCurly QuoteMarks = iota
	QuoteCorner
)

// BracketMarks 选择方括号的字形。
type BracketMarks uint8

const (
	BracketSolid BracketMarks = iota
	BracketHollow
)

// Marks 是已经解析好的标点样式和顿号键开关。
type Marks struct {
	Quotes                    QuoteMarks
	Brackets                  BracketMarks
	EnumerationCommaBackslash bool
	EnumerationCommaSlash     bool
}

// DefaultMarks 是契约的默认样式。
func DefaultMarks() Marks {
	return Marks{EnumerationCommaBackslash: true}
}

const (
	nestedOpeningInput = byte('<')
	nestedClosingInput = byte('>')
	nestedOpening      = "《"
	nestedOpeningInner = "〈"
	nestedClosing      = "》"
	nestedClosingInner = "〉"
)

var simple = map[byte]string{
	',': "，", '.': "。", '?': "？", '!': "！", ';': "；", ':': "：",
	'(': "（", ')': "）", '[': "【", ']': "】", '\\': "、", '`': "·",
	'$': "￥", '^': "……", '_': "——", '{': "「", '}': "」",
}

// Policy 保存交替引号和书名号嵌套状态。
type Policy struct {
	pairedEnabled          bool
	marks                  Marks
	nextDoubleQuoteOpening bool
	nextSingleQuoteOpening bool
	bookTitleNesting       uint32
	lastAlternatingQuote   byte
}

// New 返回使用默认样式的标点策略。
func New() *Policy {
	return &Policy{pairedEnabled: true, marks: DefaultMarks(), nextDoubleQuoteOpening: true, nextSingleQuoteOpening: true}
}

// Translate 将一个 ASCII 按键转换成中文标点并推进状态。没有映射时返回 false。
func (p *Policy) Translate(key byte) (string, bool) {
	if p.marks.Brackets == BracketHollow {
		switch key {
		case '[':
			p.lastAlternatingQuote = 0
			return "〖", true
		case ']':
			p.lastAlternatingQuote = 0
			return "〗", true
		}
	}
	if key == '\\' || key == '/' {
		enabled := p.marks.EnumerationCommaBackslash
		if key == '/' {
			enabled = p.marks.EnumerationCommaSlash
		}
		p.lastAlternatingQuote = 0
		if enabled {
			return "、", true
		}
		return "", false
	}
	if output, ok := simple[key]; ok {
		p.lastAlternatingQuote = 0
		return output, true
	}
	if key != '"' && key != '\'' {
		p.lastAlternatingQuote = 0
	}
	switch key {
	case '"':
		p.lastAlternatingQuote = key
		if p.marks.Quotes == QuoteCorner {
			return p.alternate(&p.nextDoubleQuoteOpening, "『", "』"), true
		}
		return p.alternate(&p.nextDoubleQuoteOpening, "“", "”"), true
	case '\'':
		p.lastAlternatingQuote = key
		if p.marks.Quotes == QuoteCorner {
			return p.alternate(&p.nextSingleQuoteOpening, "「", "」"), true
		}
		return p.alternate(&p.nextSingleQuoteOpening, "‘", "’"), true
	case nestedOpeningInput:
		p.bookTitleNesting++
		if p.bookTitleNesting == 1 {
			return nestedOpening, true
		}
		return nestedOpeningInner, true
	case nestedClosingInput:
		if p.bookTitleNesting == 0 {
			return nestedClosing, true
		}
		p.bookTitleNesting--
		if p.bookTitleNesting == 0 {
			return nestedClosing, true
		}
		return nestedClosingInner, true
	default:
		return "", false
	}
}

func (p *Policy) alternate(opening *bool, open, close string) string {
	if *opening {
		*opening = false
		return open
	}
	*opening = true
	return close
}

// ClearQuoteUndo 结束空闲退格对最近引号的撤销窗口。
func (p *Policy) ClearQuoteUndo() { p.lastAlternatingQuote = 0 }

// UndoLastQuote 撤销最近一次交替引号的方向。
func (p *Policy) UndoLastQuote() {
	switch p.lastAlternatingQuote {
	case '"':
		p.nextDoubleQuoteOpening = !p.nextDoubleQuoteOpening
	case '\'':
		p.nextSingleQuoteOpening = !p.nextSingleQuoteOpening
	}
	p.lastAlternatingQuote = 0
}

// SetPairedEnabled 设置宿主是否会自动补成对标点。
func (p *Policy) SetPairedEnabled(enabled bool) { p.pairedEnabled = enabled }

// SetMarks 替换样式，不重置交替和嵌套状态。
func (p *Policy) SetMarks(marks Marks) { p.marks = marks }

// Marks 返回当前样式。
func (p *Policy) Marks() Marks { return p.marks }

// BalanceAfterAutoClose 记录宿主已经输出 opening 对应的闭合半边。
func (p *Policy) BalanceAfterAutoClose(opening byte) {
	if p.pairedEnabled && opening == nestedOpeningInput && p.bookTitleNesting > 0 {
		p.bookTitleNesting--
	}
}
