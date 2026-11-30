package vocabulary

import (
	"strings"
)

// 「朗读」读哪段文字（read_aloud.rs）。
//
// 候选菜单里的「朗读」和背单词卡片上的喇叭都只读英文单词或短语，由各平台系统自带的语音合成读出。读哪段文字在这里定，各前端经 read_aloud_text 取得同一个答案，不各写一份。决定和理由见 .agents/notes/implemented/feature/2026-11-01-system-tts-read-aloud.md。

// MaxReadAloudChars is the longest text handed to speech synthesis, the same limit as a wordbook headword.
const MaxReadAloudChars = MaxWordChars

// EnglishText reports whether text is English that can be read aloud: after trimming surrounding whitespace it holds only ASCII letters, spaces, `-`, `'` and `.`, starts with a letter and is at most MaxReadAloudChars characters. If so it returns the trimmed text.
//
// 带中文、日文、括号或数字的都不算：宁可不出「朗读」，也不让系统用别的语言的声音念一串读不通的东西。
func EnglishText(value string) (string, bool) {
	// strings.TrimSpace trims exactly the Unicode White_Space set Rust's str::trim trims.
	value = strings.TrimSpace(value)
	if value == "" || !isASCIIAlphabetic(value[0]) || len(value) > MaxReadAloudChars {
		return "", false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if !isASCIIAlphabetic(c) && c != ' ' && c != '-' && c != '\'' && c != '.' {
			return "", false
		}
	}
	return value, true
}

func isASCIIAlphabetic(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// ReadAloudText is the text 「朗读」 reads for candidate while gloss is shown, and false when there is nothing to read, in which case the host leaves the item out.
//
// 释义按行（换行、回车或 U+2028，各宿主交给会话的分行符）拆开，每行取第一个义项（`;` 或 `；` 之前的第一个非空义项），第一个是英文的就是答案，和「加入生词本」取词头的方式相同；几种语言的释义里英文不在第一行也找得到。没有英文释义时，候选本身是英文（混输里的英文候选）就读候选。背单词卡片把词头当作 candidate、释义留空。
func ReadAloudText(candidate, gloss string) (string, bool) {
	for line := range strings.FieldsFuncSeq(gloss, isReadAloudLineBreak) {
		sense, ok := firstSense(line)
		if !ok {
			continue
		}
		if english, ok := EnglishText(sense); ok {
			return english, true
		}
	}
	return EnglishText(candidate)
}

func isReadAloudLineBreak(c rune) bool {
	return c == '\n' || c == '\r' || c == '\u2028'
}

// firstSense is the first non-empty sense of line after trimming, splitting at `;` and `；`.
func firstSense(line string) (string, bool) {
	for sense := range strings.FieldsFuncSeq(line, isSenseSeparator) {
		if sense = strings.TrimSpace(sense); sense != "" {
			return sense, true
		}
	}
	return "", false
}

func isSenseSeparator(c rune) bool {
	return c == ';' || c == '；'
}
