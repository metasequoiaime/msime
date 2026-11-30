package ninekey

import (
	"sort"

	"msime/core/prefs"
)

var initialUnits = []string{"b", "p", "m", "f", "d", "t", "n", "l", "g", "k", "h", "j", "q", "x", "r", "z", "c", "s", "y", "w", "zh", "ch", "sh"}
var finalUnits = []string{"a", "o", "e", "i", "u", "v", "ai", "ei", "ui", "ao", "ou", "iu", "ie", "ve", "ue", "an", "en", "in", "un", "ang", "eng", "ing", "ong", "ia", "ua", "uo", "uai", "ian", "uan", "iao", "iang", "uang", "iong"}
var zeroInitialUnits = []string{"a", "ai", "an", "ang", "ao", "e", "ei", "en", "eng", "er", "o", "ou"}
var digitOrder = []byte("1234567890")

// Layout 是九键双拼编辑器需要的有效方案、问题和键面投影。
type Layout struct {
	Effective prefs.NineKeyShuangpinProfile `json:"effective"`
	Table     prefs.ShuangpinCustomProfile  `json:"table"`
	Problem   *Problem                      `json:"problem"`
	Keys      []KeyFace                     `json:"keys"`
}

// Problem 是自定义九键双拼表的第一处结构化错误。
type Problem struct {
	Kind   string  `json:"kind"`
	Part   *string `json:"part,omitempty"`
	Unit   *string `json:"unit,omitempty"`
	Key    *string `json:"key,omitempty"`
	Code   *string `json:"code,omitempty"`
	First  *string `json:"first,omitempty"`
	Second *string `json:"second,omitempty"`
}

// KeyFace 是一个实际使用的数字键上的声母、韵母和零声母标记。
type KeyFace struct {
	Key         string   `json:"key"`
	Initials    []string `json:"initials"`
	Finals      []string `json:"finals"`
	ZeroInitial bool     `json:"zero_initial"`
}

// Resolve 按 Rust 的宿主查询规则解析内置或自定义方案。
func Resolve(profile prefs.NineKeyShuangpinProfile, custom prefs.ShuangpinCustomProfile) Layout {
	table, builtin := builtinTable(profile)
	if !builtin {
		table = copyTable(custom)
	}
	problem := validate(table)
	effective := profile
	if profile == prefs.NineKeyShuangpinCustom && problem != nil {
		effective = prefs.NineKeyShuangpinMigala3
		table, _ = builtinTable(effective)
	}
	return Layout{Effective: effective, Table: table, Problem: problem, Keys: keyFaces(table)}
}

func builtinTable(profile prefs.NineKeyShuangpinProfile) (prefs.ShuangpinCustomProfile, bool) {
	var initials, finals map[string]string
	var zeroKey, erKey string
	switch profile {
	case prefs.NineKeyShuangpinMigala2:
		initials, finals, zeroKey, erKey = migala2Initials, migala2Finals, migala2ZeroInitialKey, migala2ErKey
	case prefs.NineKeyShuangpinMigala3:
		initials, finals, zeroKey, erKey = migala3Initials, migala3Finals, migala3ZeroInitialKey, migala3ErKey
	case prefs.NineKeyShuangpinGushi2Low:
		initials, finals, zeroKey, erKey = gushi2LowInitials, gushi2LowFinals, gushi2LowZeroInitialKey, gushi2LowErKey
	default:
		return prefs.ShuangpinCustomProfile{}, false
	}
	zero := make(map[string]string, len(zeroInitialUnits))
	for _, unit := range zeroInitialUnits {
		key := erKey
		if unit != "er" {
			key = finals[unit]
		}
		zero[unit] = zeroKey + key
	}
	return prefs.ShuangpinCustomProfile{Initials: cloneMap(initials), Finals: cloneMap(finals), ZeroInitials: zero}, true
}

func copyTable(table prefs.ShuangpinCustomProfile) prefs.ShuangpinCustomProfile {
	return prefs.ShuangpinCustomProfile{Initials: cloneMap(table.Initials), Finals: cloneMap(table.Finals), ZeroInitials: cloneMap(table.ZeroInitials)}
}

func cloneMap(source map[string]string) map[string]string {
	if source == nil {
		return map[string]string{}
	}
	copy := make(map[string]string, len(source))
	for key, value := range source {
		copy[key] = value
	}
	return copy
}

func validate(table prefs.ShuangpinCustomProfile) *Problem {
	if problem := validatePart("initials", table.Initials, initialUnits, 1); problem != nil {
		return problem
	}
	if problem := validatePart("finals", table.Finals, finalUnits, 1); problem != nil {
		return problem
	}
	if problem := validatePart("zero_initials", table.ZeroInitials, zeroInitialUnits, 2); problem != nil {
		return problem
	}
	return nil
}

func validatePart(part string, entries map[string]string, units []string, keyLength int) *Problem {
	known := make(map[string]bool, len(units))
	for _, unit := range units {
		known[unit] = true
	}
	keys := make([]string, 0, len(entries))
	for unit := range entries {
		keys = append(keys, unit)
	}
	sort.Strings(keys)
	for _, unit := range keys {
		key := entries[unit]
		if !known[unit] {
			return &Problem{Kind: "unknown_unit", Part: stringPtr(part), Unit: stringPtr(unit)}
		}
		if len(key) != keyLength || !allDigits(key) {
			return &Problem{Kind: "invalid_key", Part: stringPtr(part), Unit: stringPtr(unit), Key: stringPtr(key)}
		}
	}
	for _, unit := range units {
		if _, ok := entries[unit]; !ok {
			return &Problem{Kind: "missing_unit", Part: stringPtr(part), Unit: stringPtr(unit)}
		}
	}
	return nil
}

func allDigits(value string) bool {
	for index := 0; index < len(value); index++ {
		if value[index] < '0' || value[index] > '9' {
			return false
		}
	}
	return true
}

func keyFaces(table prefs.ShuangpinCustomProfile) []KeyFace {
	used := make(map[byte]bool)
	for _, key := range table.Initials {
		if len(key) == 1 {
			used[key[0]] = true
		}
	}
	for _, key := range table.Finals {
		if len(key) == 1 {
			used[key[0]] = true
		}
	}
	zero := make(map[byte]bool)
	for _, key := range table.ZeroInitials {
		if len(key) == 2 {
			used[key[0]] = true
			zero[key[0]] = true
		}
	}
	faces := make([]KeyFace, 0, len(digitOrder))
	for _, digit := range digitOrder {
		if !used[digit] {
			continue
		}
		initials := make([]string, 0)
		for unit, key := range table.Initials {
			if key == string(digit) {
				initials = append(initials, unit)
			}
		}
		sort.Slice(initials, func(i, j int) bool {
			if len(initials[i]) != len(initials[j]) {
				return len(initials[i]) < len(initials[j])
			}
			return initials[i] < initials[j]
		})
		finals := make([]string, 0)
		for _, unit := range finalUnits {
			if table.Finals[unit] == string(digit) {
				if unit[0] == 'v' {
					unit = "ü" + unit[1:]
				}
				finals = append(finals, unit)
			}
		}
		faces = append(faces, KeyFace{Key: string(digit), Initials: initials, Finals: finals, ZeroInitial: zero[digit]})
	}
	return faces
}

func stringPtr(value string) *string { return &value }

var migala2Initials = map[string]string{
	"b":  "2",
	"p":  "7",
	"m":  "6",
	"f":  "3",
	"d":  "3",
	"t":  "8",
	"n":  "6",
	"l":  "5",
	"g":  "4",
	"k":  "5",
	"h":  "4",
	"j":  "5",
	"q":  "7",
	"x":  "9",
	"r":  "7",
	"z":  "9",
	"c":  "2",
	"s":  "7",
	"y":  "9",
	"w":  "9",
	"zh": "8",
	"ch": "5",
	"sh": "8",
}
var migala2Finals = map[string]string{
	"a":    "2",
	"o":    "6",
	"e":    "3",
	"i":    "4",
	"u":    "8",
	"v":    "8",
	"ai":   "2",
	"ei":   "3",
	"ui":   "9",
	"ao":   "2",
	"ou":   "6",
	"iu":   "1",
	"ie":   "1",
	"ve":   "9",
	"ue":   "9",
	"an":   "2",
	"en":   "3",
	"in":   "1",
	"un":   "9",
	"ang":  "5",
	"eng":  "5",
	"ing":  "4",
	"ong":  "5",
	"ia":   "1",
	"ua":   "9",
	"uo":   "9",
	"uai":  "8",
	"ian":  "4",
	"uan":  "8",
	"iao":  "4",
	"iang": "7",
	"uang": "7",
	"iong": "7",
}

const migala2ZeroInitialKey = "6"
const migala2ErKey = "3"

var migala3Initials = map[string]string{
	"b":  "2",
	"p":  "7",
	"m":  "6",
	"f":  "3",
	"d":  "3",
	"t":  "8",
	"n":  "6",
	"l":  "5",
	"g":  "4",
	"k":  "5",
	"h":  "4",
	"j":  "5",
	"q":  "7",
	"x":  "9",
	"r":  "4",
	"z":  "9",
	"c":  "2",
	"s":  "7",
	"y":  "9",
	"w":  "9",
	"zh": "8",
	"ch": "3",
	"sh": "8",
}
var migala3Finals = map[string]string{
	"a":    "2",
	"o":    "6",
	"e":    "3",
	"i":    "4",
	"u":    "0",
	"v":    "0",
	"ai":   "2",
	"ei":   "0",
	"ui":   "6",
	"ao":   "7",
	"ou":   "1",
	"iu":   "8",
	"ie":   "4",
	"ve":   "3",
	"ue":   "3",
	"an":   "5",
	"en":   "3",
	"in":   "6",
	"un":   "8",
	"ang":  "5",
	"eng":  "8",
	"ing":  "1",
	"ong":  "1",
	"ia":   "4",
	"ua":   "9",
	"uo":   "6",
	"uai":  "9",
	"ian":  "9",
	"uan":  "7",
	"iao":  "9",
	"iang": "2",
	"uang": "4",
	"iong": "6",
}

const migala3ZeroInitialKey = "2"
const migala3ErKey = "3"

var gushi2LowInitials = map[string]string{
	"b":  "2",
	"p":  "7",
	"m":  "6",
	"f":  "3",
	"d":  "3",
	"t":  "8",
	"n":  "6",
	"l":  "5",
	"g":  "4",
	"k":  "5",
	"h":  "4",
	"j":  "5",
	"q":  "7",
	"x":  "9",
	"r":  "7",
	"z":  "9",
	"c":  "2",
	"s":  "7",
	"y":  "9",
	"w":  "9",
	"zh": "8",
	"ch": "3",
	"sh": "8",
}
var gushi2LowFinals = map[string]string{
	"a":    "2",
	"o":    "6",
	"e":    "3",
	"i":    "4",
	"u":    "8",
	"v":    "8",
	"ai":   "2",
	"ei":   "3",
	"ui":   "8",
	"ao":   "7",
	"ou":   "1",
	"iu":   "4",
	"ie":   "4",
	"ve":   "8",
	"ue":   "8",
	"an":   "5",
	"en":   "3",
	"in":   "0",
	"un":   "6",
	"ang":  "5",
	"eng":  "0",
	"ing":  "0",
	"ong":  "1",
	"ia":   "4",
	"ua":   "9",
	"uo":   "6",
	"uai":  "9",
	"ian":  "9",
	"uan":  "7",
	"iao":  "9",
	"iang": "9",
	"uang": "7",
	"iong": "1",
}

const gushi2LowZeroInitialKey = "2"
const gushi2LowErKey = "3"
