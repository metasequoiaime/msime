// Package sceltest 按搜狗细胞词库的布局拼出测试用的字节，供各包的测试和差分语料共用。
//
// 拼出来的文件只含解析器要读的部分：文件头、拼音表、词条区和声明的组数与词数。读音表只收各音节一次，
// 与宿主真实导出的文件同样有序；词条区的扩展长度固定为 10 字节，内容不参与解析。
package sceltest

import (
	"encoding/base64"
	"encoding/binary"

	"unicode/utf16"
)

// Group 是一组读音相同、词不同的词条。
type Group struct {
	// Reading 是这组词的拼音，每个音节一项，例如 {"ni", "hao"}。
	Reading []string
	// Words 是这组词，每项至少一个字符。
	Words []string
}

const (
	magic               = 0x40
	groupCountOffset    = 0x120
	entryCountOffset    = 0x124
	nameOffset          = 0x130
	pinyinOffset        = 0x1540
	entriesOffset       = 0x2628
	extensionLength     = 10
	syntheticDictionary = "合成词库"
)

// Build 返回一个能通过 Parse 的细胞词库文件。groups 为空时文件头与拼音表仍然完整，但声明的组数为零。
func Build(groups []Group) []byte {
	table := []string{}
	for _, group := range groups {
		for _, syllable := range group.Reading {
			if syllable == "?" || tableIndex(table, syllable) >= 0 {
				continue
			}
			table = append(table, syllable)
		}
	}
	data := make([]byte, entriesOffset)
	copy(data, []byte{magic, 0x15, 0, 0})
	copy(data[4:], []byte("DCS\x01\x01\x00\x00\x00"))
	binary.LittleEndian.PutUint32(data[groupCountOffset:], uint32(len(groups)))
	entries := 0
	for _, group := range groups {
		entries += len(group.Words)
	}
	binary.LittleEndian.PutUint32(data[entryCountOffset:], uint32(entries))
	copy(data[nameOffset:], utf16Bytes(syntheticDictionary))
	binary.LittleEndian.PutUint32(data[pinyinOffset:], uint32(len(table)))
	position := pinyinOffset + 4
	for index, syllable := range table {
		encoded := utf16Bytes(syllable)
		binary.LittleEndian.PutUint16(data[position:], uint16(index))
		binary.LittleEndian.PutUint16(data[position+2:], uint16(len(encoded)))
		position += 4
		copy(data[position:], encoded)
		position += len(encoded)
	}
	for _, group := range groups {
		data = appendU16(data, uint16(len(group.Words)))
		data = appendU16(data, uint16(len(group.Reading)*2))
		for _, syllable := range group.Reading {
			index := tableIndex(table, syllable)
			if index < 0 {
				// 故意写一个越界的序号：解析器要把它当作读不出读音的一行，而不是失败。
				index = 999
			}
			data = appendU16(data, uint16(index))
		}
		for _, word := range group.Words {
			encoded := utf16Bytes(word)
			data = appendU16(data, uint16(len(encoded)))
			data = append(data, encoded...)
			data = appendU16(data, uint16(extensionLength))
			data = append(data, make([]byte, extensionLength)...)
		}
	}
	return data
}

// Base64 是 Build 的字节的标准 base64，供只接受 `bytes_base64` 的请求使用。
func Base64(groups []Group) string {
	return base64.StdEncoding.EncodeToString(Build(groups))
}

// Empty 是声明零组、拼音表却完整的文件：解析器给出的错误是「没有词条」。
func Empty() []byte {
	data := Build([]Group{{Reading: []string{"ni"}, Words: []string{"你"}}})
	binary.LittleEndian.PutUint32(data[groupCountOffset:], 0)
	return data
}

func appendU16(target []byte, value uint16) []byte {
	var bytes [2]byte
	binary.LittleEndian.PutUint16(bytes[:], value)
	return append(target, bytes[:]...)
}

func utf16Bytes(value string) []byte {
	encoded := make([]byte, 0, len(value)*2)
	for _, unit := range utf16.Encode([]rune(value)) {
		encoded = append(encoded, byte(unit), byte(unit>>8))
	}
	return encoded
}

func tableIndex(values []string, target string) int {
	for index, value := range values {
		if value == target {
			return index
		}
	}
	return -1
}
