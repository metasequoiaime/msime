package svc

import (
	"sort"
	"time"

	"msime/core/base/sjson"
)

const (
	typingStatisticsWeekDays           = 7
	typingStatisticsHeatmapDays        = 84
	typingStatisticsMinSelectionSample = 50
	typingStatisticsSpeedBadgeMs       = 10 * 60 * 1000
)

type typingStatisticsSummaryDocument struct {
	Enabled       bool                                        `json:"enabled"`
	Total         uint64                                      `json:"total"`
	Days          map[string]uint64                           `json:"days"`
	Detail        typingStatisticsSummaryBreakdown            `json:"detail"`
	DailyDetails  map[string]typingStatisticsSummaryBreakdown `json:"dailyDetails"`
	Selections    typingStatisticsSummarySelections           `json:"selections"`
	DailyActiveMs map[string]uint64                           `json:"dailyActiveMs"`
	DailyHours    map[string][]uint64                         `json:"dailyHours"`
	DailyKeys     map[string]map[string]uint64                `json:"dailyKeys"`
	Efficiency    typingStatisticsSummaryEfficiency           `json:"efficiency"`
	LongestRun    typingStatisticsSummaryRun                  `json:"longestRun"`
	DailyVoiceMs  map[string]uint64                           `json:"dailyVoiceMs"`
	SkinsTried    []string                                    `json:"skinsTried"`
	Achievements  map[string]string                           `json:"achievements"`
}

type typingStatisticsSummaryBreakdown struct {
	Characters map[string]uint64 `json:"characters"`
	Sources    map[string]uint64 `json:"sources"`
}

type typingStatisticsSummarySelections struct {
	Ranks  []uint64 `json:"ranks"`
	Beyond uint64   `json:"beyond"`
}

type typingStatisticsSummaryEfficiency struct {
	Commits           uint64 `json:"commits"`
	TypedKeys         uint64 `json:"typed_keys"`
	SpelledKeys       uint64 `json:"spelled_keys"`
	SentenceCommits   uint64 `json:"sentence_commits"`
	PredictionCommits uint64 `json:"prediction_commits"`
}

type typingStatisticsSummaryRun struct {
	Characters uint64 `json:"characters"`
	Day        string `json:"day"`
}

type typingStatisticsSummaryInputs struct {
	UserWords *uint64
}

type typingStatisticsDayCount struct {
	Day   string `json:"day"`
	Count uint64 `json:"count"`
}

type typingStatisticsOverviewSummary struct {
	WeekTotal            uint64                     `json:"week_total"`
	PreviousWeekTotal    uint64                     `json:"previous_week_total"`
	Last7                []typingStatisticsDayCount `json:"last7"`
	AverageSpeed         *float64                   `json:"average_speed"`
	PreviousAverageSpeed *float64                   `json:"previous_average_speed"`
	FirstCandidateRate   *float64                   `json:"first_candidate_rate"`
	KeystrokesSavedRate  *float64                   `json:"keystrokes_saved_rate"`
	CurrentStreak        uint64                     `json:"current_streak"`
	LongestStreak        uint64                     `json:"longest_streak"`
}

type typingStatisticsPeakWindow struct {
	Start uint8 `json:"start"`
	End   uint8 `json:"end"`
}

type typingStatisticsHabitsSummary struct {
	Weeks12    []typingStatisticsDayCount       `json:"weeks12"`
	Hours24    []uint64                         `json:"hours24"`
	UsualHours *[]float64                       `json:"usual_hours"`
	PeakWindow *typingStatisticsPeakWindow      `json:"peak_window"`
	ActiveDays uint64                           `json:"active_days"`
	Breakdown  typingStatisticsSummaryBreakdown `json:"breakdown"`
}

type typingStatisticsKeysSummary struct {
	PerCharacterKeys         *float64                    `json:"per_character_keys"`
	PreviousPerCharacterKeys *float64                    `json:"previous_per_character_keys"`
	BackspaceRate            *float64                    `json:"backspace_rate"`
	PredictionRate           *float64                    `json:"prediction_rate"`
	LongestRun               *typingStatisticsSummaryRun `json:"longest_run"`
	Positions                *[4]float64                 `json:"positions"`
}

type typingStatisticsAchievement struct {
	ID          string  `json:"id"`
	Glyph       string  `json:"glyph"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Group       string  `json:"group"`
	UnlockedDay *string `json:"unlocked_day"`
	Current     uint64  `json:"current"`
	Target      uint64  `json:"target"`
}

type typingStatisticsSummary struct {
	Overview     typingStatisticsOverviewSummary `json:"overview"`
	Habits       typingStatisticsHabitsSummary   `json:"habits"`
	Keys         typingStatisticsKeysSummary     `json:"keys"`
	Achievements []typingStatisticsAchievement   `json:"achievements"`
}

type typingStatisticsAchievementSpec struct {
	ID, Glyph, Title, Description, Group string
	Target                               uint64
}

var typingStatisticsAchievementSpecs = []typingStatisticsAchievementSpec{
	{"chars_10k", "1万", "初出茅庐", "累计输入 1 万字", "volume", 10000},
	{"chars_100k", "10万", "十万字", "累计输入 10 万字", "volume", 100000},
	{"chars_1m", "百万", "著作等身", "累计输入 100 万字", "volume", 1000000},
	{"streak_7", "7", "连续一周", "连续使用 7 天", "streak", 7},
	{"streak_30", "30", "连续 30 天", "连续使用 30 天", "streak", 30},
	{"streak_100", "100", "百日坚持", "连续使用 100 天", "streak", 100},
	{"speed_60", "60", "快手", "平均每分钟 60 字", "skill", 60},
	{"accuracy_90", "准", "神准", "首选命中超 90%", "skill", 90},
	{"sentence_1000", "整", "整句达人", "整句上屏 1000 次", "skill", 1000},
	{"night_owl", "夜", "夜猫子", "深夜输入 1000 字", "streak", 1000},
	{"early_bird", "早", "早起鸟", "早上 6 点前输入", "streak", 1},
	{"shuangpin_10k", "双", "双拼玩家", "用双拼输入 1 万字", "skill", 10000},
	{"handwriting_500", "笔", "书法家", "手写 500 个字", "fun", 500},
	{"voice_1h", "声", "动口不动手", "语音输入 1 小时", "fun", 60},
	{"words_50", "词", "造词者", "添加 50 个自定义词", "fun", 50},
	{"skins_5", "肤", "换装达人", "试用 5 款皮肤", "fun", 5},
}

func typingStatisticsBuildSummary(document map[string]any, today string, inputs typingStatisticsSummaryInputs) (typingStatisticsSummary, error) {
	data, err := typingStatisticsSummaryDocumentFromMap(document)
	if err != nil {
		return typingStatisticsSummary{}, err
	}
	return typingStatisticsSummarize(data, today, inputs), nil
}

func typingStatisticsSummaryDocumentFromMap(document map[string]any) (typingStatisticsSummaryDocument, error) {
	data, err := sjson.Marshal(document)
	if err != nil {
		return typingStatisticsSummaryDocument{}, err
	}
	var result typingStatisticsSummaryDocument
	if err := sjson.Unmarshal(data, &result); err != nil {
		return typingStatisticsSummaryDocument{}, err
	}
	return result, nil
}

func typingStatisticsSummarize(data typingStatisticsSummaryDocument, today string, inputs typingStatisticsSummaryInputs) typingStatisticsSummary {
	week := typingStatisticsSummaryWindow(today, 0, typingStatisticsWeekDays)
	previous := typingStatisticsSummaryWindow(today, typingStatisticsWeekDays, typingStatisticsWeekDays)
	heatmap := typingStatisticsSummaryWindow(today, 0, typingStatisticsHeatmapDays)
	recorded := make([]string, 0, len(data.Days))
	for day := range data.Days {
		recorded = append(recorded, day)
	}
	sort.Strings(recorded)
	currentStreak := typingStatisticsCurrentStreak(recorded, today)
	longestStreak := typingStatisticsLongestStreak(recorded)
	selections := data.Selections.Beyond
	for _, count := range data.Selections.Ranks {
		selections += count
	}
	var firstCandidate uint64
	if len(data.Selections.Ranks) > 0 {
		firstCandidate = data.Selections.Ranks[0]
	}
	average := typingStatisticsAverageSpeed(data, week)
	previousAverage := typingStatisticsAverageSpeed(data, previous)
	var firstRate, savedRate *float64
	if selections >= typingStatisticsMinSelectionSample {
		value := float64(firstCandidate) / float64(selections)
		firstRate = &value
	}
	if data.Efficiency.SpelledKeys > 0 {
		value := 1 - float64(data.Efficiency.TypedKeys)/float64(data.Efficiency.SpelledKeys)
		if value < 0 {
			value = 0
		}
		savedRate = &value
	}
	positions := typingStatisticsPositions(data)
	var longestRun *typingStatisticsSummaryRun
	if data.LongestRun.Characters > 0 {
		run := data.LongestRun
		longestRun = &run
	}
	return typingStatisticsSummary{
		Overview: typingStatisticsOverviewSummary{
			WeekTotal: typingStatisticsSumDays(data.Days, week), PreviousWeekTotal: typingStatisticsSumDays(data.Days, previous), Last7: typingStatisticsDayCounts(data.Days, week),
			AverageSpeed: average, PreviousAverageSpeed: previousAverage, FirstCandidateRate: firstRate, KeystrokesSavedRate: savedRate, CurrentStreak: currentStreak, LongestStreak: longestStreak,
		},
		Habits:       typingStatisticsHabits(data, today, heatmap, week),
		Keys:         typingStatisticsKeys(data, week, previous, positions, longestRun),
		Achievements: typingStatisticsAchievements(data, today, inputs, longestStreak, average, week),
	}
}

func typingStatisticsSummaryWindow(today string, offset, length int) []string {
	result := make([]string, 0, length)
	parsed, err := time.Parse("2006-01-02", today)
	if err != nil || parsed.Format("2006-01-02") != today {
		return result
	}
	for index := length - 1; index >= 0; index-- {
		day := parsed.AddDate(0, 0, -(offset + index)).Format("2006-01-02")
		result = append(result, day)
	}
	return result
}

func typingStatisticsSumDays(days map[string]uint64, selected []string) uint64 {
	var total uint64
	for _, day := range selected {
		total += days[day]
	}
	return total
}

func typingStatisticsDayCounts(days map[string]uint64, selected []string) []typingStatisticsDayCount {
	result := make([]typingStatisticsDayCount, 0, len(selected))
	for _, day := range selected {
		result = append(result, typingStatisticsDayCount{Day: day, Count: days[day]})
	}
	return result
}

func typingStatisticsCurrentStreak(recorded []string, today string) uint64 {
	set := make(map[string]struct{}, len(recorded))
	for _, day := range recorded {
		set[day] = struct{}{}
	}
	cursor := today
	if _, ok := set[cursor]; !ok {
		cursor = typingStatisticsShiftDay(today, -1)
	}
	var count uint64
	for cursor != "" {
		if _, ok := set[cursor]; !ok {
			break
		}
		count++
		cursor = typingStatisticsShiftDay(cursor, -1)
	}
	return count
}

func typingStatisticsLongestStreak(recorded []string) uint64 {
	if len(recorded) == 0 {
		return 0
	}
	longest, run := uint64(1), uint64(1)
	for index := 1; index < len(recorded); index++ {
		if typingStatisticsShiftDay(recorded[index-1], 1) == recorded[index] {
			run++
		} else {
			run = 1
		}
		if run > longest {
			longest = run
		}
	}
	return longest
}

func typingStatisticsShiftDay(day string, delta int) string {
	parsed, err := time.Parse("2006-01-02", day)
	if err != nil || parsed.Format("2006-01-02") != day {
		return ""
	}
	shifted := parsed.AddDate(0, 0, delta)
	result := shifted.Format("2006-01-02")
	if len(result) != 10 || result[0] == '-' || result[:4] < "0000" || result[:4] > "9999" {
		return ""
	}
	return result
}

func typingStatisticsAverageSpeed(data typingStatisticsSummaryDocument, days []string) *float64 {
	var readable, active uint64
	for _, day := range days {
		dayActive := data.DailyActiveMs[day]
		if dayActive == 0 || data.Days[day] == 0 {
			continue
		}
		active += dayActive
		detail := data.DailyDetails[day]
		readable += detail.Characters["han"] + detail.Characters["latin"] + detail.Characters["otherLetter"]
	}
	if active == 0 {
		return nil
	}
	value := float64(readable) / (float64(active) / 60000)
	return &value
}

func typingStatisticsHabits(data typingStatisticsSummaryDocument, today string, heatmap, week []string) typingStatisticsHabitsSummary {
	hours := make([]uint64, 24)
	for _, day := range week {
		for hour, count := range data.DailyHours[day] {
			if hour < len(hours) {
				hours[hour] += count
			}
		}
	}
	var usualSums [24]float64
	var usualDays uint64
	for day, values := range data.DailyHours {
		if day >= today || len(values) != 24 {
			continue
		}
		var nonzero bool
		for _, count := range values {
			if count > 0 {
				nonzero = true
				break
			}
		}
		if !nonzero {
			continue
		}
		for hour, count := range values {
			usualSums[hour] += float64(count)
		}
		usualDays++
	}
	var usual *[]float64
	if usualDays > 0 {
		values := make([]float64, 24)
		for hour, sum := range usualSums {
			values[hour] = sum / float64(usualDays)
		}
		usual = &values
	}
	var peak *typingStatisticsPeakWindow
	var best uint64
	for start := 0; start < 24; start++ {
		sum := hours[start] + hours[(start+1)%24]
		if sum > 0 && (peak == nil || sum > best) {
			end := uint8((start + 2) % 24)
			value := typingStatisticsPeakWindow{Start: uint8(start), End: end}
			peak, best = &value, sum
		}
	}
	var active uint64
	for _, day := range heatmap {
		if data.Days[day] > 0 {
			active++
		}
	}
	return typingStatisticsHabitsSummary{Weeks12: typingStatisticsDayCounts(data.Days, heatmap), Hours24: hours, UsualHours: usual, PeakWindow: peak, ActiveDays: active, Breakdown: typingStatisticsBreakdownWithUnknown(data.Detail, data.Total)}
}

func typingStatisticsBreakdownWithUnknown(detail typingStatisticsSummaryBreakdown, total uint64) typingStatisticsSummaryBreakdown {
	result := typingStatisticsSummaryBreakdown{Characters: map[string]uint64{}, Sources: map[string]uint64{}}
	var characters, sources uint64
	for key, count := range detail.Characters {
		result.Characters[key] = count
		characters += count
	}
	for key, count := range detail.Sources {
		result.Sources[key] = count
		sources += count
	}
	result.Characters["unknown"] = total - minUint64(total, characters)
	result.Sources["unknown"] = total - minUint64(total, sources)
	return result
}

func typingStatisticsKeys(data typingStatisticsSummaryDocument, week, previous []string, positions *[4]float64, longestRun *typingStatisticsSummaryRun) typingStatisticsKeysSummary {
	value := typingStatisticsKeysSummary{Positions: positions, LongestRun: longestRun}
	value.PerCharacterKeys = typingStatisticsPerCharacterKeys(data, week)
	value.PreviousPerCharacterKeys = typingStatisticsPerCharacterKeys(data, previous)
	total := typingStatisticsKeyPresses(data, week, func(string) bool { return true })
	if total > 0 {
		rate := float64(typingStatisticsKeyPresses(data, week, func(key string) bool { return key == "Backspace" })) / float64(total)
		value.BackspaceRate = &rate
	}
	if data.Efficiency.Commits > 0 {
		rate := float64(data.Efficiency.PredictionCommits) / float64(data.Efficiency.Commits)
		value.PredictionRate = &rate
	}
	return value
}

func typingStatisticsPerCharacterKeys(data typingStatisticsSummaryDocument, days []string) *float64 {
	var characters, keys uint64
	recorded := false
	for _, day := range days {
		characters += data.Days[day]
		if _, ok := data.DailyKeys[day]; ok {
			recorded = true
		}
		keys += typingStatisticsKeyPresses(data, []string{day}, func(key string) bool {
			return len(key) == 4 && key[:3] == "Key" && key[3] >= 'A' && key[3] <= 'Z' || key >= "Nine2" && key <= "Nine9"
		})
	}
	if characters == 0 || !recorded {
		return nil
	}
	value := float64(keys) / float64(characters)
	return &value
}

func typingStatisticsKeyPresses(data typingStatisticsSummaryDocument, days []string, wanted func(string) bool) uint64 {
	var total uint64
	for _, day := range days {
		for key, count := range data.DailyKeys[day] {
			if wanted(key) {
				total += count
			}
		}
	}
	return total
}

func typingStatisticsPositions(data typingStatisticsSummaryDocument) *[4]float64 {
	var total uint64 = data.Selections.Beyond
	for _, count := range data.Selections.Ranks {
		total += count
	}
	if total == 0 {
		return nil
	}
	var top [3]uint64
	for index := range top {
		if index < len(data.Selections.Ranks) {
			top[index] = data.Selections.Ranks[index]
		}
	}
	positions := [4]float64{float64(top[0]) / float64(total), float64(top[1]) / float64(total), float64(top[2]) / float64(total), float64(total-top[0]-top[1]-top[2]) / float64(total)}
	return &positions
}

func typingStatisticsAchievements(data typingStatisticsSummaryDocument, today string, inputs typingStatisticsSummaryInputs, longest uint64, speed *float64, week []string) []typingStatisticsAchievement {
	result := make([]typingStatisticsAchievement, 0, len(typingStatisticsAchievementSpecs))
	for _, spec := range typingStatisticsAchievementSpecs {
		current, met := typingStatisticsAchievementProgress(data, spec.ID, inputs, longest, speed, week)
		unlocked, ok := data.Achievements[spec.ID]
		if !ok && met {
			unlocked = today
		}
		var unlockedDay *string
		if ok || met {
			value := unlocked
			unlockedDay = &value
		}
		result = append(result, typingStatisticsAchievement{ID: spec.ID, Glyph: spec.Glyph, Title: spec.Title, Description: spec.Description, Group: spec.Group, UnlockedDay: unlockedDay, Current: current, Target: spec.Target})
	}
	return result
}

func typingStatisticsAchievementProgress(data typingStatisticsSummaryDocument, id string, inputs typingStatisticsSummaryInputs, longest uint64, speed *float64, week []string) (uint64, bool) {
	var current uint64
	switch id {
	case "chars_10k", "chars_100k", "chars_1m":
		current = data.Total
	case "streak_7", "streak_30", "streak_100":
		current = longest
	case "speed_60":
		if speed != nil {
			current = uint64(*speed)
		}
		return current, speed != nil && *speed >= 60 && typingStatisticsActiveMs(data, week) >= typingStatisticsSpeedBadgeMs
	case "accuracy_90":
		var total uint64 = data.Selections.Beyond
		for _, count := range data.Selections.Ranks {
			total += count
		}
		if total < 500 {
			return 0, false
		}
		var first uint64
		if len(data.Selections.Ranks) > 0 {
			first = data.Selections.Ranks[0]
		}
		rate := float64(first) * 100 / float64(total)
		return uint64(rate), rate > 90
	case "sentence_1000":
		current = data.Efficiency.SentenceCommits
	case "night_owl":
		current = typingStatisticsHourTotal(data, []int{23, 0, 1, 2, 3})
	case "early_bird":
		current = typingStatisticsHourTotal(data, []int{4, 5})
	case "shuangpin_10k":
		for _, source := range []string{"shuangpin", "ziranma", "microsoft", "shoudao", "smart_abc"} {
			current += data.Detail.Sources[source]
		}
	case "handwriting_500":
		current = data.Detail.Sources["handwriting"]
	case "voice_1h":
		for _, value := range data.DailyVoiceMs {
			current += value
		}
		current /= 60000
		return current, current >= 60
	case "words_50":
		if inputs.UserWords != nil {
			current = *inputs.UserWords
		}
	case "skins_5":
		current = uint64(len(data.SkinsTried))
	default:
		return 0, false
	}
	var target uint64
	for _, spec := range typingStatisticsAchievementSpecs {
		if spec.ID == id {
			target = spec.Target
			break
		}
	}
	return current, current >= target
}

func typingStatisticsActiveMs(data typingStatisticsSummaryDocument, days []string) uint64 {
	var total uint64
	for _, day := range days {
		total += data.DailyActiveMs[day]
	}
	return total
}
func typingStatisticsHourTotal(data typingStatisticsSummaryDocument, hours []int) uint64 {
	var total uint64
	for _, buckets := range data.DailyHours {
		for _, hour := range hours {
			if hour < len(buckets) {
				total += buckets[hour]
			}
		}
	}
	return total
}
