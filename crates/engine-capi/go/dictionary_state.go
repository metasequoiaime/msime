// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"runtime"
)

type dictionaryStateFunctions struct {
	revision func(*cPaths, **byte) int32
}

var dictionaryStateGroup = registerGroup(&group{
	name:  "dictionary_state",
	minor: 4,
	table: func() (any, []groupSymbol) {
		table := new(dictionaryStateFunctions)
		return table, []groupSymbol{
			{"msime_engine_dictionary_state_revision", &table.revision},
		}
	},
})

// DictionaryStateRevision 返回 Engine 计算的本机词库日志修订号。
func (l *Library) DictionaryStateRevision(paths Paths) (string, error) {
	table, err := groupTable[*dictionaryStateFunctions](l, dictionaryStateGroup, "msime_engine_dictionary_state_revision")
	if err != nil {
		return "", err
	}
	var pinner runtime.Pinner
	defer pinner.Unpin()
	c := paths.c(&pinner)
	var out *byte
	err = l.call("msime_engine_dictionary_state_revision", func() int32 {
		return table.revision(&c, &out)
	})
	if err != nil {
		return "", err
	}
	return l.takeString(out), nil
}
