package text

import "unicode/utf8"

// LossyUTF8 按 Rust Utf8Chunks 将每个最大非法子序列替换成一个 U+FFFD。
func LossyUTF8(value string) string {
	if utf8.ValidString(value) {
		return value
	}
	out := make([]byte, 0, len(value)+8)
	for i := 0; i < len(value); {
		r, size := utf8.DecodeRuneInString(value[i:])
		if r != utf8.RuneError || size != 1 {
			out = append(out, value[i:i+size]...)
			i += size
			continue
		}
		out = utf8.AppendRune(out, utf8.RuneError)
		i += lossyInvalidPrefix(value[i:])
	}
	return string(out)
}

// lossyInvalidPrefix 返回可以作为一个有效 UTF-8 序列前缀的最大长度。
func lossyInvalidPrefix(value string) int {
	lead := value[0]
	var need int
	low, high := byte(0x80), byte(0xBF)
	switch {
	case lead >= 0xC2 && lead <= 0xDF:
		need = 1
	case lead == 0xE0:
		need, low = 2, 0xA0
	case lead >= 0xE1 && lead <= 0xEC, lead == 0xEE, lead == 0xEF:
		need = 2
	case lead == 0xED:
		need, high = 2, 0x9F
	case lead == 0xF0:
		need, low = 3, 0x90
	case lead >= 0xF1 && lead <= 0xF3:
		need = 3
	case lead == 0xF4:
		need, high = 3, 0x8F
	default:
		return 1
	}
	length := 1
	for length <= need && length < len(value) {
		b := value[length]
		if b < low || b > high {
			break
		}
		low, high = 0x80, 0xBF
		length++
	}
	return length
}
