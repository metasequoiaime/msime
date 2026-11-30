// Package vocabulary is the 背单词 settings page (route settings:vocabulary), the settings surface of settings/vocabulary-review.tsx: today's numbers, the word book to study and how many new words a day, importing and removing word lists, the personal word book (生词本) and clearing the progress. Where the desktop shell opens the 背单词 panel the page sends the user there to review; elsewhere it deals the cards itself, with a speaker for the English headword where this host can read aloud.
//
// Every action goes to vocabulary.review with the HostOptions document the launcher named, so the bundled books are found beside its resources, and answers with the whole status, so one request at a time is ever in flight.
package vocabulary

import (
	"context"
	"errors"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/legacy"
	"msime/settings-nsgo/internal/pages/dictionary/textfile"
	"msime/settings-nsgo/internal/pages/vocabulary/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/row"
)

// ID is the page's route id.
const ID = "vocabulary"

// Method names this package calls.
const (
	methodReview    = "vocabulary.review"
	methodExport    = "settings.export_personal_vocabulary"
	methodReadAloud = "linux.read_aloud"
)

// PanelSurface is the desktop route of the 背单词 panel, where reviewing happens.
const PanelSurface = "vocabulary"

// wordbookFileBytes is the largest word list the page reads; the shared layer takes up to 8 MiB, the page keeps the 1 MiB it always read.
const wordbookFileBytes = 1 << 20

// maxNewPerDay bounds 每日新词, as the field did.
const maxNewPerDay = 200

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.GraduationCap, New: New,
		Keywords: func(cx *core.Scope) []string { return strings.Fields(locales.Keywords(cx)) }})
}

// Wordbook is one book the host can draw a session from.
type Wordbook struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Total   int    `json:"total"`
	Builtin bool   `json:"builtin"`
	// Pack is a word book plugin's, removed on the plugins page.
	Pack bool `json:"pack"`
	// Personal is the 生词本, which the candidate menu's 加入生词本 fills.
	Personal bool `json:"personal"`
}

// Card is one card, resolved from its book by the host.
type Card struct {
	Word     string `json:"word"`
	Phonetic string `json:"phonetic"`
	Meaning  string `json:"meaning"`
}

// Settings are the review settings.
type Settings struct {
	Wordbook     string `json:"wordbook"`
	NewPerDay    int    `json:"newPerDay"`
	SessionLimit int    `json:"sessionLimit"`
}

// Status is everything the page draws, returned whole by every action.
type Status struct {
	Wordbooks     []Wordbook `json:"wordbooks"`
	Settings      Settings   `json:"settings"`
	Due           int        `json:"due"`
	AnsweredToday int        `json:"answeredToday"`
	Introducing   int        `json:"introducing"`
	Remaining     int        `json:"remaining"`
	Queue         []Card     `json:"queue"`
}

func (s *Status) selected() *Wordbook {
	for i := range s.Wordbooks {
		if s.Wordbooks[i].ID == s.Settings.Wordbook {
			return &s.Wordbooks[i]
		}
	}
	return nil
}

func (s *Status) personal() *Wordbook {
	for i := range s.Wordbooks {
		if s.Wordbooks[i].Personal {
			return &s.Wordbooks[i]
		}
	}
	return nil
}

// readable is the headword the speaker reads: letters, spaces, - ' and . starting with a letter, at most 64 characters, the shared layer's rule (vocabulary::read_aloud::english_text); "" when it cannot be read.
func readable(word string) string {
	text := strings.TrimSpace(word)
	if utf8.RuneCountInString(text) > 64 || !readablePattern.MatchString(text) {
		return ""
	}
	return text
}

var readablePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z '.-]*$`)

// bookName is an imported list's name: the file's name without its extension, at most 64 characters.
func bookName(file string, fallback string) string {
	name := strings.TrimSuffix(file, filepath.Ext(file))
	if r := []rune(name); len(r) > 64 {
		name = string(r[:64])
	}
	if name == "" {
		return fallback
	}
	return name
}

// today is the user's local day, which every action needs: the counts and the queue are per day, and only this process knows the user's time zone.
func today(now time.Time) string { return now.Format("2006-01-02") }

// page is one showing of the page.
type page struct {
	cx          *core.Scope
	client      *rust.Client
	hostOptions string
	directory   string
	caps        caps.Caps
	shell       platform.Shell
	now         func() time.Time

	status     *core.Signal[*Status]
	busy       *core.Signal[bool]
	failed     *core.Signal[bool]
	errText    *core.Signal[string]
	note       *core.Signal[string]
	revealed   *core.Signal[bool]
	confirming *core.Signal[*question]
	// inFlight is the one request allowed at a time; fileGen drops a file read the user replaced with another pick.
	inFlight bool
	fileGen  int
}

// question is a confirmation before something cannot be undone.
type question struct {
	title, message, confirm string
	yes                     func()
}

// New builds the page; without the HostOptions document there are no books to read, so it stays in the legacy settings.
func New(cx *core.Scope) core.Node {
	env := hostenv.Use(cx)
	client := rust.Use(cx)
	paths := hostenv.UsePaths(cx)
	if client == nil || env.HostOptions == "" || paths.PreferencesDirectory == "" || !client.Has(methodReview) {
		return legacy.Fallback(cx, ID)
	}
	p := &page{cx: cx, client: client, hostOptions: env.HostOptions, directory: paths.PreferencesDirectory, caps: caps.Use(cx),
		shell: platform.Use(cx), now: time.Now, status: core.NewSignalFunc[*Status](cx, nil, nil), busy: core.NewSignal(cx, true),
		failed: core.NewSignal(cx, false), errText: core.NewSignal(cx, ""), note: core.NewSignal(cx, ""), revealed: core.NewSignal(cx, false),
		confirming: core.NewSignal[*question](cx, nil)}
	p.update(map[string]any{"operation": "load"}, nil)
	return core.View{TestID: "vocabulary", Style: core.Style{Gap: 20}, Children: []core.Node{
		core.Dynamic(p.content),
		p.dialog(cx),
	}}
}

// update sends one action unless another is in flight; the answer replaces the status, and done runs after a success.
func (p *page) update(action map[string]any, done func()) {
	if p.inFlight {
		return
	}
	p.inFlight = true
	p.busy.Set(true)
	p.errText.Set("")
	var got Status
	params := map[string]any{"host_options": p.hostOptions, "directory": p.directory, "day": today(p.now()), "action": action}
	rust.Do(p.cx, func(ctx context.Context) error {
		return p.client.Call(ctx, methodReview, params, &got)
	}, func(err error) {
		p.inFlight = false
		p.busy.Set(false)
		if err != nil {
			p.errText.Set(locales.SaveFailed(p.cx))
			if p.status.GetUntracked() == nil {
				p.failed.Set(true)
			}
			return
		}
		p.failed.Set(false)
		p.status.Set(&got)
		p.revealed.Set(false)
		if done != nil {
			done()
		}
	})
}

// reviewInline reports whether the page deals the cards itself: a host that cannot open the panel would otherwise offer a deck and no way to study it.
func (p *page) reviewInline() bool {
	return p.shell == nil || !p.shell.Can(platform.CanOpenPanel)
}

// canSpeak reports whether the card's speaker shows: the host reads aloud (HostCapabilities.read_aloud) and this settings app can make it speak.
func (p *page) canSpeak() bool {
	return p.caps.Bool("read_aloud", false) && p.client.Has(methodReadAloud)
}

func (p *page) content(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	s := p.status.Get()
	if s == nil {
		if p.failed.Get() {
			msg := p.errText.Get()
			if msg == "" {
				msg = locales.LoadFailed(cx)
			}
			t := ui.Text(msg, 13, ui.Regular, colors.Muted)
			t.TestID = "vocabulary-failed"
			return core.View{Style: core.Style{AlignItems: core.AlignCenter, Gap: 12, Padding: core.All(24)}, Children: []core.Node{t,
				ui.Button{Text: locales.Retry(cx), Variant: ui.ButtonSecondary, TestID: "vocabulary-retry",
					OnPress: func() { p.failed.Set(false); p.update(map[string]any{"operation": "load"}, nil) }}}}
		}
		t := ui.Text(locales.Loading(cx), 13, ui.Regular, colors.Muted)
		t.TestID = "vocabulary-loading"
		return core.View{Style: core.Style{AlignItems: core.AlignCenter, Padding: core.All(24)}, Children: []core.Node{t}}
	}
	groups := []core.Node{p.summary(cx, s), p.manage(cx, s)}
	if p.reviewInline() {
		groups = append(groups, p.review(cx, s))
	}
	groups = append(groups, p.resetGroup(cx))
	groups = append(groups, core.Show{When: func() bool { return p.errText.Get() != "" }, Then: func(cx *core.Scope) core.Node {
		t := ui.Textf(p.errText.Get, 12, ui.Regular, colors.Danger)
		t.TestID = "vocabulary-error"
		return core.View{Style: core.Style{Padding: core.Symmetric(0, 12)}, Children: []core.Node{t}}
	}})
	return core.View{Style: core.Style{Gap: 20}, Children: groups}
}

// summary is the title with its "?", today's three numbers and, where reviewing happens in the panel, 开始复习.
func (p *page) summary(cx *core.Scope, s *Status) core.Node {
	colors := ui.ColorsOf(cx)
	help := []string{locales.HelpPanel(cx)}
	if p.reviewInline() {
		help = []string{locales.HelpInline(cx)}
	}
	help = append(help, locales.HelpPersonal(cx))
	metric := func(id string, value int, label string) core.Node {
		v := ui.Text(strconv.Itoa(value), 30, ui.Semibold, colors.Accent)
		v.TestID = id
		return core.View{Style: core.Style{Gap: 2}, Children: []core.Node{v, ui.Text(label, 12, ui.Regular, colors.Muted)}}
	}
	metrics := core.View{TestID: "vocabulary-metrics", LiveRegion: core.LiveRegionPolite, Style: core.Style{Direction: core.Row, Gap: 24, Padding: core.Symmetric(8, 12)},
		Children: []core.Node{
			metric("metric-due", s.Due, locales.Due(cx)),
			metric("metric-answered", s.AnsweredToday, locales.Answered(cx)),
			metric("metric-remaining", s.Remaining, locales.Remaining(cx)),
		}}
	rows := []core.Node{metrics}
	if !p.reviewInline() {
		failed := core.NewSignal(cx, "")
		rows = append(rows, actionLine(cx, "start-review", failed.Get,
			ui.Button{Text: locales.StartReview(cx), Label: locales.StartReviewLabel(cx), Variant: ui.ButtonPrimary, TestID: "start-review-button",
				Disabled: func() bool { st := p.status.Get(); return p.busy.Get() || st == nil || st.Settings.Wordbook == "" },
				OnPress: func() {
					failed.Set("")
					shell := p.shell
					rust.Do(p.cx, func(ctx context.Context) error { return shell.OpenPanel(ctx, PanelSurface) }, func(err error) {
						if err != nil {
							failed.Set(locales.OpenPanelFailed(p.cx))
						}
					})
				}}))
	}
	return row.Group{Title: locales.Title(cx), Help: help, TestID: "vocabulary-summary", Rows: rows}
}

// manage is the word book, 每日新词, importing, the personal book and deleting the selected list.
func (p *page) manage(cx *core.Scope, s *Status) core.Node {
	options := []ui.Option[string]{{Value: "", Label: locales.NoBook(cx), TestID: "book-none"}}
	for _, b := range s.Wordbooks {
		label := locales.BookLabel(cx, b.Name, strconv.Itoa(b.Total))
		if b.Pack {
			label += locales.BookPack(cx)
		}
		options = append(options, ui.Option[string]{Value: b.ID, Label: label, TestID: "book-" + b.ID})
	}
	settings := s.Settings
	book := row.Row{Title: locales.Book(cx), TestID: "book", Disabled: func() bool { return p.busy.Get() || len(s.Wordbooks) == 0 },
		Control: ui.Select[string]{Options: options, Value: func() string { return settings.Wordbook }, Label: locales.Book(cx), TestID: "book-select",
			Disabled: func() bool { return p.busy.Get() || len(s.Wordbooks) == 0 }, Style: core.Style{MinWidth: core.Pt(200)},
			OnChange: func(id string) {
				p.update(map[string]any{"operation": "set_settings", "wordbook": id, "new_per_day": settings.NewPerDay, "session_limit": settings.SessionLimit}, nil)
			}}}
	newPerDay := row.Row{Title: locales.NewPerDay(cx), TestID: "new-per-day", Disabled: p.busy.Get,
		Control: ui.NumberInput{Value: func() float64 { return float64(settings.NewPerDay) }, Min: 0, Max: maxNewPerDay, Step: 1,
			Label: locales.NewPerDay(cx), TestID: "new-per-day-input", Disabled: p.busy.Get, Style: core.Style{Width: core.Pt(120)},
			OnChange: func(v float64) {
				n := int(v)
				if n < 0 || n == settings.NewPerDay {
					return
				}
				p.update(map[string]any{"operation": "set_settings", "wordbook": settings.Wordbook, "new_per_day": n, "session_limit": settings.SessionLimit}, nil)
			}}}
	rows := []core.Node{book, newPerDay,
		row.Row{Title: locales.ImportTitle(cx), Help: []string{locales.ImportHelp(cx)}, TestID: "import-book",
			Control: ui.Button{Text: locales.ImportButton(cx), Label: locales.ImportLabel(cx), Variant: ui.ButtonSecondary, Disabled: p.busy.Get,
				TestID: "import-book-button", OnPress: p.pickImport}},
	}
	selected := s.selected()
	if selected != nil && selected.Pack {
		rows = append(rows, note(cx, "book-pack-note", locales.PackNote(cx)))
	}
	personal := s.personal()
	personalStatus := locales.PersonalEmpty(cx)
	if personal != nil {
		personalStatus = locales.PersonalCount(cx, strconv.Itoa(personal.Total))
	}
	var exportButton core.Node
	if personal != nil && p.client.Has(methodExport) {
		exportButton = ui.Button{Text: locales.ExportPersonal(cx), Variant: ui.ButtonSecondary, Disabled: p.busy.Get, TestID: "export-personal",
			OnPress: p.exportPersonal}
	}
	rows = append(rows, row.Row{Title: locales.PersonalTitle(cx), Status: func() string { return personalStatus }, TestID: "personal", Control: exportButton})
	if selected != nil && !selected.Builtin && !selected.Pack {
		b := *selected
		text, title, message, confirm := locales.RemoveBook(cx), locales.RemoveBookTitle(cx), locales.RemoveBookMessage(cx, b.Name), locales.RemoveConfirm(cx)
		if b.Personal {
			text, title, message, confirm = locales.ClearPersonal(cx), locales.ClearPersonalTitle(cx), locales.ClearPersonalMessage(cx, strconv.Itoa(b.Total)), locales.ClearConfirm(cx)
		}
		rows = append(rows, actionLine(cx, "remove-book", nil, ui.Button{Text: text, Variant: ui.ButtonSecondary,
			Color: ui.ColorsOf(cx).Danger, Disabled: p.busy.Get, TestID: "remove-book-button",
			OnPress: func() {
				p.ask(question{title: title, message: message, confirm: confirm, yes: func() {
					p.update(map[string]any{"operation": "remove", "wordbook": b.ID}, nil)
				}})
			}}))
	}
	return row.Group{Title: locales.ManageGroup(cx), TestID: "vocabulary-manage", Note: p.note.Get, Rows: rows}
}

func note(cx *core.Scope, id, text string) core.Node {
	t := ui.Text(text, 12, ui.Regular, ui.ColorsOf(cx).Muted)
	t.TestID = id
	return core.View{Style: core.Style{Padding: core.Symmetric(6, 12)}, Children: []core.Node{t}}
}

// pickImport picks a CSV or TXT word list and imports it as a new book, which becomes the selected one.
func (p *page) pickImport() {
	if p.inFlight {
		return
	}
	p.cx.PickFiles(core.PickFilesOptions{Types: []string{".csv", ".txt", "text/csv", "text/plain"}}, func(files []core.File, err error) {
		if err != nil {
			p.note.Set(locales.FileUnreadable(p.cx))
			return
		}
		if len(files) == 0 {
			return
		}
		p.importFile(files[0])
	})
}

func (p *page) importFile(f core.File) {
	p.fileGen++
	gen := p.fileGen
	p.note.Set("")
	p.errText.Set("")
	name := bookName(f.Name, locales.ImportedName(p.cx))
	var text string
	rust.Do(p.cx, func(context.Context) error {
		data, err := textfile.Read(f, wordbookFileBytes)
		if err != nil {
			return err
		}
		text, err = textfile.Decode(data)
		return err
	}, func(err error) {
		if gen != p.fileGen {
			return
		}
		if errors.Is(err, textfile.ErrTooLarge) {
			p.note.Set(locales.FileTooLarge(p.cx, textfile.SizeLabel(wordbookFileBytes)))
			return
		}
		if err != nil {
			p.note.Set(locales.FileUnreadable(p.cx))
			return
		}
		p.update(map[string]any{"operation": "import", "name": name, "text": text}, func() {
			if gen == p.fileGen {
				p.note.Set(locales.Imported(p.cx, name))
			}
		})
	})
}

// exportPersonal saves the personal book as CSV through the save dialog.
func (p *page) exportPersonal() {
	if p.inFlight {
		return
	}
	p.note.Set("")
	p.errText.Set("")
	var text *string
	rust.Do(p.cx, func(ctx context.Context) error {
		return p.client.Call(ctx, methodExport, map[string]string{"directory": p.directory}, &text)
	}, func(err error) {
		if err != nil {
			p.note.Set(locales.ExportFailed(p.cx))
			return
		}
		if text == nil {
			p.note.Set(locales.PersonalEmpty(p.cx))
			return
		}
		name := locales.ExportName(p.cx)
		p.cx.SaveFile(core.SaveOptions{Name: name, MIME: "text/csv", Data: []byte(*text)}, func(saved bool, path string, err error) {
			switch {
			case err != nil:
				p.note.Set(locales.ExportFailed(p.cx))
			case !saved:
			case path != "":
				p.note.Set(locales.ExportedTo(p.cx, path))
			default:
				p.note.Set(locales.Exported(p.cx, name))
			}
		})
	})
}

// review is the card: the word, its phonetic, the meaning once revealed, 不认识 and 认识, and the speaker and 移出生词本 where they apply.
func (p *page) review(cx *core.Scope, s *Status) core.Node {
	colors := ui.ColorsOf(cx)
	empty := func(text, id string) core.Node {
		t := ui.Text(text, 13, ui.Regular, colors.Muted)
		t.TestID = id
		return core.View{Style: core.Style{AlignItems: core.AlignCenter, Padding: core.All(24)}, Children: []core.Node{t}}
	}
	var body core.Node
	switch {
	case s.Settings.Wordbook == "":
		body = empty(locales.PickBookFirst(cx), "review-no-book")
	case len(s.Queue) == 0:
		body = empty(locales.ReviewDone(cx), "review-done")
	default:
		body = p.card(cx, s, s.Queue[0])
	}
	return row.Group{Title: locales.ReviewGroup(cx), TestID: "review", Rows: []core.Node{body}}
}

func (p *page) card(cx *core.Scope, s *Status, c Card) core.Node {
	colors := ui.ColorsOf(cx)
	mobile := p.caps.Mobile
	wordSize := core.Points(38)
	minHeight := core.Points(230)
	if mobile {
		wordSize, minHeight = 30, 190
	}
	word := ui.Text(c.Word, wordSize, ui.Semibold, colors.Text)
	word.TestID = "card-word"
	face := []core.Node{word}
	if c.Phonetic != "" {
		t := ui.Text(c.Phonetic, 14, ui.Regular, colors.Muted)
		t.TestID = "card-phonetic"
		face = append(face, t)
	}
	face = append(face, core.Dynamic(func(cx *core.Scope) core.Node {
		if p.revealed.Get() {
			t := ui.Text(c.Meaning, 15, ui.Regular, colors.Text)
			t.TestID = "card-meaning"
			t.Style.TextAlign = core.TextAlignCenter
			return t
		}
		t := ui.Text(locales.TapToReveal(cx), 12, ui.Regular, colors.Muted)
		t.TestID = "card-hint"
		return t
	}))
	faceLabel := func() string {
		if p.revealed.Get() {
			return locales.CardMeaningLabel(cx, c.Word)
		}
		return locales.CardRevealLabel(cx, c.Word)
	}
	children := []core.Node{core.View{TestID: "card", LabelFunc: faceLabel, Role: core.RoleButton,
		OnPress: func(core.PressEvent) { p.revealed.Set(true) },
		Style: core.Style{MinHeight: core.Pt(minHeight), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 12,
			Padding: core.Symmetric(28, 20), CornerRadius: 14, BorderWidth: 1},
		StyleFunc: func() core.Style { return core.Style{BorderColor: colors.Border()} }, Children: face}}
	var aside []core.Node
	if text := readable(c.Word); text != "" && p.canSpeak() {
		aside = append(aside, ui.Button{Text: locales.Speak(cx), Icon: lucide.Volume2, Label: locales.SpeakLabel(cx, c.Word), Variant: ui.ButtonSecondary,
			TestID: "card-speak", OnPress: func() { p.speak(text) }})
	}
	children = append(children, core.View{Style: core.Style{Direction: core.Row, Gap: 10}, Children: []core.Node{
		ui.Button{Text: locales.Unknown(cx), Variant: ui.ButtonSecondary, Flex: 1, Disabled: p.busy.Get, TestID: "answer-unknown",
			OnPress: func() { p.answer(s, c, false) }},
		ui.Button{Text: locales.Known(cx), Variant: ui.ButtonPrimary, Flex: 1, Disabled: p.busy.Get, TestID: "answer-known",
			OnPress: func() { p.answer(s, c, true) }},
	}})
	if b := s.selected(); b != nil && b.Personal {
		word := c.Word
		aside = append(aside, ui.Button{Text: locales.RemovePersonalWord(cx), Label: locales.RemovePersonalWordLabel(cx, word), Variant: ui.ButtonSecondary,
			Disabled: p.busy.Get, TestID: "card-remove-personal",
			OnPress: func() { p.update(map[string]any{"operation": "remove_personal_word", "word": word}, nil) }})
	}
	if len(aside) > 0 {
		children = append(children, core.View{Style: core.Style{Direction: core.Row, Gap: 8, JustifyContent: core.JustifyCenter}, Children: aside})
	}
	return core.View{Style: core.Style{Gap: 12, Padding: core.All(12)}, Children: children}
}

// answer records 认识 or 不认识 for the card shown, with the book it came from.
func (p *page) answer(s *Status, c Card, known bool) {
	p.revealed.Set(false)
	p.update(map[string]any{"operation": "answer", "wordbook": s.Settings.Wordbook, "word": c.Word, "known": known}, nil)
}

// speak reads the headword aloud through linux.read_aloud.
func (p *page) speak(text string) {
	p.errText.Set("")
	rust.Do(p.cx, func(ctx context.Context) error {
		return p.client.Call(ctx, methodReadAloud, map[string]string{"text": text}, nil)
	}, func(err error) {
		if err == nil {
			return
		}
		switch {
		case rust.IsCode(err, "read_aloud_not_english"):
			p.errText.Set(locales.SpeakNotEnglish(p.cx))
		case rust.IsCode(err, "read_aloud_unavailable"):
			p.errText.Set(locales.SpeakUnavailable(p.cx))
		default:
			p.errText.Set(locales.SpeakFailed(p.cx))
		}
	})
}

// resetGroup is 清空复习进度, confirmed first.
func (p *page) resetGroup(cx *core.Scope) core.Node {
	return row.Group{TestID: "vocabulary-reset", Rows: []core.Node{actionLine(cx, "reset-progress", nil,
		ui.Button{Text: locales.ResetProgress(cx), Variant: ui.ButtonSecondary, Color: ui.ColorsOf(cx).Danger, Disabled: p.busy.Get,
			TestID: "reset-progress-button",
			OnPress: func() {
				p.ask(question{title: locales.ResetTitle(cx), message: locales.ResetMessage(cx), confirm: locales.ClearConfirm(cx), yes: func() {
					p.update(map[string]any{"operation": "reset"}, nil)
				}})
			}})}}
}

// actionLine is a button on a line of its own in a group, with what its last press failed with under it.
func actionLine(cx *core.Scope, id string, problem func() string, button core.Node) core.Node {
	children := []core.Node{button}
	if problem != nil {
		colors := ui.ColorsOf(cx)
		children = append(children, core.Show{When: func() bool { return problem() != "" }, Then: func(*core.Scope) core.Node {
			t := ui.Textf(problem, 11.5, ui.Regular, colors.Danger)
			t.TestID = id + "-problem"
			return t
		}})
	}
	return core.View{TestID: id, Style: core.Style{Gap: 4, Padding: core.Symmetric(8, 12), AlignItems: core.AlignStart}, Children: children}
}

func (p *page) ask(q question) {
	if p.confirming.GetUntracked() == nil {
		p.confirming.Set(&q)
	}
}

func (p *page) dialog(cx *core.Scope) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		q := p.confirming.Get()
		if q == nil {
			return core.View{}
		}
		return ui.AlertDialog{Open: func() bool { return p.confirming.Get() != nil }, TestID: "vocabulary-confirm",
			OnOpenChange: func(open bool, _ base.Reason) {
				if !open {
					p.confirming.Set(nil)
				}
			},
			Title: q.title, Description: q.message,
			Actions: []ui.AlertAction{
				{Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, TestID: "vocabulary-confirm-cancel", OnPress: func() { p.confirming.Set(nil) }},
				{Text: q.confirm, Variant: ui.ButtonPrimary, Color: ui.ColorsOf(cx).Danger, TestID: "vocabulary-confirm-yes",
					OnPress: func() { p.confirming.Set(nil); q.yes() }},
			}}
	})
}
