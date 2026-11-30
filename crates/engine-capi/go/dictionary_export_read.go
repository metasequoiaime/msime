// SPDX-License-Identifier: MPL-2.0

package msimeengine

import "encoding/json"

// 全库导出追加请求形状，沿用 1.19 的 C 符号与静态表，独立要求 minor 20。
var dictionaryExportReadGroup = registerGroup(&group{
	name: "dictionary_export_read", minor: 20,
	table: func() (any, []groupSymbol) {
		table := new(dictionaryRequestFunctions)
		return table, []groupSymbol{{"msime_engine_dictionary_read", &table.request}}
	},
})

// DictionaryExportRead 按全库顺序读取导出行，不执行计数或按种类筛选。
func (l *Library) DictionaryExportRead(paths DictionaryReadPaths, includeLearned bool, offset, limit uint64) ([]byte, error) {
	table, err := groupTable[*dictionaryRequestFunctions](l, dictionaryExportReadGroup, "msime_engine_dictionary_read")
	if err != nil {
		return nil, err
	}
	request, err := json.Marshal(struct {
		Operation      string `json:"operation"`
		IncludeLearned bool   `json:"include_learned_pinyin"`
		Offset         uint64 `json:"offset"`
		Limit          uint64 `json:"limit"`
	}{"export_all", includeLearned, offset, limit})
	if err != nil {
		return nil, err
	}
	return l.dictionaryRead(table, paths, request)
}
