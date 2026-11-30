package plugins

import (
	"fmt"

	"msime/core/base/serde"
	"msime/core/base/text"
)

type AuthoredKind string

func (AuthoredKind) SerdeVariants() []string {
	return []string{"phrase_table", "command_table", "symbol_set", "wordbook"}
}

type AuthoredPhrase struct {
	_    serde.Serde `serde:"AuthoredPhrase,deny_unknown_fields"`
	Key  string      `serde:"key"`
	Text string      `serde:"text"`
}

type AuthoredCommand struct {
	_        serde.Serde `serde:"AuthoredCommand,deny_unknown_fields"`
	Trigger  string      `serde:"trigger"`
	Title    string      `serde:"title"`
	Template string      `serde:"template"`
}

type AuthoredGroup struct {
	_        serde.Serde `serde:"AuthoredGroup,deny_unknown_fields"`
	Tab      string      `serde:"tab"`
	Title    string      `serde:"title"`
	Keywords *string     `serde:"keywords"`
	Items    []string    `serde:"items"`
}

type AuthoredWord struct {
	_        serde.Serde `serde:"AuthoredWord,deny_unknown_fields"`
	Word     string      `serde:"word"`
	Phonetic *string     `serde:"phonetic"`
	Gloss    string      `serde:"gloss"`
}

// AuthoredPack 的数组指针区分缺失或 null 与空数组；必需字段由 serde 解码器校验。
type AuthoredPack struct {
	_           serde.Serde        `serde:"AuthoredPack,deny_unknown_fields"`
	Kind        AuthoredKind       `serde:"kind"`
	ID          *string            `serde:"id"`
	Name        string             `serde:"name"`
	Version     string             `serde:"version"`
	License     string             `serde:"license"`
	Author      *string            `serde:"author"`
	Description *string            `serde:"description"`
	Phrases     *[]AuthoredPhrase  `serde:"phrases"`
	Commands    *[]AuthoredCommand `serde:"commands"`
	Groups      *[]AuthoredGroup   `serde:"groups"`
	Words       *[]AuthoredWord    `serde:"words"`
}

// CheckAuthored 在创建根目录和获取写锁前检查内容形状及显式 id。
func CheckAuthored(pack *AuthoredPack) error {
	fields := []struct {
		kind    AuthoredKind
		name    string
		present bool
	}{{"phrase_table", "phrases", pack.Phrases != nil}, {"command_table", "commands", pack.Commands != nil}, {"symbol_set", "groups", pack.Groups != nil}, {"wordbook", "words", pack.Words != nil}}
	expected, valid := "", true
	for _, field := range fields {
		if field.kind == pack.Kind {
			expected = field.name
		}
		valid = valid && field.present == (field.kind == pack.Kind)
	}
	if expected == "" || !valid {
		return invalid(fmt.Sprintf("%s 只能带 %s 这一项内容", pack.Kind, expected))
	}
	if pack.ID != nil {
		if !text.SafeID(*pack.ID) {
			return invalid("插件 id 无效")
		}
		if IsBuiltin(Kind(pack.Kind), *pack.ID) {
			return &Error{Code: "plugin_reserved"}
		}
	}
	return nil
}
