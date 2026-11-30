package voice

import (
	"fmt"
	"math/bits"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// 把识别结果里用汉字写的数字改成打字时习惯的阿拉伯数字（二零二四年 → 2024年，百分之十二 → 12%，三百二十块 → 320块）。Go port of crates/client-providers/src/voice/numbers.rs.
//
// 只用于自己不做反向文本规整的模型：X-ASR transducer（online_transducer、offline_transducer）一个阿拉伯数字都不写，而 SenseVoice 和 FunASR-nano 在 sherpa-onnx 里已经打开了模型自带的 ITN。见 NumbersApplyToKind。
//
// 原则是宁可少改：汉字数字大量出现在不表示数量的词里（一个、十分、万一、一点儿），改错一个比漏改一个难受得多。所以只在下面这些读起来确定是数的场合改写，其余一律保留汉字：
//
// - 百分数：百分之十二 → 12%，百分之三点五 → 3.5%。
// - 年份：两到四个数字字后接「年」（二零二四年、九八年），两个数字字后接「后」或「年代」（八零后）。
// - 完整日期：某月某日（号）。
// - 时刻：小时后接「点」，再接「X分」、「半」或「整」；只有小时时，前面要有早上、下午这类时段词。
// - 小数：后面跟着单位（元、公斤、万、亿……），或整数部分是零（零点五）。
// - 带位的整数：含十、百、千、万、亿并且读得通的数（三百二十、一千四百万、两万五）。只有一个「十」时，要后接量词或前有「第」。
// - 三个及以上的数字字连写（电话、编号）：一三八零零 → 13800。
//
// 约数（几十、二十几、十来个）、并列的两个数（三四个）、叠词（三三两两）和几个固定说法（二百五、一五一十）保留汉字。

// NumbersApplyToKind reports whether 这种模型的最终文本要经过 ConvertNumbers。按清单里的 kind 判断，所以在这一规则出现之前装好的模型同样适用，不必重装。
func NumbersApplyToKind(kind string) bool {
	return kind == "online_transducer" || kind == "offline_transducer"
}

// numbersKeepAsWritten 读起来像数、其实不是的固定说法，整段保留。Order matters: the first match wins.
var numbersKeepAsWritten = []string{
	"二百五",
	"一五一十",
	"十全十美",
	"五十步笑百步",
	"三十而立",
	"四十不惑",
	"十万火急",
	"十万八千里",
	"七十二变",
	"三十六计",
	"十八般",
	"十有八九",
	"九九归一",
	"百分之百",
}

// numbersTimesOfDay 一天中的时段词：后面的「X点」即使没有分钟也是钟点。
var numbersTimesOfDay = []string{
	"凌晨", "早上", "早晨", "上午", "中午", "下午", "傍晚", "晚上", "夜里", "半夜", "今晚", "明早", "明晚",
}

// numbersDecimalUnits 小数后面跟着这些字时一定是一个量。Order matters: the first match wins.
var numbersDecimalUnits = []string{
	"万", "亿", "元", "块", "角", "毛", "米", "公里", "千米", "厘米", "毫米", "公斤", "千克", "克",
	"斤", "吨", "升", "毫升", "度", "秒", "倍", "寸", "英寸", "分",
}

// numbersMeasures 单独一个「十」后面跟着这些量词时才写成 10。
var numbersMeasures = []string{
	"个", "人", "位", "名", "次", "遍", "天", "年", "月", "日", "号", "岁", "分钟", "秒", "小时",
	"元", "块", "米", "公里", "斤", "公斤", "件", "条", "张", "本", "页", "家", "款", "台", "辆",
	"届", "期", "章", "节", "层", "楼", "点",
}

func numbersDigitOf(c rune) (uint64, bool) {
	switch c {
	case '零', '〇':
		return 0, true
	case '一':
		return 1, true
	case '二', '两':
		return 2, true
	case '三':
		return 3, true
	case '四':
		return 4, true
	case '五':
		return 5, true
	case '六':
		return 6, true
	case '七':
		return 7, true
	case '八':
		return 8, true
	case '九':
		return 9, true
	}
	return 0, false
}

func numbersIsDigit(c rune) bool {
	_, ok := numbersDigitOf(c)
	return ok
}

func numbersPlaceOf(c rune) (uint64, bool) {
	switch c {
	case '十':
		return 10, true
	case '百':
		return 100, true
	case '千':
		return 1_000, true
	}
	return 0, false
}

func numbersIsPlace(c rune) bool {
	_, ok := numbersPlaceOf(c)
	return ok
}

func numbersIsNumeral(c rune) bool {
	return numbersIsDigit(c) || numbersIsPlace(c) || c == '万' || c == '亿'
}

func numbersLastRune(word string) rune {
	c, _ := utf8.DecodeLastRuneInString(word)
	return c
}

// numbersText 文本按字符切开后的视图，所有规则都在它上面按位置匹配。
type numbersText struct {
	chars []rune
}

// at returns the character at index; ok is false past the end.
func (text *numbersText) at(index int) (rune, bool) {
	if index < 0 || index >= len(text.chars) {
		return 0, false
	}
	return text.chars[index], true
}

func (text *numbersText) is(index int, want rune) bool {
	c, ok := text.at(index)
	return ok && c == want
}

func (text *numbersText) has(index int, word string) bool {
	offset := 0
	for _, c := range word {
		if !text.is(index+offset, c) {
			return false
		}
		offset++
	}
	return true
}

// hasAny returns the first of words found at index.
func (text *numbersText) hasAny(index int, words []string) (string, bool) {
	for _, word := range words {
		if text.has(index, word) {
			return word, true
		}
	}
	return "", false
}

func (text *numbersText) endsWithAny(end int, words []string) bool {
	for _, word := range words {
		length := utf8.RuneCountInString(word)
		if end >= length && text.has(end-length, word) {
			return true
		}
	}
	return false
}

// numeralEnd 从 start 起连续的数字字和位字的结束位置。
func (text *numbersText) numeralEnd(start int) int {
	end := start
	for {
		c, ok := text.at(end)
		if !ok || !numbersIsNumeral(c) {
			return end
		}
		end++
	}
}

// digitEnd 从 start 起连续的数字字（不含位字）的结束位置：小数点后的部分只由它们组成。
func (text *numbersText) digitEnd(start int) int {
	end := start
	for {
		c, ok := text.at(end)
		if !ok || !numbersIsDigit(c) {
			return end
		}
		end++
	}
}

func (text *numbersText) slice(start, end int) []rune {
	return text.chars[start:end]
}

// numbersDigitString 一段只含数字字的串写成数字（二零二四 → 2024）。An empty run gives the empty string.
func numbersDigitString(chars []rune) (string, bool) {
	var out strings.Builder
	for _, c := range chars {
		digit, ok := numbersDigitOf(c)
		if !ok {
			return "", false
		}
		out.WriteByte(byte('0' + digit))
	}
	return out.String(), true
}

// numbersSectionValue 万以下的一节：千、百、十与数字，允许中间的「零」和末尾省略的位（三千五 = 3500）。
func numbersSectionValue(chars []rune) (uint64, bool) {
	if len(chars) == 0 {
		return 0, false
	}
	var total uint64
	var pending uint64
	hasPending := false
	lastPlace := uint64(10_000)
	zeroAfterPlace := false
	for index, c := range chars {
		if place, ok := numbersPlaceOf(c); ok {
			if place >= lastPlace {
				return 0, false
			}
			var count uint64
			switch {
			case hasPending:
				count = pending
				hasPending = false
			case place == 10 && index == 0:
				// 开头单独的「十」就是一十；其他位前面必须有数字。
				count = 1
			default:
				return 0, false
			}
			total += count * place
			lastPlace = place
			zeroAfterPlace = false
			continue
		}
		digit, ok := numbersDigitOf(c)
		if !ok {
			return 0, false
		}
		if hasPending {
			// 两个数字并列（三四）读不成一个数。
			return 0, false
		}
		if digit == 0 {
			if zeroAfterPlace || lastPlace == 10_000 {
				return 0, false
			}
			zeroAfterPlace = true
		} else {
			pending = digit
			hasPending = true
		}
	}
	switch {
	case !hasPending && zeroAfterPlace:
		return 0, false
	case !hasPending:
		return total, true
	case lastPlace == 10_000:
		return pending, true
	case zeroAfterPlace || lastPlace == 10:
		return total + pending, true
	default:
		// 末尾省略了位：三千五是 3500。
		return total + pending*lastPlace/10, true
	}
}

// numbersCardinalValue 整个数的值：先按亿、再按万切开，每一节交给 numbersSectionValue。读不通时 ok 为 false.
func numbersCardinalValue(chars []rune) (uint64, bool) {
	if len(chars) == 1 {
		if digit, ok := numbersDigitOf(chars[0]); ok && digit == 0 {
			return 0, true
		}
	}
	for _, level := range [...]struct {
		char rune
		unit uint64
	}{{'亿', 100_000_000}, {'万', 10_000}} {
		split := slices.Index(chars, level.char)
		if split < 0 {
			continue
		}
		rest := chars[split+1:]
		// 低位再含同级单位时必然不小于当前单位，递归前拒绝；每条路径最多经过亿、万、节三层。
		if slices.Contains(rest, level.char) {
			return 0, false
		}
		high, ok := numbersCardinalValue(chars[:split])
		if !ok {
			return 0, false
		}
		var low uint64
		switch {
		case len(rest) == 0:
			low = 0
		case len(rest) == 1 && numbersPositiveDigit(rest[0]):
			// 两万五：位后只剩一个数字时，它是下一位。
			digit, _ := numbersDigitOf(rest[0])
			low = digit * (level.unit / 10)
		case rest[0] == '零':
			if low, ok = numbersCardinalValue(rest[1:]); !ok {
				return 0, false
			}
		default:
			if low, ok = numbersCardinalValue(rest); !ok {
				return 0, false
			}
		}
		if high == 0 || low >= level.unit {
			return 0, false
		}
		hi, product := bits.Mul64(high, level.unit)
		if hi != 0 {
			return 0, false
		}
		sum, carry := bits.Add64(product, low, 0)
		if carry != 0 {
			return 0, false
		}
		return sum, true
	}
	return numbersSectionValue(chars)
}

func numbersPositiveDigit(c rune) bool {
	digit, ok := numbersDigitOf(c)
	return ok && digit > 0
}

// numbersCardinalWritten 一段整数的写法：以万或亿结尾、前面没有更大的位时保留这个字（一千四百万 → 1400万），否则写成完整的数。
func numbersCardinalWritten(chars []rune) (string, bool) {
	value, ok := numbersCardinalValue(chars)
	if !ok {
		return "", false
	}
	if len(chars) > 0 {
		last, body := chars[len(chars)-1], chars[:len(chars)-1]
		if (last == '万' || last == '亿') && !slices.Contains(body, '万') && !slices.Contains(body, '亿') {
			bodyValue, ok := numbersCardinalValue(body)
			if !ok {
				return "", false
			}
			return strconv.FormatUint(bodyValue, 10) + string(last), true
		}
	}
	return strconv.FormatUint(value, 10), true
}

// numbersMatch 一个匹配：从当前位置到 end 的文字换成 written。
type numbersMatch struct {
	end     int
	written string
}

// numbersPercent 百分之 + 数（可带小数）。
func numbersPercent(text *numbersText, start int) (numbersMatch, bool) {
	numberStart := start + 3
	runEnd := text.numeralEnd(numberStart)
	if runEnd == numberStart {
		return numbersMatch{}, false
	}
	// 保留时也消耗整段，防止后续整数规则再改写约数里的「二十」。
	original := func(end int) (numbersMatch, bool) {
		return numbersMatch{end: end, written: string(text.slice(start, end))}, true
	}
	end := runEnd
	fraction, hasFraction := "", false
	if text.is(end, '点') {
		fractionEnd := text.numeralEnd(end + 1)
		digits, ok := numbersDigitString(text.slice(end+1, fractionEnd))
		if !ok || digits == "" {
			return original(fractionEnd)
		}
		end = fractionEnd
		fraction, hasFraction = digits, true
	}
	if text.is(end, '几') || text.is(end, '多') || text.is(end, '来') {
		return original(end + 1)
	}
	// 整段必须读得通，不能只改写「百分之三四十」开头的合法前缀。
	value, ok := numbersCardinalValue(text.slice(numberStart, runEnd))
	if !ok {
		return original(end)
	}
	written := strconv.FormatUint(value, 10)
	if hasFraction {
		written += "." + fraction
	}
	return numbersMatch{end: end, written: written + "%"}, true
}

// numbersYear 年份、年代：二零二四年、九八年、八零后、九零年代。
func numbersYear(text *numbersText, start, runEnd int) (numbersMatch, bool) {
	run := text.slice(start, runEnd)
	// 年份不用「两」来读；带「两」的是约数（一两年、两三年）。相邻递增的两个数字（三四年、七八年）同样是约数：把它们当成年份的代价（三四年前 → 34年前）比漏改二三年、八九年这类简称大。
	if slices.Contains(run, '两') {
		return numbersMatch{}, false
	}
	if len(run) == 2 {
		first, firstOK := numbersDigitOf(run[0])
		second, secondOK := numbersDigitOf(run[1])
		if firstOK && secondOK && second == first+1 {
			return numbersMatch{}, false
		}
	}
	digits, ok := numbersDigitString(run)
	if !ok {
		return numbersMatch{}, false
	}
	afterYear := text.is(runEnd, '年') && !text.has(runEnd, "年级")
	decade := len(run) == 2 && (text.is(runEnd, '后') || text.has(runEnd, "年代"))
	if len(run) >= 2 && len(run) <= 4 && (afterYear || decade) {
		return numbersMatch{end: runEnd, written: digits}, true
	}
	return numbersMatch{}, false
}

// numbersDate 月和日都在的日期：十月一日、三月十五号。
func numbersDate(text *numbersText, start, runEnd int) (numbersMatch, bool) {
	month, ok := numbersCardinalValue(text.slice(start, runEnd))
	if !ok || !text.is(runEnd, '月') || month < 1 || month > 12 {
		return numbersMatch{}, false
	}
	dayStart := runEnd + 1
	dayEnd := text.numeralEnd(dayStart)
	day, ok := numbersCardinalValue(text.slice(dayStart, dayEnd))
	if !ok {
		return numbersMatch{}, false
	}
	mark, ok := text.at(dayEnd)
	if !ok || (mark != '日' && mark != '号') || day < 1 || day > 31 {
		return numbersMatch{}, false
	}
	return numbersMatch{end: dayEnd + 1, written: fmt.Sprintf("%d月%d%c", month, day, mark)}, true
}

// numbersClock 时刻：小时 + 点 + 分钟/半/整，或者时段词后的「X点」。
func numbersClock(text *numbersText, start, runEnd int) (numbersMatch, bool) {
	hour, ok := numbersCardinalValue(text.slice(start, runEnd))
	if !ok || !text.is(runEnd, '点') || hour > 24 {
		return numbersMatch{}, false
	}
	afterPoint := runEnd + 1
	afterTimeOfDay := text.endsWithAny(start, numbersTimesOfDay)
	minuteRun := text.numeralEnd(afterPoint)
	if minuteRun > afterPoint {
		// 分钟：数 + 分（不是「分钟」）。点后跟着数却没有「分」时，可能是小数也可能是时刻，交给小数规则或保留。
		said := text.slice(afterPoint, minuteRun)
		padded := len(said) > 1 && said[0] == '零'
		minuteSaid := said
		if padded {
			minuteSaid = said[1:]
		}
		minute, ok := numbersCardinalValue(minuteSaid)
		if !ok || minute >= 60 {
			return numbersMatch{}, false
		}
		if !text.is(minuteRun, '分') || text.has(minuteRun, "分钟") {
			return numbersMatch{}, false
		}
		// 「X点十分」也是「这一点十分重要」里的副词「十分」，没有时段词时分不清，保留汉字。
		if len(said) == 1 && said[0] == '十' && !afterTimeOfDay {
			return numbersMatch{}, false
		}
		written := fmt.Sprintf("%d点%d分", hour, minute)
		if padded {
			written = fmt.Sprintf("%d点%02d分", hour, minute)
		}
		return numbersMatch{end: minuteRun + 1, written: written}, true
	}
	// 半、整：「一点半」常是「一点儿」开头，所以小时是一时要有时段词。
	if mark, ok := text.at(afterPoint); ok && (mark == '半' || mark == '整') {
		if hour != 1 || afterTimeOfDay {
			return numbersMatch{end: afterPoint + 1, written: fmt.Sprintf("%d点%c", hour, mark)}, true
		}
		return numbersMatch{}, false
	}
	if afterTimeOfDay {
		return numbersMatch{end: afterPoint, written: fmt.Sprintf("%d点", hour)}, true
	}
	return numbersMatch{}, false
}

// numbersDecimal 小数：整数 + 点 + 数字串，后面跟单位，或整数部分为零。
func numbersDecimal(text *numbersText, start, runEnd int) (numbersMatch, bool) {
	whole, ok := numbersCardinalValue(text.slice(start, runEnd))
	if !ok || !text.is(runEnd, '点') {
		return numbersMatch{}, false
	}
	fractionEnd := text.digitEnd(runEnd + 1)
	fraction, ok := numbersDigitString(text.slice(runEnd+1, fractionEnd))
	if !ok || fraction == "" {
		return numbersMatch{}, false
	}
	// 「分之」属于百分数，不是单位「分」。
	unit, hasUnit := text.hasAny(fractionEnd, numbersDecimalUnits)
	if hasUnit && unit == "分" && text.has(fractionEnd, "分之") {
		hasUnit = false
	}
	if !hasUnit && !text.is(start, '零') {
		return numbersMatch{}, false
	}
	written := strconv.FormatUint(whole, 10) + "." + fraction
	// 万、亿并进数里：三点五亿 → 3.5亿。
	if hasUnit && (unit == "万" || unit == "亿") {
		return numbersMatch{end: fractionEnd + 1, written: written + unit}, true
	}
	return numbersMatch{end: fractionEnd, written: written}, true
}

// numbersDigitRun 整个数字字连写的串：三个以上写成数字（电话、编号），叠词和带「两」的不算。
func numbersDigitRun(text *numbersText, start, runEnd int) (numbersMatch, bool) {
	run := text.slice(start, runEnd)
	if len(run) < 3 || slices.Contains(run, '两') {
		return numbersMatch{}, false
	}
	// 三三两两、七七八八这样的 AABB 叠词。
	if len(run) == 4 && run[0] == run[1] && run[2] == run[3] {
		return numbersMatch{}, false
	}
	digits, ok := numbersDigitString(run)
	if !ok {
		return numbersMatch{}, false
	}
	return numbersMatch{end: runEnd, written: digits}, true
}

// numbersCardinal 带位的整数。
func numbersCardinal(text *numbersText, start, runEnd int) (numbersMatch, bool) {
	run := text.slice(start, runEnd)
	if !slices.ContainsFunc(run, func(c rune) bool { return numbersIsPlace(c) || c == '万' || c == '亿' }) {
		return numbersMatch{}, false
	}
	// 约数：几十、数百、二十几、十来个。
	before, hasBefore := text.at(start - 1)
	if (hasBefore && (before == '几' || before == '数')) || text.is(runEnd, '几') || text.is(runEnd, '来') {
		return numbersMatch{}, false
	}
	// 单独的十和十一到十九常是别的词（十分、十全、十一长假），后面跟着量词或前面有「第」才确定是数。
	teens := len(run) > 0 && run[0] == '十' && len(run) <= 2
	if _, measured := text.hasAny(runEnd, numbersMeasures); teens && !measured && !(hasBefore && before == '第') {
		return numbersMatch{}, false
	}
	written, ok := numbersCardinalWritten(run)
	if !ok {
		return numbersMatch{}, false
	}
	return numbersMatch{end: runEnd, written: written}, true
}

// ConvertNumbers 把 text 里读起来确定是数的汉字数字改写成阿拉伯数字，其余原样返回。
func ConvertNumbers(input string) string {
	text := &numbersText{chars: []rune(input)}
	var out strings.Builder
	out.Grow(len(text.chars) * 3)
	index := 0
	for index < len(text.chars) {
		// 固定说法以数字结尾且后面紧跟数字字时，可能只是更长数字的开头（二百五十块），交给下面的规则整段读。The first fixed phrase found decides, as in Rust's find followed by filter.
		if kept, ok := text.hasAny(index, numbersKeepAsWritten); ok {
			length := utf8.RuneCountInString(kept)
			next, hasNext := text.at(index + length)
			if !numbersIsNumeral(numbersLastRune(kept)) || !hasNext || !numbersIsNumeral(next) {
				out.WriteString(kept)
				index += length
				continue
			}
		}
		if text.has(index, "百分之") {
			if found, ok := numbersPercent(text, index); ok {
				out.WriteString(found.written)
				index = found.end
				continue
			}
		}
		if !numbersIsNumeral(text.chars[index]) {
			out.WriteRune(text.chars[index])
			index++
			continue
		}
		runEnd := text.numeralEnd(index)
		found, ok := numbersFirstMatch(text, index, runEnd)
		if ok {
			out.WriteString(found.written)
			index = found.end
		} else {
			out.WriteString(string(text.slice(index, runEnd)))
			index = runEnd
		}
	}
	return out.String()
}

// numbersFirstMatch tries the rules in Rust's order: year, date, clock, decimal, digit run, cardinal.
func numbersFirstMatch(text *numbersText, start, runEnd int) (numbersMatch, bool) {
	for _, rule := range [...]func(*numbersText, int, int) (numbersMatch, bool){
		numbersYear, numbersDate, numbersClock, numbersDecimal, numbersDigitRun, numbersCardinal,
	} {
		if found, ok := rule(text, start, runEnd); ok {
			return found, true
		}
	}
	return numbersMatch{}, false
}
