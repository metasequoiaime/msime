package sync

import (
	"encoding/json"
	"strings"

	"msime/core/base/sjson"
)

type WordKey struct {
	Kind string
	Code string
	Word string
}

// IsSyncedKind 返回 WebDAV 日志这一版实际接受的词库类别。
// 新世纪五笔可以作为本机词条存在，但尚未加入跨设备同步。
func IsSyncedKind(kind string) bool {
	switch kind {
	case "pinyin", "cantonese", "english", "quick", "wubi", "wubi98":
		return true
	default:
		return false
	}
}

func ValidWordKey(key WordKey) bool {
	if len(key.Code) > 512 || key.Word == "" || len(key.Word) > 4096 || strings.IndexFunc(key.Word, func(r rune) bool {
		return r < 0x20 && !(key.Kind == "quick" && (r == '\n' || r == '\t')) || r == 0x7f
	}) >= 0 {
		return false
	}
	var codeOK bool
	switch key.Kind {
	case "pinyin":
		codeOK = key.Code != "" && strings.IndexFunc(key.Code, func(r rune) bool { return !(r >= 'a' && r <= 'z' || r == '\'') }) < 0 && !strings.HasPrefix(key.Code, "'") && !strings.HasSuffix(key.Code, "'") && !strings.Contains(key.Code, "''")
	case "cantonese":
		codeOK = key.Code != "" && strings.IndexFunc(key.Code, func(r rune) bool { return !(r >= 'a' && r <= 'z' || r == ' ') }) < 0 && !strings.HasPrefix(key.Code, " ") && !strings.HasSuffix(key.Code, " ") && !strings.Contains(key.Code, "  ")
		if codeOK {
			for _, syllable := range strings.Split(key.Code, " ") {
				if len(syllable) == 0 || len(syllable) > 8 {
					codeOK = false
					break
				}
			}
		}
	case "wubi", "wubi98", "wubixsj":
		codeOK = len(key.Code) > 0 && len(key.Code) <= 4
		for _, ch := range key.Code {
			if ch < 'a' || ch > 'z' {
				codeOK = false
			}
		}
	case "quick":
		codeOK = len(key.Code) > 0 && len(key.Code) <= 32
		for _, ch := range key.Code {
			if !(ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9') {
				codeOK = false
			}
		}
	case "english":
		codeOK = len(key.Code) > 0 && len(key.Code) <= 64
		for _, ch := range key.Code {
			if !(ch >= 'a' && ch <= 'z' || ch == '-' || ch == '\'') {
				codeOK = false
			}
		}
	default:
		return false
	}
	return codeOK
}

// ParseWordKeyTuple 解析状态文件里的 [类别, 编码, 词] 元组。
func ParseWordKeyTuple(tuple []json.RawMessage) (WordKey, bool) {
	if len(tuple) != 3 {
		return WordKey{}, false
	}
	var values [3]string
	for index := range tuple {
		if sjson.Unmarshal(tuple[index], &values[index]) != nil {
			return WordKey{}, false
		}
	}
	key := WordKey{Kind: values[0], Code: values[1], Word: values[2]}
	return key, ValidWordKey(key)
}
