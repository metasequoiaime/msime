// Package heatmap draws the typing statistics' two heatmaps: the calendar of characters per day over the last year (statistics-heatmaps.tsx's StatisticsHeatmap) and the keyboard of key presses (KeyboardHeatmap with keyboard-heatmap.ts's model), both on the same five shade levels.
package heatmap

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Levels is how many shades a count can take: 0 for none and 1 to 4 relative to the largest count.
const Levels = 5

// Level is the shade of count against maximum, 0 (none) to 4, as the calendar and the keys use it: any count above zero is at least 1.
func Level(count, maximum int64) int {
	if count <= 0 {
		return 0
	}
	if maximum < 1 {
		maximum = 1
	}
	return min(max(int(math.Ceil(float64(count)/float64(maximum)*4)), 1), 4)
}

// Day is one cell of the calendar: its local date key, its month-and-day label, its count and whether it is after today.
type Day struct {
	Key    string
	Label  string
	Count  int64
	Future bool
}

// DayKey is t's local calendar date as YYYY-MM-DD, in t's location.
func DayKey(t time.Time) string { return t.Format("2006-01-02") }

// MonthDay is the zh label of a date, such as 9月28日.
func MonthDay(t time.Time) string { return monthDay(int(t.Month()), t.Day()) }

func monthDay(month, day int) string {
	return strconv.Itoa(month) + "月" + strconv.Itoa(day) + "日"
}

// Weeks lays the last year out as the calendar draws it: 53 weeks, each a column of seven days from Monday, ending with the week holding today; days after today are marked Future.
func Weeks(days map[string]int64, today time.Time) [][]Day {
	current := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, today.Location())
	monday := current.AddDate(0, 0, -((int(current.Weekday()) + 6) % 7))
	start := monday.AddDate(0, 0, -52*7)
	weeks := make([][]Day, 53)
	for w := range weeks {
		week := make([]Day, 7)
		for r := range week {
			date := start.AddDate(0, 0, w*7+r)
			key := DayKey(date)
			week[r] = Day{Key: key, Label: MonthDay(date), Count: days[key], Future: date.After(current)}
		}
		weeks[w] = week
	}
	return weeks
}

// MonthLabels names each week column holding the first of a month with that month, such as 3月, and leaves the others empty, so each label sits where its month starts.
func MonthLabels(weeks [][]Day) []string {
	labels := make([]string, len(weeks))
	for i, week := range weeks {
		for _, d := range week {
			if strings.HasSuffix(d.Key, "-01") {
				labels[i] = strings.SplitN(d.Label, "月", 2)[0] + "月"
				break
			}
		}
	}
	return labels
}

// Maximum is the largest count of weeks, at least 1, which the shades are relative to.
func Maximum(weeks [][]Day) int64 {
	var m int64 = 1
	for _, w := range weeks {
		for _, d := range w {
			m = max(m, d.Count)
		}
	}
	return m
}

// DailyKeys is the per-key press counts per local day, as the statistics store keeps them: day, then key id, then presses.
type DailyKeys map[string]map[string]int64

// ScopedKeys sums the counts of the days in scope, nil being the whole retained history, keeping only positive counts.
func ScopedKeys(daily DailyKeys, scope []string) map[string]int64 {
	out := map[string]int64{}
	if daily == nil {
		return out
	}
	days := scope
	if days == nil {
		for day := range daily {
			days = append(days, day)
		}
	}
	for _, day := range days {
		for code, n := range daily[day] {
			if n > 0 {
				out[code] += n
			}
		}
	}
	return out
}

// Layout is the keyboard the key heatmap draws.
type Layout uint8

const (
	// LayoutANSI is the physical ANSI board with the function row.
	LayoutANSI Layout = iota
	// LayoutTouch is the phone's 26-key layout.
	LayoutTouch
)

// softKey reports whether code is a key only the on-screen keyboard has: the nine-key grid, the letter-group grids and the other touch keys.
func softKey(code string) bool {
	for _, p := range []string{"Nine", "Fourteen", "Eighteen", "Soft"} {
		if strings.HasPrefix(code, p) {
			return true
		}
	}
	return false
}

// ChooseLayout is the touch layout on a phone page or whenever a soft-keyboard key was counted, else the ANSI board.
func ChooseLayout(counts map[string]int64, mobile bool) Layout {
	if mobile {
		return LayoutTouch
	}
	for code := range counts {
		if softKey(code) {
			return LayoutTouch
		}
	}
	return LayoutANSI
}

// Cap is one key of a drawn layout: its label, its share of the row's width and its id; a spacer has no code.
type Cap struct {
	Label  string
	Weight float64
	Code   string
}

func key(label string, weight float64, code string) Cap {
	return Cap{Label: label, Weight: weight, Code: code}
}

var punctuationCodes = map[rune]string{'`': "Backquote", '-': "Minus", '=': "Equal", '[': "BracketLeft", ']': "BracketRight",
	'\\': "Backslash", ';': "Semicolon", '\'': "Quote", ',': "Comma", '.': "Period", '/': "Slash"}

// characterCode is the KeyboardEvent.code of the key typing c unshifted on an ANSI board.
func characterCode(c rune) string {
	switch {
	case c >= 'a' && c <= 'z':
		return "Key" + strings.ToUpper(string(c))
	case c >= '0' && c <= '9':
		return "Digit" + string(c)
	}
	return punctuationCodes[c]
}

func letters(text string) []Cap {
	out := make([]Cap, 0, len(text))
	for _, c := range text {
		out = append(out, key(string(c), 1, characterCode(c)))
	}
	return out
}

func join(parts ...[]Cap) []Cap {
	var out []Cap
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func functionKeys(from, to int) []Cap {
	var out []Cap
	for i := from; i <= to; i++ {
		name := "F" + strconv.Itoa(i)
		out = append(out, key(name, 1, name))
	}
	return out
}

// ANSIRows is the physical board the heatmap draws (keyboard-layouts.ts ansiHeatmapKeyboardRows): the escape and function row over the main block, with the context-menu key where a real ANSI board has it.
var ANSIRows = [][]Cap{
	join([]Cap{key("Esc", 1, "Escape"), key("", 0.9, "")}, functionKeys(1, 4), []Cap{key("", 0.5, "")}, functionKeys(5, 8), []Cap{key("", 0.5, "")}, functionKeys(9, 12)),
	join(letters("`1234567890-="), []Cap{key("Backspace", 1.9, "Backspace")}),
	join([]Cap{key("Tab", 1.5, "Tab")}, letters("qwertyuiop[]"), []Cap{key("\\", 1.4, "Backslash")}),
	join([]Cap{key("Caps Lock", 1.85, "CapsLock")}, letters("asdfghjkl;'"), []Cap{key("Enter", 2, "Enter")}),
	join([]Cap{key("Shift", 2.35, "ShiftLeft")}, letters("zxcvbnm,./"), []Cap{key("Shift", 2.15, "ShiftRight")}),
	{key("Ctrl", 1.25, "ControlLeft"), key("Win", 1.25, "MetaLeft"), key("Alt", 1.25, "AltLeft"), key("Space", 6.7, "Space"),
		key("Alt", 1.25, "AltRight"), key("Win", 1.25, "MetaRight"), key("Menu", 1.25, "ContextMenu"), key("Ctrl", 1.25, "ControlRight")},
}

// TouchRows is the phone's 26-key layout (keyboard-layouts.ts touchKeyboardRows).
var TouchRows = [][]Cap{
	letters("qwertyuiop"),
	join([]Cap{key("", 0.5, "")}, letters("asdfghjkl"), []Cap{key("", 0.5, "")}),
	join([]Cap{key("⇧", 1.5, "ShiftLeft")}, letters("zxcvbnm"), []Cap{key("⌫", 1.5, "Backspace")}),
	{key("符号", 1.5, "SoftSymbol"), key("中/英", 1.5, "SoftLanguage"), key("空格", 4.5, "Space"), key("，", 1, "Comma"), key("↵", 1.5, "Enter")},
}

// NineRows is the nine-key grid (keyboard-layouts.ts nineKeyHeatmapRows).
var NineRows = [][]Cap{
	{key("1 ，。", 1, "Nine1"), key("2 ABC", 1, "Nine2"), key("3 DEF", 1, "Nine3")},
	{key("4 GHI", 1, "Nine4"), key("5 JKL", 1, "Nine5"), key("6 MNO", 1, "Nine6")},
	{key("7 PQRS", 1, "Nine7"), key("8 TUV", 1, "Nine8"), key("9 WXYZ", 1, "Nine9")},
	{key("", 1, ""), key("0", 1, "Nine0"), key("", 1, "")},
}

func mac(platform string) bool { return platform == "macos" }

func metaName(platform string) string {
	switch platform {
	case "macos":
		return "Command"
	case "linux":
		return "Super"
	}
	return "Win"
}

var fixedLabels = map[string]string{
	"Backquote": "`", "Minus": "-", "Equal": "=", "BracketLeft": "[", "BracketRight": "]", "Backslash": "\\", "Semicolon": ";",
	"Quote": "'", "Comma": ",", "Period": ".", "Slash": "/", "IntlBackslash": "ISO \\", "IntlRo": "ろ", "IntlYen": "¥",
	"Lang1": "Lang1", "Lang2": "Lang2", "Convert": "変換", "NonConvert": "無変換", "KanaMode": "かな",
	"Space": "空格", "Enter": "回车", "Backspace": "退格", "Tab": "Tab", "Escape": "Esc", "Delete": "Delete", "Insert": "Insert",
	"Home": "Home", "End": "End", "PageUp": "Page Up", "PageDown": "Page Down",
	"ArrowUp": "上箭头", "ArrowDown": "下箭头", "ArrowLeft": "左箭头", "ArrowRight": "右箭头",
	"CapsLock": "Caps Lock", "ShiftLeft": "左 Shift", "ShiftRight": "右 Shift", "Fn": "Fn", "ContextMenu": "菜单键",
	"NumpadDecimal": "小键盘 .", "NumpadEnter": "小键盘回车", "NumpadAdd": "小键盘 +", "NumpadSubtract": "小键盘 -",
	"NumpadMultiply": "小键盘 *", "NumpadDivide": "小键盘 /", "NumLock": "Num Lock",
	"Nine1": "九宫格 1（标点）", "SoftPunctuation": "九宫格侧栏标点", "SoftSymbol": "符号", "SoftLayer": "123",
	"SoftLanguage": "中/英", "SoftGlobe": "地球键", "SoftEmoji": "表情", "SoftVoice": "语音",
}

var (
	reLetter   = regexp.MustCompile(`^Key([A-Z])$`)
	reDigit    = regexp.MustCompile(`^Digit([0-9])$`)
	reFunction = regexp.MustCompile(`^(F[0-9]{1,2})$`)
	reNumpad   = regexp.MustCompile(`^Numpad([0-9])$`)
	reNine     = regexp.MustCompile(`^Nine([0-9])$`)
	reEighteen = regexp.MustCompile(`^Eighteen([A-Z]{1,2})$`)
	reFourteen = regexp.MustCompile(`^Fourteen([A-Z]{1,2})$`)
	reModifier = regexp.MustCompile(`^(Control|Alt|Meta)(Left|Right)$`)
)

// KeyLabel is the name a key is listed and announced under, such as A, 空格 or 左 Shift; an id the page does not know is shown as itself.
func KeyLabel(code, platform string) string {
	if fixed, ok := fixedLabels[code]; ok {
		return fixed
	}
	for _, re := range []*regexp.Regexp{reLetter, reDigit, reFunction} {
		if m := re.FindStringSubmatch(code); m != nil {
			return m[1]
		}
	}
	if m := reNumpad.FindStringSubmatch(code); m != nil {
		return "小键盘 " + m[1]
	}
	if m := reNine.FindStringSubmatch(code); m != nil {
		return "九宫格 " + m[1]
	}
	if m := reEighteen.FindStringSubmatch(code); m != nil {
		return "18 键 " + m[1]
	}
	if m := reFourteen.FindStringSubmatch(code); m != nil {
		return "14 键 " + m[1]
	}
	if m := reModifier.FindStringSubmatch(code); m != nil {
		side := "右"
		if m[2] == "Left" {
			side = "左"
		}
		var name string
		switch m[1] {
		case "Meta":
			name = metaName(platform)
		case "Alt":
			name = "Alt"
			if mac(platform) {
				name = "Option"
			}
		default:
			name = "Ctrl"
			if mac(platform) {
				name = "Control"
			}
		}
		return side + " " + name
	}
	return code
}

// capLabel is the text printed on a drawn key: the layout's label, upper-case letters and the platform's names for the modifiers.
func capLabel(k Cap, platform string) string {
	code := k.Code
	switch {
	case code == "":
		return k.Label
	case reLetter.MatchString(code):
		return code[3:]
	case strings.HasPrefix(code, "Meta"):
		if mac(platform) {
			return "⌘"
		}
		return metaName(platform)
	case strings.HasPrefix(code, "Alt"):
		if mac(platform) {
			return "⌥"
		}
		return "Alt"
	case strings.HasPrefix(code, "Control"):
		if mac(platform) {
			return "⌃"
		}
		return "Ctrl"
	}
	return k.Label
}

// Key is a drawn key with its count: Label is printed on the cap and Name announced; a spacer has no Code and no count.
type Key struct {
	Code   string
	Label  string
	Name   string
	Weight float64
	Count  int64
}

// KeyCount is a counted key in a list.
type KeyCount struct {
	Code  string
	Label string
	Count int64
}

// Model is the counts of a scope placed on the chosen keyboard.
type Model struct {
	Layout Layout
	Rows   [][]Key
	// NineRows is the nine-key grid, only on the touch layout and only when one of its cells was pressed.
	NineRows [][]Key
	// Others are the counted keys the layout cannot draw, most pressed first.
	Others []KeyCount
	// Top are the five most pressed keys, drawn or not.
	Top []KeyCount
	// Maximum is the largest single count, at least 1.
	Maximum int64
	Total   int64
}

// NewModel places counts on the keyboard a page on mobile (or not) on platform draws.
func NewModel(counts map[string]int64, mobile bool, platform string) Model {
	layout := ChooseLayout(counts, mobile)
	drawn := map[string]bool{}
	place := func(rows [][]Cap) [][]Key {
		out := make([][]Key, len(rows))
		for i, r := range rows {
			out[i] = make([]Key, len(r))
			for j, k := range r {
				placed := Key{Label: capLabel(k, platform), Weight: k.Weight}
				if k.Code != "" {
					drawn[k.Code] = true
					placed.Code, placed.Name, placed.Count = k.Code, KeyLabel(k.Code, platform), counts[k.Code]
				}
				out[i][j] = placed
			}
		}
		return out
	}
	m := Model{Layout: layout}
	if layout == LayoutTouch {
		m.Rows = place(TouchRows)
		for code := range counts {
			if strings.HasPrefix(code, "Nine") {
				m.NineRows = place(NineRows)
				break
			}
		}
	} else {
		m.Rows = place(ANSIRows)
	}
	var listed []KeyCount
	for code, n := range counts {
		if n > 0 {
			listed = append(listed, KeyCount{Code: code, Label: KeyLabel(code, platform), Count: n})
		}
	}
	sort.Slice(listed, func(i, j int) bool {
		if listed[i].Count != listed[j].Count {
			return listed[i].Count > listed[j].Count
		}
		return listed[i].Code < listed[j].Code
	})
	m.Maximum = 1
	for _, k := range listed {
		m.Total += k.Count
		m.Maximum = max(m.Maximum, k.Count)
		if !drawn[k.Code] {
			m.Others = append(m.Others, k)
		}
	}
	m.Top = listed[:min(5, len(listed))]
	return m
}
