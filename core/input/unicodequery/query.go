// SPDX-License-Identifier: GPL-3.0-only

// Package unicodequery 提供 U 模式的 Unicode 码位查询。
package unicodequery

import (
	"strconv"
)

type Result struct {
	Text   string `json:"text"`
	Pinyin string `json:"pinyin"`
	Weight int    `json:"weight"`
	Source uint32 `json:"source"`
}

// Query 解析可选加号和 1 到 6 位十六进制码位。
func Query(code string) (Result, bool) {
	if len(code) > 0 && code[0] == '+' {
		code = code[1:]
	}
	if len(code) == 0 || len(code) > 6 {
		return Result{}, false
	}
	for index := 0; index < len(code); index++ {
		value := code[index]
		if !((value >= '0' && value <= '9') || (value >= 'a' && value <= 'f') || (value >= 'A' && value <= 'F')) {
			return Result{}, false
		}
	}
	value, err := strconv.ParseUint(code, 16, 32)
	if err != nil || value > 0x10ffff || value >= 0xd800 && value <= 0xdfff {
		return Result{}, false
	}
	return Result{Text: string(rune(value)), Pinyin: "U+" + upperHex(value), Weight: len(code), Source: 8}, true
}

func upperHex(value uint64) string {
	const digits = "0123456789ABCDEF"
	result := []byte{'0', '0', '0', '0'}
	for index := len(result) - 1; value != 0; index-- {
		if index < 0 {
			result = append([]byte{digits[value&0xf]}, result...)
			value >>= 4
			continue
		}
		result[index] = digits[value&0xf]
		value >>= 4
	}
	return string(result)
}
