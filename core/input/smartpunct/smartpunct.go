// Package smartpunct 保存宿主上下文相关的智能标点手势规则。
package smartpunct

import "unicode/utf8"

const RepeatWindowMillis uint64 = 2000

type Settings struct {
	Enabled             bool
	RepeatEnabled       bool
	SpaceConvertEnabled bool
	CommaBackslash      bool
	CommaSlash          bool
}

type RepeatSnapshot struct {
	ASCII            byte
	Committed        rune
	TimestampMillis  uint64
	EditorGeneration uint64
}

type SpaceSnapshot struct {
	Chinese          rune
	ASCII            byte
	EditorGeneration uint64
}

func ArmRepeat(ascii byte, commit string, timestamp, generation uint64) (RepeatSnapshot, bool) {
	if chineseMark(ascii) == 0 {
		return RepeatSnapshot{}, false
	}
	last, size := utf8.DecodeLastRuneInString(commit)
	if last == utf8.RuneError && size == 0 {
		return RepeatSnapshot{}, false
	}
	if last != rune(ascii) && last != fullWidthMark(ascii) {
		return RepeatSnapshot{}, false
	}
	return RepeatSnapshot{ASCII: ascii, Committed: last, TimestampMillis: timestamp, EditorGeneration: generation}, true
}

func ShouldReplaceRepeat(snapshot *RepeatSnapshot, ascii byte, preceding rune, hasPreceding bool, timestamp, generation uint64, candidateCount uint32, hasComposition bool, settings Settings, schemeAllows bool) (rune, bool) {
	if snapshot == nil || !settings.Enabled || !settings.RepeatEnabled || !schemeAllows || hasComposition || candidateCount != 0 {
		return 0, false
	}
	if snapshot.ASCII != ascii || snapshot.EditorGeneration != generation || !hasPreceding || preceding != snapshot.Committed || timestamp < snapshot.TimestampMillis || timestamp-snapshot.TimestampMillis > RepeatWindowMillis {
		return 0, false
	}
	mark := chineseMark(ascii)
	return mark, mark != 0
}

func ArmSpace(committed string, autoClosedPair bool, generation uint64, source byte, marks Settings) (SpaceSnapshot, bool) {
	if !marks.Enabled || !marks.SpaceConvertEnabled || autoClosedPair {
		return SpaceSnapshot{}, false
	}
	characters := []rune(committed)
	if len(characters) != 1 {
		return SpaceSnapshot{}, false
	}
	ascii, ok := ASCIIForChineseMark(characters[0], source, marks)
	if !ok {
		return SpaceSnapshot{}, false
	}
	return SpaceSnapshot{Chinese: characters[0], ASCII: ascii, EditorGeneration: generation}, true
}

func DecideSpace(snapshot *SpaceSnapshot, character byte, preceding rune, hasPreceding bool, hasComposition bool, generation uint64) (byte, bool) {
	if snapshot == nil || character != ' ' || hasComposition || snapshot.EditorGeneration != generation || !hasPreceding || preceding != snapshot.Chinese {
		return 0, false
	}
	return snapshot.ASCII, true
}

func ASCIIForChineseMark(chinese rune, source byte, marks Settings) (byte, bool) {
	switch chinese {
	case '。':
		return '.', true
	case '，':
		return ',', true
	case '！':
		return '!', true
	case '？':
		return '?', true
	case '；':
		return ';', true
	case '：':
		return ':', true
	case '、':
		return enumerationCommaASCII(source, marks), true
	case '“', '”', '『', '』':
		return '"', true
	case '‘', '’', '「', '」':
		return '\'', true
	case '【', '〖':
		return '[', true
	case '】', '〗':
		return ']', true
	case '《':
		return '<', true
	case '》':
		return '>', true
	case '（':
		return '(', true
	case '）':
		return ')', true
	default:
		return 0, false
	}
}

func chineseMark(ascii byte) rune {
	switch ascii {
	case ',':
		return '，'
	case '.':
		return '。'
	case ':':
		return '：'
	default:
		return 0
	}
}

func fullWidthMark(ascii byte) rune {
	switch ascii {
	case ',':
		return '，'
	case '.':
		return '．'
	case ':':
		return '：'
	default:
		return rune(ascii)
	}
}

func enumerationCommaASCII(source byte, marks Settings) byte {
	if source == '\\' && marks.CommaBackslash {
		return '\\'
	}
	if source == '/' && marks.CommaSlash {
		return '/'
	}
	if marks.CommaBackslash {
		return '\\'
	}
	if marks.CommaSlash {
		return '/'
	}
	return '\\'
}
