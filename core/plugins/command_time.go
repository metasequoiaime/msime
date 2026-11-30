package plugins

import (
	"strconv"
	"strings"
	"time"
)

// formatCommandDateTime 复现 time 0.3.55 的 strftime 方言；这里只格式化无时区的校验时刻。
// 日期、时间字段均可用，但不能因为 Go 的 time.Time 有 Location 就放行时区或时间戳。
func formatCommandDateTime(format string, instant time.Time) (string, bool) {
	var output strings.Builder
	for {
		at := strings.IndexByte(format, '%')
		if at < 0 {
			output.WriteString(format)
			return output.String(), true
		}
		output.WriteString(format[:at])
		format = format[at+1:]
		if format == "" {
			return "", false
		}
		padding := byte(0)
		if strings.ContainsRune("_-0", rune(format[0])) {
			padding = format[0]
			format = format[1:]
			if format == "" {
				return "", false
			}
		}
		code := format[0]
		format = format[1:]
		value, ok := commandTimePart(code, padding, instant)
		if !ok {
			return "", false
		}
		output.WriteString(value)
	}
}

func commandTimePart(code, padding byte, instant time.Time) (string, bool) {
	number, width, defaultPadding := 0, 2, byte('0')
	isoYear, isoWeek := instant.ISOWeek()
	weekday := int(instant.Weekday())
	switch code {
	case '%':
		return "%", true
	case 'a':
		return instant.Weekday().String()[:3], true
	case 'A':
		return instant.Weekday().String(), true
	case 'b', 'h':
		return instant.Month().String()[:3], true
	case 'B':
		return instant.Month().String(), true
	case 'c':
		return instant.Format("Mon Jan _2 15:04:05 2006"), true
	case 'C':
		number = instant.Year() / 100
	case 'd':
		number = instant.Day()
	case 'D', 'x':
		return instant.Format("01/02/06"), true
	case 'e':
		number = instant.Day()
		defaultPadding = '_'
	case 'F':
		return instant.Format("2006-01-02"), true
	case 'g':
		number = isoYear % 100
	case 'G':
		number = isoYear
		width = 4
		padding = '0'
	case 'H':
		number = instant.Hour()
	case 'I':
		number = instant.Hour() % 12
		if number == 0 {
			number = 12
		}
	case 'j':
		number = instant.YearDay()
		width = 3
	case 'k':
		number = instant.Hour()
		defaultPadding = '_'
	case 'l':
		number = instant.Hour() % 12
		if number == 0 {
			number = 12
		}
		defaultPadding = '_'
	case 'm':
		number = int(instant.Month())
	case 'M':
		number = instant.Minute()
	case 'n':
		return "\n", true
	case 'p':
		return instant.Format("PM"), true
	case 'P':
		return strings.ToLower(instant.Format("PM")), true
	case 'r':
		return instant.Format("03:04:05 PM"), true
	case 'R':
		return instant.Format("15:04"), true
	case 'S':
		number = instant.Second()
	case 't':
		return "\t", true
	case 'T', 'X':
		return instant.Format("15:04:05"), true
	case 'u':
		return strconv.Itoa((weekday+6)%7 + 1), true
	case 'U':
		number = (instant.YearDay() - weekday + 6) / 7
	case 'V':
		number = isoWeek
	// Rust 的此项使用 one_indexed=true，星期日为 1，不能套用平台 strftime 的从 0 编号。
	case 'w':
		return strconv.Itoa(weekday + 1), true
	case 'W':
		number = (instant.YearDay() - (weekday+6)%7 + 6) / 7
	case 'y':
		number = instant.Year() % 100
	case 'Y':
		number = instant.Year()
		width = 4
		padding = '0'
	default:
		return "", false
	}
	if padding == 0 {
		padding = defaultPadding
	}
	value := strconv.Itoa(number)
	if padding == '-' || len(value) >= width {
		return value, true
	}
	fill := "0"
	if padding == '_' {
		fill = " "
	}
	return strings.Repeat(fill, width-len(value)) + value, true
}
