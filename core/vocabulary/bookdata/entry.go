// Package bookdata 定义词书标识和词条的格式约束，不读取插件或词库文件。
package bookdata

import "msime/core/base/text"

const (
	MaxWordChars     = 64
	MaxPhoneticChars = 64
	MaxMeaningChars  = 256
	MaxIDChars       = 64
	MaxNameChars     = 64
	MaxEntries       = 20_000
)

// Entry 保持词书 JSON 的字段名称和顺序，音标允许为空。
type Entry struct {
	Word     string `json:"word"`
	Phonetic string `json:"phonetic"`
	Meaning  string `json:"meaning"`
}

func WordIsValid(value string) bool {
	return value != "" && text.IsBoundedChars(value, MaxWordChars)
}

func (e Entry) IsValid() bool {
	return WordIsValid(e.Word) && text.IsBoundedChars(e.Phonetic, MaxPhoneticChars) && e.Meaning != "" && text.IsBoundedChars(e.Meaning, MaxMeaningChars)
}

// IDIsWellFormed 限制存储键的字符集，保证原生宿主也能接收同一个 id。
func IDIsWellFormed(id string) bool {
	if id == "" || len(id) > MaxIDChars {
		return false
	}
	for i := 0; i < len(id); i++ {
		b := id[i]
		if !(b >= 'a' && b <= 'z') && !(b >= '0' && b <= '9') && b != '-' {
			return false
		}
	}
	return id[0] != '-' && id[len(id)-1] != '-'
}
