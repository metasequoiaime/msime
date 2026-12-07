// SPDX-License-Identifier: GPL-3.0-only

// Package datetime 提供 T 模式和独立日期时间查询的无状态规则。
package datetime

import (
	"fmt"
	"time"
)

const (
	ResultLimit            = 20
	SourceGenerated uint32 = 8
)

// LocalDateTime 是查询使用的本地墙上时钟。Weekday 与 Go 的 time.Weekday 相同，星期日为 0。
type LocalDateTime struct {
	Year    uint32 `json:"year"`
	Month   uint32 `json:"month"`
	Day     uint32 `json:"day"`
	Weekday uint32 `json:"weekday"`
	Hour    uint32 `json:"hour"`
	Minute  uint32 `json:"minute"`
	Second  uint32 `json:"second"`
}

// Result 是一行日期时间候选。
type Result struct {
	Text   string `json:"text"`
	Weight int    `json:"weight"`
	Source uint32 `json:"source"`
}

// Valid 检查独立查询的日期字段边界。
func (value LocalDateTime) Valid() bool {
	if value.Year < 1 || value.Year > 9999 || value.Month < 1 || value.Month > 12 || value.Weekday > 6 || value.Hour > 23 || value.Minute > 59 || value.Second > 59 {
		return false
	}
	date := time.Date(int(value.Year), time.Month(value.Month), int(value.Day), 0, 0, 0, 0, time.UTC)
	return date.Year() == int(value.Year) && uint32(date.Month()) == value.Month && uint32(date.Day()) == value.Day && value.Day != 0
}

// Query 根据关键词返回日期时间候选。第二个返回值表示关键词和日期均有效。
func Query(keyword string, now LocalDateTime, limit int) ([]Result, bool) {
	if limit < 1 || limit > 200 {
		return nil, false
	}
	texts, ok := queryTexts(keyword, now)
	if !ok {
		return nil, false
	}
	if len(texts) > limit {
		texts = texts[:limit]
	}
	results := make([]Result, len(texts))
	for index, text := range texts {
		results[index] = Result{Text: text, Weight: len(texts) - index, Source: SourceGenerated}
	}
	return results, true
}

func queryTexts(keyword string, now LocalDateTime) ([]string, bool) {
	switch keyword {
	case "rq", "riqi", "date":
		return dateCandidatesWithLabel("今天", now), true
	case "sj", "shijian", "time":
		return timeCandidates(now), true
	case "xq", "xingqi", "week":
		return weekCandidates(now), true
	case "nl", "nongli", "yinli":
		return lunarCandidates(now), true
	case "jidu":
		return []string{fmt.Sprintf("%d年第%d季度", now.Year, (now.Month+2)/3)}, true
	case "tianshu", "daojishi":
		return dayCountCandidates(now), true
	case "zhou":
		return weekCountCandidates(now), true
	case "shengxiao", "shu":
		return []string{fmt.Sprintf("%s年", zodiac[mod(int(now.Year)+8, 12)])}, true
	}
	kind, ok := inlineKeyword(keyword)
	if !ok {
		return nil, false
	}
	return inlineRows(kind, now), true
}

var weekdays = [...]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}
var shortWeekdays = [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}
var englishWeekdays = [...]string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}
var englishFullWeekdays = [...]string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}
var yearDigitsTable = [...]string{"〇", "一", "二", "三", "四", "五", "六", "七", "八", "九"}
var numberDigits = [...]string{"", "一", "二", "三", "四", "五", "六", "七", "八", "九"}
var financialDigits = [...]string{"零", "壹", "贰", "叁", "肆", "伍", "陆", "柒", "捌", "玖"}
var stems = [...]string{"甲", "乙", "丙", "丁", "戊", "己", "庚", "辛", "壬", "癸"}
var branches = [...]string{"子", "丑", "寅", "卯", "辰", "巳", "午", "未", "申", "酉", "戌", "亥"}
var zodiac = [...]string{"鼠", "牛", "虎", "兔", "龙", "蛇", "马", "羊", "猴", "鸡", "狗", "猪"}

func dateValue(now LocalDateTime) time.Time {
	return time.Date(int(now.Year), time.Month(now.Month), int(now.Day), int(now.Hour), int(now.Minute), int(now.Second), 0, time.UTC)
}

func withDate(now LocalDateTime, date time.Time) LocalDateTime {
	return LocalDateTime{Year: uint32(date.Year()), Month: uint32(date.Month()), Day: uint32(date.Day()), Weekday: uint32(date.Weekday()), Hour: now.Hour, Minute: now.Minute, Second: now.Second}
}

func dateCandidatesWithLabel(label string, now LocalDateTime) []string {
	results := dateCandidates(now)
	if lunar, ok := lunarDateText(now); ok {
		results = append(results, lunar)
	}
	if now.Valid() {
		results = append(results, relativeDayLabels(label, now)...)
	}
	return results
}

func dateCandidates(now LocalDateTime) []string {
	weekday := weekdayIndex(now)
	results := []string{
		fmt.Sprintf("%d年%d月%d日", now.Year, now.Month, now.Day),
		fmt.Sprintf("%04d-%02d-%02d", now.Year, now.Month, now.Day),
		fmt.Sprintf("%04d/%02d/%02d", now.Year, now.Month, now.Day),
		fmt.Sprintf("%04d.%02d.%02d", now.Year, now.Month, now.Day),
		fmt.Sprintf("%04d%02d%02d", now.Year, now.Month, now.Day),
		fmt.Sprintf("%02d年%d月%d日", now.Year%100, now.Month, now.Day),
		fmt.Sprintf("%d月%d日", now.Month, now.Day),
		fmt.Sprintf("%02d-%02d", now.Month, now.Day),
		fmt.Sprintf("%02d%02d", now.Month, now.Day),
		fmt.Sprintf("%d年%d月%d日 %s", now.Year, now.Month, now.Day, weekdays[weekday]),
		fmt.Sprintf("%d月%d日 %s", now.Month, now.Day, shortWeekdays[weekday]),
		fmt.Sprintf("%04d-%02d-%02d %s", now.Year, now.Month, now.Day, englishWeekdays[weekday]),
		fmt.Sprintf("%04d-%02d-%02d %02d:%02d", now.Year, now.Month, now.Day, now.Hour, now.Minute),
		fmt.Sprintf("%d月%d日 %02d:%02d", now.Month, now.Day, now.Hour, now.Minute),
		fmt.Sprintf("%s年%s月%s日", yearDigits(now.Year), chineseNumber(now.Month), chineseNumber(now.Day)),
		fmt.Sprintf("%s年%s月%s日", financialDigitsFor(now.Year, 1), financialDigitsFor(now.Month, 1), financialDigitsFor(now.Day, 2)),
	}
	return results
}

func timeCandidates(now LocalDateTime) []string {
	hour12 := now.Hour % 12
	if hour12 == 0 {
		hour12 = 12
	}
	period := "上午"
	upper, lower := "AM", "am"
	if now.Hour >= 12 {
		period, upper, lower = "下午", "PM", "pm"
	}
	colloquialHour := chineseNumber(hour12)
	if hour12 == 2 {
		colloquialHour = "两"
	}
	colloquialMinutes := fmt.Sprintf("%s分", chineseNumber(now.Minute))
	if now.Minute == 0 {
		colloquialMinutes = ""
	} else if now.Minute == 30 {
		colloquialMinutes = "半"
	}
	return []string{
		fmt.Sprintf("%02d:%02d", now.Hour, now.Minute),
		fmt.Sprintf("%02d:%02d:%02d", now.Hour, now.Minute, now.Second),
		fmt.Sprintf("%02d%02d", now.Hour, now.Minute),
		fmt.Sprintf("%02d%02d%02d", now.Hour, now.Minute, now.Second),
		fmt.Sprintf("%s%d:%02d", period, hour12, now.Minute),
		fmt.Sprintf("%s%d点%02d分", period, hour12, now.Minute),
		fmt.Sprintf("%s%s点%s", period, colloquialHour, colloquialMinutes),
		fmt.Sprintf("%d:%02d %s", hour12, now.Minute, upper),
		fmt.Sprintf("%d:%02d%s", hour12, now.Minute, lower),
		fmt.Sprintf("%02d:%02d:%02d %s", hour12, now.Minute, now.Second, upper),
		fmt.Sprintf("%04d-%02d-%02d %02d:%02d:%02d", now.Year, now.Month, now.Day, now.Hour, now.Minute, now.Second),
		fmt.Sprintf("%d年%d月%d日 %02d:%02d", now.Year, now.Month, now.Day, now.Hour, now.Minute),
		fmt.Sprintf("%d月%d日 %s%d:%02d", now.Month, now.Day, period, hour12, now.Minute),
	}
}

func weekCandidates(now LocalDateTime) []string {
	weekday := weekdayIndex(now)
	results := []string{weekdays[weekday]}
	if weekday == 0 {
		results = append(results, "星期天")
	}
	return append(results, englishFullWeekdays[weekday], englishWeekdays[weekday])
}

func lunarCandidates(now LocalDateTime) []string {
	text, ok := lunarDateText(now)
	if !ok {
		return nil
	}
	weekday := weekdayIndex(now)
	return []string{text, fmt.Sprintf("%s %s", text, weekdays[weekday]), fmt.Sprintf("%s %s", text, shortWeekdays[weekday])}
}

func dayCountCandidates(now LocalDateTime) []string {
	if !now.Valid() {
		return nil
	}
	date := dateValue(now)
	elapsed := date.YearDay() - 1
	remaining := daysInYear(date.Year()) - elapsed
	return []string{fmt.Sprintf("已过%d天/剩%d天", elapsed, remaining)}
}

func weekCountCandidates(now LocalDateTime) []string {
	if !now.Valid() {
		return nil
	}
	date := dateValue(now)
	isoYear, week := date.ISOWeek()
	_, total := time.Date(isoYear, time.December, 28, 0, 0, 0, 0, time.UTC).ISOWeek()
	return []string{fmt.Sprintf("已过%d周/剩%d周", week-1, total-(week-1))}
}

func daysInYear(year int) int {
	if time.Date(year, time.December, 31, 0, 0, 0, 0, time.UTC).YearDay() == 366 {
		return 366
	}
	return 365
}

func yearDigits(value uint32) string {
	result := ""
	for _, digit := range fmt.Sprintf("%d", value) {
		result += yearDigitsTable[digit-'0']
	}
	return result
}

func chineseNumber(value uint32) string {
	digit := func(number uint32) string { return numberDigits[number] }
	switch {
	case value <= 9:
		return digit(value)
	case value == 10:
		return "十"
	case value <= 19:
		return "十" + digit(value-10)
	case value%10 == 0:
		return digit(value/10%10) + "十"
	default:
		return digit(value/10%10) + "十" + digit(value%10)
	}
}

func financialDigitsFor(value uint32, minimum int) string {
	text := fmt.Sprintf("%0*d", minimum, value)
	result := ""
	for _, digit := range text {
		result += financialDigits[digit-'0']
	}
	return result
}

type inlineKind struct {
	anchor      string
	date        bool
	time        bool
	week        bool
	lunar       bool
	label       string
	days        int
	years       int
	relativeDay bool
}

func inlineKeyword(keyword string) (inlineKind, bool) {
	keywords := map[string]inlineKind{
		"riqi": {anchor: "日期", date: true}, "rq": {anchor: "日期", date: true},
		"shijian": {anchor: "时间", time: true}, "sj": {anchor: "时间", time: true},
		"xingqi": {anchor: "星期", week: true}, "xq": {anchor: "星期", week: true},
		"nongli": {anchor: "农历", lunar: true}, "nl": {anchor: "农历", lunar: true}, "yinli": {anchor: "阴历", lunar: true},
		"jintian": {anchor: "今天", label: "今天", days: 0, relativeDay: true}, "zuotian": {anchor: "昨天", label: "昨天", days: -1, relativeDay: true},
		"qiantian": {anchor: "前天", label: "前天", days: -2, relativeDay: true}, "mingtian": {anchor: "明天", label: "明天", days: 1, relativeDay: true},
		"houtian": {anchor: "后天", label: "后天", days: 2, relativeDay: true}, "mingnian": {anchor: "明年", label: "明年", years: 1},
		"qunian": {anchor: "去年", label: "去年", years: -1}, "jinnian": {anchor: "今年", label: "今年", years: 0},
		"lainian": {anchor: "来年", label: "来年", years: 1}, "hounian": {anchor: "后年", label: "后年", years: 2},
	}
	value, ok := keywords[keyword]
	return value, ok
}

func inlineRows(kind inlineKind, now LocalDateTime) []string {
	weekday := weekdayIndex(now)
	switch {
	case kind.date:
		results := inlineDateRows(now)
		if now.Valid() {
			results = append(results, relativeDayLabels("今天", now)...)
		}
		return results
	case kind.time:
		hour12 := now.Hour % 12
		if hour12 == 0 {
			hour12 = 12
		}
		period := "上午"
		if now.Hour >= 12 {
			period = "下午"
		}
		return []string{fmt.Sprintf("%02d:%02d", now.Hour, now.Minute), fmt.Sprintf("%02d:%02d:%02d", now.Hour, now.Minute, now.Second), fmt.Sprintf("%s%d:%02d", period, hour12, now.Minute)}
	case kind.week:
		return []string{weekdays[weekday], shortWeekdays[weekday]}
	case kind.lunar:
		if text, ok := lunarDateText(now); ok {
			return []string{text}
		}
		return nil
	case kind.label != "":
		if !now.Valid() {
			return nil
		}
		if kind.relativeDay {
			date := withDate(now, dateValue(now).AddDate(0, 0, kind.days))
			return append(inlineDateRows(date), relativeDayLabels(kind.label, date)...)
		}
		if kind.years != 0 || kind.label == "今年" {
			date := dateValue(now)
			year := date.Year() + kind.years
			if year < 1 || year > 9999 {
				return nil
			}
			return []string{fmt.Sprintf("%s(%d年)", kind.label, year)}
		}
	}
	return nil
}

func inlineDateRows(now LocalDateTime) []string {
	weekday := weekdayIndex(now)
	return []string{
		fmt.Sprintf("%d年%d月%d日", now.Year, now.Month, now.Day),
		fmt.Sprintf("%04d-%02d-%02d", now.Year, now.Month, now.Day),
		fmt.Sprintf("%d年%d月%d日 %s", now.Year, now.Month, now.Day, weekdays[weekday]),
	}
}

func relativeDayLabels(label string, now LocalDateTime) []string {
	weekday := weekdayIndex(now)
	date := fmt.Sprintf("%d月%d日", now.Month, now.Day)
	return []string{fmt.Sprintf("%s(%s)", label, date), fmt.Sprintf("%s(%s)", label, weekdays[weekday]), fmt.Sprintf("%s(%s %s)", label, date, weekdays[weekday])}
}

func weekdayIndex(now LocalDateTime) int {
	if now.Weekday > 6 {
		return 6
	}
	return int(now.Weekday)
}

func lunarDateText(now LocalDateTime) (string, bool) {
	if now.Year < minLunarYear || now.Year > maxLunarYear || !now.Valid() {
		return "", false
	}
	year := now.Year
	info := lunarYears[year-minLunarYear]
	if compareDate(int(now.Year), now.Month, now.Day, info.newYear) < 0 {
		year--
		if year < minLunarYear {
			return "", false
		}
		info = lunarYears[year-minLunarYear]
	}
	offset := daysBetween(info.newYear, lunarDate{year: int(now.Year), month: uint8(now.Month), day: uint8(now.Day)})
	for index := 0; index < info.monthCount; index++ {
		monthDays := int(info.monthDays[index])
		if offset < monthDays {
			month := info.monthCodes[index]
			leap := month < 0
			if leap {
				month = -month
			}
			cycle := int(year) - 4
			return fmt.Sprintf("%s%s年%s%s月%s日", stems[mod(cycle, 10)], branches[mod(cycle, 12)], ternary(leap, "闰", ""), chineseNumber(uint32(month)), chineseNumber(uint32(offset+1))), true
		}
		offset -= monthDays
	}
	return "", false
}

func ternary(condition bool, yes, no string) string {
	if condition {
		return yes
	}
	return no
}

func compareDate(year int, month, day uint32, other lunarDate) int {
	left := daysFromCivil(year, month, day)
	right := daysFromCivil(other.year, uint32(other.month), uint32(other.day))
	if left < right {
		return -1
	}
	if left > right {
		return 1
	}
	return 0
}

func daysBetween(start, end lunarDate) int {
	return daysFromCivil(end.year, uint32(end.month), uint32(end.day)) - daysFromCivil(start.year, uint32(start.month), uint32(start.day))
}

func daysFromCivil(year int, month, day uint32) int {
	y := year
	m := int(month)
	d := int(day)
	if m <= 2 {
		y--
	}
	era := y / 400
	yoe := y - era*400
	mp := m
	if m > 2 {
		mp -= 3
	} else {
		mp += 9
	}
	doy := (153*mp+2)/5 + d - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return era*146097 + doe - 719468
}

func mod(value, divisor int) int {
	result := value % divisor
	if result < 0 {
		return result + divisor
	}
	return result
}
