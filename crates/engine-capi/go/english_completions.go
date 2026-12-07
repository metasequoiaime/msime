// SPDX-License-Identifier: MPL-2.0

package msimeengine

import "runtime"

type englishCompletionsFunctions struct {
	query func(*byte, uintptr, *byte, uintptr, **byte) int32
}

var englishCompletionsGroup = registerGroup(&group{
	name:  "english_completions",
	minor: 7,
	table: func() (any, []groupSymbol) {
		table := new(englishCompletionsFunctions)
		return table, []groupSymbol{{"msime_engine_english_completions", &table.query}}
	},
})

// EnglishCompletions 执行 Engine 的英文补全与纠错查询。
func (l *Library) EnglishCompletions(request []byte, resources string) ([]byte, error) {
	if result, handled, err := englishCanonicalCorrection(request, resources); handled {
		return result, err
	}
	table, err := groupTable[*englishCompletionsFunctions](l, englishCompletionsGroup, "msime_engine_english_completions")
	if err != nil {
		return nil, err
	}
	resourcesBytes := []byte(resources)
	var out *byte
	err = l.call("msime_engine_english_completions", func() int32 {
		return table.query(bytesData(request), uintptr(len(request)), bytesData(resourcesBytes), uintptr(len(resourcesBytes)), &out)
	})
	runtime.KeepAlive(request)
	runtime.KeepAlive(resourcesBytes)
	if err != nil {
		return nil, err
	}
	return []byte(l.takeString(out)), nil
}
