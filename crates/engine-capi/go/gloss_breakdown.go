// SPDX-License-Identifier: MPL-2.0

package msimeengine

import "runtime"

type glossBreakdownFunctions struct {
	query func(*byte, uintptr, *byte, uintptr, **byte) int32
}

var glossBreakdownGroup = registerGroup(&group{
	name:  "gloss_breakdown",
	minor: 10,
	table: func() (any, []groupSymbol) {
		table := new(glossBreakdownFunctions)
		return table, []groupSymbol{{"msime_engine_gloss_breakdown", &table.query}}
	},
})

// GlossBreakdown 执行 Engine 的离线中文候选逐词英文释义。
func (l *Library) GlossBreakdown(request []byte, resources string) ([]byte, error) {
	table, err := groupTable[*glossBreakdownFunctions](l, glossBreakdownGroup, "msime_engine_gloss_breakdown")
	if err != nil {
		return nil, err
	}
	resourcesBytes := []byte(resources)
	var out *byte
	err = l.call("msime_engine_gloss_breakdown", func() int32 {
		return table.query(bytesData(request), uintptr(len(request)), bytesData(resourcesBytes), uintptr(len(resourcesBytes)), &out)
	})
	runtime.KeepAlive(request)
	runtime.KeepAlive(resourcesBytes)
	if err != nil {
		return nil, err
	}
	return []byte(l.takeString(out)), nil
}
