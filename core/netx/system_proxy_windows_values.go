package netx

import (
	"encoding/binary"
	"slices"
	"strings"
	"unicode/utf16"
)

// windows-registry 0.6.1 的 as_wide 只读取完整的 u16，随后严格解码 UTF-16，只去掉末尾 NUL，保留中间 NUL；GetStringValue 会提前截断，不能用于该契约。编解码交给标准库，并用回转验证拒绝孤立的 UTF-16 代理码元。
func proxyRegistryString(data []byte) (string, bool) {
	units := make([]uint16, len(data)/2)
	if _, err := binary.Decode(data[:len(units)*2], binary.LittleEndian, units); err != nil {
		return "", false
	}
	for len(units) > 0 && units[len(units)-1] == 0 {
		units = units[:len(units)-1]
	}
	runes := utf16.Decode(units)
	if !slices.Equal(utf16.Encode(runes), units) {
		return "", false
	}
	return string(runes), true
}

func proxyWindowsExclusions(value string) string {
	parts := strings.Split(value, ";")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return strings.ReplaceAll(strings.Join(parts, ","), "*.", "")
}
