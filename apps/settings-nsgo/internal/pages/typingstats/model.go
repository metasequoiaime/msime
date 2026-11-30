package typingstats

import (
	"encoding/json"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"msime/settings-nsgo/internal/widgets/chart"
)

// Retention is how long recorded days are kept: forever, 30d, 90d, 180d or 365d. Rust reads anything else as forever, never as a shorter window.
type Retention string

// RetentionChoices are the retentions in the order the select offers them.
var RetentionChoices = []Retention{"forever", "30d", "90d", "180d", "365d"}

// Breakdown is the characters by kind and by source (typing-speed.ts TypingBreakdown).
type Breakdown struct {
	Characters map[string]int64 `json:"characters"`
	Sources    map[string]int64 `json:"sources"`
}

// Selections counts commits by candidate position: Ranks[0] the first candidate, up to nine, and Beyond the rest.
type Selections struct {
	Ranks  []int64 `json:"ranks"`
	Beyond int64   `json:"beyond"`
}

// Statistics is client-services' TypingStatistics as the page reads it.
type Statistics struct {
	Enabled bool `json:"enabled"`
	// Retention is absent from documents written before automatic clean-up existed, which keep everything.
	Retention    Retention                   `json:"retention"`
	Total        int64                       `json:"total"`
	Days         map[string]int64            `json:"days"`
	Detail       Breakdown                   `json:"detail"`
	DailyDetails map[string]Breakdown        `json:"dailyDetails"`
	Selections   Selections                  `json:"selections"`
	DailyActive  map[string]int64            `json:"dailyActiveMs"`
	DailyHours   map[string][]int64          `json:"dailyHours"`
	DailyKeys    map[string]map[string]int64 `json:"dailyKeys"`
}

// Status is the typing_statistics answer with status:true: the statistics and why they may be empty.
type Status struct {
	Statistics Statistics `json:"statistics"`
	// Availability is ready once the statistics file exists, neverWritten before.
	Availability string `json:"availability"`
	LastWritten  *int64 `json:"lastWrittenMs"`
}

// decodeStatus reads a status, keeping the raw form so an unchanged poll can be recognized.
func decodeStatus(raw json.RawMessage) (Status, error) {
	var s Status
	err := json.Unmarshal(raw, &s)
	return s, err
}

var dayKeyPattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// DayKey is t's calendar date in t's location as YYYY-MM-DD.
func DayKey(t time.Time) string { return t.Format("2006-01-02") }

// DayLabel writes a day key as 9月28日.
func DayLabel(key string) string {
	parts := strings.Split(key, "-")
	if len(parts) != 3 {
		return key
	}
	m, err1 := strconv.Atoi(parts[1])
	d, err2 := strconv.Atoi(parts[2])
	if err1 != nil || err2 != nil {
		return key
	}
	return strconv.Itoa(m) + "月" + strconv.Itoa(d) + "日"
}

// RecentDays are the length days ending with today, oldest first.
func RecentDays(length int, today time.Time) []chart.Day {
	start := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, today.Location())
	out := make([]chart.Day, length)
	for i := range out {
		date := start.AddDate(0, 0, -(length - i - 1))
		out[i] = chart.Day{Key: DayKey(date), Label: strconv.Itoa(int(date.Month())) + "月" + strconv.Itoa(date.Day()) + "日"}
	}
	return out
}

// RecordedDays are the well-formed day keys of days in date order; malformed keys a host wrote are ignored.
func RecordedDays(days map[string]int64) []string {
	var keys []string
	for k := range days {
		if dayKeyPattern.MatchString(k) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return keys
}

// parseDay reads a day key as midnight UTC, comparing calendar dates without daylight-saving's 23- and 25-hour days.
func parseDay(key string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", key)
	return t, err == nil
}

// AddDays is the day key days after key, key itself when it is malformed.
func AddDays(key string, days int) string {
	t, ok := parseDay(key)
	if !ok {
		return key
	}
	return DayKey(t.AddDate(0, 0, days))
}

// MobileTrendLength is how many days the phone's trend covers: from the first recorded day to today, at least 30 and at most 366.
func MobileTrendLength(days map[string]int64, today time.Time) int {
	recorded := RecordedDays(days)
	if len(recorded) == 0 {
		return 30
	}
	start, ok := parseDay(recorded[0])
	if !ok {
		return 30
	}
	end, _ := parseDay(DayKey(today))
	span := int(math.Floor(end.Sub(start).Hours()/24)) + 1
	return min(max(span, 30), 366)
}

// CurrentStreak is how many consecutive days up to today, or up to yesterday while today has nothing yet, have records.
func CurrentStreak(recorded []string, today string) int {
	present := map[string]bool{}
	for _, k := range recorded {
		present[k] = true
	}
	cursor := today
	if !present[today] {
		cursor = AddDays(today, -1)
	}
	streak := 0
	for present[cursor] {
		streak++
		cursor = AddDays(cursor, -1)
	}
	return streak
}

// LongestStreak is the longest run of consecutive recorded days; recorded is in date order.
func LongestStreak(recorded []string) int {
	if len(recorded) == 0 {
		return 0
	}
	longest, run := 1, 1
	for i := 1; i < len(recorded); i++ {
		if recorded[i] == recorded[i-1] {
			continue
		}
		if recorded[i] == AddDays(recorded[i-1], 1) {
			run++
		} else {
			run = 1
		}
		longest = max(longest, run)
	}
	return longest
}

// FormatActiveTime writes milliseconds of active typing as 0分, 45秒, 12分, 2小时 or 1小时5分.
func FormatActiveTime(ms int64) string {
	if ms <= 0 {
		return "0分"
	}
	minutes := ms / 60_000
	if minutes == 0 {
		return strconv.FormatInt(max(1, chart.Round(float64(ms)/1000)), 10) + "秒"
	}
	hours, rest := minutes/60, minutes%60
	switch {
	case hours == 0:
		return strconv.FormatInt(rest, 10) + "分"
	case rest == 0:
		return strconv.FormatInt(hours, 10) + "小时"
	}
	return strconv.FormatInt(hours, 10) + "小时" + strconv.FormatInt(rest, 10) + "分"
}

// WithUnknown adds to each map the part of total its counts leave unclassified, under unknown.
func WithUnknown(b Breakdown, total int64) Breakdown {
	out := Breakdown{Characters: map[string]int64{}, Sources: map[string]int64{}}
	var chars, sources int64
	for k, v := range b.Characters {
		out.Characters[k] = v
		chars += v
	}
	for k, v := range b.Sources {
		out.Sources[k] = v
		sources += v
	}
	out.Characters["unknown"] += max(0, total-chars)
	out.Sources["unknown"] += max(0, total-sources)
	return out
}

// Scoped is the breakdown of the days in scope, nil being the whole history.
func Scoped(s Statistics, scope []string) Breakdown {
	if scope == nil {
		return WithUnknown(s.Detail, s.Total)
	}
	out := Breakdown{Characters: map[string]int64{}, Sources: map[string]int64{}}
	for _, key := range scope {
		d := WithUnknown(s.DailyDetails[key], s.Days[key])
		for k, v := range d.Characters {
			out.Characters[k] += v
		}
		for k, v := range d.Sources {
			out.Sources[k] += v
		}
	}
	return out
}

// Readable is the characters that count toward speed: Han, Latin and other letters (kana, hangul), not digits, punctuation, emoji or symbols, so a phone number typed in a burst is no typing speed.
func Readable(b Breakdown) int64 {
	return b.Characters["han"] + b.Characters["latin"] + b.Characters["otherLetter"]
}

// PerMinute is characters per active minute, 0 while either is missing.
func PerMinute(characters, activeMs int64) float64 {
	if characters <= 0 || activeMs <= 0 {
		return 0
	}
	return float64(characters) / (float64(activeMs) / 60_000)
}

// Hours is the number of hourly buckets per day.
const Hours = 24

// fastestDayMinimumMs is the least active time a day needs to rank as fastest or to be drawn on the speed line, so a short burst does not lead for good.
const fastestDayMinimumMs = 60_000

// Activity is what the overview derives from the statistics for today (typing-statistics-model.ts ActivityMetrics).
type Activity struct {
	RecordedDays      int
	AveragePerDay     float64
	TodayActiveMs     int64
	TotalActiveMs     int64
	TodaySpeed        float64
	AverageSpeed      float64
	FastestSpeed      float64
	FastestDay        string
	CurrentStreak     int
	LongestStreak     int
	BestDay           string
	BestDayCharacters int64
	// TodayHours are today's 24 buckets, nil when the host recorded none for today.
	TodayHours []int64
	// HasActivity is false while no active time was ever measured, which differs from a measured speed of zero.
	HasActivity bool
}

// ActivityOf derives the overview from s for today.
func ActivityOf(s Statistics, today string) Activity {
	recorded := RecordedDays(s.Days)
	a := Activity{RecordedDays: len(recorded)}
	var readable, characters int64
	for _, key := range recorded {
		active := s.DailyActive[key]
		r := Readable(s.DailyDetails[key])
		if active > 0 {
			a.TotalActiveMs += active
			readable += r
			if active >= fastestDayMinimumMs {
				// Days are in order and only a strictly faster one replaces the leader, so a tie keeps the earliest day.
				if speed := PerMinute(r, active); speed > a.FastestSpeed {
					a.FastestSpeed, a.FastestDay = speed, key
				}
			}
		}
		count := s.Days[key]
		characters += count
		if count > a.BestDayCharacters {
			a.BestDayCharacters, a.BestDay = count, key
		}
	}
	if len(recorded) > 0 {
		a.AveragePerDay = float64(characters) / float64(len(recorded))
	}
	a.TodayActiveMs = s.DailyActive[today]
	a.TodaySpeed = PerMinute(Readable(s.DailyDetails[today]), a.TodayActiveMs)
	a.AverageSpeed = PerMinute(readable, a.TotalActiveMs)
	a.CurrentStreak = CurrentStreak(recorded, today)
	a.LongestStreak = LongestStreak(recorded)
	if h := s.DailyHours[today]; len(h) == Hours {
		a.TodayHours = h
	}
	a.HasActivity = a.TotalActiveMs > 0
	return a
}

// Usual is the mean of each hour over the earlier days with a full set of buckets and some input, and how many days that is; nil when there are none.
func Usual(hours map[string][]int64, today string) ([]float64, int) {
	sums := make([]float64, Hours)
	days := 0
	for key, h := range hours {
		if key >= today || len(h) != Hours {
			continue
		}
		any := false
		for _, v := range h {
			if v > 0 {
				any = true
			}
		}
		if !any {
			continue
		}
		for i, v := range h {
			sums[i] += float64(v)
		}
		days++
	}
	if days == 0 {
		return nil, 0
	}
	for i := range sums {
		sums[i] /= float64(days)
	}
	return sums, days
}

// DailySpeeds is each day's characters per active minute, NaN for a day below the minute the fastest day needs.
func DailySpeeds(s Statistics, keys []string) []float64 {
	out := make([]float64, len(keys))
	for i, key := range keys {
		active := s.DailyActive[key]
		if active < fastestDayMinimumMs {
			out[i] = math.NaN()
			continue
		}
		out[i] = PerMinute(Readable(s.DailyDetails[key]), active)
	}
	return out
}

// DetailDays is how many recorded days the daily table lists.
const DetailDays = 30

// DetailRow is one row of the daily table.
type DetailRow struct {
	Key                              string
	Total, Han, Latin, Number, Punct int64
	// Other holds other scripts, emoji, symbols and what history left unclassified.
	Other int64
	// ActiveMs is nil for a day from before active time was measured, unknown rather than zero.
	ActiveMs *int64
	Speed    float64
}

// DetailRows are the latest recorded days up to today, newest first.
func DetailRows(s Statistics, today string) []DetailRow {
	var keys []string
	for _, k := range RecordedDays(s.Days) {
		if k <= today {
			keys = append(keys, k)
		}
	}
	if len(keys) > DetailDays {
		keys = keys[len(keys)-DetailDays:]
	}
	rows := make([]DetailRow, 0, len(keys))
	for i := len(keys) - 1; i >= 0; i-- {
		key := keys[i]
		total := s.Days[key]
		detail := s.DailyDetails[key]
		c := WithUnknown(detail, total).Characters
		var classified int64
		for _, v := range c {
			classified += v
		}
		r := DetailRow{Key: key, Total: total, Han: c["han"], Latin: c["latin"], Number: c["number"], Punct: c["punctuation"]}
		r.Other = max(0, classified-r.Han-r.Latin-r.Number-r.Punct)
		if active, ok := s.DailyActive[key]; ok {
			r.ActiveMs = &active
			r.Speed = PerMinute(Readable(detail), active)
		}
		rows = append(rows, r)
	}
	return rows
}

// Slice is one part of a distribution.
type Slice struct {
	ID     string
	Title  string
	Count  int64
	Color  uint32
	Symbol string
}

var palette = []uint32{0x19a78d, 0x4c8ee8, 0x7772df, 0xe59b43, 0xdb6f9f, 0xa879d7, 0x98705a, 0x888b92}

// Palette is the distributions' colors, the first the candidate positions' bars.
func Palette(i int) uint32 { return palette[i%len(palette)] }

var characterKinds = [][3]string{
	{"han", "汉字", "汉"}, {"latin", "拉丁字母", "A"}, {"otherLetter", "其他文字", "文"}, {"number", "数字", "123"},
	{"punctuation", "标点", "，"}, {"emoji", "表情", "😀"}, {"symbol", "其他符号", "#"}, {"unknown", "历史未分类", "?"},
}

var sourceKinds = [][3]string{
	{"quanpin", "全拼 26 键", "全"}, {"nineKey", "全拼 9 键", "9"}, {"fourteenKey", "全拼 14 键", "14"}, {"eighteenKey", "全拼 18 键", "18"},
	{"shuangpin", "小鹤双拼", "鹤"}, {"ziranma", "自然码双拼", "自"}, {"microsoft", "微软双拼", "微"}, {"shoudao", "首道双拼", "首"},
	{"smart_abc", "智能 ABC 双拼", "智"}, {"wubi", "五笔", "五"}, {"japanese", "日语", "日"}, {"korean", "韩语", "韩"},
	{"cantonese", "粤拼", "粤"}, {"zhuyin", "注音", "注"}, {"vietnamese", "越南语", "越"}, {"tibetan", "藏文", "藏"},
	{"stroke", "笔画", "笔"}, {"handwriting", "手写", "手"}, {"english", "英文键盘", "A"}, {"local", "本地输入", "本"},
	{"ai", "AI 润色", "✦"}, {"reply", "高情商回复", "回"}, {"voice", "语音输入", "♪"}, {"unknown", "历史未分类", "?"},
}

// chineseSources are the sources typed in the Chinese keyboard mode.
var chineseSources = []string{"quanpin", "nineKey", "fourteenKey", "eighteenKey", "shuangpin", "ziranma", "microsoft", "shoudao",
	"smart_abc", "wubi", "cantonese", "zhuyin", "stroke"}

func aiSource(id string) bool { return id == "ai" || id == "reply" }

// Distributions are the page's three distributions of b: character kinds, input schemes and keyboard modes. Without AI generation (the host's ai_generation false) the AI polish and smart reply sources are not drawn; their history stays in the file (statistics-distribution-model.ts).
func Distributions(b Breakdown, aiGeneration bool) (characters, sources, modes []Slice) {
	for i, k := range characterKinds {
		characters = append(characters, Slice{ID: k[0], Title: k[1], Count: b.Characters[k[0]], Color: Palette(i), Symbol: k[2]})
	}
	for i, k := range sourceKinds {
		if !aiGeneration && aiSource(k[0]) {
			continue
		}
		sources = append(sources, Slice{ID: k[0], Title: k[1], Count: b.Sources[k[0]], Color: Palette(i), Symbol: k[2]})
	}
	var chinese int64
	for _, id := range chineseSources {
		chinese += b.Sources[id]
	}
	all := []Slice{
		{ID: "chinese", Title: "中文模式", Count: chinese, Color: palette[0], Symbol: "中"},
		{ID: "japanese", Title: "日语模式", Count: b.Sources["japanese"], Color: palette[4], Symbol: "日"},
		{ID: "korean", Title: "韩语模式", Count: b.Sources["korean"], Color: palette[6], Symbol: "韩"},
		// The palette's colors are all taken here; Vietnamese and Tibetan have their own, as smart reply does.
		{ID: "vietnamese", Title: "越南语模式", Count: b.Sources["vietnamese"], Color: 0xd0605e, Symbol: "越"},
		{ID: "tibetan", Title: "藏文模式", Count: b.Sources["tibetan"], Color: 0xb8873a, Symbol: "藏"},
		{ID: "english", Title: "英文模式", Count: b.Sources["english"], Color: palette[1], Symbol: "A"},
		{ID: "local", Title: "本地输入", Count: b.Sources["local"], Color: palette[5], Symbol: "本"},
		{ID: "ai", Title: "AI 润色", Count: b.Sources["ai"], Color: palette[3], Symbol: "✦"},
		{ID: "reply", Title: "高情商回复", Count: b.Sources["reply"], Color: 0x55bfa0, Symbol: "回"},
		{ID: "voice", Title: "语音输入", Count: b.Sources["voice"], Color: palette[2], Symbol: "♪"},
		{ID: "unknown", Title: "历史未分类", Count: b.Sources["unknown"], Color: palette[7], Symbol: "?"},
	}
	for _, s := range all {
		if aiGeneration || !aiSource(s.ID) {
			modes = append(modes, s)
		}
	}
	return characters, sources, modes
}

// SelectionTotal is every commit counted by position: the nine ranks and those beyond.
func SelectionTotal(s Selections) (ranks [9]int64, total int64) {
	for i := range ranks {
		if i < len(s.Ranks) {
			ranks[i] = s.Ranks[i]
		}
		total += ranks[i]
	}
	return ranks, total + s.Beyond
}
