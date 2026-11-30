// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"encoding/json"
	"runtime"
)

var dictionaryReadGroup = registerGroup(&group{
	name: "dictionary_read", minor: 19,
	table: func() (any, []groupSymbol) {
		table := new(dictionaryRequestFunctions)
		return table, []groupSymbol{{"msime_engine_dictionary_read", &table.request}}
	},
})

// DictionaryReadPaths 在四个目录与方案集合上补充已由宿主解析的可选词库路径。
type DictionaryReadPaths struct {
	DictionaryRequestPaths
	JapaneseDictionary  string `json:"japanese_dictionary"`
	CantoneseDictionary string `json:"cantonese_dictionary"`
	ZhuyinDictionary    string `json:"zhuyin_dictionary"`
	StrokeDictionary    string `json:"stroke_dictionary"`
	WubiDictionary      string `json:"wubi_dictionary"`
}

// DictionaryRead 只调用 ABI 1.19 的分页原语；旧库明确 Unsupported，不重放旧请求。
func (l *Library) DictionaryRead(paths DictionaryReadPaths, request []byte) ([]byte, error) {
	table, err := groupTable[*dictionaryRequestFunctions](l, dictionaryReadGroup, "msime_engine_dictionary_read")
	if err != nil {
		return nil, err
	}
	return l.dictionaryRead(table, paths, request)
}

func (l *Library) dictionaryRead(table *dictionaryRequestFunctions, paths DictionaryReadPaths, request []byte) ([]byte, error) {
	encoded, err := json.Marshal(paths)
	if err != nil {
		return nil, err
	}
	var out *byte
	err = l.call("msime_engine_dictionary_read", func() int32 {
		return table.request(bytesData(encoded), uintptr(len(encoded)), bytesData(request), uintptr(len(request)), &out)
	})
	runtime.KeepAlive(encoded)
	runtime.KeepAlive(request)
	if err != nil {
		return nil, err
	}
	return []byte(l.takeString(out)), nil
}
