package prefs

//go:generate go run ./internal/gentyping -in ../../shared/contracts/preferences/typing-fields.json -o typing_gen.go

import (
	"fmt"
	"slices"

	"github.com/go-json-experiment/json/jsontext"

	"msime/core/base/sjson"
)

// TypingField 描述打字子集的一个顶层字段；默认填充和读时迁移仍由 Preferences 的所有者负责，getter 只读取已经加载的快照。
type TypingField struct {
	Key            string
	RustType       string
	GoField        string
	GoType         string
	Opaque         bool
	EngineOptions  []string
	Surfaces       []string
	ReadMigrations []string
}

type typingAccessor struct {
	field TypingField
	read  func(Preferences) (jsontext.Value, error)
}

// TypingFields 按契约顺序返回元数据副本，调用方不能修改生成表。
func TypingFields() []TypingField {
	fields := make([]TypingField, len(typingAccessors))
	for i, a := range typingAccessors {
		fields[i] = a.field
		fields[i].EngineOptions = slices.Clone(a.field.EngineOptions)
		fields[i].Surfaces = slices.Clone(a.field.Surfaces)
		fields[i].ReadMigrations = slices.Clone(a.field.ReadMigrations)
	}
	return fields
}

// TypingProjection 只编码清单中的字段，包括完整 Preferences 在落盘或响应时省略的零值；opaque 字段始终保持原始 JSON 值。
func (p Preferences) TypingProjection() (map[string]jsontext.Value, error) {
	values := make(map[string]jsontext.Value, len(typingAccessors))
	for _, a := range typingAccessors {
		value, err := a.read(p)
		if err != nil {
			return nil, fmt.Errorf("typing field %s: %w", a.field.Key, err)
		}
		values[a.field.Key] = value
	}
	return values, nil
}

func typingJSON(value any) (jsontext.Value, error) {
	encoded, err := sjson.Marshal(value)
	return jsontext.Value(encoded), err
}
