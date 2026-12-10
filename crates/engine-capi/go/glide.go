// SPDX-License-Identifier: MPL-2.0

package msimeengine

import "runtime"

type glideFunctions struct {
	query func(uintptr, *byte, uintptr, *cInputResult) int32
}

var glideGroup = registerGroup(&group{
	name:  "glide",
	minor: 29,
	table: func() (any, []groupSymbol) {
		table := new(glideFunctions)
		return table, []groupSymbol{{"msime_engine_input_glide", &table.query}}
	},
})

// Glide 派发一笔滑行输入，request 沿用 Android 滑行策略生成的 JSON。
func (s *InputSession) Glide(request []byte) (InputResult, error) {
	table, err := groupTable[*glideFunctions](s.lib, glideGroup, "msime_engine_input_glide")
	if err != nil {
		return InputResult{}, err
	}
	payload := string(request)
	value, callErr := s.result("msime_engine_input_glide", func(handle uintptr, result *cInputResult) int32 {
		return table.query(handle, stringData(payload), uintptr(len(payload)), result)
	})
	runtime.KeepAlive(payload)
	return value, callErr
}
