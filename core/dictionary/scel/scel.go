// Package scel 解析搜狗细胞词库并生成标准 TSV 文本。
package scel

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"msime/core/base/sjson"
)

const (
	MaxBytes     = 8 * 1024 * 1024
	MaxTextBytes = 16 * 1024 * 1024
	Base64Limit  = ((MaxBytes + 2) / 3) * 4
	requestLimit = Base64Limit + 4096

	groupCountOffset = 0x120
	entryCountOffset = 0x124
	nameOffset       = 0x130
	categoryOffset   = 0x338
	labelBytes       = 520
	pinyinOffset     = 0x1540
	entriesOffset    = 0x2628
	maxPinyinTable   = 512
	maxSyllableBytes = 12
	maxReadingBytes  = 128
	maxWordBytes     = 2048
	maxExtension     = 256
	minGroupBytes    = 12
	labelChars       = 32
)

var magic = []byte{0x40, 0x15, 0, 0}
var version = []byte("DCS\x01\x01\x00\x00\x00")

// Result 是细胞词库转换结果。
type Result struct {
	Name     string `json:"name"`
	Category string `json:"category"`
	Entries  int    `json:"entries"`
	Text     string `json:"text"`
}

// ErrorCode 是转换失败时的稳定错误码。
type ErrorCode string

const (
	Invalid     ErrorCode = "dictionary_scel_invalid"
	Unsupported ErrorCode = "dictionary_scel_unsupported"
	Malformed   ErrorCode = "dictionary_scel_malformed"
	Empty       ErrorCode = "dictionary_scel_empty"
	TooLarge    ErrorCode = "dictionary_too_large"
)

func (e ErrorCode) Error() string { return string(e) }

// Request 将 wire 请求解码并转换成结果。
func Request(params []byte) (Result, error) {
	if len(params) == 0 || len(params) > requestLimit {
		return Result{}, Invalid
	}
	var request struct {
		sjson.DenyUnknownFields
		BytesBase64 *string `json:"bytes_base64"`
	}
	if err := sjson.Unmarshal(params, &request); err != nil || request.BytesBase64 == nil {
		return Result{}, Invalid
	}
	bytesBase64 := *request.BytesBase64
	if len(bytesBase64) > Base64Limit {
		return Result{}, TooLarge
	}
	bytes, err := base64.StdEncoding.DecodeString(bytesBase64)
	if err != nil {
		return Result{}, Invalid
	}
	return Decode(bytes)
}

// Decode 转换一个完整的细胞词库文件。
func Decode(bytes []byte) (Result, error) {
	if len(bytes) > MaxBytes {
		return Result{}, TooLarge
	}
	if len(bytes) < len(magic) || !equalBytes(bytes[:len(magic)], magic) {
		return Result{}, Unsupported
	}
	if len(bytes) < len(magic)+len(version) {
		return Result{}, Malformed
	}
	if !equalBytes(bytes[len(magic):len(magic)+len(version)], version) {
		return Result{}, Unsupported
	}
	if len(bytes) < entriesOffset+4 {
		return Result{}, Malformed
	}
	syllables, err := pinyinTable(bytes)
	if err != nil {
		return Result{}, err
	}
	groups, ok := u32At(bytes, groupCountOffset)
	if !ok {
		return Result{}, Malformed
	}
	if groups == 0 {
		return Result{}, Empty
	}
	remaining := len(bytes) - entriesOffset
	if int(groups) > remaining/minGroupBytes {
		return Result{}, Malformed
	}
	declared, ok := u32At(bytes, entryCountOffset)
	if !ok {
		return Result{}, Malformed
	}
	rows := int(declared)
	if rows > remaining/8 {
		rows = remaining / 8
	}
	capacity := rows * 24
	if capacity > MaxTextBytes {
		capacity = MaxTextBytes
	}
	text := make([]byte, 0, capacity)
	reading := make([]byte, 0, maxReadingBytes*4)
	reader := newReader(bytes, entriesOffset)
	entries := 0
	for range int(groups) {
		words, ok := reader.u16()
		if !ok || words == 0 {
			return Result{}, Malformed
		}
		readingBytes, ok := reader.u16()
		if !ok || readingBytes < 2 || readingBytes > maxReadingBytes || readingBytes%2 != 0 {
			return Result{}, Malformed
		}
		indices, ok := reader.take(int(readingBytes))
		if !ok {
			return Result{}, Malformed
		}
		readable, reading := readReading(indices, syllables, reading)
		for range int(words) {
			wordBytes, ok := reader.u16()
			if !ok || wordBytes < 2 || wordBytes > maxWordBytes || wordBytes%2 != 0 {
				return Result{}, Malformed
			}
			word, ok := reader.take(int(wordBytes))
			if !ok {
				return Result{}, Malformed
			}
			extension, ok := reader.u16()
			if !ok || extension > maxExtension {
				return Result{}, Malformed
			}
			if _, ok := reader.take(int(extension)); !ok {
				return Result{}, Malformed
			}
			text = appendRow(text, word, reading, readable)
			if len(text) > MaxTextBytes {
				return Result{}, TooLarge
			}
			entries++
		}
	}
	return Result{Name: label(bytes, nameOffset), Category: label(bytes, categoryOffset), Entries: entries, Text: string(text)}, nil
}

func pinyinTable(bytes []byte) ([]string, error) {
	count, ok := u32At(bytes, pinyinOffset)
	if !ok || count == 0 || count > maxPinyinTable {
		return nil, Malformed
	}
	if len(bytes) < entriesOffset {
		return nil, Malformed
	}
	reader := newReader(bytes[:entriesOffset], pinyinOffset+4)
	syllables := make([]string, count)
	for range int(count) {
		index, ok := reader.u16()
		if !ok {
			return nil, Malformed
		}
		length, ok := reader.u16()
		if !ok || length < 2 || length > maxSyllableBytes || length%2 != 0 {
			return nil, Malformed
		}
		units, ok := reader.take(int(length))
		if !ok || int(index) >= len(syllables) || syllables[index] != "" {
			return nil, Malformed
		}
		var value strings.Builder
		for offset := 0; offset < len(units); offset += 2 {
			unit := binary.LittleEndian.Uint16(units[offset:])
			if unit > 127 || unit < 'a' || unit > 'z' {
				return nil, Malformed
			}
			value.WriteByte(byte(unit))
		}
		syllables[index] = value.String()
	}
	return syllables, nil
}

func readReading(indices []byte, syllables []string, buffer []byte) (bool, []byte) {
	buffer = buffer[:0]
	for offset := 0; offset < len(indices); offset += 2 {
		index := binary.LittleEndian.Uint16(indices[offset:])
		if int(index) >= len(syllables) {
			return false, buffer
		}
		if len(buffer) > 0 {
			buffer = append(buffer, '\'')
		}
		buffer = append(buffer, syllables[index]...)
	}
	return true, buffer
}

func appendRow(text, word, reading []byte, readable bool) []byte {
	start := len(text)
	wordOK := appendWord(&text, word)
	if !wordOK {
		text = text[:start]
	}
	text = append(text, '\t')
	if readable {
		text = append(text, reading...)
	} else if !wordOK {
		text = append(text, '\'')
	}
	return append(text, '\n')
}

func appendWord(text *[]byte, bytes []byte) bool {
	start := len(*text)
	units := make([]uint16, len(bytes)/2)
	for index := range units {
		units[index] = binary.LittleEndian.Uint16(bytes[index*2:])
	}
	for index := 0; index < len(units); index++ {
		unit := units[index]
		var character rune
		switch {
		case unit >= 0xd800 && unit <= 0xdbff:
			if index+1 >= len(units) || units[index+1] < 0xdc00 || units[index+1] > 0xdfff {
				return false
			}
			character = utf16.Decode([]uint16{unit, units[index+1]})[0]
			index++
		case unit >= 0xdc00 && unit <= 0xdfff:
			return false
		default:
			character = rune(unit)
		}
		if unicode.IsControl(character) || character == '\ufeff' {
			return false
		}
		*text = append(*text, string(character)...)
	}
	word := string((*text)[start:])
	if word == "" {
		return false
	}
	first, _ := utf8.DecodeRuneInString(word)
	last, _ := utf8.DecodeLastRuneInString(word)
	return !unicode.IsSpace(first) && !unicode.IsSpace(last) && first != '#'
}

func label(bytes []byte, offset int) string {
	if offset < 0 || offset+labelBytes > len(bytes) {
		return ""
	}
	region := bytes[offset : offset+labelBytes]
	units := make([]uint16, 0, len(region)/2)
	for index := 0; index+1 < len(region); index += 2 {
		unit := binary.LittleEndian.Uint16(region[index:])
		if unit == 0 {
			break
		}
		units = append(units, unit)
	}
	decoded := string(utf16.Decode(units))
	var filtered []rune
	for _, character := range decoded {
		if !unicode.IsControl(character) {
			filtered = append(filtered, character)
		}
	}
	filtered = []rune(strings.TrimSpace(string(filtered)))
	if len(filtered) > labelChars {
		filtered = filtered[:labelChars]
	}
	return strings.TrimRightFunc(string(filtered), unicode.IsSpace)
}

type reader struct {
	bytes    []byte
	position int
}

func newReader(bytes []byte, position int) *reader { return &reader{bytes: bytes, position: position} }

func (r *reader) take(length int) ([]byte, bool) {
	if length < 0 || r.position < 0 || length > len(r.bytes)-r.position {
		return nil, false
	}
	start := r.position
	r.position += length
	return r.bytes[start:r.position], true
}

func (r *reader) u16() (uint16, bool) {
	bytes, ok := r.take(2)
	if !ok {
		return 0, false
	}
	return binary.LittleEndian.Uint16(bytes), true
}

func u32At(bytes []byte, offset int) (uint32, bool) {
	if offset < 0 || offset+4 > len(bytes) {
		return 0, false
	}
	return binary.LittleEndian.Uint32(bytes[offset:]), true
}

func equalBytes(a, b []byte) bool { return bytes.Equal(a, b) }
