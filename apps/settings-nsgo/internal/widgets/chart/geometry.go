package chart

import (
	"math"
)

// Day is one column of a daily chart: its YYYY-MM-DD key and its label, such as 9月28日.
type Day struct {
	Key   string
	Label string
}

// RecordedAverage is the mean of the positive values, 0 when none is: days without input do not pull the reference line down (StatisticsDailyTrend).
func RecordedAverage(values []int64) float64 {
	var sum, n int64
	for _, v := range values {
		if v > 0 {
			sum += v
			n++
		}
	}
	if n == 0 {
		return 0
	}
	return float64(sum) / float64(n)
}

// Peak is the largest of values, at least 1, the top of a bar chart's scale.
func Peak(values ...int64) int64 {
	var m int64 = 1
	for _, v := range values {
		m = max(m, v)
	}
	return m
}

// SpeedRange is the speed line's y scale: it does not start at zero but a little below the slowest speed (or the average) and ends a little above the fastest, so day-to-day changes stay visible (SpeedTrend).
func SpeedRange(known []float64, average float64) (top, bottom float64) {
	high, low := average, average
	for _, v := range known {
		high, low = math.Max(high, v), math.Min(low, v)
	}
	spread := math.Max(math.Max(high-low, high*0.2), 1)
	top = math.Ceil(high + spread*0.15)
	bottom = math.Max(0, math.Floor(low-spread*0.25))
	return top, bottom
}

// Segments are the runs of values that are not NaN, as [start, end) index pairs: the speed line lifts its pen at a day that was not measured instead of dropping to zero.
func Segments(values []float64) [][2]int {
	var out [][2]int
	start := -1
	for i, v := range values {
		if math.IsNaN(v) {
			if start >= 0 {
				out = append(out, [2]int{start, i})
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		out = append(out, [2]int{start, len(values)})
	}
	return out
}

// Dotted reports which points of the speed line get a dot: every measured day while the range is short enough to tell them apart, else only those with no neighbour, which no line would otherwise show.
func Dotted(values []float64, days int) []bool {
	out := make([]bool, len(values))
	for i, v := range values {
		if math.IsNaN(v) {
			continue
		}
		lone := (i == 0 || math.IsNaN(values[i-1])) && (i == len(values)-1 || math.IsNaN(values[i+1]))
		out[i] = days <= 45 || lone
	}
	return out
}

// SevenDayAverage is the trailing mean of up to seven values ending at each index, which the phone's long trend draws as its line.
func SevenDayAverage(values []int64) []float64 {
	out := make([]float64, len(values))
	for i := range values {
		start := max(0, i-6)
		var sum int64
		for _, v := range values[start : i+1] {
			sum += v
		}
		out[i] = float64(sum) / float64(i+1-start)
	}
	return out
}

// minSweep is the smallest angle, in degrees, a non-empty donut slice takes, so a 0.2% share stays visible beside the gaps.
const minSweep = 5.0

// Sweeps shares 360 degrees among counts in proportion, raising any slice below minSweep to it and taking the difference from the others, again until none falls below (typing-chart.ts sweeps). It expects positive counts.
func Sweeps(counts []int64) []float64 {
	pinned := make([]bool, len(counts))
	for {
		var pinnedCount int
		var rest int64
		for i, c := range counts {
			if pinned[i] {
				pinnedCount++
			} else {
				rest += c
			}
		}
		free := 360 - float64(pinnedCount)*minSweep
		out := make([]float64, len(counts))
		below := -1
		for i, c := range counts {
			if pinned[i] {
				out[i] = minSweep
				continue
			}
			if rest > 0 {
				out[i] = float64(c) / float64(rest) * free
			}
			if below < 0 && out[i] < minSweep {
				below = i
			}
		}
		if below < 0 {
			return out
		}
		pinned[below] = true
	}
}
