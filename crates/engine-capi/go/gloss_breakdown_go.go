// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"strings"
	"unicode"
)

const (
	maxGlossWordChars      = 8
	maxGlossPieces         = 8
	maxGlossCandidateChars = 32
)

var learnerGlosses = map[string]string{
	"他": "he", "哪": "which", "哪儿": "where", "哪里": "where", "谁": "who", "什么": "what", "怎么": "how", "为什么": "why", "多少": "how many", "那个": "that", "这样": "like this", "那样": "like that", "个": "(measure word)",
	"是": "to be", "去": "to go", "来": "to come", "有": "to have", "没有": "not have", "做": "to do", "看": "to look", "说": "to say", "想": "to want", "要": "to want", "会": "can", "能": "can", "给": "to give", "让": "to let", "在": "at", "到": "to arrive", "用": "to use", "吃": "to eat", "喝": "to drink", "爱": "to love", "走": "to walk", "回": "to return", "进": "to enter", "买": "to buy", "卖": "to sell", "找": "to look for", "学": "to study", "打": "to hit", "开": "to open", "关": "to close", "住": "to live", "坐": "to sit", "站": "to stand", "听": "to listen", "写": "to write", "读": "to read", "玩": "to play", "睡": "to sleep", "起": "to get up", "穿": "to wear", "带": "to bring", "等": "to wait", "帮": "to help", "问": "to ask", "告诉": "to tell", "觉得": "to feel", "准备": "to prepare",
	"不": "not", "都": "all", "太": "too", "就": "then", "才": "only then", "又": "again", "真": "really", "刚": "just", "别": "do not", "一起": "together", "一直": "always", "一定": "definitely", "可能": "maybe", "应该": "should", "正在": "(in progress)", "比较": "rather", "特别": "especially", "突然": "suddenly", "和": "and", "跟": "with", "对": "to / correct", "把": "(object marker)", "被": "(passive marker)", "比": "than", "为": "for", "关于": "about", "像": "like", "离": "from", "当": "when", "的": "(possessive)", "了": "(completed)", "着": "(ongoing)", "过": "(experienced)", "得": "(complement)", "地": "(adverbial)", "吗": "(question)", "呢": "(question)", "吧": "(suggestion)",
	"东西": "thing", "事": "matter", "事情": "matter", "地方": "place", "办法": "way", "意思": "meaning", "人": "person", "家": "home", "天": "day", "日": "day", "月": "month", "上": "on", "前": "before", "后": "after", "中": "middle", "晚": "late", "坏": "bad", "快": "fast",
}

func hasControl(text string) bool {
	for _, r := range text {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

func eligibleGlossText(text string) bool {
	count := 0
	for _, r := range text {
		count++
		if !isHan(r) {
			return false
		}
	}
	return count >= 2 && count <= maxGlossCandidateChars
}

func isHan(r rune) bool {
	return (r >= 0x3400 && r <= 0x4DBF) ||
		(r >= 0x4E00 && r <= 0x9FFF) ||
		(r >= 0xF900 && r <= 0xFAFF) ||
		(r >= 0x20000 && r <= 0x2FA1F)
}

func glossPiecesToAsk(texts []string) []string {
	asked := make([]string, 0)
	seen := make(map[string]struct{})
	for _, text := range texts {
		chars := []rune(text)
		for start := range chars {
			maxLength := maxGlossWordChars
			if remaining := len(chars) - start; remaining < maxLength {
				maxLength = remaining
			}
			for length := 1; length <= maxLength; length++ {
				piece := string(chars[start : start+length])
				if _, exists := seen[piece]; exists {
					continue
				}
				seen[piece] = struct{}{}
				asked = append(asked, piece)
			}
		}
	}
	return asked
}

func firstGlossPhrase(gloss string) string {
	phrase := gloss
	if index := strings.IndexByte(phrase, ';'); index >= 0 {
		phrase = phrase[:index]
	}
	if index := strings.IndexByte(phrase, ','); index >= 0 {
		phrase = phrase[:index]
	}
	phrase = strings.TrimSpace(phrase)
	var plain strings.Builder
	depth := 0
	for _, r := range phrase {
		switch {
		case r == '(':
			depth++
		case r == ')':
			if depth > 0 {
				depth--
			}
		case depth == 0:
			plain.WriteRune(r)
		}
	}
	result := strings.Join(strings.Fields(plain.String()), " ")
	if result == "" {
		return phrase
	}
	return result
}

func renderGloss(text string, known map[string]string) string {
	chars := []rune(text)
	type piece struct {
		text  string
		gloss string
	}
	pieces := make([]piece, 0, len(chars))
	start := 0
	for start < len(chars) {
		found := false
		maxLength := maxGlossWordChars
		if remaining := len(chars) - start; remaining < maxLength {
			maxLength = remaining
		}
		for length := maxLength; length >= 1; length-- {
			word := string(chars[start : start+length])
			gloss, ok := learnerGlosses[word]
			if !ok {
				gloss, ok = known[word]
				if ok {
					gloss = firstGlossPhrase(gloss)
				}
			}
			if !ok {
				continue
			}
			pieces = append(pieces, piece{text: word, gloss: gloss})
			start += length
			found = true
			break
		}
		if !found {
			pieces = append(pieces, piece{text: string(chars[start])})
			start++
		}
	}
	glossed := 0
	for _, item := range pieces {
		if item.gloss != "" {
			glossed++
		}
	}
	if glossed < 2 || len(pieces) > maxGlossPieces {
		return ""
	}
	parts := make([]string, len(pieces))
	for index, item := range pieces {
		if item.gloss == "" {
			parts[index] = item.text
		} else {
			parts[index] = item.text + " " + item.gloss
		}
	}
	return strings.Join(parts, " · ")
}
