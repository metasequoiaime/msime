// SPDX-License-Identifier: MPL-2.0

package msimeengine

import "runtime"

type pronunciationFunctions struct {
	query func(*byte, uintptr, *byte, uintptr, **byte) int32
}

var pronunciationGroup = registerGroup(&group{
	name:  "pronunciation",
	minor: 8,
	table: func() (any, []groupSymbol) {
		table := new(pronunciationFunctions)
		return table, []groupSymbol{{"msime_engine_pronunciation", &table.query}}
	},
})

// Pronunciation 执行 Engine 的离线读音查询。
func (l *Library) Pronunciation(request []byte, resources string) ([]byte, error) {
	table, err := groupTable[*pronunciationFunctions](l, pronunciationGroup, "msime_engine_pronunciation")
	if err != nil {
		return nil, err
	}
	resourcesBytes := []byte(resources)
	var out *byte
	err = l.call("msime_engine_pronunciation", func() int32 {
		return table.query(bytesData(request), uintptr(len(request)), bytesData(resourcesBytes), uintptr(len(resourcesBytes)), &out)
	})
	runtime.KeepAlive(request)
	runtime.KeepAlive(resourcesBytes)
	if err != nil {
		return nil, err
	}
	return []byte(l.takeString(out)), nil
}
