// SPDX-License-Identifier: MPL-2.0

package msimeengine

import "runtime"

type handwritingFunctions struct {
	local func(*byte, uintptr, *byte, uintptr, **byte) int32
}

var handwritingGroup = registerGroup(&group{
	name:  "handwriting",
	minor: 9,
	table: func() (any, []groupSymbol) {
		table := new(handwritingFunctions)
		return table, []groupSymbol{{"msime_engine_handwriting_local", &table.local}}
	},
})

// HandwritingLocal 对一个笔画单元执行 Engine 的离线手写识别。
func (l *Library) HandwritingLocal(request []byte, model string) ([]byte, error) {
	table, err := groupTable[*handwritingFunctions](l, handwritingGroup, "msime_engine_handwriting_local")
	if err != nil {
		return nil, err
	}
	modelBytes := []byte(model)
	var out *byte
	err = l.call("msime_engine_handwriting_local", func() int32 {
		return table.local(bytesData(request), uintptr(len(request)), bytesData(modelBytes), uintptr(len(modelBytes)), &out)
	})
	runtime.KeepAlive(request)
	runtime.KeepAlive(modelBytes)
	if err != nil {
		return nil, err
	}
	return []byte(l.takeString(out)), nil
}
