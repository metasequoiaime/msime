// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"bytes"
	"encoding/json"
	"errors"
	"path/filepath"
	"runtime"
	"strings"
)

type dictionaryHansFunctions struct {
	entries func(*byte, uintptr, *byte, uintptr, **byte) int32
}

var dictionaryHansGroup = registerGroup(&group{
	name:  "dictionary_hans",
	minor: 12,
	table: func() (any, []groupSymbol) {
		table := new(dictionaryHansFunctions)
		return table, []groupSymbol{{"msime_engine_dictionary_hans_entries", &table.entries}}
	},
})

// DictionaryHansEntries 将纯汉字文本转换为可导入的拼音词条。
func (l *Library) DictionaryHansEntries(text []byte, resources string) ([]byte, error) {
	if table, err := groupTable[*dictionaryHansLookupFunctions](l, dictionaryHansLookupGroup, "msime_engine_dictionary_hans_lookup"); err == nil {
		return l.dictionaryHansGo(text, resources, table)
	} else if !errors.Is(err, StatusUnsupported) {
		return nil, err
	}
	table, err := groupTable[*dictionaryHansFunctions](l, dictionaryHansGroup, "msime_engine_dictionary_hans_entries")
	if err != nil {
		return nil, err
	}
	resourcesBytes := []byte(resources)
	var out *byte
	err = l.call("msime_engine_dictionary_hans_entries", func() int32 {
		return table.entries(bytesData(text), uintptr(len(text)), bytesData(resourcesBytes), uintptr(len(resourcesBytes)), &out)
	})
	runtime.KeepAlive(text)
	runtime.KeepAlive(resourcesBytes)
	if err != nil {
		return nil, err
	}
	return []byte(l.takeString(out)), nil
}

type dictionaryHansLookupFunctions struct {
	lookup func(*byte, uintptr, *byte, uintptr, **byte) int32
}

var dictionaryHansLookupGroup = registerGroup(&group{
	name:  "dictionary_hans_lookup",
	minor: 27,
	table: func() (any, []groupSymbol) {
		table := new(dictionaryHansLookupFunctions)
		return table, []groupSymbol{{"msime_engine_dictionary_hans_lookup", &table.lookup}}
	},
})

type dictionaryHansEntry struct {
	Kind   string `json:"kind"`
	Key    string `json:"key"`
	Value  string `json:"value"`
	Weight int64  `json:"weight"`
}

type dictionaryHansResponse struct {
	Entries []dictionaryHansEntry `json:"entries"`
}

func (l *Library) dictionaryHansGo(text []byte, resources string, table *dictionaryHansLookupFunctions) ([]byte, error) {
	if text == nil || len(text) == 0 || len(text) > 1_048_576 || len(resources) == 0 || len(resources) > 4_096 || !filepath.IsAbs(resources) {
		return nil, &Error{Function: "msime_engine_dictionary_hans_entries", Status: StatusInvalidArgument, Message: "invalid dictionary import"}
	}
	if bytes.IndexByte(text, 0) >= 0 {
		return nil, &Error{Function: "msime_engine_dictionary_hans_entries", Status: StatusInvalidArgument, Message: "invalid dictionary import"}
	}
	for _, r := range string(text) {
		if r < 0x20 && r != '\n' && r != '\r' {
			return nil, &Error{Function: "msime_engine_dictionary_hans_entries", Status: StatusInvalidArgument, Message: "invalid dictionary import"}
		}
	}
	lines := strings.Split(strings.ReplaceAll(string(text), "\r\n", "\n"), "\n")
	words := make([]string, 0, len(lines))
	for _, line := range lines {
		word := strings.TrimSpace(line)
		if word == "" || strings.HasPrefix(word, "#") {
			continue
		}
		if len(words) >= 1_000 || len(word) > 1_024 || !allHan(word) {
			return nil, &Error{Function: "msime_engine_dictionary_hans_entries", Status: StatusInvalidArgument, Message: "invalid dictionary import"}
		}
		words = append(words, word)
	}
	if len(words) == 0 {
		return nil, &Error{Function: "msime_engine_dictionary_hans_entries", Status: StatusInvalidArgument, Message: "invalid dictionary import"}
	}
	lookupRequest, err := json.Marshal(struct {
		Words []string `json:"words"`
	}{Words: words})
	if err != nil {
		return nil, err
	}
	resourcesBytes := []byte(resources)
	var output *byte
	err = l.call("msime_engine_dictionary_hans_lookup", func() int32 {
		return table.lookup(bytesData(lookupRequest), uintptr(len(lookupRequest)), bytesData(resourcesBytes), uintptr(len(resourcesBytes)), &output)
	})
	runtime.KeepAlive(lookupRequest)
	runtime.KeepAlive(resourcesBytes)
	if err != nil {
		return nil, err
	}
	var lookup struct {
		Keys []string `json:"keys"`
	}
	if err := json.Unmarshal([]byte(l.takeString(output)), &lookup); err != nil {
		return nil, err
	}
	if len(lookup.Keys) != len(words) {
		return nil, &Error{Function: "msime_engine_dictionary_hans_lookup", Status: StatusFailed, Message: "dictionary pinyin response mismatch"}
	}
	entries := make([]dictionaryHansEntry, len(words))
	for index, word := range words {
		if lookup.Keys[index] == "" || len(lookup.Keys[index]) > 256 {
			return nil, &Error{Function: "msime_engine_dictionary_hans_entries", Status: StatusFailed, Message: "dictionary pinyin unavailable"}
		}
		entries[index] = dictionaryHansEntry{Kind: "pinyin", Key: lookup.Keys[index], Value: word, Weight: 10_000}
	}
	return json.Marshal(dictionaryHansResponse{Entries: entries})
}

func allHan(text string) bool {
	if text == "" {
		return false
	}
	for _, r := range text {
		if !((r >= 0x3400 && r <= 0x4DBF) || (r >= 0x4E00 && r <= 0x9FFF) || (r >= 0xF900 && r <= 0xFAFF) || (r >= 0x20000 && r <= 0x2FA1F)) {
			return false
		}
	}
	return true
}
