// SPDX-License-Identifier: MPL-2.0

package msimeengine

import "runtime"

type dictionaryHansFunctions struct {
	entries func(*byte, uintptr, *byte, uintptr, **byte) int32
}

var dictionaryHansGroup = registerGroup(&group{
	name:  "dictionary_hans",
	minor: 12,
	table: func() (any, []groupSymbol) {
		table := new(dictionaryHansFunctions)
		return table, []groupSymbol{{"msime_engine_dictionary_hans_entries", &table.entries}}
	},
})

// DictionaryHansEntries 将纯汉字文本转换为可导入的拼音词条。
func (l *Library) DictionaryHansEntries(text []byte, resources string) ([]byte, error) {
	table, err := groupTable[*dictionaryHansFunctions](l, dictionaryHansGroup, "msime_engine_dictionary_hans_entries")
	if err != nil {
		return nil, err
	}
	resourcesBytes := []byte(resources)
	var out *byte
	err = l.call("msime_engine_dictionary_hans_entries", func() int32 {
		return table.entries(bytesData(text), uintptr(len(text)), bytesData(resourcesBytes), uintptr(len(resourcesBytes)), &out)
	})
	runtime.KeepAlive(text)
	runtime.KeepAlive(resourcesBytes)
	if err != nil {
		return nil, err
	}
	return []byte(l.takeString(out)), nil
}
