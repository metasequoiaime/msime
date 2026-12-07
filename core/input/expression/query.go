// SPDX-License-Identifier: GPL-3.0-only

// Package expression 提供 V 模式的算术和数字格式化规则。
package expression

import (
	"math"
	"strconv"
	"strings"
)

const (
	ResultLimit     = 9
	SourceGenerated = uint32(8)
)

type Result struct {
	Text   string `json:"text"`
	Weight int    `json:"weight"`
	Source uint32 `json:"source"`
}

// Query 计算仅由数字、运算符和括号组成的表达式，或格式化一个非负十进制数。
func Query(code string) []Result {
	if code == "" || !validSymbols(code) {
		return nil
	}
	var texts []string
	if isPlainNumber(code) {
		texts = numberRows(code)
	} else {
		texts = expressionRows(code)
	}
	if len(texts) > ResultLimit {
		texts = texts[:ResultLimit]
	}
	results := make([]Result, len(texts))
	for index, text := range texts {
		results[index] = Result{Text: text, Weight: len(texts) - index, Source: SourceGenerated}
	}
	return results
}

func validSymbols(code string) bool {
	for _, value := range code {
		if !strings.ContainsRune("0123456789+-*/.()%^", value) {
			return false
		}
	}
	return true
}

func isPlainNumber(code string) bool {
	for _, value := range code {
		if (value < '0' || value > '9') && value != '.' {
			return false
		}
	}
	return true
}

func expressionRows(code string) []string {
	if powerIsDisputed(code) {
		return nil
	}
	value, ok := evaluate(code)
	if !ok {
		return nil
	}
	result, ok := formatNumber(value)
	if !ok {
		return nil
	}
	rows := []string{result, code + "=" + result}
	if amount, ok := amountInCapitals(result); ok {
		rows = append(rows, amount)
	}
	return rows
}

func powerIsDisputed(code string) bool {
	bytes := []byte(code)
	operandEnd := func(index int) int {
		for index < len(bytes) && (bytes[index] == '+' || bytes[index] == '-') {
			index++
		}
		if index < len(bytes) && bytes[index] == '(' {
			depth := 0
			for index < len(bytes) {
				switch bytes[index] {
				case '(':
					depth++
				case ')':
					depth--
					if depth == 0 {
						return index + 1
					}
				}
				index++
			}
			return index
		}
		for index < len(bytes) && ((bytes[index] >= '0' && bytes[index] <= '9') || bytes[index] == '.') {
			index++
		}
		return index
	}
	for index, value := range bytes {
		sign := value == '-' && (index == 0 || strings.ContainsRune("+-*/%^(", rune(bytes[index-1])))
		if (value == '^' || sign) && operandEnd(index+1) < len(bytes) && bytes[operandEnd(index+1)] == '^' {
			return true
		}
	}
	return false
}

type parser struct {
	code  string
	index int
}

func evaluate(code string) (float64, bool) {
	parser := parser{code: code}
	value, ok := parser.parseAdd()
	if !ok || parser.index != len(code) || !isFinite(value) {
		return 0, false
	}
	return value, true
}

func (p *parser) parseAdd() (float64, bool) {
	value, ok := p.parseMul()
	if !ok {
		return 0, false
	}
	for p.index < len(p.code) && (p.code[p.index] == '+' || p.code[p.index] == '-') {
		operator := p.code[p.index]
		p.index++
		right, valid := p.parseMul()
		if !valid {
			return 0, false
		}
		if operator == '+' {
			value += right
		} else {
			value -= right
		}
	}
	return value, true
}

func (p *parser) parseMul() (float64, bool) {
	value, ok := p.parsePower()
	if !ok {
		return 0, false
	}
	for p.index < len(p.code) && strings.ContainsRune("*/%", rune(p.code[p.index])) {
		operator := p.code[p.index]
		p.index++
		right, valid := p.parsePower()
		if !valid {
			return 0, false
		}
		switch operator {
		case '*':
			value *= right
		case '/':
			value /= right
		case '%':
			value = math.Mod(value, right)
		}
		if !isFinite(value) {
			return 0, false
		}
	}
	return value, true
}

func (p *parser) parsePower() (float64, bool) {
	value, ok := p.parseUnary()
	if !ok {
		return 0, false
	}
	for p.index < len(p.code) && p.code[p.index] == '^' {
		p.index++
		right, valid := p.parseUnary()
		if !valid {
			return 0, false
		}
		value = math.Pow(value, right)
		if !isFinite(value) {
			return 0, false
		}
	}
	return value, true
}

func (p *parser) parseUnary() (float64, bool) {
	if p.index < len(p.code) && (p.code[p.index] == '+' || p.code[p.index] == '-') {
		negative := p.code[p.index] == '-'
		p.index++
		value, ok := p.parseUnary()
		if !ok {
			return 0, false
		}
		if negative {
			return -value, true
		}
		return value, true
	}
	if p.index < len(p.code) && p.code[p.index] == '(' {
		p.index++
		value, ok := p.parseAdd()
		if !ok || p.index >= len(p.code) || p.code[p.index] != ')' {
			return 0, false
		}
		p.index++
		return value, true
	}
	start := p.index
	dots := 0
	for p.index < len(p.code) && ((p.code[p.index] >= '0' && p.code[p.index] <= '9') || p.code[p.index] == '.') {
		if p.code[p.index] == '.' {
			dots++
		}
		p.index++
	}
	if start == p.index || dots > 1 {
		return 0, false
	}
	value, err := strconv.ParseFloat(p.code[start:p.index], 64)
	return value, err == nil && isFinite(value)
}

func isFinite(value float64) bool { return !math.IsNaN(value) && !math.IsInf(value, 0) }

func formatNumber(value float64) (string, bool) {
	if !isFinite(value) {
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

func numberRows(code string) []string {
	parts := strings.Split(code, ".")
	if len(parts) > 2 || parts[0] == "" || (len(parts) == 2 && parts[1] == "") {
		return nil
	}
	value, err := strconv.ParseUint(parts[0], 10, 64)
	if err != nil || value >= 1_000_000_000_000_000 {
		return nil
	}
	lower, ok := chineseInteger(value, false)
	if !ok {
		return nil
	}
	if len(parts) == 1 {
		upper, _ := chineseInteger(value, true)
		rows := []string{lower, upper}
		if amount, ok := amountInCapitals(code); ok {
			rows = append(rows, amount)
		}
		return rows
	}
	digits := strings.Builder{}
	for _, value := range parts[1] {
		digits.WriteString(chineseDigit(byte(value-'0'), false))
	}
	rows := []string{lower + "点" + digits.String()}
	if amount, ok := amountInCapitals(code); ok {
		rows = append(rows, amount)
	}
	return rows
}

var lowerDigits = [...]string{"零", "一", "二", "三", "四", "五", "六", "七", "八", "九"}
var upperDigits = [...]string{"零", "壹", "贰", "叁", "肆", "伍", "陆", "柒", "捌", "玖"}

func chineseDigit(value byte, upper bool) string {
	if upper {
		return upperDigits[value]
	}
	return lowerDigits[value]
}

func chineseInteger(value uint64, upper bool) (string, bool) {
	if value >= 1_000_000_000_000_000 {
		return "", false
	}
	if value == 0 {
		return "零", true
	}
	groups := []uint64{value % 10000, value / 10000 % 10000, value / 100000000 % 10000, value / 1000000000000 % 10000}
	units := []string{"", "万", "亿", "万亿"}
	result := ""
	zero := false
	for index := len(groups) - 1; index >= 0; index-- {
		group := groups[index]
		if group == 0 {
			if result != "" {
				zero = true
			}
			continue
		}
		if result != "" && (zero || group < 1000) {
			result += "零"
		}
		zero = false
		part := groupToChinese(group, upper)
		result += part + units[index]
	}
	return result, true
}

func groupToChinese(value uint64, upper bool) string {
	unit := [...]string{"", "十", "百", "千"}
	if upper {
		unit = [...]string{"", "拾", "佰", "仟"}
	}
	result := ""
	zero := false
	for position := 3; position >= 0; position-- {
		digit := byte(value / pow10(position) % 10)
		if digit == 0 {
			if result != "" {
				zero = true
			}
			continue
		}
		if zero {
			result += "零"
			zero = false
		}
		if !(position == 1 && digit == 1 && result == "" && !upper) {
			result += chineseDigit(digit, upper)
		}
		result += unit[position]
	}
	return result
}

func pow10(power int) uint64 {
	value := uint64(1)
	for index := 0; index < power; index++ {
		value *= 10
	}
	return value
}

func amountInCapitals(number string) (string, bool) {
	parts := strings.SplitN(number, ".", 2)
	integer := parts[0]
	fraction := ""
	if len(parts) == 2 {
		fraction = parts[1]
	}
	if len(fraction) > 2 || integer == "" || !allDigits(integer) || !allDigits(fraction) {
		return "", false
	}
	yuan, err := strconv.ParseUint(integer, 10, 64)
	if err != nil || yuan >= 1_000_000_000_000_000 {
		return "", false
	}
	jiao, fen := byte(0), byte(0)
	if len(fraction) > 0 {
		jiao = fraction[0] - '0'
	}
	if len(fraction) > 1 {
		fen = fraction[1] - '0'
	}
	result := ""
	if yuan > 0 || (jiao == 0 && fen == 0) {
		text, _ := chineseInteger(yuan, true)
		if strings.HasPrefix(text, "拾") {
			text = "壹" + text
		}
		result = text + "元"
	}
	if jiao == 0 && fen == 0 {
		return result + "整", true
	}
	if jiao > 0 {
		result += chineseDigit(jiao, true) + "角"
	} else if yuan > 0 {
		result += "零"
	}
	if fen > 0 {
		result += chineseDigit(fen, true) + "分"
	}
	return result, true
}

func allDigits(value string) bool {
	for _, char := range value {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}
