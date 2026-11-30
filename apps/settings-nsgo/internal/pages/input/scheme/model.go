package scheme

import (
	"encoding/json"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/caps"
)

// anySignal is a signal of a value that is not comparable, such as a list or a map; every Set notifies its readers.
func anySignal[T any](cx *core.Scope, v T) *core.Signal[T] {
	return core.NewSignalFunc(cx, v, func(T, T) bool { return false })
}

// Input schemes, client-core's InputScheme serialized names.
const (
	Quanpin    = "quanpin"
	Shuangpin  = "shuangpin"
	Wubi       = "wubi"
	Japanese   = "japanese"
	Korean     = "korean"
	Cantonese  = "cantonese"
	Zhuyin     = "zhuyin"
	Vietnamese = "vietnamese"
	Tibetan    = "tibetan"
	Stroke     = "stroke"
)

// chineseSchemes are the Chinese schemes in the selector's order.
var chineseSchemes = []string{Quanpin, Shuangpin, Wubi, Cantonese, Zhuyin, Stroke}

// nonChineseSchemes are the input modes besides Chinese; picking one remembers the Chinese scheme in last_chinese_scheme.
var nonChineseSchemes = []string{Japanese, Korean, Vietnamese, Tibetan}

// baseSchemes are the schemes offered without a host (tests and previews).
var baseSchemes = []string{Quanpin, Shuangpin, Wubi, Japanese, Korean}

// knownSchemes are the schemes the page has labels for; a host's other values are dropped rather than shown unlabelled.
var knownSchemes = []string{Quanpin, Shuangpin, Wubi, Japanese, Korean, Cantonese, Zhuyin, Vietnamese, Tibetan, Stroke}

func isChinese(scheme string) bool { return !slices.Contains(nonChineseSchemes, scheme) }

// edition is HostCapabilities.edition: present only when the running edition is not full.
type edition struct {
	ID                     string   `json:"id"`
	DisplayName            string   `json:"display_name"`
	InputSchemes           []string `json:"input_schemes"`
	DefaultScheme          string   `json:"default_scheme"`
	TemporaryJapanese      bool     `json:"temporary_japanese"`
	Handwriting            bool     `json:"handwriting"`
	WubiMixedPinyinDefault bool     `json:"wubi_mixed_pinyin_default"`
}

// host is what the scheme tab reads of settings.host_capabilities.
type host struct {
	schemes []string
	edition *edition
	// The host draws or honours these, so their rows show (HostCapabilities members of the same names).
	koreanRomaja     bool
	shuangpinPreedit bool
	keymapHint       bool
	helpcodeShift    bool
	helpcodeTrigger  bool
}

// hostOf reads the scheme tab's capabilities. A host that reports no input_schemes offers the base five, as the React page's supportedInputSchemes without a host.
func hostOf(c caps.Caps) host {
	h := host{
		koreanRomaja:     c.Bool("korean_romaja", false),
		shuangpinPreedit: c.Bool("shuangpin_preedit", false),
		keymapHint:       c.Bool("shuangpin_keymap_hint", false),
		helpcodeShift:    c.Bool("helpcode_shift_entry", false),
		helpcodeTrigger:  c.Bool("helpcode_trigger_key", false),
	}
	var reported []string
	if raw, ok := c.Host["input_schemes"]; ok && json.Unmarshal(raw, &reported) == nil {
		for _, s := range reported {
			if slices.Contains(knownSchemes, s) {
				h.schemes = append(h.schemes, s)
			}
		}
	} else {
		h.schemes = append([]string(nil), baseSchemes...)
	}
	if raw, ok := c.Host["edition"]; ok {
		var e edition
		if json.Unmarshal(raw, &e) == nil && e.ID != "" {
			h.edition = &e
		}
	}
	return h
}

func (h host) supports(scheme string) bool { return slices.Contains(h.schemes, scheme) }

// inEdition reports whether the edition offers scheme; full offers every scheme.
func (h host) inEdition(scheme string) bool {
	return h.edition == nil || slices.Contains(h.edition.InputSchemes, scheme)
}

// defaultScheme is the edition's default Chinese scheme, quanpin for full.
func (h host) defaultScheme() string {
	if h.edition != nil && isChinese(h.edition.DefaultScheme) && h.edition.DefaultScheme != "" {
		return h.edition.DefaultScheme
	}
	return Quanpin
}

// singleScheme is the only scheme of an edition that has one, "" otherwise.
func (h host) singleScheme() string {
	if h.edition != nil && len(h.edition.InputSchemes) == 1 {
		return h.edition.InputSchemes[0]
	}
	return ""
}

// usesHelpcode reports whether the edition offers quanpin or shuangpin, the only schemes the Engine uses helpcodes in.
func (h host) usesHelpcode() bool {
	return h.edition == nil || slices.Contains(h.edition.InputSchemes, Quanpin) || slices.Contains(h.edition.InputSchemes, Shuangpin)
}

// fallbackChinese is the scheme host-api runs when the document's is not offered: the remembered Chinese scheme when this host offers it, else the edition's default.
func (h host) fallbackChinese(last string) string {
	if last != "" && h.supports(last) {
		return last
	}
	return h.defaultScheme()
}

// packForScheme is the resource pack a scheme needs on desktop, "" when it needs none.
func packForScheme(scheme string) string {
	switch scheme {
	case Japanese:
		return PackJapanese
	case Wubi:
		return PackWubi
	case Cantonese, Zhuyin, Stroke:
		return PackLanguageDictionaries
	}
	return ""
}

// Wubi profiles, client-core's WubiProfile.
var wubiProfiles = []string{"wubi86", "wubi98", "wubixsj"}

// knownWubiProfile reads a stored profile, showing an absent or unknown one as 86, as the engine and client-core default.
func knownWubiProfile(p string) string {
	if slices.Contains(wubiProfiles, p) {
		return p
	}
	return "wubi86"
}

var wubiKeyPattern = regexp.MustCompile(`^[!-/:-@\[-` + "`" + `{-~]$`)

// validWubiKeys mirrors the shared preference check: two different single ASCII punctuation marks.
func validWubiKeys(second, third string) bool {
	return wubiKeyPattern.MatchString(second) && wubiKeyPattern.MatchString(third) && second != third
}

// Shuangpin preedit styles: shuangpin_preedit_uses_raw false is pinyin; otherwise separated when shuangpin_preedit_separated.
const (
	preeditRaw       = "raw"
	preeditSeparated = "separated"
	preeditPinyin    = "pinyin"
)

func preeditStyle(usesRaw, separated bool) string {
	if !usesRaw {
		return preeditPinyin
	}
	if separated {
		return preeditSeparated
	}
	return preeditRaw
}

func preeditPatch(style string) map[string]any {
	return map[string]any{"shuangpin_preedit_uses_raw": style != preeditPinyin, "shuangpin_preedit_separated": style == preeditSeparated}
}

// validModelMirror is the download mirror check of the voice model page (validModelMirror): empty, or an https URL with a host and no credentials, query, fragment or whitespace.
func validModelMirror(mirror string) bool {
	if mirror == "" {
		return true
	}
	if len(mirror) > 2048 || !strings.HasPrefix(mirror, "https://") || strings.HasPrefix(mirror[len("https://"):], "/") ||
		strings.ContainsAny(mirror, "?#") {
		return false
	}
	for _, r := range mirror {
		if r < 0x20 || r == 0x7f || unicode.IsSpace(r) {
			return false
		}
	}
	u, err := url.Parse(mirror)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil
}

// formatBytes is a download size as the React page's formatModelBytes writes it, halves rounding up as JavaScript's toFixed and Math.round do; "" for an unknown size.
func formatBytes(n float64) string {
	half := func(v float64) float64 { return math.Floor(v + 0.5) }
	switch {
	case n <= 0:
		return ""
	case n >= 1e9:
		return strconv.FormatFloat(half(n/1e8)/10, 'f', 1, 64) + " GB"
	case n >= 1e6:
		return strconv.FormatFloat(half(n/1e6), 'f', 0, 64) + " MB"
	}
	return strconv.Itoa(max(1, int(half(n/1e3)))) + " KB"
}

// ---- macOS input menu entries ----

// menuEntry is one mode of the macOS input method: its mode suffix, the scheme it belongs to ("" for none) and, by message key, its name and the language System Settings lists it under.
type menuEntry struct {
	mode     string
	scheme   string
	name     string
	language string
}

// menuEntries are in the input menu's order, names and languages as platforms/macos/resources and Info.plist.in give them.
var menuEntries = []menuEntry{
	{"Hans", "", "modeHans", "languageSimplified"},
	{"Shuangpin", Shuangpin, "modeShuangpin", "languageSimplified"},
	{"Wubi", Wubi, "modeWubi", "languageSimplified"},
	{"Cantonese", Cantonese, "modeCantonese", "languageCantonese"},
	{"Zhuyin", Zhuyin, "modeZhuyin", "languageTraditional"},
	{"Japanese", Japanese, "modeJapaneseEntry", "languageJapanese"},
	{"Korean", Korean, "modeKoreanEntry", "languageKorean"},
	{"Vietnamese", Vietnamese, "modeVietnameseEntry", "languageVietnamese"},
	{"Tibetan", Tibetan, "modeTibetanEntry", "languageTibetan"},
	{"Stroke", Stroke, "modeStroke", "languageSimplified"},
	{"Roman", "", "modeRoman", "languageSimplified"},
}

// shownEntry is an entry as this edition's menu shows it: nameOf is the entry whose name it carries.
type shownEntry struct {
	menuEntry
	nameOf string
}

// entriesFor is this edition's menu (macosInputModeEntriesFor): the modes of its schemes and Roman, with Hans always there. Without quanpin, Hans carries the default scheme's name and that scheme's own mode is not listed again; when the default scheme is not under Simplified Chinese, Hans and Roman move to its language.
func entriesFor(e *edition) []shownEntry {
	var out []shownEntry
	if e == nil {
		for _, m := range menuEntries {
			out = append(out, shownEntry{m, m.name})
		}
		return out
	}
	var primary *menuEntry
	if !slices.Contains(e.InputSchemes, Quanpin) {
		for i := range menuEntries {
			if menuEntries[i].scheme == e.DefaultScheme {
				primary = &menuEntries[i]
				break
			}
		}
	}
	for _, m := range menuEntries {
		if primary != nil && m.mode == primary.mode {
			continue
		}
		if m.scheme != "" && !slices.Contains(e.InputSchemes, m.scheme) {
			continue
		}
		s := shownEntry{m, m.name}
		if m.mode == "Hans" && primary != nil {
			s.nameOf = primary.name
		}
		if (m.mode == "Hans" || m.mode == "Roman") && primary != nil {
			s.language = primary.language
		}
		out = append(out, s)
	}
	return out
}

// missingEntries are the entries this host offers that the enabled identifiers lack.
func missingEntries(enabled []string, schemes []string, e *edition) []shownEntry {
	var out []shownEntry
	for _, m := range entriesFor(e) {
		if m.scheme != "" && !slices.Contains(schemes, m.scheme) {
			continue
		}
		if slices.ContainsFunc(enabled, func(id string) bool { return strings.HasSuffix(id, "."+m.mode) }) {
			continue
		}
		out = append(out, m)
	}
	return out
}

// entryGroup is the missing entries under one language, in menu order; languages in order of first appearance.
type entryGroup struct {
	language string
	entries  []shownEntry
}

func groupEntries(entries []shownEntry) []entryGroup {
	var groups []entryGroup
	for _, m := range entries {
		i := slices.IndexFunc(groups, func(g entryGroup) bool { return g.language == m.language })
		if i < 0 {
			groups = append(groups, entryGroup{language: m.language})
			i = len(groups) - 1
		}
		groups[i].entries = append(groups[i].entries, m)
	}
	return groups
}
