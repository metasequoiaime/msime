package serde

import (
	"reflect"
	"slices"
	"strings"
)

// 别名只影响字段匹配；共享同一个字段槽、重复检查和缺字段规则，不改 JSON 解析或位置计算。
func deserializeFieldTag(parent reflect.Type, field reflect.StructField, tag string, tagged bool) fieldInfo {
	parts := strings.Split(tag, ",")
	invalid := func() {
		panic("svc: " + parent.String() + "." + field.Name + " needs a serde field name with optional default and alias=name tags")
	}
	if !tagged || parts[0] == "" {
		invalid()
	}
	info := fieldInfo{name: parts[0], names: []string{parts[0]}, optional: field.Type.Kind() == reflect.Pointer}
	for _, option := range parts[1:] {
		if option == "default" && !info.def {
			info.def = true
			continue
		}
		alias, ok := strings.CutPrefix(option, "alias=")
		if !ok || alias == "" {
			invalid()
		}
		info.names = append(info.names, alias)
	}
	// serde_derive 1.0.229 用 BTreeSet 保存每个字段的全部名字。
	slices.Sort(info.names)
	info.names = slices.Compact(info.names)
	return info
}

func (field fieldInfo) matchesName(name string) bool { return slices.Contains(field.names, name) }
