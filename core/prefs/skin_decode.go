package prefs

import (
	"encoding/json"
	"reflect"
	"strings"
	"sync"

	"msime/core/base/serde"
	"msime/core/base/sjson"
)

// 从现有字段表生成原始值载体，避免再维护一份皮肤字段清单；serde 负责已知字段重复、未知字段跳过和容器默认值，既有类型解码器负责各字段的值。
var touchSkinRawType = sync.OnceValue(func() reflect.Type {
	typeOfDesign := reflect.TypeFor[TouchKeyboardSkinDesign]()
	fields := make([]reflect.StructField, 1, typeOfDesign.NumField()+1)
	fields[0] = reflect.StructField{Name: "_", PkgPath: "msime/core/prefs", Type: reflect.TypeFor[serde.Serde](), Tag: `serde:"TouchKeyboardSkinDesign"`}
	for index := range typeOfDesign.NumField() {
		field := typeOfDesign.Field(index)
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		fields = append(fields, reflect.StructField{Name: field.Name, Type: reflect.TypeFor[json.RawMessage](), Tag: reflect.StructTag(`serde:"` + name + `,default"`)})
	}
	return reflect.StructOf(fields)
})

// DeserializeTouchKeyboardSkinDesign 是账号 ABI 的 serde 入口；文档 JSON 的既有严格读取仍由 UnmarshalJSON 负责。
func DeserializeTouchKeyboardSkinDesign(data []byte) (TouchKeyboardSkinDesign, error) {
	raw := reflect.New(touchSkinRawType())
	if err := serde.Parse(data, raw.Interface()); err != nil {
		return TouchKeyboardSkinDesign{}, err
	}
	design := DefaultTouchKeyboardSkinDesign()
	target := reflect.ValueOf(&design).Elem()
	for index := range target.NumField() {
		value := raw.Elem().Field(index + 1).Bytes()
		if len(value) == 0 {
			continue
		}
		switch target.Type().Field(index).Name {
		case "KeyShape":
			var shape *serdeSkinKeyShape
			if err := serde.Parse(value, &shape); err != nil {
				return TouchKeyboardSkinDesign{}, err
			}
			if shape != nil {
				parsed, _ := ParseTouchSkinKeyShape(string(*shape))
				design.KeyShape = &parsed
			}
			continue
		case "KeyMaterial":
			var material *serdeSkinKeyMaterial
			if err := serde.Parse(value, &material); err != nil {
				return TouchKeyboardSkinDesign{}, err
			}
			if material != nil {
				parsed, _ := ParseTouchSkinKeyMaterial(string(*material))
				design.KeyMaterial = &parsed
			}
			continue
		}
		if err := sjson.Unmarshal(value, target.Field(index).Addr().Interface()); err != nil {
			return TouchKeyboardSkinDesign{}, err
		}
	}
	return design, nil
}

// 单元枚举在 serde 中也接受单键对象；复用原枚举表，文档 JSON 的枚举读取不变。
type serdeSkinKeyShape string

func (serdeSkinKeyShape) SerdeVariants() []string { return enumsTouchSkinKeyShapeCodec.names }

type serdeSkinKeyMaterial string

func (serdeSkinKeyMaterial) SerdeVariants() []string { return enumsTouchSkinKeyMaterialCodec.names }
