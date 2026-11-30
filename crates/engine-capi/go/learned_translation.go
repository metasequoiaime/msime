// SPDX-License-Identifier: MPL-2.0

package msimeengine

import "runtime"

type learnedTranslationFunctions struct {
	query func(*byte, uintptr, **byte) int32
}

var learnedTranslationGroup = registerGroup(&group{
	name:  "learned_translation",
	minor: 11,
	table: func() (any, []groupSymbol) {
		table := new(learnedTranslationFunctions)
		return table, []groupSymbol{{"msime_engine_learned_translation", &table.query}}
	},
})

// LearnedTranslation 查询或写入 Engine 的私有已学习释义。
func (l *Library) LearnedTranslation(request []byte) ([]byte, error) {
	table, err := groupTable[*learnedTranslationFunctions](l, learnedTranslationGroup, "msime_engine_learned_translation")
	if err != nil {
		return nil, err
	}
	var out *byte
	err = l.call("msime_engine_learned_translation", func() int32 {
		return table.query(bytesData(request), uintptr(len(request)), &out)
	})
	runtime.KeepAlive(request)
	if err != nil {
		return nil, err
	}
	return []byte(l.takeString(out)), nil
}
