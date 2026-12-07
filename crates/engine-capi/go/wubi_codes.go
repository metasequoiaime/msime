// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"runtime"
	"unicode"
)

type wubiCodesFunctions struct {
	lookup func(*cPaths, *byte, uintptr, **byte) int32
}

var wubiCodesGroup = registerGroup(&group{
	name:  "wubi_codes",
	minor: 13,
	table: func() (any, []groupSymbol) {
		table := new(wubiCodesFunctions)
		return table, []groupSymbol{{"msime_engine_wubi_codes", &table.lookup}}
	},
})

// WubiCodes 查询 Engine 当前码表中的五笔编码，返回与 dictionary 的 wubi_codes 操作相同的 JSON。
func (l *Library) WubiCodes(paths Paths, text string) ([]byte, error) {
	if err := wubiCodesTextBoundary(text); err != nil {
		return nil, err
	}
	table, err := groupTable[*wubiCodesFunctions](l, wubiCodesGroup, "msime_engine_wubi_codes")
	if err != nil {
		return nil, err
	}
	var pinner runtime.Pinner
	defer pinner.Unpin()
	c := paths.c(&pinner)
	var out *byte
	err = l.call("msime_engine_wubi_codes", func() int32 {
		return table.lookup(&c, stringData(text), uintptr(len(text)), &out)
	})
	runtime.KeepAlive(text)
	if err != nil {
		return nil, err
	}
	return []byte(l.takeString(out)), nil
}

func wubiCodesTextBoundary(text string) error {
	if len(text) > 4*1024 {
		return &Error{Function: "msime_engine_wubi_codes", Status: StatusInvalidArgument, Message: "invalid wubi lookup"}
	}
	for _, r := range text {
		if unicode.IsControl(r) {
			return &Error{Function: "msime_engine_wubi_codes", Status: StatusInvalidArgument, Message: "invalid wubi lookup"}
		}
	}
	return nil
}
