package catalog

import (
	"msime/core/base/text"
	"msime/core/theme"
)

// IsExternalID 判断名字是否可以作为外部候选皮肤目录名。
// 全局主题、Windows 内置外观和内置外观的 default 目录不能被用户包占用。
func IsExternalID(id string) bool {
	if !text.SafeID(id) {
		return false
	}
	if _, ok := theme.FromID(id); ok {
		return false
	}
	for _, reserved := range []string{
		"fluent",
		"wechat",
		"wechat_scroll",
		"graphite",
		"willow_green",
		"autumn_osmanthus",
		"microsoft",
		"canvas",
		"default",
	} {
		if id == reserved {
			return false
		}
	}
	return true
}
