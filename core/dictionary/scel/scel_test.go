package scel

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"testing"
	"unicode/utf16"
)

type scelGroup struct {
	reading []string
	words   []string
}

func makeScel(groups []scelGroup) []byte {
	table := make([]string, 0)
	for _, group := range groups {
		for _, syllable := range group.reading {
			if syllable == "?" || containsString(table, syllable) {
				continue
			}
			table = append(table, syllable)
		}
	}
	bytes := make([]byte, entriesOffset)
	copy(bytes, append(append([]byte{}, magic...), version...))
	binary.LittleEndian.PutUint32(bytes[groupCountOffset:], uint32(len(groups)))
	entries := 0
	for _, group := range groups {
		entries += len(group.words)
	}
	binary.LittleEndian.PutUint32(bytes[entryCountOffset:], uint32(entries))
	copy(bytes[nameOffset:], utf16Bytes("合成词库"))
	binary.LittleEndian.PutUint32(bytes[pinyinOffset:], uint32(len(table)))
	position := pinyinOffset + 4
	for index, syllable := range table {
		encoded := utf16Bytes(syllable)
		binary.LittleEndian.PutUint16(bytes[position:], uint16(index))
		binary.LittleEndian.PutUint16(bytes[position+2:], uint16(len(encoded)))
		position += 4
		copy(bytes[position:], encoded)
		position += len(encoded)
	}
	for _, group := range groups {
		appendU16(&bytes, uint16(len(group.words)))
		appendU16(&bytes, uint16(len(group.reading)*2))
		for _, syllable := range group.reading {
			index := indexOf(table, syllable)
			if index < 0 {
				index = 999
			}
			appendU16(&bytes, uint16(index))
		}
		for index, word := range group.words {
			encoded := utf16Bytes(word)
			appendU16(&bytes, uint16(len(encoded)))
			bytes = append(bytes, encoded...)
			appendU16(&bytes, 10)
			nonce := make([]byte, 10)
			binary.LittleEndian.PutUint32(nonce, uint32(index+1))
			bytes = append(bytes, nonce...)
		}
	}
	return bytes
}

func appendU16(target *[]byte, value uint16) {
	var bytes [2]byte
	binary.LittleEndian.PutUint16(bytes[:], value)
	*target = append(*target, bytes[:]...)
}

func utf16Bytes(value string) []byte {
	encoded := make([]byte, 0, len(value)*2)
	for _, unit := range utf16.Encode([]rune(value)) {
		encoded = append(encoded, byte(unit), byte(unit>>8))
	}
	return encoded
}

func containsString(values []string, target string) bool { return indexOf(values, target) >= 0 }

func indexOf(values []string, target string) int {
	for index, value := range values {
		if value == target {
			return index
		}
	}
	return -1
}

func TestDecodeConvertsRowsAndKeepsMalformedRowsCounted(t *testing.T) {
	bytes := makeScel([]scelGroup{
		{reading: []string{"ce", "shi"}, words: []string{"测试"}},
		{reading: []string{"shi", "li"}, words: []string{"实例", "事例"}},
		{reading: []string{"?", "jie"}, words: []string{"越界"}},
	})
	got, err := Decode(bytes)
	if err != nil {
		t.Fatal(err)
	}
	want := Result{Name: "合成词库", Entries: 4, Text: "测试\tce'shi\n实例\tshi'li\n事例\tshi'li\n越界\t\n"}
	if got != want {
		t.Fatalf("result = %#v, want %#v", got, want)
	}
}

func TestRequestUsesStableErrorsAndRejectsUnknownFields(t *testing.T) {
	bytes := makeScel([]scelGroup{{reading: []string{"ce"}, words: []string{"测试"}}})
	encoded := base64.StdEncoding.EncodeToString(bytes)
	params, err := json.Marshal(map[string]string{"bytes_base64": encoded})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Request(append(params[:len(params)-1], []byte(`,"extra":true}`)...)); !errors.Is(err, Invalid) {
		t.Fatalf("unknown field error = %v", err)
	}
	for _, test := range []struct {
		name  string
		bytes []byte
		want  ErrorCode
	}{
		{"not scel", []byte("plain"), Unsupported},
		{"truncated", bytes[:len(bytes)-1], Malformed},
		{"empty", func() []byte {
			value := append([]byte(nil), bytes...)
			binary.LittleEndian.PutUint32(value[groupCountOffset:], 0)
			return value
		}(), Empty},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := Decode(test.bytes); err != test.want {
				t.Fatalf("error = %v, want %v", err, test.want)
			}
		})
	}
}

func TestDecodeRejectsUnsupportedVersionAndOversizedText(t *testing.T) {
	bytes := makeScel([]scelGroup{{reading: []string{"ce"}, words: []string{"测试"}}})
	copy(bytes[4:12], []byte("other-v1"))
	if _, err := Decode(bytes); err != Unsupported {
		t.Fatalf("version error = %v", err)
	}
	if _, err := Decode(make([]byte, MaxBytes+1)); err != TooLarge {
		t.Fatalf("size error = %v", err)
	}
}
