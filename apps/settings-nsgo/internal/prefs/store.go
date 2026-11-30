// Package prefs mirrors the shared preferences document (preferences.json, owned by client-core's PreferencesStore) for the settings pages: it loads it with load_preferences, overlays the user's unsaved edits, saves with settings.save_preferences (save_preferences on phones) under compare-and-swap on the revision, and follows changes others make through events.watch and preferences.changed.
//
// Everything here runs on the graph goroutine except the Rust calls, which run on goroutines of their own and post their results back.
package prefs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/rust"
)

// Snapshot is a PreferencesSnapshot: {format_version, revision, preferences}. Preferences keep every member as decoded with json.Number, so values the app never touches go back exactly as they came.
type Snapshot struct {
	FormatVersion int            `json:"format_version"`
	Revision      uint64         `json:"revision"`
	Preferences   map[string]any `json:"preferences"`
}

// State is where the store stands with the file.
type State uint8

const (
	// Loading: the first load has not finished.
	Loading State = iota
	// Ready: the document is loaded; edits may be saving.
	Ready
	// Conflict: a save found the file changed by someone else. The edits are kept over the reloaded file until the user re-applies or discards them.
	Conflict
	// Failed: the document could not be loaded; Err says why.
	Failed
)

// conflictErrors are the error strings a compare-and-swap save fails with when the revision moved: PreferencesError::Conflict's message from save_preferences, and the code import_settings uses.
var conflictErrors = []string{"preferences changed; reload before saving", "settings_conflict"}

// saveMethod is the method a save goes to. Desktop saves through settings.save_preferences, which msime-settings-host adds so platform post hooks (the Linux runtime options sync) run on the settings app's saves. msime-settings-host is desktop only, so a phone's core has no settings.* methods and saves through the save_preferences export itself, which takes the same {directory, expected_revision, snapshot} and fails the same way.
func saveMethod(c *rust.Client) string {
	if c.Has("settings.save_preferences") {
		return "settings.save_preferences"
	}
	return "save_preferences"
}

// IsConflict reports whether err is a save that lost the compare-and-swap.
func IsConflict(err error) bool {
	var e *rust.Error
	if !errors.As(err, &e) {
		return false
	}
	for _, c := range conflictErrors {
		if e.Code == c {
			return true
		}
	}
	return false
}

// edit is one change the user made: path is dot-separated members of the preferences object.
type edit struct {
	path  string
	value any
}

// Store is the preferences of one directory. Create it with Open on the graph goroutine.
type Store struct {
	cx     *core.Scope
	c      *rust.Client
	dir    string
	saveTo string // saveMethod(c)

	// version is bumped by every change to what Get returns; readers track it.
	version *core.Signal[uint64]
	state   *core.Signal[State]
	err     *core.Signal[string]
	saveErr *core.Signal[string]

	base   Snapshot
	edits  []edit // unsaved, oldest first
	saving int    // how many of edits' first entries the save in flight carries; -1 when none is in flight
	again  bool   // edits came while a save was in flight
	loads  uint64 // generation of the latest load, so an older one's answer is dropped

	onSaved func(revision uint64) // OnSaved's, nil when none
}

// watchTimeout bounds events.watch. The call is not tied to the store's scope: a watch the core started must be known so it can be ended, even when the scope went while the call was on its way.
const watchTimeout = 30 * time.Second

// Open starts loading the preferences in dir, watching it for outside changes. Call it on the graph goroutine; the store lives as long as cx.
func Open(cx *core.Scope, c *rust.Client, dir string) *Store {
	s := &Store{
		cx:      cx,
		c:       c,
		dir:     dir,
		saveTo:  saveMethod(c),
		version: core.NewSignal[uint64](cx, 0),
		state:   core.NewSignal(cx, Loading),
		err:     core.NewSignal(cx, ""),
		saveErr: core.NewSignal(cx, ""),
		saving:  -1,
	}
	stopChanged := c.On(rust.EventPreferencesChanged, s.changed)
	stopDropped := c.On(rust.EventDropped, func(rust.Event) { s.refresh() })
	stopWatch := s.watch()
	// Under cx, not the owner running now (core.Scope.Cleanup follows it): the store's subscriptions end with cx.
	cx.Run(func() {
		cx.Cleanup(func() {
			stopChanged()
			stopDropped()
			stopWatch()
		})
	})
	s.load()
	return s
}

// watch has the core follow the directory with events.watch and returns what ends the watch, for the store's cleanup. The id arrives on a goroutine and the cleanup runs on the graph, so whichever comes second ends the watch: the core keeps it as long as it lives, which outlasts the page everywhere and the settings window on phones. A watch the client is closed before ending is ended by the client's Close.
func (s *Store) watch() (stop func()) {
	var mu sync.Mutex
	var id uint64
	stopped := false
	unwatch := func(id uint64) {
		ctx, cancel := context.WithTimeout(context.Background(), watchTimeout)
		defer cancel()
		if err := s.c.Unwatch(ctx, id); err != nil && !errors.Is(err, rust.ErrClosed) {
			log.Printf("prefs: end the watch of %s: %v", s.dir, err)
		}
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), watchTimeout)
		w, err := s.c.Watch(ctx, s.dir, "")
		cancel()
		if err != nil {
			if !errors.Is(err, rust.ErrClosed) {
				log.Printf("prefs: watch %s: %v", s.dir, err)
			}
			return
		}
		mu.Lock()
		if !stopped {
			id = w
			mu.Unlock()
			return
		}
		mu.Unlock()
		unwatch(w)
	}()
	return func() {
		mu.Lock()
		stopped = true
		w := id
		mu.Unlock()
		if w != 0 {
			go unwatch(w)
		}
	}
}

// Directory is the preferences directory.
func (s *Store) Directory() string { return s.dir }

// OnSaved has fn hear each save of the user's edits that the file took, with the revision it is at afterwards, on the graph goroutine; nil stops it. It hears only this store's own saves, never a change another process made, so a phone host can mark the settings changed for its cloud sync as its own settings pages do after a write (iOS CloudSyncState.markDirty(.settings)) without marking what the sync wrote itself. Call it on the graph goroutine.
func (s *Store) OnSaved(fn func(revision uint64)) { s.onSaved = fn }

// State is the store's state, tracked.
func (s *Store) State() State { return s.state.Get() }

// Err is why the document could not be loaded, tracked; "" while it could.
func (s *Store) Err() string { return s.err.Get() }

// SaveErr is why the last save failed for a reason other than a conflict, tracked; "" after a save succeeds.
func (s *Store) SaveErr() string { return s.saveErr.Get() }

// Revision is the revision of the file the store last read or wrote, tracked.
func (s *Store) Revision() uint64 {
	s.version.Get()
	return s.base.Revision
}

// Dirty reports whether edits are waiting to be saved or in flight, tracked.
func (s *Store) Dirty() bool {
	s.version.Get()
	return len(s.edits) > 0
}

// Get returns the value at path, the user's edits over the file, tracked; nil when absent. Edits apply in order at any depth, as a save applies them: an edit of a member shows in the object that holds it, and an edit of an object shows in its members.
func (s *Store) Get(path string) any {
	s.version.Get()
	v := lookup(s.base.Preferences, path)
	// copied is whether v is an object of Get's own, which a member edit may change in place.
	copied := false
	for _, e := range s.edits {
		switch {
		case e.path == path:
			v, copied = e.value, false
		case strings.HasPrefix(path, e.path+"."):
			obj, _ := e.value.(map[string]any)
			v, copied = lookup(obj, path[len(e.path)+1:]), false
		case strings.HasPrefix(e.path, path+"."):
			obj, ok := v.(map[string]any)
			switch {
			case !ok:
				obj = map[string]any{}
			case !copied:
				obj = clone(obj)
			}
			value := e.value
			if m, ok := value.(map[string]any); ok {
				value = clone(m)
			}
			assign(obj, e.path[len(path)+1:], value)
			v, copied = obj, true
		}
	}
	return v
}

// Set records the user's change of path to value and saves it. Saves never overlap: an edit made while one is in flight goes in the next.
func (s *Store) Set(path string, value any) {
	s.edits = append(s.edits, edit{path, normalize(value)})
	s.bump()
	if s.state.GetUntracked() == Ready && s.saving < 0 {
		s.save()
	} else if s.saving >= 0 {
		s.again = true
	}
}

// SetMany records several changes as one patch and saves them together, as one change of the React settings draft did: members that only make sense together (a scheme and the Chinese scheme it remembers, a touch keyboard and its layout) never reach the file one without the other. Paths are applied in sorted order.
func (s *Store) SetMany(values map[string]any) {
	if len(values) == 0 {
		return
	}
	paths := make([]string, 0, len(values))
	for p := range values {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		s.edits = append(s.edits, edit{p, normalize(values[p])})
	}
	s.bump()
	if s.state.GetUntracked() == Ready && s.saving < 0 {
		s.save()
	} else if s.saving >= 0 {
		s.again = true
	}
}

// Reapply saves the kept edits over the file a conflict reloaded.
func (s *Store) Reapply() {
	if s.state.GetUntracked() != Conflict {
		return
	}
	s.state.Set(Ready)
	if len(s.edits) > 0 && s.saving < 0 {
		s.save()
	}
}

// Discard drops the kept edits after a conflict and shows the file as it is.
func (s *Store) Discard() {
	s.edits = nil
	s.again = false
	if s.state.GetUntracked() == Conflict {
		s.state.Set(Ready)
	}
	s.bump()
}

// Reload reads the file again, as after an outside change. Unsaved edits stay on top.
func (s *Store) Reload() { s.load() }

func (s *Store) bump() { s.version.Set(s.version.GetUntracked() + 1) }

// load reads the file on a goroutine and makes it the base. While a save is in flight its answer decides the base instead.
func (s *Store) load() {
	s.loads++
	gen := s.loads
	rust.Do(s.cx, func(ctx context.Context) error {
		snap, err := s.read(ctx)
		s.cx.Post(func() {
			if gen != s.loads {
				return
			}
			if err != nil {
				if s.state.GetUntracked() == Loading {
					s.err.Set(err.Error())
					s.state.Set(Failed)
				}
				return
			}
			if s.saving >= 0 {
				return
			}
			s.base = snap
			s.err.Set("")
			if st := s.state.GetUntracked(); st == Loading || st == Failed {
				s.state.Set(Ready)
				if len(s.edits) > 0 {
					s.save()
				}
			}
			s.bump()
		})
		return nil
	}, nil)
}

func (s *Store) read(ctx context.Context) (Snapshot, error) {
	var raw json.RawMessage
	if err := s.c.Call(ctx, "load_preferences", s.dir, &raw); err != nil {
		return Snapshot{}, err
	}
	return decodeSnapshot(raw)
}

func decodeSnapshot(raw []byte) (Snapshot, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var snap Snapshot
	if err := d.Decode(&snap); err != nil {
		return Snapshot{}, fmt.Errorf("prefs: malformed snapshot: %w", err)
	}
	if snap.Preferences == nil {
		snap.Preferences = map[string]any{}
	}
	return snap, nil
}

// save sends the base with every edit so far applied, expecting the base's revision.
func (s *Store) save() {
	s.saving = len(s.edits)
	s.again = false
	doc := Snapshot{FormatVersion: s.base.FormatVersion, Revision: s.base.Revision, Preferences: clone(s.base.Preferences)}
	if doc.FormatVersion == 0 {
		doc.FormatVersion = 1
	}
	for _, e := range s.edits {
		assign(doc.Preferences, e.path, e.value)
	}
	params := map[string]any{"directory": s.dir, "expected_revision": doc.Revision, "snapshot": doc}
	rust.Do(s.cx, func(ctx context.Context) error {
		var raw json.RawMessage
		err := s.c.Call(ctx, s.saveTo, params, &raw)
		var saved Snapshot
		if err == nil {
			saved, err = decodeSnapshot(raw)
		}
		s.cx.Post(func() { s.saved(saved, err) })
		return nil
	}, nil)
}

// saved takes a save's answer on the graph goroutine.
func (s *Store) saved(snap Snapshot, err error) {
	carried := s.saving
	s.saving = -1
	switch {
	case err == nil:
		// A read still in flight was made before this answer and may hold the file as it was before the save; it must not replace the saved document. An outside write after the save reports itself with preferences.changed, which reads again.
		s.loads++
		s.base = snap
		s.edits = s.edits[carried:]
		s.saveErr.Set("")
		s.bump()
		if s.onSaved != nil {
			s.onSaved(snap.Revision)
		}
		if len(s.edits) > 0 {
			s.save()
		}
	case IsConflict(err):
		s.state.Set(Conflict)
		s.load()
	default:
		// The file refused these values (a validation error) or could not be written: drop them and show the file as it is.
		s.edits = s.edits[carried:]
		s.saveErr.Set(rustMessage(err))
		s.bump()
		s.load()
	}
}

// changed reacts to preferences.changed: an outside write to this directory is shown at once when the user has no edits; with edits, the next save reports the conflict.
func (s *Store) changed(ev rust.Event) {
	var d struct {
		Directory string `json:"directory"`
		Revision  uint64 `json:"revision"`
	}
	if json.Unmarshal(ev.Data, &d) != nil || d.Directory != s.dir || d.Revision == s.base.Revision {
		return
	}
	s.refresh()
}

// refresh reloads when nothing of the user's would be lost.
func (s *Store) refresh() {
	if len(s.edits) == 0 && s.saving < 0 {
		s.load()
	}
}

// rustMessage is what the user sees for err.
func rustMessage(err error) string {
	var e *rust.Error
	if errors.As(err, &e) {
		if d := e.String("detail"); d != "" {
			return e.Code + ": " + d
		}
		return e.Code
	}
	return err.Error()
}

// lookup returns the member at a dot-separated path.
func lookup(m map[string]any, path string) any {
	var cur any = m
	for _, key := range strings.Split(path, ".") {
		obj, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = obj[key]
	}
	return cur
}

// assign sets the member at a dot-separated path, making objects on the way.
func assign(m map[string]any, path string, value any) {
	keys := strings.Split(path, ".")
	for _, key := range keys[:len(keys)-1] {
		next, ok := m[key].(map[string]any)
		if !ok {
			next = map[string]any{}
			m[key] = next
		}
		m = next
	}
	m[keys[len(keys)-1]] = value
}

// clone copies the objects of a decoded document; arrays and scalars are never changed in place, so they are shared.
func clone(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		if obj, ok := v.(map[string]any); ok {
			v = clone(obj)
		}
		out[k] = v
	}
	return out
}

// normalize turns Go numbers into json.Number, as decoded values are, so Get compares and formats both the same way.
func normalize(v any) any {
	switch n := v.(type) {
	case int:
		return json.Number(fmt.Sprint(n))
	case int64:
		return json.Number(fmt.Sprint(n))
	case uint64:
		return json.Number(fmt.Sprint(n))
	case float64:
		b, _ := json.Marshal(n)
		return json.Number(b)
	}
	return v
}

var storeKey = core.NewKey[*Store]("msime.prefs.store", nil)

// Provide makes s the preferences of cx's subtree.
func Provide(cx *core.Scope, s *Store) { storeKey.Provide(cx, s) }

// Use returns the preferences the nearest owner provides, nil outside the app shell.
func Use(cx *core.Scope) *Store { return storeKey.Use(cx) }
