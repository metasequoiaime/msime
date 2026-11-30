package serde

import (
	"encoding/json"
	"reflect"
)

var jsonUnmarshalerType = reflect.TypeFor[json.Unmarshaler]()

// 无派生标记的结构体可复用已有标准 JSON 解码器，例如 untagged 标量枚举；派生结构体的字段规则不受自定义钩子覆盖。
func (d *decoder) customStruct(value reflect.Value) (bool, error) {
	if !reflect.PointerTo(value.Type()).Implements(jsonUnmarshalerType) {
		return false, nil
	}
	for i := range value.Type().NumField() {
		if value.Type().Field(i).Type == reflect.TypeFor[Serde]() {
			return false, nil
		}
	}
	start, err := d.valueStart()
	if err != nil {
		return true, err
	}
	if _, err := d.any(); err != nil {
		return true, err
	}
	decoded := reflect.New(value.Type())
	if err := decoded.Interface().(json.Unmarshaler).UnmarshalJSON(d.s[start:d.i]); err != nil {
		return true, d.fix(custom(err.Error()))
	}
	value.Set(decoded.Elem())
	return true, nil
}
