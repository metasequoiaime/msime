// This Source Code Form is subject to the terms of the Mozilla Public License, v. 2.0. If a copy of the MPL was not distributed with this file, You can obtain one at https://mozilla.org/MPL/2.0/.

package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"

	msimeengine "msime/engine-go"
)

// pageSize is how many candidates a page shows; the session is told the same through first_page_rows.
const pageSize = 5

// queueLength is how many calls may wait for the engine's goroutine before the caller does.
const queueLength = 256

// contentID names the dictionary generation prepared in user_data. The app's user_data is a fresh directory every run, so one fixed name is enough.
const contentID = "nsgo-example"

// schemes are the ones the fixture dictionary serves: both read msime-pinyin.db.
var schemes = msimeengine.Schemes(msimeengine.SchemeQuanpin, msimeengine.SchemeShuangpin)

// Phase is where loading the engine stands.
type Phase uint8

const (
	Loading Phase = iota
	Ready
	Failed
)

// Candidate is one row of the page shown; Index is its row in the engine's list.
type Candidate struct {
	Index uint32
	Word  string
}

// Snapshot is what the window shows of the engine after one call, made on the engine's goroutine and handed to the UI whole.
type Snapshot struct {
	Phase Phase
	// Problem is why loading failed, or why the last call did.
	Problem    string
	Version    string
	Scheme     msimeengine.Scheme
	Preedit    string
	Revision   uint64
	Candidates []Candidate
	// HasPrevious and HasNext say whether there are pages before and after this one.
	HasPrevious, HasNext bool
	// Commit is the text the call committed, which the UI appends to its text; Erase asks it to delete the last character of that text first.
	Commit string
	Erase  bool
}

// Config says where the engine and its data are.
type Config struct {
	// Library is the absolute path of the C library and Resources the absolute path of the dictionary directory.
	Library, Resources string
	// Data is an absolute directory of the app's own, where the engine keeps user_data and cache.
	Data string
}

// Engine owns the binding on a goroutine of its own. Every call goes through jobs in order, so keys are routed against the state the previous key left and NSGo's graph goroutine does not wait for the C library until queueLength calls are queued behind a slow one; then it waits for room rather than drop a key. Each call's Snapshot goes to the publish function Start was given.
type Engine struct {
	config  Config
	jobs    chan func()
	publish func(Snapshot)

	// Owned by the engine's goroutine.
	lib       *msimeengine.Library
	session   *msimeengine.Session
	version   string
	pageStart uint32
}

// NewEngine returns an engine that loads once Start is called.
func NewEngine(config Config) *Engine { return &Engine{config: config} }

// Start loads the library and opens a session on the engine's goroutine, then hands publish a Snapshot after every call. Call it once.
func (e *Engine) Start(publish func(Snapshot)) {
	e.publish = publish
	e.jobs = make(chan func(), queueLength)
	go func() {
		for job := range e.jobs {
			job()
		}
	}()
	e.jobs <- e.load
}

// Close closes the session, writes the pending learning, stops the library's writer thread and closes its databases, after every call queued before it. Nothing may be called after it.
func (e *Engine) Close() error {
	if e.jobs == nil {
		return nil
	}
	done := make(chan error, 1)
	e.jobs <- func() { done <- e.shutdown() }
	close(e.jobs)
	return <-done
}

// Key routes a key binding's name ("a", "shift+a", "1", "space", "enter", "escape", "backspace", "pageup", "pagedown", ",", "shift+/") as the engine README's key routing says.
func (e *Engine) Key(name string) { e.do(func() (string, bool, error) { return e.key(name) }) }

// Select commits row index of the list at revision, as a click on it does. A stale revision means the list changed since the UI showed it: the new one is shown instead.
func (e *Engine) Select(revision uint64, index uint32) {
	e.do(func() (string, bool, error) {
		e.pageStart = 0
		r, err := e.session.Select(revision, index)
		if errors.Is(err, msimeengine.StatusStale) {
			return "", false, nil
		}
		return r.Commit, false, err
	})
}

// Page shows the next page, or the previous one.
func (e *Engine) Page(next bool) {
	e.do(func() (string, bool, error) { return "", false, e.turn(next) })
}

// SwitchScheme switches the session to scheme, which must be one of schemes.
func (e *Engine) SwitchScheme(scheme msimeengine.Scheme) {
	e.do(func() (string, bool, error) {
		e.pageStart = 0
		return "", false, e.session.SwitchScheme(scheme)
	})
}

// do queues call for when the session is open and publishes what it leaves; calls while loading wait for it, and calls after loading failed do nothing.
func (e *Engine) do(call func() (commit string, erase bool, err error)) {
	e.jobs <- func() {
		if e.session == nil {
			return
		}
		commit, erase, err := call()
		e.show(commit, erase, err)
	}
}

func (e *Engine) load() {
	if err := e.open(); err != nil {
		e.publish(Snapshot{Phase: Failed, Problem: err.Error(), Version: e.version})
		return
	}
	e.show("", false, nil)
}

func (e *Engine) open() error {
	c := e.config
	if !filepath.IsAbs(c.Library) {
		return fmt.Errorf("MSIME_ENGINE_LIB must be the absolute path of the engine library, not %q", c.Library)
	}
	if !filepath.IsAbs(c.Resources) {
		return fmt.Errorf("MSIME_ENGINE_RESOURCES must be the absolute path of a dictionary directory, not %q", c.Resources)
	}
	lib, err := openLibrary(c.Library)
	if err != nil {
		return err
	}
	e.lib, e.version = lib, lib.Version()
	paths := msimeengine.Paths{Resources: c.Resources, UserData: filepath.Join(c.Data, "user"), Cache: filepath.Join(c.Data, "cache")}
	if paths.Dictionaries, err = lib.PrepareRuntimeFor(paths, contentID, schemes); err != nil {
		return err
	}
	rows := uint32(pageSize)
	e.session, err = lib.NewSession(msimeengine.Options{Paths: paths, Scheme: "quanpin", EnabledSchemes: []string{"quanpin", "shuangpin"}, FirstPageRows: &rows})
	return err
}

func (e *Engine) shutdown() error {
	var errs []error
	if e.session != nil {
		errs = append(errs, e.session.Close())
		e.session = nil
	}
	if e.lib != nil {
		errs = append(errs, e.lib.FlushLearning(msimeengine.FlushStopThread), e.lib.CloseDatabases())
	}
	return errors.Join(errs...)
}

// show publishes the session's state and the current page, with what the call that led here committed and why it failed.
func (e *Engine) show(commit string, erase bool, err error) {
	s := Snapshot{Phase: Ready, Version: e.version, Commit: commit, Erase: erase}
	if err != nil {
		s.Problem = err.Error()
	}
	st, err := e.session.State()
	if err == nil {
		if e.pageStart >= st.CandidateCount {
			e.pageStart = 0
		}
		var rows []msimeengine.Candidate
		rows, err = e.session.Candidates(st.Revision, e.pageStart, min(pageSize, st.CandidateCount-e.pageStart))
		s.Scheme, s.Preedit, s.Revision = st.Scheme, st.Preedit, st.Revision
		for _, row := range rows {
			s.Candidates = append(s.Candidates, Candidate{Index: row.Index, Word: row.Word})
		}
		s.HasPrevious, s.HasNext = e.pageStart > 0, e.pageStart+pageSize < st.CandidateCount
	}
	if err != nil {
		s.Problem = err.Error()
	}
	e.publish(s)
}

// key routes one key and returns what it commits: the engine's commit, and the key's own character when the engine leaves it to the app.
func (e *Engine) key(name string) (commit string, erase bool, err error) {
	s := e.session
	st, err := s.State()
	if err != nil {
		return "", false, err
	}
	composing := st.EditingText != "" || st.CandidateCount > 0
	// Prediction rows are committed only by an explicit choice: neither Space nor a digit picks them.
	choosing := st.CandidateCount > 0 && st.Flags&msimeengine.StatePrediction == 0
	page := e.pageStart
	e.pageStart = 0
	var r msimeengine.Result
	switch name {
	case "pageup", "pagedown":
		e.pageStart = page
		return "", false, e.turn(name == "pagedown")
	case "enter":
		if !composing {
			return "\n", false, nil
		}
		r, err = s.Command(msimeengine.CommandCommitRaw)
		return r.Commit, false, err
	case "escape":
		if !composing {
			return "", false, nil
		}
		r, err = s.Command(msimeengine.CommandCancel)
		return r.Commit, false, err
	case "backspace":
		if !composing {
			return "", true, nil
		}
		r, err = s.Command(msimeengine.CommandBackspace)
		return r.Commit, false, err
	}
	c := typed(name)
	switch {
	case 'a' <= c && c <= 'z':
		r, err = s.KeyChar(c, 0)
	case 'A' <= c && c <= 'Z':
		r, err = s.KeyChar(c, msimeengine.KeyShiftOnly)
	case '0' <= c && c <= '9':
		// Digits go to the engine first, which modes such as Unicode use; one it leaves is a selection key on the page shown, with the revision the key returned.
		r, err = s.KeyChar(c, 0)
		if err != nil || r.Handled || r.HasCommit {
			break
		}
		if choosing && c != '0' && page+uint32(c-'1') < st.CandidateCount {
			r, err = s.Select(r.Revision, page+uint32(c-'1'))
		} else {
			// The rows have not changed, so the page shown stays.
			e.pageStart = page
		}
	case strings.IndexByte(st.SpellingSymbols, c) >= 0 || c == '\'' && st.Flags&msimeengine.StateTakesSeparator != 0:
		r, err = s.KeyChar(c, 0)
	case c == ' ':
		if !choosing {
			if composing {
				return "", false, nil
			}
			return " ", false, nil
		}
		r, err = s.Select(st.Revision, page)
	case (c == '-' || c == '=') && choosing:
		e.pageStart = page
		return "", false, e.turn(c == '=')
	default:
		// Punctuation ends the composition with the highlighted row, the first of the page shown, before key_punct, as msime's own host does (finish_with_punctuation in crates/input-runtime/src/runtime.rs): key_punct finishes with row 0 only for a key it has a Chinese mark for, and leaves the composition alone for one it has none for ('+', '/'), whose own character then follows the commit.
		finished := composing && st.Flags&msimeengine.StatePrediction == 0
		if finished {
			if r, err = s.Finish(st.Revision, page); err != nil {
				return "", false, err
			}
			commit = r.Commit
		}
		if r, err = s.KeyPunct(c); err != nil {
			return commit, false, err
		}
		commit += r.Commit
		if !r.Handled && (finished || !composing) {
			commit += string(c)
		}
		return commit, false, nil
	}
	if err != nil {
		return commit, false, err
	}
	commit += r.Commit
	if !r.Handled && (r.HasCommit || !composing) {
		commit += string(c)
	}
	return commit, false, nil
}

// turn moves the page shown. Single-letter quanpin holds rows back until the first page is left, so leaving it asks for them.
func (e *Engine) turn(next bool) error {
	if !next {
		e.pageStart -= min(e.pageStart, pageSize)
		return nil
	}
	if e.pageStart == 0 {
		if _, err := e.session.ExpandCandidates(); err != nil {
			return err
		}
	}
	st, err := e.session.State()
	if err != nil {
		return err
	}
	if e.pageStart+pageSize < st.CandidateCount {
		e.pageStart += pageSize
	}
	return nil
}

// typed is the ASCII character a key binding's name types with the US layout: "a", "shift+a" is 'A', "shift+1" is '!', "space" is ' '.
func typed(name string) byte {
	const plain, shifted = "`1234567890-=[]\\;',./", "~!@#$%^&*()_+{}|:\"<>?"
	if name == "space" {
		return ' '
	}
	key, shift := strings.CutPrefix(name, "shift+")
	c := key[0]
	if !shift {
		return c
	}
	if i := strings.IndexByte(plain, c); i >= 0 {
		return shifted[i]
	}
	return c - 'a' + 'A'
}

var (
	libraryMu sync.Mutex
	library   *msimeengine.Library
)

// openLibrary opens the C library once per process, as the binding requires.
func openLibrary(path string) (*msimeengine.Library, error) {
	libraryMu.Lock()
	defer libraryMu.Unlock()
	if library == nil {
		lib, err := msimeengine.Open(path)
		if err != nil {
			return nil, err
		}
		library = lib
	}
	if library.Path() != path {
		return nil, fmt.Errorf("this process already loaded the engine library %s", library.Path())
	}
	return library, nil
}
