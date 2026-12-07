// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"encoding/json"
	"path/filepath"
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
	if result, handled, err := emojiCatalogBoundary(query, resources); handled {
		return result, err
	}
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

type emojiCatalogRequest struct {
	Search                 string `json:"search"`
	Category               string `json:"category"`
	Limit                  *uint8 `json:"limit"`
	Offset                 uint64 `json:"offset"`
	Group                  string `json:"group"`
	ListGroups             bool   `json:"list_groups"`
	ListSymbolGroups       bool   `json:"list_symbol_groups"`
	Parent                 string `json:"parent"`
	Cursor                 bool   `json:"cursor"`
	ListPluginSymbolGroups bool   `json:"list_plugin_symbol_groups"`
}

func emojiCatalogBoundary(query, resources []byte) ([]byte, bool, error) {
	if query == nil || resources == nil {
		return nil, false, nil
	}
	if len(query) > 16_384 || len(resources) > 4_096 || !filepath.IsAbs(string(resources)) {
		return nil, false, nil
	}
	var input emojiCatalogRequest
	if err := json.Unmarshal(query, &input); err != nil {
		return nil, false, nil
	}
	limit := uint8(48)
	if input.Limit != nil {
		limit = *input.Limit
	}
	if limit == 0 {
		return nil, false, nil
	}
	if input.ListPluginSymbolGroups {
		return nil, true, &Error{Function: "msime_engine_emoji_catalog", Status: StatusUnsupported, Message: "plugin symbol groups belong to the host"}
	}
	if input.Parent != "" && input.Category != "symbols" {
		return nil, false, nil
	}
	return nil, false, nil
}

func bytesData(value []byte) *byte {
	if len(value) == 0 {
		return nil
	}
	return (*byte)(unsafe.Pointer(&value[0]))
}
