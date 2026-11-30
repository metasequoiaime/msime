package keylayoutstyles

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	kp "msime/settings-nsgo/internal/widgets/keyboardpreview"
)

// Shared preferences the page edits (client-core's Preferences; TouchKeyStyle, NineKeySidebarPolicy and FourteenKeyLetterWidths on Android).
const (
	KeyTwentySixStyle = "touch_twenty_six_key_style"
	KeyFourteenStyle  = "touch_fourteen_key_style"
	KeyNineStyle      = "touch_nine_key_style"
	KeyNumberRow      = "touch_number_row"
	KeySymbolFirst    = "touch_twenty_six_symbol_first"
	KeyLanguageSide   = "touch_language_key_side"
	KeyLetterWidths   = "touch_fourteen_key_letter_widths"
	KeyNumberPadSpace = "touch_number_pad_space"
	KeyLetterSidebar  = "touch_nine_key_sidebar_symbols"
	KeyDigitSidebar   = "touch_nine_key_digit_sidebar_symbols"
)

// Style is a bottom-row style's wire name (TouchKeyStyle.Row).
type Style string

const (
	Standard    Style = "standard"
	CommaPeriod Style = "comma_period"
	LongSpace   Style = "long_space"
	Emoji       Style = "emoji"
	TallReturn  Style = "tall_return"
)

// Kind is a keyboard type of the segmented control, each with its own style preference (KeyLayoutStylesPolicy.Kind).
type Kind uint8

const (
	TwentySix Kind = iota
	Fourteen
	Nine
)

// Preference is where the kind's style is stored.
func (k Kind) Preference() string {
	switch k {
	case Fourteen:
		return KeyFourteenStyle
	case Nine:
		return KeyNineStyle
	}
	return KeyTwentySixStyle
}

// Styles are the styles the kind offers, in the chips' order: 14/18 keys have their own comma and period and no comma_period, nine keys have no room for a long space and add the tall return.
func (k Kind) Styles() []Style {
	switch k {
	case Fourteen:
		return []Style{Standard, LongSpace, Emoji}
	case Nine:
		return []Style{Standard, CommaPeriod, Emoji, TallReturn}
	}
	return []Style{Standard, CommaPeriod, LongSpace, Emoji}
}

// Parse is the stored style the kind draws: missing, unknown (a later version's) or one this kind lacks reads standard, as client-core's lenient reading does.
func (k Kind) Parse(v any) Style {
	s, _ := v.(string)
	if slices.Contains(k.Styles(), Style(s)) {
		return Style(s)
	}
	return Standard
}

// Groups are the keyboard types the edition offers (TouchKeyStyle.Groups.offeredBy, touchKeyLayoutGroups): 26 keys with quanpin, shuangpin, wubi or cantonese; 14/18 keys with quanpin, shuangpin or wubi; 9 keys with quanpin (nine-key), shuangpin (nine-key shuangpin) or stroke.
type Groups struct{ TwentySix, Fourteen, Nine bool }

// GroupsOf reads the groups from the edition's input schemes.
func GroupsOf(schemes []string) Groups {
	has := func(any ...string) bool {
		for _, s := range any {
			if slices.Contains(schemes, s) {
				return true
			}
		}
		return false
	}
	return Groups{TwentySix: has("quanpin", "shuangpin", "wubi", "cantonese"), Fourteen: has("quanpin", "shuangpin", "wubi"),
		Nine: has("quanpin", "shuangpin", "stroke")}
}

// Any reports whether there is a group at all: without one the keyboard page lists no entry.
func (g Groups) Any() bool { return g.TwentySix || g.Fourteen || g.Nine }

// NumberRow reports whether the top number row can show: it is drawn on the 26, 14 and 18-key keyboards only.
func (g Groups) NumberRow() bool { return g.TwentySix || g.Fourteen }

// Kinds are the offered kinds, 26, 14/18 and 9 keys.
func (g Groups) Kinds() []Kind {
	var out []Kind
	if g.TwentySix {
		out = append(out, TwentySix)
	}
	if g.Fourteen {
		out = append(out, Fourteen)
	}
	if g.Nine {
		out = append(out, Nine)
	}
	return out
}

// Current is what the page reads of the user's Chinese keyboard: the touch scheme in use and the shuangpin and wubi letter layouts.
type Current struct {
	Scheme, ShuangpinLayout, WubiLayout string
}

func isShuangpin(scheme string) bool {
	return scheme == "xiaohe" || scheme == "ziranma" || scheme == "microsoft" || scheme == "shoudao"
}

// kindOf is the kind of the keyboard in use (initialKind): 26 keys for quanpin, shuangpin, wubi and cantonese on 26 keys; 14/18 keys for quanpin 14/18 and shuangpin or wubi laid out on them; 9 keys for nine-key pinyin, nine-key shuangpin and stroke; none for the rest.
func kindOf(c Current) (Kind, bool) {
	switch {
	case isShuangpin(c.Scheme):
		if c.ShuangpinLayout == "fourteen_key" || c.ShuangpinLayout == "eighteen_key" {
			return Fourteen, true
		}
		return TwentySix, true
	case c.Scheme == "wubi":
		if c.WubiLayout == "fourteen_key" {
			return Fourteen, true
		}
		return TwentySix, true
	case c.Scheme == "quanpin" || c.Scheme == "cantonese" || c.Scheme == "cantonese_shuangpin":
		return TwentySix, true
	case c.Scheme == "fourteen_key" || c.Scheme == "eighteen_key":
		return Fourteen, true
	case c.Scheme == "nine_key" || c.Scheme == "nine_key_shuangpin" || c.Scheme == "stroke":
		return Nine, true
	}
	return 0, false
}

// InitialKind is where the segmented control starts: the kind of the keyboard in use, the first offered kind when that cannot be told or is not offered.
func InitialKind(kinds []Kind, c Current) Kind {
	if k, ok := kindOf(c); ok && slices.Contains(kinds, k) {
		return k
	}
	if len(kinds) > 0 {
		return kinds[0]
	}
	return TwentySix
}

// Eighteen reports whether the 14/18-key picture draws the 18-key letters: quanpin 18 keys, or shuangpin laid out on 18 keys (wubi has no 18 keys).
func Eighteen(c Current) bool {
	if isShuangpin(c.Scheme) {
		return c.ShuangpinLayout == "eighteen_key"
	}
	return c.Scheme == "eighteen_key"
}

// Note is the line under the chips: the selected style's side effect that is not obvious, "" for none (KeyLayoutStylesPolicy.note).
func Note(k Kind, s Style) (key string) {
	switch {
	case s == LongSpace && k == TwentySix:
		return "long_space"
	case s == Emoji && k != Nine:
		return "emoji"
	case s == TallReturn && k == Nine:
		return "tall_return"
	}
	return ""
}

// Key ids of the picture, the statistics heatmap's (KeyHeatmapLayout).
const (
	IDComma    = "Comma"
	IDPeriod   = "Period"
	IDSpace    = "Space"
	IDEmoji    = "SoftEmoji"
	IDReturn   = "Enter"
	IDSymbol   = "SoftSymbol"
	IDLayer    = "SoftLayer"
	IDLanguage = "SoftLanguage"
	// IDSidebar is the nine-key sidebar drawn as one column, an id only the picture uses: the keyboard counts that column as SoftPunctuation, which the standard frame's ！ shares.
	IDSidebar = "NineKeySidebar"
)

// Layout is everything the picture and its highlights follow.
type Layout struct {
	Kind         Kind
	Style        Style
	NumberRow    bool
	Eighteen     bool
	SymbolFirst  bool
	LanguageLeft bool
	// Sidebar is the stored letter sidebar table, empty for the factory one.
	Sidebar []string
	Varied  bool
}

// Highlights are the keys ringed in the accent: the ones the style changes from standard; with 符 and 123 swapped on a 26-key row that has 符, those two; with 中/英 left of the space, that key; on 9 keys with a custom sidebar, the whole column (KeyLayoutStylesPolicy.highlights).
func Highlights(l Layout) map[string]bool {
	out := map[string]bool{}
	switch l.Kind.Parse(string(l.Style)) {
	case CommaPeriod:
		out[IDComma], out[IDPeriod] = true, true
	case LongSpace:
		out[IDSpace] = true
	case Emoji:
		out[IDEmoji] = true
	case TallReturn:
		out[IDReturn] = true
	}
	style := l.Kind.Parse(string(l.Style))
	if l.SymbolFirst && l.Kind == TwentySix && (style == Standard || style == CommaPeriod) {
		out[IDSymbol], out[IDLayer] = true, true
	}
	if l.LanguageLeft {
		out[IDLanguage] = true
	}
	if l.Kind == Nine && Custom(l.Sidebar, DefaultLetterSymbols) {
		out[IDSidebar] = true
	}
	return out
}

// Weights of the bottom rows (KeyboardActionRow's DESIGN_* weights).
const (
	wSymbol    = 1.05
	wLayer     = 1.25
	wLanguage  = 1.05
	wPunct     = 1.0
	wSpace     = 4.0
	wReturn    = 1.9
	wEdge      = 1.4
	wNineSide  = 3.0
	wNineGrid  = 14.0
	singleVary = 0.75
)

func tone(id, face string) kp.Tone {
	switch id {
	case IDReturn:
		return kp.ToneReturn
	case "ShiftLeft", "Quote", "Backspace", IDSymbol, IDLayer, IDLanguage, "SoftGlobe", IDEmoji:
		return kp.ToneFunction
	}
	if id == "" && face != "" {
		return kp.ToneFunction
	}
	return kp.ToneCharacter
}

func key(face string, weight float64, id string) kp.Key {
	return kp.K(face, weight, id, tone(id, face))
}

var (
	symbolKey   = func() kp.Key { return key("符", wSymbol, IDSymbol) }
	layerKey    = func() kp.Key { return key("123", wLayer, IDLayer) }
	languageKey = func() kp.Key { return key("中", wLanguage, IDLanguage) }
	commaKey    = func() kp.Key { return key("，", wPunct, IDComma) }
	periodKey   = func() kp.Key { return key("。", wPunct, IDPeriod) }
	returnKey   = func() kp.Key { return key("↵", wReturn, IDReturn) }
	spaceKey    = func(w float64) kp.Key { return key("空格", w, IDSpace) }
	emojiKey    = func(w float64) kp.Key { return key("😀", w, IDEmoji) }
)

// bottomRow is a kind's bottom row in a style, before 符 and 123 swap and 中/英 moves (KeyboardActionRow.baseEntries without the globe key, which Android 9 and later do not draw).
func bottomRow(k Kind, s Style) []kp.Key {
	switch k {
	case Nine:
		row := []kp.Key{symbolKey(), layerKey()}
		switch s {
		case CommaPeriod:
			row = append(row, commaKey(), spaceKey(wSpace-2*wPunct), periodKey())
		case Emoji:
			row = append(row, emojiKey(wSymbol), spaceKey(wSpace-wSymbol))
		default:
			row = append(row, spaceKey(wSpace))
		}
		return append(row, languageKey(), returnKey())
	case Fourteen:
		row := []kp.Key{layerKey()}
		switch s {
		case LongSpace:
			row = append(row, commaKey(), spaceKey(wSpace+wPunct))
		case Emoji:
			row = append(row, emojiKey(wPunct), spaceKey(wSpace), commaKey())
		default:
			row = append(row, commaKey(), spaceKey(wSpace), periodKey())
		}
		return append(row, languageKey(), returnKey())
	}
	row := []kp.Key{layerKey()}
	switch s {
	case LongSpace:
		row = append(row, commaKey(), spaceKey(wSpace+wSymbol))
	case CommaPeriod:
		row = append(row, symbolKey(), commaKey(), spaceKey(wSpace-wPunct), periodKey())
	case Emoji:
		row = append(row, emojiKey(wSymbol), spaceKey(wSpace), commaKey())
	default:
		row = append(row, symbolKey(), periodKey(), spaceKey(wSpace-wPunct), commaKey())
	}
	return append(row, languageKey(), returnKey())
}

// SymbolFirst moves 符 left of 123 where it comes after it, nothing else (KeyboardActionRow.symbolFirst).
func SymbolFirst(row []kp.Key) []kp.Key {
	layer, symbol := -1, -1
	for i, k := range row {
		switch k.ID {
		case IDLayer:
			layer = i
		case IDSymbol:
			symbol = i
		}
	}
	if layer < 0 || symbol < layer {
		return row
	}
	out := slices.Clone(row)
	moved := out[symbol]
	out = slices.Delete(out, symbol, symbol+1)
	return slices.Insert(out, layer, moved)
}

// LanguageBeforeSpace moves 中/英 left past the run of space, 0, comma and period keys right before it, the widths unchanged (KeyboardActionRow.languageBeforeSpace).
func LanguageBeforeSpace(row []kp.Key) []kp.Key {
	language := slices.IndexFunc(row, func(k kp.Key) bool { return k.ID == IDLanguage })
	if language < 0 {
		return row
	}
	passes := func(id string) bool { return id == IDSpace || id == "Nine0" || id == IDComma || id == IDPeriod }
	start := language
	for start > 0 && passes(row[start-1].ID) {
		start--
	}
	if start == language {
		return row
	}
	out := slices.Clone(row)
	moved := out[language]
	out = slices.Delete(out, language, language+1)
	return slices.Insert(out, start, moved)
}

func numberRow() []kp.Key {
	var out []kp.Key
	for _, d := range "1234567890" {
		out = append(out, key(string(d), 1, "Digit"+string(d)))
	}
	return out
}

func twentySixRows(l Layout) [][]kp.Key {
	var rows [][]kp.Key
	if l.NumberRow {
		rows = append(rows, numberRow())
	}
	letters := []string{"qwertyuiop", "asdfghjkl", "zxcvbnm"}
	for i, line := range letters {
		var r []kp.Key
		last := i == len(letters)-1
		if last {
			r = append(r, key("⇧", wEdge, "ShiftLeft"))
		}
		for _, c := range line {
			up := string(unicode.ToUpper(c))
			r = append(r, key(up, 1, "Key"+up))
		}
		if last {
			r = append(r, key("⌫", wEdge, "Backspace"))
		}
		rows = append(rows, r)
	}
	bottom := bottomRow(TwentySix, l.Style)
	if l.SymbolFirst {
		bottom = SymbolFirst(bottom)
	}
	if l.LanguageLeft {
		bottom = LanguageBeforeSpace(bottom)
	}
	return append(rows, bottom)
}

var nineGrid = [3][3]struct {
	digit int
	face  string
}{
	{{1, "@#"}, {2, "ABC"}, {3, "DEF"}},
	{{4, "GHI"}, {5, "JKL"}, {6, "MNO"}},
	{{7, "PQRS"}, {8, "TUV"}, {9, "WXYZ"}},
}

func nineRows(l Layout) [][]kp.Key {
	tall := l.Style == TallReturn
	sidebar := DefaultLetterSymbols
	actions := []kp.Key{key("⌫", wNineSide, "Backspace"), key("重输", wNineSide, ""), key("！", wNineSide, "SoftPunctuation")}
	if tall {
		sidebar = TallReturnLetterSymbols
		actions[2] = kp.Key{Face: "↵", Weight: wNineSide, ID: IDReturn, Tone: kp.ToneReturn, Rows: 2}
	}
	var rows [][]kp.Key
	for i, line := range nineGrid {
		r := []kp.Key{key(sidebar[i], wNineSide, "SoftPunctuation")}
		for _, cell := range line {
			r = append(r, key(cell.face, wNineGrid/3, "Nine"+strconv.Itoa(cell.digit)))
		}
		right := actions[i]
		// The right column (⌫, 重输, the standard frame's ！) is function keys on the keyboard; ！ shares SoftPunctuation with the sidebar, so it is told by place.
		if right.Tone == kp.ToneCharacter {
			right.Tone = kp.ToneFunction
		}
		rows = append(rows, append(r, right))
	}
	if !tall {
		bottom := bottomRow(Nine, l.Style)
		if l.LanguageLeft {
			bottom = LanguageBeforeSpace(bottom)
		}
		rows = append(rows, bottom)
	} else {
		// Under the grid: 123 | space | 中/英 keep their widths in the standard nine-key bottom row and fill exactly the grid's width (tallReturnEntries).
		total := wSymbol + wLayer + wSpace + wLanguage + wReturn
		share := wNineGrid / (2*wNineSide + wNineGrid)
		middle := []kp.Key{layerKey(), spaceKey(total*share - wLayer - wLanguage), languageKey()}
		if l.LanguageLeft {
			middle = LanguageBeforeSpace(middle)
		}
		sum := 0.0
		for _, k := range middle {
			sum += k.Weight
		}
		bottom := []kp.Key{key("符", wNineSide, IDSymbol)}
		for _, k := range middle {
			k.Weight = k.Weight * wNineGrid / sum
			bottom = append(bottom, k)
		}
		rows = append(rows, append(bottom, kp.Gap(wNineSide)))
	}
	if !tall && !Custom(l.Sidebar, DefaultLetterSymbols) {
		return rows
	}
	return withSidebar(rows, LetterSymbols(l.Sidebar, tall))
}

// withSidebar makes the first cell of the first three rows one column carrying a screen of the sidebar's symbols.
func withSidebar(rows [][]kp.Key, symbols []string) [][]kp.Key {
	visible := symbols[:min(len(symbols), VisibleRows)]
	spanned := min(3, len(rows)-1)
	for i := 0; i < spanned; i++ {
		w := rows[i][0].Weight
		if i == 0 {
			rows[i][0] = kp.Key{Weight: w, ID: IDSidebar, Tone: kp.ToneCharacter, Rows: spanned, Stack: slices.Clone(visible)}
		} else {
			rows[i][0] = kp.Gap(w)
		}
	}
	return rows
}

var (
	fourteenRows = [][]string{{"qw", "er", "ty", "ui", "op"}, {"as", "df", "gh", "jk", "l"}, {"zx", "cv", "bn", "m"}}
	eighteenRows = [][]string{{"q", "we", "rt", "y", "u", "io", "p"}, {"a", "sd", "fg", "h", "jk", "l"}, {"z", "xc", "v", "bn", "m"}}
)

// fourteenRowsOf lays out the 14 or 18-key letters by the letter width mode (FourteenKeyLetterWidths.plan): equal fills each row with letter keys of one share; varied makes single letters 0.75 of a pair and centres the shorter rows on the first row's unit, the gaps an empty cell on the first two rows and the 符 and ⌫ keys on the third.
func fourteenRowsOf(l Layout) [][]kp.Key {
	letters, letterWeight, edgeWeight := fourteenRows, 2.0, wEdge
	prefix := "Fourteen"
	if l.Eighteen {
		letters, letterWeight, edgeWeight, prefix = eighteenRows, 1.0, 1.0, "Eighteen"
	}
	single := 1.0
	if l.Varied {
		single = singleVary
	}
	weight := func(k string) float64 {
		if len(k) > 1 {
			return letterWeight
		}
		return letterWeight * single
	}
	sum := func(keys []string) float64 {
		t := 0.0
		for _, k := range keys {
			t += weight(k)
		}
		return t
	}
	first := sum(letters[0])
	var rows [][]kp.Key
	if l.NumberRow {
		rows = append(rows, numberRow())
	}
	for i, keys := range letters {
		last := i == len(letters)-1
		rest := 0.0
		if l.Varied {
			rest = max(0, (first-sum(keys))/2)
		}
		edge := edgeWeight
		if l.Varied {
			edge = rest
		}
		var cells []kp.Key
		if last {
			cells = append(cells, key("符", edge, IDSymbol))
		} else if rest > 1e-4 {
			cells = append(cells, kp.Gap(rest))
		}
		for _, k := range keys {
			face := strings.ToUpper(k)
			cells = append(cells, key(face, weight(k), prefix+face))
		}
		if last {
			cells = append(cells, key("⌫", edge, "Backspace"))
		} else if rest > 1e-4 {
			cells = append(cells, kp.Gap(rest))
		}
		total := 0.0
		for _, c := range cells {
			total += c.Weight
		}
		for j := range cells {
			cells[j].Weight /= total
		}
		rows = append(rows, cells)
	}
	bottom := bottomRow(Fourteen, l.Style)
	if l.LanguageLeft {
		bottom = LanguageBeforeSpace(bottom)
	}
	return append(rows, bottom)
}

// Rows is the whole keyboard the picture draws, top to bottom (KeyLayoutStylesPolicy.keyboard): the number row where it applies, the kind's letters, and the selected style's bottom row with 符 and 123 swapped and 中/英 moved as the switches say.
func Rows(l Layout) [][]kp.Key {
	l.Style = l.Kind.Parse(string(l.Style))
	l.NumberRow = l.NumberRow && l.Kind != Nine
	switch l.Kind {
	case Fourteen:
		return fourteenRowsOf(l)
	case Nine:
		return nineRows(l)
	}
	return twentySixRows(l)
}

// Number pad space choices (TouchKeyStyle.NumberPadSpace): Android draws platform_default as right_column.
const (
	SpaceRightColumn = "right_column"
	SpaceAfterZero   = "after_zero"
	SpaceBeforeZero  = "before_zero"
)

// NumberPadSpaces are the choices in the chips' order.
var NumberPadSpaces = []string{SpaceRightColumn, SpaceAfterZero, SpaceBeforeZero}

// NumberPadSpace is the stored choice as Android draws it: missing, platform_default and unknown values read right_column.
func NumberPadSpace(v any) string {
	s, _ := v.(string)
	if s == SpaceAfterZero || s == SpaceBeforeZero {
		return s
	}
	return SpaceRightColumn
}

// LanguageLeft reads touch_language_key_side: only "left" is left.
func LanguageLeft(v any) bool { return v == "left" }

// Varied reads touch_fourteen_key_letter_widths: only "varied" is 宽窄, anything else equal.
func Varied(v any) bool { return v == "varied" }

// Nine-key sidebar tables (NineKeySidebarPolicy): limits shared with client-core and the other hosts.
const (
	MaxSymbols          = 30
	MaxSymbolCodePoints = 4
	MaxTextUTF16        = 200
	// VisibleRows is how many symbols one screen of the sidebar shows.
	VisibleRows = 5
	// SummaryLimit is how many symbols the row's summary lists before 「等 N 个」.
	SummaryLimit = 4
)

// Factory tables of Android: the letter layer's ，。？ (with ！ appended under the tall return) and the number pad's arithmetic then punctuation.
var (
	DefaultLetterSymbols    = []string{"，", "。", "？"}
	TallReturnLetterSymbols = []string{"，", "。", "？", "！"}
	DefaultDigitSymbols     = []string{"+", "-", "*", "/", "=", "%", "(", ")", ":", "@", "，", "。", "？", "！"}
	// AddableSymbols are the editor's one-press symbols, the same on every host, in this order.
	AddableSymbols = []string{"，", "。", "？", "！", "、", "；", "：", "…", "……", "—", "·",
		"“", "”", "‘", "’", "（", "）", "（）", "《", "》", "【", "】", "～",
		"+", "-", "*", "/", "=", "%", "(", ")", "()", ":", "@", "#", "&",
		"_", "|", "<", ">", "^", "￥", "★", "☆", "♡", "♥", "→", "←", "↑", "↓", ":-)"}
)

// Stored reads a stored table: not an array is empty, non-string members are dropped (client-core normalized the rest).
func Stored(v any) []string {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	var out []string
	for _, item := range list {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// Custom reports whether a stored table is the user's own: not empty and not the factory table.
func Custom(stored, defaults []string) bool {
	return len(stored) > 0 && !slices.Equal(stored, defaults)
}

// Symbols is what a table shows: the factory table for an empty one.
func Symbols(stored, defaults []string) []string {
	if len(stored) == 0 {
		return defaults
	}
	return stored
}

// LetterSymbols is the letter layer's sidebar: a custom table as it is, else the factory table, with ！ under the tall return.
func LetterSymbols(stored []string, tall bool) []string {
	if Custom(stored, DefaultLetterSymbols) {
		return stored
	}
	if tall {
		return TallReturnLetterSymbols
	}
	return DefaultLetterSymbols
}

// Summary is the row's summary: up to four symbols joined by a space, else the first four and 「等 N 个」 (more is the localized tail).
func Summary(symbols []string, more func(n int) string) string {
	if len(symbols) <= SummaryLimit {
		return strings.Join(symbols, " ")
	}
	return strings.Join(symbols[:SummaryLimit], " ") + more(len(symbols))
}

// ToPreference is what saving writes: an empty table when it is the factory one, so every device draws its own, else the user's.
func ToPreference(symbols, defaults []string) []string {
	if slices.Equal(symbols, defaults) {
		return []string{}
	}
	return slices.Clone(symbols)
}

func space(r rune) bool { return unicode.IsSpace(r) || unicode.Is(unicode.Zs, r) }

// validSymbol reports whether one item may stand in a table: not empty, no white space or control character, at most four code points.
func validSymbol(s string) bool {
	if s == "" || utf8.RuneCountInString(s) > MaxSymbolCodePoints {
		return false
	}
	for _, r := range s {
		if space(r) || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// Valid reports whether a table can be saved (NineKeySidebarPolicy.valid): not empty, at most thirty valid distinct items, at most 200 UTF-16 units joined by a space.
func Valid(symbols []string) bool {
	if len(symbols) == 0 || len(symbols) > MaxSymbols {
		return false
	}
	seen := map[string]bool{}
	for _, s := range symbols {
		if !validSymbol(s) || seen[s] {
			return false
		}
		seen[s] = true
	}
	return len(utf16.Encode([]rune(strings.Join(symbols, " ")))) <= MaxTextUTF16
}

// Addable is input, trimmed, when it can go at the end of current: one valid symbol not yet there, the table staying valid; "" otherwise.
func Addable(current []string, input string) string {
	s := strings.TrimFunc(input, space)
	if !validSymbol(s) || slices.Contains(current, s) {
		return ""
	}
	if !Valid(append(slices.Clone(current), s)) {
		return ""
	}
	return s
}

// AddableChoices are the one-press symbols not yet in current that can still go in, in their fixed order.
func AddableChoices(current []string) []string {
	var out []string
	for _, s := range AddableSymbols {
		if Addable(current, s) != "" {
			out = append(out, s)
		}
	}
	return out
}

// Ordinal is the number before an item, 「1.」 for the first.
func Ordinal(i int) string { return strconv.Itoa(i+1) + "." }
