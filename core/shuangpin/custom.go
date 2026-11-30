// Package shuangpin 提供设置和输入引擎共用的双拼方案表与无状态校验。
package shuangpin

import (
	"maps"
	"slices"
	"strings"

	"msime/core/prefs"
)

var multiInitials = []string{"zh", "ch", "sh"}

const singleInitials = "bpmfdtnlgkhjqxrzcsyw"

var finals = []string{
	"a", "o", "e", "i", "u", "v", "ai", "ei", "ui", "ao", "ou", "iu", "ie", "ve", "ue", "an", "en",
	"in", "un", "ang", "eng", "ing", "ong", "ia", "ua", "uo", "uai", "ian", "uan", "iao", "iang", "uang", "iong",
}

var zeroInitials = []string{"a", "ai", "an", "ang", "ao", "e", "ei", "en", "eng", "er", "o", "ou"}

// Problem 是设置页定位无效键位或同码冲突所需的数据。
type Problem struct {
	Code   string  `json:"code,omitzero"`
	First  string  `json:"first,omitzero"`
	Key    *string `json:"key,omitzero"`
	Kind   string  `json:"kind"`
	Part   string  `json:"part,omitzero"`
	Second string  `json:"second,omitzero"`
	Unit   *string `json:"unit,omitzero"`
}

// Check 返回首个问题，可用的方案返回 nil。校验过程中不修改或留存用户的表。
func Check(profile prefs.ShuangpinCustomProfile) *Problem {
	initials, problem := checkPart("initials", profile.Initials, multiInitials, 1, false)
	if problem != nil {
		return problem
	}
	finalKeys, problem := checkPart("finals", profile.Finals, finals, 1, true)
	if problem != nil {
		return problem
	}
	zeroKeys, problem := checkPart("zero_initials", profile.ZeroInitials, zeroInitials, 2, true)
	if problem != nil {
		return problem
	}

	var initialsByKey [128]string
	for _, unit := range multiInitials {
		key := initials[unit]
		if strings.Contains(singleInitials, key) || initialsByKey[key[0]] != "" {
			return &Problem{Kind: "initial_key_taken", Part: "initials", Unit: &unit, Key: &key}
		}
		initialsByKey[key[0]] = unit
	}
	var finalsByKey [128][]string
	for _, unit := range finals {
		key := finalKeys[unit][0]
		finalsByKey[key] = append(finalsByKey[key], unit)
	}

	builtin := builtinProfiles["shoudao"]
	inheritedShoudao := maps.Equal(initials, builtin.Initials) && maps.Equal(finalKeys, builtin.Finals) && maps.Equal(zeroKeys, builtin.ZeroInitials)
	initialFor := func(key byte) string {
		if unit := initialsByKey[key]; unit != "" {
			return unit
		}
		return string(key)
	}
	for key := byte('a'); key <= 'z'; key++ {
		initial := initialFor(key)
		for second, units := range finalsByKey {
			first, secondReading := decodePair(initial, units)
			if secondReading == "" {
				continue
			}
			code := string([]byte{key, byte(second)})
			// 只有完整继承的手心表沿用 den 和 dia 的 dk 同码。
			if !(inheritedShoudao && code == "dk" && first == "den" && secondReading == "dia") {
				return ambiguous(code, first, secondReading)
			}
		}
	}

	seen := make(map[string]string, len(zeroInitials))
	for _, unit := range zeroInitials {
		code := zeroKeys[unit]
		if used := seen[code]; used != "" {
			return ambiguous(code, used, unit)
		}
		reading, second := decodePair(initialFor(code[0]), finalsByKey[code[1]])
		if second != "" {
			return ambiguous(code, reading, second)
		}
		if reading != "" && reading != unit {
			return ambiguous(code, reading, unit)
		}
		seen[code] = unit
	}
	return nil
}

func checkPart(part string, values map[string]string, units []string, length int, semicolon bool) (map[string]string, *Problem) {
	normalized := make(map[string]string, len(units))
	for _, unit := range slices.Sorted(maps.Keys(values)) {
		if !slices.Contains(units, unit) {
			return nil, &Problem{Kind: "unknown_unit", Part: part, Unit: &unit}
		}
		key := strings.Map(func(value rune) rune {
			if value >= 'A' && value <= 'Z' {
				return value + ('a' - 'A')
			}
			return value
		}, values[unit])
		if !validKey(key, length, semicolon) {
			return nil, &Problem{Kind: "invalid_key", Part: part, Unit: &unit, Key: &key}
		}
		normalized[unit] = key
	}
	for _, unit := range units {
		if _, ok := normalized[unit]; !ok {
			return nil, &Problem{Kind: "missing_unit", Part: part, Unit: &unit}
		}
	}
	return normalized, nil
}

func validKey(key string, length int, semicolon bool) bool {
	if len(key) != length {
		return false
	}
	for i := range length {
		if key[i] >= 'a' && key[i] <= 'z' {
			continue
		}
		if !(semicolon && i == length-1 && key[i] == ';') {
			return false
		}
	}
	return true
}

func decodePair(initial string, finals []string) (first, second string) {
	for _, unit := range finals {
		if unit == "v" && len(initial) == 1 && strings.Contains("jqxy", initial) {
			unit = "u"
		}
		candidate := initial + unit
		if !acceptedSyllables[candidate] {
			continue
		}
		if first == "" {
			first = candidate
		} else if first != candidate {
			return first, candidate
		}
	}
	return first, ""
}

func ambiguous(code, first, second string) *Problem {
	return &Problem{Kind: "ambiguous_code", Code: code, First: first, Second: second}
}
