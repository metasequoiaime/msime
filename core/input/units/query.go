// SPDX-License-Identifier: GPL-3.0-only

// Package units 提供 V 模式的固定单位换算规则。
package units

import (
	"math"
	"strconv"
	"strings"
	"unicode/utf16"
)

const (
	ResultLimit            = 9
	NumberLimit            = 16
	SourceGenerated uint32 = 8
)

type Result struct {
	Text   string `json:"text"`
	Weight int    `json:"weight"`
	Source uint32 `json:"source"`
}

type quantity uint8

const (
	mass quantity = iota
	length
	area
	volume
	temperature
)

type unit struct {
	aliases       []string
	name          string
	label         string
	quantity      quantity
	factor        float64
	defaultTarget bool
}

var units = []unit{
	{[]string{"jin", "shijin"}, "shijin", "斤", mass, 0.5, true},
	{[]string{"liang", "shiliang"}, "shiliang", "两", mass, 0.05, false},
	{[]string{"g", "ke"}, "g", "克", mass, 0.001, true},
	{[]string{"kg", "gongjin", "qianke"}, "kg", "千克", mass, 1, true},
	{[]string{"mg", "haoke"}, "mg", "毫克", mass, 0.000001, false},
	{[]string{"t", "dun"}, "tonne", "吨", mass, 1000, false},
	{[]string{"lb", "bang"}, "lb", "磅", mass, 0.45359237, true},
	{[]string{"oz", "angsi"}, "oz", "盎司", mass, 0.028349523125, false},
	{[]string{"li", "shili"}, "shili", "里", length, 500, true},
	{[]string{"chi", "shichi"}, "shichi", "尺", length, 1.0 / 3, true},
	{[]string{"cun", "shicun"}, "shicun", "寸", length, 1.0 / 30, false},
	{[]string{"m"}, "m", "米", length, 1, true},
	{[]string{"km", "gongli", "qianmi"}, "km", "千米", length, 1000, true},
	{[]string{"cm", "limi"}, "cm", "厘米", length, 0.01, true},
	{[]string{"mm", "haomi"}, "mm", "毫米", length, 0.001, false},
	{[]string{"mi", "mile", "yingli"}, "mile", "英里", length, 1609.344, true},
	{[]string{"ft", "yingchi"}, "ft", "英尺", length, 0.3048, true},
	{[]string{"inch", "yingcun"}, "inch", "英寸", length, 0.0254, true},
	{[]string{"yd", "ma"}, "yard", "码", length, 0.9144, false},
	{[]string{"mu", "shimu"}, "shimu", "亩", area, 10000.0 / 15, true},
	{[]string{"sqm", "pingfangmi"}, "sqm", "平方米", area, 1, true},
	{[]string{"sqkm", "pingfanggongli"}, "sqkm", "平方千米", area, 1_000_000, false},
	{[]string{"ha", "gongqing"}, "hectare", "公顷", area, 10000, true},
	{[]string{"acre", "yingmu"}, "acre", "英亩", area, 4046.8564224, true},
	{[]string{"l", "sheng"}, "liter", "升", volume, 0.001, true},
	{[]string{"ml", "haosheng"}, "mL", "毫升", volume, 0.000001, true},
	{[]string{"gal", "jialun"}, "usgallon", "加仑", volume, 0.003785411784, true},
	{[]string{"c", "sheshidu"}, "celsius", "℃", temperature, 1, true},
	{[]string{"f", "huashidu"}, "fahrenheit", "℉", temperature, 1, true},
	{[]string{"k", "kaierwen"}, "kelvin", "K", temperature, 1, true},
}

// Query 解析带源单位和可选目标单位的数值。没有合法单位时返回空切片。
func Query(code string) []Result {
	source, target, number, value, ok := parse(code)
	if !ok {
		return nil
	}
	targets := []*unit{}
	if target != nil {
		targets = append(targets, target)
	} else {
		for index := range units {
			candidate := &units[index]
			if candidate.defaultTarget && candidate.quantity == source.quantity && candidate.name != source.name {
				targets = append(targets, candidate)
			}
		}
	}
	results := make([]Result, 0, len(targets)*3)
	for _, destination := range targets {
		converted, ok := convert(value, source, destination)
		if !ok {
			continue
		}
		text, ok := formatNumber(converted)
		if !ok {
			continue
		}
		appendResult(&results, text+destination.label)
		if target != nil {
			appendResult(&results, text)
			appendResult(&results, number+source.label+"="+text+destination.label)
		}
	}
	if len(results) == 0 {
		return nil
	}
	for index := range results {
		results[index].Weight = len(results) - index
	}
	return results
}

func appendResult(results *[]Result, text string) {
	if len(*results) >= ResultLimit || utf16Length(text) > 32 {
		return
	}
	for _, result := range *results {
		if result.Text == text {
			return
		}
	}
	*results = append(*results, Result{Text: text, Weight: ResultLimit - len(*results), Source: SourceGenerated})
}

func utf16Length(value string) int {
	return len(utf16.Encode([]rune(value)))
}

func parse(code string) (*unit, *unit, string, float64, bool) {
	unsigned := code
	if strings.HasPrefix(unsigned, "-") || strings.HasPrefix(unsigned, "+") {
		unsigned = unsigned[1:]
	}
	if len(unsigned) == 0 {
		return nil, nil, "", 0, false
	}
	numberEnd := 0
	for numberEnd < len(unsigned) && ((unsigned[numberEnd] >= '0' && unsigned[numberEnd] <= '9') || unsigned[numberEnd] == '.') {
		numberEnd++
	}
	if numberEnd == 0 {
		return nil, nil, "", 0, false
	}
	magnitude := unsigned[:numberEnd]
	if len(magnitude) > NumberLimit || magnitude[0] == '.' || magnitude[len(magnitude)-1] == '.' || strings.Count(magnitude, ".") > 1 {
		return nil, nil, "", 0, false
	}
	number := code[:len(code)-len(unsigned)+numberEnd]
	value, err := strconv.ParseFloat(number, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return nil, nil, "", 0, false
	}
	source, target, ok := parseUnits(unsigned[numberEnd:])
	return source, target, number, value, ok
}

func parseUnits(letters string) (*unit, *unit, bool) {
	if letters == "" || !lowerLetters(letters) {
		return nil, nil, false
	}
	if separator := strings.IndexByte(letters, '\''); separator >= 0 {
		source := lookup(letters[:separator])
		if source == nil {
			return nil, nil, false
		}
		targetText := letters[separator+1:]
		if targetText == "" {
			return source, nil, true
		}
		if strings.HasPrefix(targetText, "to") && lookup(targetText[2:]) != nil {
			targetText = targetText[2:]
		}
		target := lookup(targetText)
		return compatible(source, target)
	}
	if source := lookup(letters); source != nil {
		return source, nil, true
	}
	for split := len(letters) - 1; split > 0; split-- {
		source := lookup(letters[:split])
		if source == nil {
			continue
		}
		targetText := letters[split:]
		target := lookup(targetText)
		if target == nil && strings.HasPrefix(targetText, "to") {
			target = lookup(targetText[2:])
		}
		if source, target, ok := compatible(source, target); ok {
			return source, target, true
		}
	}
	return nil, nil, false
}

func compatible(source, target *unit) (*unit, *unit, bool) {
	if source == nil {
		return nil, nil, false
	}
	if target != nil && (target.quantity != source.quantity || target.name == source.name) {
		return nil, nil, false
	}
	return source, target, true
}

func lookup(alias string) *unit {
	for index := range units {
		for _, candidate := range units[index].aliases {
			if candidate == alias {
				return &units[index]
			}
		}
	}
	return nil
}

func lowerLetters(value string) bool {
	for _, char := range value {
		if (char < 'a' || char > 'z') && char != '\'' {
			return false
		}
	}
	return true
}

func convert(value float64, source, target *unit) (float64, bool) {
	if source.quantity == temperature {
		kelvin := value
		switch source.name {
		case "celsius":
			kelvin = value + 273.15
		case "fahrenheit":
			kelvin = (value-32)*5/9 + 273.15
		}
		var converted float64
		switch target.name {
		case "celsius":
			converted = kelvin - 273.15
		case "fahrenheit":
			converted = (kelvin-273.15)*9/5 + 32
		default:
			converted = kelvin
		}
		return converted, !math.IsNaN(converted) && !math.IsInf(converted, 0)
	}
	converted := value * source.factor / target.factor
	return converted, !math.IsNaN(converted) && !math.IsInf(converted, 0)
}

func formatNumber(value float64) (string, bool) {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return "", false
	}
	rounded := value
	if value != math.Trunc(value) || math.Abs(value) >= 9007199254740992 {
		text := strconv.FormatFloat(value, 'e', 14, 64)
		var err error
		rounded, err = strconv.ParseFloat(text, 64)
		if err != nil {
			return text, true
		}
	}
	if rounded == 0 {
		rounded = 0
	}
	magnitude := math.Abs(rounded)
	if magnitude != 0 && (magnitude < 1e-6 || magnitude >= 1e16) {
		return normalizeExponent(strconv.FormatFloat(rounded, 'e', -1, 64)), true
	}
	return strconv.FormatFloat(rounded, 'f', -1, 64), true
}

func normalizeExponent(value string) string {
	value = strings.Replace(value, "e+", "e", 1)
	if index := strings.Index(value, "e-"); index >= 0 {
		prefix, exponent := value[:index+2], strings.TrimLeft(value[index+2:], "0")
		if exponent == "" {
			exponent = "0"
		}
		return prefix + exponent
	}
	return value
}
