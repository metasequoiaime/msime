// Package voice is the Go port of the pure transcript functions of crates/client-providers/src/voice: the punctuation handling (punctuation.rs) and the rule-based number normalization (numbers.rs) that the host runs on a recognizer's final text, with the request bounds the C ABI exports msime_client_voice_punctuation and msime_client_voice_normalize_numbers check (crates/host-api/src/ffi/voice.rs).
//
// Rust works on &str, which is always valid UTF-8, and on char, a Unicode scalar value. A Go string may hold invalid UTF-8; the transforms here decode it as U+FFFD like any range over a string, and the request functions reject it before that, as the Rust boundary never sees it.
package voice

import (
	"strings"
	"unicode"
)

// 语音结果上屏前的标点处理（voice_input.punctuation_mode）。
//
// 标点是识别器自己加的：本地模型、系统识别、豆包和整句上传的模型都会出标点，AI 润色的提示词也要求补标点。这里不改识别过程，只在最终文本上按用户选的方式处理，所以对每一种识别服务、润色前后都一样生效。中间结果不经过这里。
//
// 只处理识别器会写出的句读：`，。、；：？！…～`、它们的全角写法，以及半角的 `, . ; : ? !`。引号、括号、书名号、连字符、撇号、`%`、`@` 不在其中，原样保留。数字和网址里的半角点（3.5、v1.2、example.com）、数字之间的冒号和逗号（10:30、10：30、1,000）不算标点。

// PunctuationMode is the user's choice of how voice punctuation is handled.
type PunctuationMode int

const (
	// PunctuationAuto 识别器给什么就上屏什么（出厂默认，等于加这个选项之前的行为）。
	PunctuationAuto PunctuationMode = iota
	// PunctuationOmitTrailing 去掉结尾的句读，句中的保留。
	PunctuationOmitTrailing
	// PunctuationOmitAll 去掉所有句读。
	PunctuationOmitAll
	// PunctuationSpace 每一串句读换成一个空格，开头和结尾的直接去掉。
	PunctuationSpace
)

// String returns the value stored in the preferences (Rust PunctuationMode::as_str).
func (mode PunctuationMode) String() string {
	switch mode {
	case PunctuationOmitTrailing:
		return "omit_trailing"
	case PunctuationOmitAll:
		return "omit_all"
	case PunctuationSpace:
		return "space"
	default:
		return "auto"
	}
}

// ParsePunctuationMode 读偏好里的值；空串和不认识的值（例如更新版本写下的新选项）按 PunctuationAuto，不改动识别结果。
func ParsePunctuationMode(value string) PunctuationMode {
	switch trimWhitespace(value) {
	case "omit_trailing":
		return PunctuationOmitTrailing
	case "omit_all":
		return PunctuationOmitAll
	case "space":
		return PunctuationSpace
	default:
		return PunctuationAuto
	}
}

// isWhitespace is Rust's char::is_whitespace: the Unicode White_Space property.
func isWhitespace(c rune) bool {
	return unicode.Is(unicode.White_Space, c)
}

// trimWhitespace is Rust's str::trim.
func trimWhitespace(value string) string {
	return strings.TrimFunc(value, isWhitespace)
}

// isAlphanumeric is Rust's char::is_alphanumeric: the Alphabetic property (letters, letter numbers and Other_Alphabetic) or a number of category Nd, Nl or No.
func isAlphanumeric(c rune) bool {
	return unicode.IsLetter(c) || unicode.IsNumber(c) || unicode.Is(unicode.Other_Alphabetic, c)
}

func isASCIIDigit(c rune) bool { return c >= '0' && c <= '9' }

func isASCIIAlphanumeric(c rune) bool {
	return isASCIIDigit(c) || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// isSentencePunctuation 识别器会写出的句读。
func isSentencePunctuation(c rune) bool {
	switch c {
	case '，', '。', '、', '；', '：', '？', '！', '…', '～', '．', '︒', ',', '.', ';', ':', '?', '!':
		return true
	}
	return false
}

// isRemovable reports whether chars[index] 是句读，且不是数字或网址里的一部分。
func isRemovable(chars []rune, index int) bool {
	c := chars[index]
	if !isSentencePunctuation(c) {
		return false
	}
	between := func(test func(rune) bool) bool {
		return index > 0 && test(chars[index-1]) && index+1 < len(chars) && test(chars[index+1])
	}
	switch c {
	case '.':
		// 3.5、v1.2、example.com：两边紧挨着字母或数字的半角点不是句号。
		return !between(isASCIIAlphanumeric)
	case ':', '：', ',':
		// 10:30、10：30、1,000。
		return !between(isASCIIDigit)
	}
	return true
}

// isOpening 成对符号的前半：空格代替标点时，空格不放在它后面。
func isOpening(c rune) bool {
	switch c {
	case '“', '‘', '「', '『', '（', '(', '【', '[', '《', '〈', '{':
		return true
	}
	return false
}

// isClosing 成对符号的后半：空格代替标点时，空格不放在它前面。
func isClosing(c rune) bool {
	switch c {
	case '”', '’', '」', '』', '）', ')', '】', ']', '》', '〉', '}':
		return true
	}
	return false
}

// needsWordSpace 拉丁字母、数字这类词与词之间要靠空格分开的字符。汉字、假名、谚文虽然也算字母，删掉中间的标点后直接相连才是对的。
func needsWordSpace(c rune) bool {
	return isAlphanumeric(c) && c < 0x2E80
}

// ApplyPunctuation 按 mode 处理一段最终识别结果。PunctuationAuto 原样返回；其他方式返回去掉首尾空白的结果，整段只有标点时得到空串。
func ApplyPunctuation(text string, mode PunctuationMode) string {
	switch mode {
	case PunctuationOmitTrailing:
		return omitTrailing(text)
	case PunctuationOmitAll:
		return replaceRuns(text, false)
	case PunctuationSpace:
		return replaceRuns(text, true)
	default:
		return text
	}
}

// omitTrailing 去掉结尾的句读。句读外面还包着收尾的引号、括号时（`他说：“明天见。”`），跳过这些收尾符号去掉里面的句读，再把它们接回去，得到 `他说：“明天见”`。
func omitTrailing(text string) string {
	chars := []rune(trimWhitespace(text))
	closingStart := len(chars)
	for closingStart > 0 && isClosing(chars[closingStart-1]) {
		closingStart--
	}
	end := closingStart
	// The Rust code tests chars[..end], so the character after the candidate is never seen: a trailing dot is always removable.
	for end > 0 && (isWhitespace(chars[end-1]) || isRemovable(chars[:end], end-1)) {
		end--
	}
	return string(chars[:end]) + string(chars[closingStart:])
}

// replaceRuns 把每一串句读（连同夹在其中、紧挨着它的空白）换掉。space 为真时换成一个空格，紧挨着引号、括号内侧时不加；否则只在原来就隔着空白、或两边是要用空格分词的字母数字时留一个空格（`Hello, world` 和 `Hello,world` 都得到 `Hello world`，`你好，世界` 得到 `你好世界`）。
func replaceRuns(text string, space bool) string {
	chars := []rune(trimWhitespace(text))
	output := make([]rune, 0, len(chars))
	index := 0
	for index < len(chars) {
		if !isRemovable(chars, index) {
			output = append(output, chars[index])
			index++
			continue
		}
		trimmedLen := len(output)
		for trimmedLen > 0 && isWhitespace(output[trimmedLen-1]) {
			trimmedLen--
		}
		spaced := trimmedLen != len(output)
		output = output[:trimmedLen]
		for index < len(chars) && (isWhitespace(chars[index]) || isRemovable(chars, index)) {
			spaced = spaced || isWhitespace(chars[index])
			index++
		}
		if index >= len(chars) {
			break
		}
		next := chars[index]
		if len(output) == 0 {
			continue
		}
		previous := output[len(output)-1]
		betweenPair := isOpening(previous) || isClosing(next)
		if (space && !betweenPair) || spaced || (needsWordSpace(previous) && needsWordSpace(next)) {
			output = append(output, ' ')
		}
	}
	return string(output)
}
