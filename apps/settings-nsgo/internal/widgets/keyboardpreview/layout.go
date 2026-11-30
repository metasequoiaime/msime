// Package keyboardpreview draws a picture of a keyboard as the settings pages show one: the screen keyboard in the colours of the global theme with the user's key spacing, row spacing and height (keyboard/screen-keyboard-preview.tsx), and the whole touch keyboard of a bottom-row style with the keys the style changes ringed in the accent (Android's KeyLayoutPreview). It only shows: no key can be pressed, and the screen keyboard's picture can be dragged to change its spacing.
package keyboardpreview

import (
	"math"
	"unicode/utf8"
)

// Tone is how a key is painted.
type Tone uint8

const (
	// ToneCharacter is a letter, digit, punctuation or space key, painted in the key colour.
	ToneCharacter Tone = iota
	// ToneFunction is ⇧, ⌫, 符, 123, 中/英 and the like, painted in the function key colour.
	ToneFunction
	// ToneReturn is the return key where it carries the accent.
	ToneReturn
)

// Key is one cell of a row: its face, its share of the row's width, the id statistics count it under (and highlights find it by), how it is painted, how many rows it covers and, for a column of stacked keys (the nine-key sidebar), the faces stacked in it.
type Key struct {
	Face   string
	Weight float64
	ID     string
	Tone   Tone
	// Rows is how many rows the key covers downwards: 1 for most, 2 for a key reaching into the row below, 0 for a cell another row's key covers or an inset that only takes width.
	Rows int
	// Stack, when set, splits the cell's height evenly between these faces, each drawn as a key; Face is not drawn.
	Stack []string
}

// K is a key covering one row, painted by tone.
func K(face string, weight float64, id string, tone Tone) Key {
	return Key{Face: face, Weight: weight, ID: id, Tone: tone, Rows: 1}
}

// Gap is a cell of weight that takes width and draws nothing: the half-key inset of the home row, or the cell under a key spanning rows.
func Gap(weight float64) Key { return Key{Weight: weight} }

// actionFaces are the faces the screen keyboard preview paints as function keys (actionKeyboardLabels).
var actionFaces = map[string]bool{"Backspace": true, "Enter": true, "Shift": true, "Del": true, "⇧": true, "⌫": true, "↵": true}

func skinKey(face string, weight float64, id string) Key {
	tone := ToneCharacter
	if actionFaces[face] {
		tone = ToneFunction
	}
	return K(face, weight, id, tone)
}

var punctuationCodes = map[rune]string{'`': "Backquote", '-': "Minus", '=': "Equal", '[': "BracketLeft", ']': "BracketRight",
	'\\': "Backslash", ';': "Semicolon", '\'': "Quote", ',': "Comma", '.': "Period", '/': "Slash"}

// characterCode is the KeyboardEvent.code of the key that types c unshifted on an ANSI layout.
func characterCode(c rune) string {
	switch {
	case c >= 'a' && c <= 'z':
		return "Key" + string(c-'a'+'A')
	case c >= '0' && c <= '9':
		return "Digit" + string(c)
	}
	return punctuationCodes[c]
}

func letters(text string) []Key {
	var out []Key
	for _, c := range text {
		out = append(out, skinKey(string(c), 1, characterCode(c)))
	}
	return out
}

func row(parts ...[]Key) []Key {
	var out []Key
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func one(k Key) []Key { return []Key{k} }

// DesktopRows are the desktop screen keyboard (keyboard-layouts.ts desktopKeyboardRows, after MSIME-Windows' KeyboardPanel.cpp).
func DesktopRows() [][]Key {
	return [][]Key{
		row(letters("`1234567890-="), one(skinKey("Backspace", 1.9, "Backspace"))),
		row(one(skinKey("Tab", 1.5, "Tab")), letters("qwertyuiop[]"), one(skinKey("\\", 1.4, "Backslash"))),
		row(one(skinKey("Caps Lock", 1.85, "CapsLock")), letters("asdfghjkl;'"), one(skinKey("Enter", 2, "Enter"))),
		row(one(skinKey("Shift", 2.35, "ShiftLeft")), letters("zxcvbnm,./"), one(skinKey("Shift", 2.15, "ShiftRight"))),
		{skinKey("Ctrl", 1.25, "ControlLeft"), skinKey("Win", 1.25, "MetaLeft"), skinKey("Alt", 1.25, "AltLeft"),
			skinKey("Space", 6.7, "Space"), skinKey("Alt", 1.25, "AltRight"), skinKey("Win", 1.25, "MetaRight"),
			skinKey("Del", 1.25, "Delete"), skinKey("Ctrl", 1.25, "ControlRight")},
	}
}

// TouchRows are the phone keyboard's three letter rows over its control strip (keyboard-layouts.ts touchKeyboardRows): a phone has no number row, Tab, Caps Lock or Win key.
func TouchRows() [][]Key {
	return [][]Key{
		letters("qwertyuiop"),
		row(one(Gap(0.5)), letters("asdfghjkl"), one(Gap(0.5))),
		row(one(skinKey("⇧", 1.5, "ShiftLeft")), letters("zxcvbnm"), one(skinKey("⌫", 1.5, "Backspace"))),
		{skinKey("符号", 1.5, "SoftSymbol"), skinKey("中/英", 1.5, "SoftLanguage"), skinKey("空格", 4.5, "Space"),
			skinKey("，", 1, "Comma"), skinKey("↵", 1.5, "Enter")},
	}
}

// Geometry is the canvas a keyboard is laid out on, in canvas units: its size, the insets around the rows and the gaps between keys and rows. The picture keeps the canvas's proportions at whatever width it is shown.
type Geometry struct {
	Width, Height  float64
	Inset          float64
	Top, Bottom    float64
	KeyGap, RowGap float64
}

// Spacing limits in tenths of a dp, shared by the sliders, the drag and the drawing (touch-keyboard-spacing.ts).
const (
	KeySpacingMin, KeySpacingMax = 30, 60
	RowSpacingMin, RowSpacingMax = 40, 100
	// DefaultKeySpacing, DefaultRowSpacing and DefaultHeight are the touch keyboard's defaults (touch-keyboard-geometry-defaults.ts).
	DefaultKeySpacing, DefaultRowSpacing, DefaultHeight = 60, 70, 0
	// HeightMin and HeightMax bound touch_keyboard_height_adjustment, in dp.
	HeightMin, HeightMax = -12, 48
)

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

// SkinGeometry is the screen keyboard preview's canvas (ScreenKeyboardPreview): 1100 wide for the desktop keyboard, 700 for a touch one so its keys keep a phone's proportions, 400 high plus the height adjustment, with the spacing in tenths of a dp clamped to what the sliders allow.
func SkinGeometry(touch bool, keyTenths, rowTenths, heightAdjustment int) Geometry {
	keySpacing := clamp(float64(keyTenths)/10, KeySpacingMin/10.0, KeySpacingMax/10.0)
	rowSpacing := clamp(float64(rowTenths)/10, RowSpacingMin/10.0, RowSpacingMax/10.0)
	width := 1100.0
	if touch {
		width = 700
	}
	return Geometry{Width: width, Height: 400 + clamp(float64(heightAdjustment), HeightMin, HeightMax), Inset: 7, Top: 28, Bottom: 7,
		KeyGap: 4 + keySpacing - 6, RowGap: 4 + rowSpacing - 7}
}

// CompactGeometry is the key layout page's whole-keyboard picture (Android KeyLayoutPreview): a phone's content width, 0.58 as high, 6 around the rows and 4 between keys.
func CompactGeometry() Geometry {
	return Geometry{Width: 328, Height: 190, Inset: 6, Top: 6, Bottom: 6, KeyGap: 4, RowGap: 4}
}

// Placed is one drawn key on the canvas: the key it belongs to, the face drawn (one of Stack for a stacked cell), its box in canvas units and its place among the drawn keys sharing its id.
type Placed struct {
	Key        Key
	Face       string
	X, Y, W, H float64
}

// RowHeight is the height of one row of rows on g.
func RowHeight(rows int, g Geometry) float64 {
	if rows == 0 {
		return 0
	}
	return (g.Height - g.Top - g.Bottom - g.RowGap*float64(rows-1)) / float64(rows)
}

// Place lays rows out on g: every row fills the width between the insets by its keys' weights, as the keyboards' own rows do; a key covering several rows reaches down over them and the gaps between; a stacked cell splits its height between its faces with the row gap between them. Cells that cover nothing take their width and draw nothing.
func Place(rows [][]Key, g Geometry) []Placed {
	var out []Placed
	h := RowHeight(len(rows), g)
	for r, keys := range rows {
		total := 0.0
		for _, k := range keys {
			total += k.Weight
		}
		if total <= 0 {
			continue
		}
		available := g.Width - 2*g.Inset - g.KeyGap*float64(len(keys)-1)
		x := g.Inset
		y := g.Top + float64(r)*(h+g.RowGap)
		for _, k := range keys {
			w := available * k.Weight / total
			if k.Rows > 0 && (k.Face != "" || len(k.Stack) > 0) {
				span := h*float64(k.Rows) + g.RowGap*float64(k.Rows-1)
				if len(k.Stack) == 0 {
					out = append(out, Placed{Key: k, Face: k.Face, X: x, Y: y, W: w, H: span})
				} else {
					cell := (span - g.RowGap*float64(len(k.Stack)-1)) / float64(len(k.Stack))
					for i, face := range k.Stack {
						out = append(out, Placed{Key: k, Face: face, X: x, Y: y + float64(i)*(cell+g.RowGap), W: w, H: cell})
					}
				}
			}
			x += w + g.KeyGap
		}
	}
	return out
}

// FontSize is the face's size in canvas units: 15 for one character and 12 for a word on the screen keyboard's canvas (screen-keyboard-preview.tsx), never taller than 0.42 of the key and shrunk until it fits the key's width, as KeyLayoutPreview does.
func FontSize(face string, w, h float64) float64 {
	size := 12.0
	if utf8.RuneCountInString(face) == 1 {
		size = 15
	}
	size = math.Min(size, h*0.42)
	if em := faceEms(face); em > 0 {
		size = math.Min(size, (w-4)/em)
	}
	return math.Max(size, 6)
}

// faceEms is about how many ems a face is wide: a CJK character or an emoji one, anything else six tenths.
func faceEms(face string) float64 {
	em := 0.0
	for _, c := range face {
		if c >= 0x2E80 {
			em++
		} else {
			em += 0.6
		}
	}
	return em
}
