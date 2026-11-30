// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"runtime"
	"unsafe"
)

type emojiCatalogFunctions struct {
	catalog func(*byte, uintptr, *byte, uintptr, **byte) int32
}

var emojiCatalogGroup = registerGroup(&group{
	name:  "emoji_catalog",
	minor: 6,
	table: func() (any, []groupSymbol) {
		table := new(emojiCatalogFunctions)
		return table, []groupSymbol{{"msime_engine_emoji_catalog", &table.catalog}}
	},
})

// EmojiCatalog 读取 Engine 资源目录中的本地表情、颜文字和符号目录。
func (l *Library) EmojiCatalog(query, resources []byte) ([]byte, error) {
	table, err := groupTable[*emojiCatalogFunctions](l, emojiCatalogGroup, "msime_engine_emoji_catalog")
	if err != nil {
		return nil, err
	}
	var out *byte
	err = l.call("msime_engine_emoji_catalog", func() int32 {
		return table.catalog(bytesData(query), uintptr(len(query)), bytesData(resources), uintptr(len(resources)), &out)
	})
	runtime.KeepAlive(query)
	runtime.KeepAlive(resources)
	if err != nil {
		return nil, err
	}
	return []byte(l.takeString(out)), nil
}

func bytesData(value []byte) *byte {
	if len(value) == 0 {
		return nil
	}
	return (*byte)(unsafe.Pointer(&value[0]))
}
