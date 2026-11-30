// Package publication 提供社区作品名称、简介和发布建议字段的规则。
package publication

import (
	"strings"
	"unicode/utf8"

	"msime/core/base/text"
)

func ValidName(value string, maximum int) bool {
	return value != "" && strings.TrimSpace(value) == value && text.IsBoundedChars(value, maximum)
}

func ValidDescription(value string) bool {
	return utf8.RuneCountInString(value) <= 280 && !text.HasDisallowedControlWithAllowed(value, []rune{'\n', '\t'})
}

// SuggestedFields 按字符数截取后再去空白，名称无效时取回退 id。
func SuggestedFields(name string, description *string, fallbackID string) (string, string) {
	name = strings.TrimSpace(firstCharacters(name, 32))
	if !ValidName(name, 32) {
		name = firstCharacters(fallbackID, 32)
	}
	value := ""
	if description != nil {
		value = strings.TrimSpace(firstCharacters(*description, 280))
		if !ValidDescription(value) {
			value = ""
		}
	}
	return name, value
}

func firstCharacters(value string, count int) string {
	for index := range value {
		if count == 0 {
			return value[:index]
		}
		count--
	}
	return value
}
