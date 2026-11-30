// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"encoding/json"
	"runtime"
)

type dictionaryRequestFunctions struct {
	request func(*byte, uintptr, *byte, uintptr, **byte) int32
}

var dictionaryRequestGroup = registerGroup(&group{
	name:  "dictionary_request",
	minor: 14,
	table: func() (any, []groupSymbol) {
		table := new(dictionaryRequestFunctions)
		return table, []groupSymbol{{"msime_engine_dictionary_request", &table.request}}
	},
})

// DictionaryRequestPaths 是词库请求使用的四个根目录和启用方案集合。
type DictionaryRequestPaths struct {
	Resources      string   `json:"resources"`
	UserData       string   `json:"user_data"`
	Cache          string   `json:"cache"`
	Dictionaries   string   `json:"dictionaries"`
	EnabledSchemes []string `json:"enabled_schemes"`
}

// DictionaryRequest 调用 Engine 的只读词库请求边界，返回请求操作的 JSON 值。
func (l *Library) DictionaryRequest(paths DictionaryRequestPaths, request []byte) ([]byte, error) {
	table, err := groupTable[*dictionaryRequestFunctions](l, dictionaryRequestGroup, "msime_engine_dictionary_request")
	if err != nil {
		return nil, err
	}
	pathsJSON, err := json.Marshal(paths)
	if err != nil {
		return nil, err
	}
	var out *byte
	err = l.call("msime_engine_dictionary_request", func() int32 {
		return table.request(bytesData(pathsJSON), uintptr(len(pathsJSON)), bytesData(request), uintptr(len(request)), &out)
	})
	runtime.KeepAlive(pathsJSON)
	runtime.KeepAlive(request)
	if err != nil {
		return nil, err
	}
	return []byte(l.takeString(out)), nil
}
