package account

import (
	"regexp"
	"time"
)

// time 0.3.55 的 RFC 3339 允许任意单字节日期分隔符；标准库负责日历和时区解析，词法约束排除其额外接受的宽松形式。
const accountTimePrefix = `[0-9]{4}-[0-9]{2}-[0-9]{2}[\x00-\x7f][0-9]{2}:[0-9]{2}:(?:[0-5][0-9]|60)`
const accountTimeOffset = `(?:[Zz]|[+-](?:[01][0-9]|2[0-3]):[0-5][0-9])`

var accountTimeShape = regexp.MustCompile(`^(?:` + accountTimePrefix + accountTimeOffset + `|` + accountTimePrefix + `[.][0-9]+` + accountTimeOffset + `)$`)

func validAccountTimestamp(value string) bool {
	_, valid := parseAccountTimestamp(value)
	return valid
}

func parseAccountTimestamp(value string) (time.Time, bool) {
	if len(value) > 64 || !accountTimeShape.MatchString(value) {
		return time.Time{}, false
	}
	value = value[:10] + "T" + value[11:]
	if value[len(value)-1] == 'z' {
		value = value[:len(value)-1] + "Z"
	}
	leap := value[17:19] == "60"
	if leap {
		value = value[:17] + "59" + value[19:]
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, false
	}
	if !leap {
		return parsed, true
	}
	// 原库把闰秒映射到前一秒的最后一纳秒，仅接受 UTC 月末；月份和时区转换仍交给标准库。
	utc := parsed.UTC()
	if utc.Hour() != 23 || utc.Minute() != 59 || utc.Second() != 59 || utc.Add(time.Second).Day() != 1 {
		return time.Time{}, false
	}
	return parsed.Add(time.Second - time.Nanosecond - time.Duration(parsed.Nanosecond())), true
}
