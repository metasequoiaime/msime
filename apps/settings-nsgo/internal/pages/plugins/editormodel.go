package plugins

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/pages/plugins/locales"
	"msime/settings-nsgo/internal/pages/plugins/pluginkit"
)

// AuthoredKinds are the kinds the settings editor writes (client-services' authoring::AuthoredKind), in 新建插件's order.
var AuthoredKinds = []string{pluginkit.KindPhraseTable, pluginkit.KindCommandTable, pluginkit.KindSymbolSet, pluginkit.KindWordbook}

// IsAuthoredKind reports whether the editor writes kind.
func IsAuthoredKind(kind string) bool { return slices.Contains(AuthoredKinds, kind) }

// Defaults of a new pack.
const (
	DefaultLicense = "CC0-1.0"
	DefaultVersion = "1.0.0"
)

// The limits of client-services' manifest checks, checked here first so the user sees which row to fix before saving; the host checks them again.
const (
	maxNameBytes         = 80
	maxVersionBytes      = 32
	maxLicenseBytes      = 64
	maxAuthorBytes       = 120
	maxDescriptionBytes  = 500
	MaxPhrases           = 2000
	MaxCommands          = 256
	maxKeyLetters        = 32
	MaxTextUTF16         = 199
	maxCommandTitleBytes = 48
	MaxGroups            = 32
	maxGroupItems        = 512
	maxSymbolItems       = 2048
	maxGroupTitleBytes   = 48
	maxKeywordsBytes     = 256
	maxItemUTF16         = 64
	MaxWords             = 20000
	maxWordChars         = 64
	maxPhoneticChars     = 64
	maxGlossChars        = 256
	maxWordbookNameChars = 64
)

var (
	keyPattern     = regexp.MustCompile(`^[a-z]+$`)
	licensePattern = regexp.MustCompile(`^[A-Za-z0-9.\-+() ]+$`)
	datePattern    = regexp.MustCompile(`(?s)^(?:date|time)(?::.*)?$`)
)

func control(s string) bool { return strings.ContainsFunc(s, unicode.IsControl) }
func blank(s string) bool   { return strings.TrimSpace(s) == "" }
func chars(s string) int    { return utf8.RuneCountInString(s) }

// AuthoredGroup is a symbol set group the host exchanges with the editor; Keywords nil leaves them out.
type AuthoredGroup struct {
	Tab      string   `json:"tab"`
	Title    string   `json:"title"`
	Keywords *string  `json:"keywords"`
	Items    []string `json:"items"`
}

// AuthoredWord is one word of a word book; Phonetic nil has none.
type AuthoredWord struct {
	Word     string  `json:"word"`
	Phonetic *string `json:"phonetic"`
	Gloss    string  `json:"gloss"`
}

// AuthoredPack is the pack the editor and the host exchange (authoring::AuthoredPack): ID nil is a new pack whose id the host makes; only the content member of Kind is sent.
type AuthoredPack struct {
	Kind        string              `json:"kind"`
	ID          *string             `json:"id"`
	Name        string              `json:"name"`
	Version     string              `json:"version"`
	License     string              `json:"license"`
	Author      *string             `json:"author"`
	Description *string             `json:"description"`
	Phrases     []pluginkit.Phrase  `json:"phrases,omitempty"`
	Commands    []pluginkit.Command `json:"commands,omitempty"`
	Groups      []AuthoredGroup     `json:"groups,omitempty"`
	Words       []AuthoredWord      `json:"words,omitempty"`
}

// DraftGroup is a symbol group being edited; Items is the text field, one item per line.
type DraftGroup struct {
	Tab, Title, Keywords, Items string
}

// DraftWord is a word being edited.
type DraftWord struct {
	Word, Phonetic, Gloss string
}

// Draft is the editor's draft: every field as typed, tidied by Pack before saving. All four contents are kept; only Kind's is saved.
type Draft struct {
	Kind string
	// ID is the installed pack's when editing, "" for a new one.
	ID                                          string
	Name, Version, License, Author, Description string
	Phrases                                     []pluginkit.Phrase
	Commands                                    []pluginkit.Command
	Groups                                      []DraftGroup
	Words                                       []DraftWord
}

// Equal reports whether two drafts hold the same fields.
func (d Draft) Equal(o Draft) bool {
	return d.Kind == o.Kind && d.ID == o.ID && d.Name == o.Name && d.Version == o.Version && d.License == o.License && d.Author == o.Author &&
		d.Description == o.Description && slices.Equal(d.Phrases, o.Phrases) && slices.Equal(d.Commands, o.Commands) &&
		slices.Equal(d.Groups, o.Groups) && slices.Equal(d.Words, o.Words)
}

// EmptyDraft is a new pack of kind: the default license and version, and one empty row of content.
func EmptyDraft(kind string) Draft {
	d := Draft{Kind: kind, Version: DefaultVersion, License: DefaultLicense}
	switch kind {
	case pluginkit.KindPhraseTable:
		d.Phrases = []pluginkit.Phrase{{}}
	case pluginkit.KindCommandTable:
		d.Commands = []pluginkit.Command{{}}
	case pluginkit.KindSymbolSet:
		d.Groups = []DraftGroup{{Tab: "symbols"}}
	case pluginkit.KindWordbook:
		d.Words = []DraftWord{{}}
	}
	return d
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// DraftFromPack makes an installed pack editable.
func DraftFromPack(p AuthoredPack) Draft {
	d := Draft{Kind: p.Kind, ID: deref(p.ID), Name: p.Name, Version: p.Version, License: p.License, Author: deref(p.Author), Description: deref(p.Description)}
	for _, r := range p.Phrases {
		d.Phrases = append(d.Phrases, pluginkit.Phrase{Key: r.Key, Text: r.Text})
	}
	for _, r := range p.Commands {
		d.Commands = append(d.Commands, pluginkit.Command{Trigger: r.Trigger, Title: r.Title, Template: r.Template})
	}
	for _, g := range p.Groups {
		d.Groups = append(d.Groups, DraftGroup{Tab: g.Tab, Title: g.Title, Keywords: deref(g.Keywords), Items: strings.Join(g.Items, "\n")})
	}
	for _, w := range p.Words {
		d.Words = append(d.Words, DraftWord{Word: w.Word, Phonetic: deref(w.Phonetic), Gloss: w.Gloss})
	}
	return d
}

func blankPhrase(r pluginkit.Phrase) bool { return blank(r.Key) && blank(r.Text) }
func blankCommand(r pluginkit.Command) bool {
	return blank(r.Trigger) && blank(r.Title) && blank(r.Template)
}
func blankGroup(g DraftGroup) bool { return blank(g.Title) && blank(g.Keywords) && blank(g.Items) }
func blankWord(w DraftWord) bool   { return blank(w.Word) && blank(w.Phonetic) && blank(w.Gloss) }

// GroupItems are a symbol field's items: one per line, trimmed, blank lines skipped.
func GroupItems(text string) []string {
	var out []string
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if t := strings.TrimSpace(line); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func optional(s string) *string {
	if blank(s) {
		return nil
	}
	t := strings.TrimSpace(s)
	return &t
}

// Pack tidies the draft into what the host saves: fields trimmed, empty optional ones null, rows left entirely blank dropped.
func (d Draft) Pack() AuthoredPack {
	p := AuthoredPack{Kind: d.Kind, Name: strings.TrimSpace(d.Name), Version: strings.TrimSpace(d.Version), License: strings.TrimSpace(d.License),
		Author: optional(d.Author), Description: optional(d.Description)}
	if d.ID != "" {
		id := d.ID
		p.ID = &id
	}
	switch d.Kind {
	case pluginkit.KindPhraseTable:
		p.Phrases = []pluginkit.Phrase{}
		for _, r := range d.Phrases {
			if !blankPhrase(r) {
				p.Phrases = append(p.Phrases, pluginkit.Phrase{Key: strings.TrimSpace(r.Key), Text: strings.TrimSpace(r.Text)})
			}
		}
	case pluginkit.KindCommandTable:
		p.Commands = []pluginkit.Command{}
		for _, r := range d.Commands {
			if !blankCommand(r) {
				p.Commands = append(p.Commands, pluginkit.Command{Trigger: strings.TrimSpace(r.Trigger), Title: strings.TrimSpace(r.Title), Template: strings.TrimSpace(r.Template)})
			}
		}
	case pluginkit.KindSymbolSet:
		p.Groups = []AuthoredGroup{}
		for _, g := range d.Groups {
			if !blankGroup(g) {
				items := GroupItems(g.Items)
				if items == nil {
					items = []string{}
				}
				p.Groups = append(p.Groups, AuthoredGroup{Tab: g.Tab, Title: strings.TrimSpace(g.Title), Keywords: optional(g.Keywords), Items: items})
			}
		}
	case pluginkit.KindWordbook:
		p.Words = []AuthoredWord{}
		for _, w := range d.Words {
			if !blankWord(w) {
				p.Words = append(p.Words, AuthoredWord{Word: strings.TrimSpace(w.Word), Phonetic: optional(w.Phonetic), Gloss: strings.TrimSpace(w.Gloss)})
			}
		}
	}
	return p
}

// placeholdersKnown reports whether a template's braces are all {date}, {time} (each with an optional :format) or {weekday}, paired and not nested. Whether a format is valid and how long the expansion gets the host checks.
func placeholdersKnown(template string) bool {
	rest := template
	for {
		open := strings.IndexAny(rest, "{}")
		if open < 0 {
			return true
		}
		if rest[open] == '}' {
			return false
		}
		after := rest[open+1:]
		end := strings.IndexAny(after, "{}")
		if end < 0 || after[end] == '{' {
			return false
		}
		ph := after[:end]
		if ph != "weekday" && !datePattern.MatchString(ph) {
			return false
		}
		rest = after[end+1:]
	}
}

// Issue is the first reason the draft cannot be saved, in the page's words, "" when it can: the host's manifest rules, with rows counted as the form lists them (a row left blank is no problem).
func (d Draft) Issue(cx *core.Scope) string {
	name := strings.TrimSpace(d.Name)
	switch {
	case name == "":
		return locales.IssueNoName(cx)
	case len(name) > maxNameBytes || control(name):
		return locales.IssueNameLong(cx)
	case d.Kind == pluginkit.KindWordbook && chars(name) > maxWordbookNameChars:
		return locales.IssueWordbookName(cx, strconv.Itoa(maxWordbookNameChars))
	}
	version := strings.TrimSpace(d.Version)
	switch {
	case version == "":
		return locales.IssueNoVersion(cx)
	case len(version) > maxVersionBytes || control(version):
		return locales.IssueVersionLong(cx)
	}
	license := strings.TrimSpace(d.License)
	switch {
	case license == "":
		return locales.IssueNoLicense(cx, DefaultLicense)
	case len(license) > maxLicenseBytes || !licensePattern.MatchString(license):
		return locales.IssueLicense(cx)
	}
	if len(strings.TrimSpace(d.Author)) > maxAuthorBytes || control(d.Author) {
		return locales.IssueAuthorLong(cx)
	}
	if len(strings.TrimSpace(d.Description)) > maxDescriptionBytes || control(d.Description) {
		return locales.IssueDescriptionLong(cx)
	}
	switch d.Kind {
	case pluginkit.KindPhraseTable:
		return phrasesIssue(cx, d.Phrases)
	case pluginkit.KindCommandTable:
		return commandsIssue(cx, d.Commands)
	case pluginkit.KindSymbolSet:
		return groupsIssue(cx, d.Groups)
	case pluginkit.KindWordbook:
		return wordsIssue(cx, d.Words)
	}
	return ""
}

func phrasesIssue(cx *core.Scope, rows []pluginkit.Phrase) string {
	seen := map[string]bool{}
	count := 0
	for i, r := range rows {
		if blankPhrase(r) {
			continue
		}
		count++
		n := strconv.Itoa(i + 1)
		key, text := strings.TrimSpace(r.Key), strings.TrimSpace(r.Text)
		switch {
		case key == "":
			return locales.IssuePhraseNoKey(cx, n)
		case len(key) > maxKeyLetters || !keyPattern.MatchString(key):
			return locales.IssuePhraseKey(cx, n, strconv.Itoa(maxKeyLetters))
		case text == "":
			return locales.IssuePhraseNoText(cx, n)
		case pluginkit.UTF16Len(text) > MaxTextUTF16:
			return locales.IssuePhraseLong(cx, n)
		case control(text):
			return locales.IssuePhraseControl(cx, n)
		}
		pair := key + "\n" + text
		if seen[pair] {
			return locales.IssuePhraseDuplicate(cx, n)
		}
		seen[pair] = true
	}
	switch {
	case count == 0:
		return locales.IssueNoPhrases(cx)
	case count > MaxPhrases:
		return locales.IssueTooManyPhrases(cx, strconv.Itoa(MaxPhrases))
	}
	return ""
}

func commandsIssue(cx *core.Scope, rows []pluginkit.Command) string {
	triggers := map[string]bool{}
	count := 0
	for i, r := range rows {
		if blankCommand(r) {
			continue
		}
		count++
		n := strconv.Itoa(i + 1)
		trigger, title, template := strings.TrimSpace(r.Trigger), strings.TrimSpace(r.Title), strings.TrimSpace(r.Template)
		switch {
		case trigger == "":
			return locales.IssueCommandNoTrigger(cx, n)
		case len(trigger) > maxKeyLetters || !keyPattern.MatchString(trigger):
			return locales.IssueCommandTrigger(cx, n, strconv.Itoa(maxKeyLetters))
		case triggers[trigger]:
			return locales.IssueCommandDuplicate(cx, trigger)
		}
		triggers[trigger] = true
		switch {
		case title == "":
			return locales.IssueCommandNoTitle(cx, n)
		case len(title) > maxCommandTitleBytes || control(title):
			return locales.IssueCommandTitleLong(cx, n)
		case template == "":
			return locales.IssueCommandNoTemplate(cx, n)
		case pluginkit.UTF16Len(template) > MaxTextUTF16:
			return locales.IssueCommandTemplateLong(cx, n)
		case control(template):
			return locales.IssueCommandTemplateControl(cx, n)
		case !placeholdersKnown(template):
			return locales.IssueCommandPlaceholder(cx, n)
		}
	}
	switch {
	case count == 0:
		return locales.IssueNoCommands(cx)
	case count > MaxCommands:
		return locales.IssueTooManyCommands(cx, strconv.Itoa(MaxCommands))
	}
	return ""
}

func groupsIssue(cx *core.Scope, groups []DraftGroup) string {
	titles := map[string]bool{}
	count, total := 0, 0
	for i, g := range groups {
		if blankGroup(g) {
			continue
		}
		count++
		n := strconv.Itoa(i + 1)
		title := strings.TrimSpace(g.Title)
		switch {
		case title == "":
			return locales.IssueGroupNoTitle(cx, n)
		case len(title) > maxGroupTitleBytes || control(title):
			return locales.IssueGroupTitleLong(cx, n)
		}
		key := g.Tab + "\n" + title
		if titles[key] {
			return locales.IssueGroupDuplicate(cx, n)
		}
		titles[key] = true
		if len(strings.TrimSpace(g.Keywords)) > maxKeywordsBytes || control(g.Keywords) {
			return locales.IssueGroupKeywords(cx, n)
		}
		items := GroupItems(g.Items)
		switch {
		case len(items) == 0:
			return locales.IssueGroupEmpty(cx, n)
		case len(items) > maxGroupItems:
			return locales.IssueGroupTooMany(cx, n, strconv.Itoa(maxGroupItems))
		}
		total += len(items)
		seen := map[string]bool{}
		for _, it := range items {
			if pluginkit.UTF16Len(it) > maxItemUTF16 || control(it) {
				return locales.IssueItemLong(cx, n, it)
			}
			if seen[it] {
				return locales.IssueItemDuplicate(cx, n, it)
			}
			seen[it] = true
		}
	}
	switch {
	case count == 0:
		return locales.IssueNoGroups(cx)
	case count > MaxGroups:
		return locales.IssueTooManyGroups(cx, strconv.Itoa(MaxGroups))
	case total > maxSymbolItems:
		return locales.IssueTooManyItems(cx, strconv.Itoa(maxSymbolItems))
	}
	return ""
}

func wordsIssue(cx *core.Scope, rows []DraftWord) string {
	seen := map[string]bool{}
	count := 0
	for i, r := range rows {
		if blankWord(r) {
			continue
		}
		count++
		n := strconv.Itoa(i + 1)
		word, phonetic, gloss := strings.TrimSpace(r.Word), strings.TrimSpace(r.Phonetic), strings.TrimSpace(r.Gloss)
		switch {
		case word == "":
			return locales.IssueWordNone(cx, n)
		case chars(word) > maxWordChars || control(word):
			return locales.IssueWordLong(cx, n)
		case strings.HasPrefix(word, "#"):
			return locales.IssueWordHash(cx, n)
		case chars(phonetic) > maxPhoneticChars || control(phonetic):
			return locales.IssueWordPhonetic(cx, n)
		case gloss == "":
			return locales.IssueWordNoGloss(cx, n)
		case chars(gloss) > maxGlossChars || control(gloss):
			return locales.IssueWordGlossLong(cx, n)
		case seen[word]:
			return locales.IssueWordDuplicate(cx, word)
		}
		seen[word] = true
	}
	switch {
	case count == 0:
		return locales.IssueNoWords(cx)
	case count > MaxWords:
		return locales.IssueTooManyWords(cx, strconv.Itoa(MaxWords))
	}
	return ""
}

// lines splits pasted text into lines.
func lines(text string) []string { return strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") }

var phraseLine = regexp.MustCompile(`^\s*(\S+)\s+(.+?)\s*$`)

// ParsePhraseLines reads 批量添加 of a phrase table: each line 编码 文字, the code and the text apart by spaces or a tab, the text free to hold more spaces; blank lines are skipped. issue says why the first unreadable line is not, with the rows read before it.
func ParsePhraseLines(cx *core.Scope, text string) (rows []pluginkit.Phrase, issue string) {
	for i, line := range lines(text) {
		if blank(line) {
			continue
		}
		m := phraseLine.FindStringSubmatch(line)
		if m == nil {
			return rows, locales.BulkPhraseLine(cx, strconv.Itoa(i+1))
		}
		rows = append(rows, pluginkit.Phrase{Key: m[1], Text: m[2]})
	}
	return rows, ""
}

// ParseWordLines reads 批量添加 of a word book: each line 单词 Tab 释义 or 单词 Tab 音标 Tab 释义, as a spreadsheet copies; blank lines and lines starting with # are skipped, as in a word book's file.
func ParseWordLines(cx *core.Scope, text string) (rows []DraftWord, issue string) {
	for i, line := range lines(text) {
		if blank(line) || strings.HasPrefix(line, "#") {
			continue
		}
		cols := strings.Split(line, "\t")
		switch len(cols) {
		case 2:
			rows = append(rows, DraftWord{Word: cols[0], Gloss: cols[1]})
		case 3:
			rows = append(rows, DraftWord{Word: cols[0], Phonetic: cols[1], Gloss: cols[2]})
		default:
			return rows, locales.BulkWordLine(cx, strconv.Itoa(i+1))
		}
	}
	return rows, ""
}

// AppendRows puts rows read in bulk after the existing ones, replacing a single blank row.
func AppendRows[T any](current, added []T, isBlank func(T) bool) []T {
	kept := current
	if len(current) == 1 && isBlank(current[0]) {
		kept = nil
	}
	return append(slices.Clone(kept), added...)
}

// SaveNote is the line atop a just-saved pack's detail: a table still needs 启用, and its mode turned on, before it is used; the other kinds work once installed. enabled is the table's being enabled, modeOn its quick mode's.
func SaveNote(cx *core.Scope, kind string, enabled, modeOn bool) string {
	switch kind {
	case pluginkit.KindPhraseTable:
		switch {
		case enabled && modeOn:
			return locales.SavedLive(cx)
		case enabled:
			return locales.SavedPhraseModeOff(cx)
		case modeOn:
			return locales.SavedPhraseEnable(cx)
		}
		return locales.SavedPhraseEnableAndMode(cx)
	case pluginkit.KindCommandTable:
		switch {
		case enabled && modeOn:
			return locales.SavedLive(cx)
		case enabled:
			return locales.SavedCommandModeOff(cx)
		case modeOn:
			return locales.SavedCommandEnable(cx)
		}
		return locales.SavedCommandEnableAndMode(cx)
	case pluginkit.KindSymbolSet:
		return locales.SavedSymbols(cx)
	case pluginkit.KindWordbook:
		return locales.SavedWordbook(cx)
	}
	return locales.SavedPlain(cx)
}
