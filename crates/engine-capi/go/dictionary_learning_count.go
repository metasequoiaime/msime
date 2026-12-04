// SPDX-License-Identifier: MPL-2.0

package msimeengine

import "runtime"

type dictionaryLearningCountFunctions struct {
	count func(*cPaths, *uint64, *int64) int32
}

var dictionaryLearningCountGroup = registerGroup(&group{
	name:  "dictionary_learning_count",
	minor: 22,
	table: func() (any, []groupSymbol) {
		table := new(dictionaryLearningCountFunctions)
		return table, []groupSymbol{
			{"msime_engine_dictionary_learning_count", &table.count},
		}
	},
})

// DictionaryLearningCount 返回 Engine 计算的学习记录与输入习惯条数。
// habits 为 nil 表示输入习惯日志不可读；学习记录不可读时返回错误。
func (l *Library) DictionaryLearningCount(paths Paths) (count uint64, habits *uint64, err error) {
	table, err := groupTable[*dictionaryLearningCountFunctions](l, dictionaryLearningCountGroup, "msime_engine_dictionary_learning_count")
	if err != nil {
		return 0, nil, err
	}
	var pinner runtime.Pinner
	defer pinner.Unpin()
	c := paths.c(&pinner)
	var rawHabits int64
	err = l.call("msime_engine_dictionary_learning_count", func() int32 {
		return table.count(&c, &count, &rawHabits)
	})
	if err != nil {
		return 0, nil, err
	}
	if rawHabits >= 0 {
		value := uint64(rawHabits)
		habits = &value
	}
	return count, habits, nil
}
