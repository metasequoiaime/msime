package tools

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/tools/locales"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
)

// Entry is one saved clipboard text.
type Entry struct {
	Text        string `json:"text"`
	TimestampMs int64  `json:"timestampMs"`
	Pinned      bool   `json:"pinned"`
}

// historyAnswer is what every history operation answers: the history as it now stands.
type historyAnswer struct {
	Entries []Entry `json:"entries"`
}

// historyClient reaches the saved clipboard history: desktop_clipboard_history in the preferences directory on desktop, mobile_clipboard_history in the phone's history root (whose MSIME directory holds the file) with the shared preferences beside it on phones.
type historyClient struct {
	client      *rust.Client
	mobile      bool
	directory   string
	preferences string
	platform    string
}

// newHistoryClient is the history of this host, with ok false where it has none: a phone that did not name its history root (the clipboard_directory host parameter) or a core without the method.
func newHistoryClient(client *rust.Client, env hostenv.Env, paths hostenv.Paths) (historyClient, bool) {
	h := historyClient{client: client, mobile: env.Mobile, preferences: paths.PreferencesDirectory, platform: env.Platform}
	if env.Mobile {
		h.directory = env.ClipboardDirectory
		return h, h.directory != "" && filepath.IsAbs(h.directory) && client.Has(MethodMobileHistory)
	}
	h.directory = paths.PreferencesDirectory
	return h, h.directory != "" && client.Has(MethodDesktopHistory)
}

// watched is the directory whose clipboard_history.json events.watch follows.
func (h historyClient) watched() string {
	if h.mobile {
		return filepath.Join(h.directory, "MSIME")
	}
	return h.directory
}

func (h historyClient) do(ctx context.Context, action map[string]any) ([]Entry, error) {
	var answer historyAnswer
	var err error
	if h.mobile {
		err = h.client.Call(ctx, MethodMobileHistory, map[string]any{"directory": h.directory, "preferences_directory": h.preferences, "action": action}, &answer)
	} else {
		err = h.client.Call(ctx, MethodDesktopHistory, map[string]any{"directory": h.directory, "action": action}, &answer)
	}
	return answer.Entries, err
}

func (h historyClient) list(ctx context.Context) ([]Entry, error) {
	if h.mobile {
		return h.do(ctx, map[string]any{"operation": "load"})
	}
	return h.do(ctx, map[string]any{"operation": "list"})
}

func (h historyClient) clear(ctx context.Context) error {
	_, err := h.do(ctx, map[string]any{"operation": "clear"})
	return err
}

// clearIfDisabled empties a phone's saved history only while the shared switch is still off, which mobile_clipboard_history checks under the preferences lock (ClipboardHistoryStore.clearQuietly), so a late call cannot delete what was recorded after the switch went on again.
func (h historyClient) clearIfDisabled(ctx context.Context) error {
	_, err := h.do(ctx, map[string]any{"operation": "clear_if_disabled"})
	return err
}

func (h historyClient) remove(ctx context.Context, text string) error {
	_, err := h.do(ctx, map[string]any{"operation": "remove", "text": text})
	return err
}

func (h historyClient) setPinned(ctx context.Context, text string, pinned bool) error {
	_, err := h.do(ctx, map[string]any{"operation": "set_pinned", "text": text, "pinned": pinned})
	return err
}

// syncs reports whether turning the history on records what the clipboard holds now: only Windows reads its clipboard in the core, with the privacy markers its capture honours; elsewhere the desktop monitor captures, and a read here would skip macOS's concealed-pasteboard checks.
func (h historyClient) syncs() bool { return !h.mobile && h.platform == hostenv.PlatformWindows }

func (h historyClient) sync(ctx context.Context) ([]Entry, error) {
	return h.do(ctx, map[string]any{"operation": "sync"})
}

// capture records text the user copied back, under the shared locks, so it comes first again.
func (h historyClient) capture(ctx context.Context, text string) error {
	if h.mobile {
		_, err := h.do(ctx, map[string]any{"operation": "capture", "text": text})
		return err
	}
	return h.client.Call(ctx, MethodCapture, map[string]any{"directory": h.directory, "text": text}, nil)
}

// history is the saved history while the page shows (use-clipboard-history.ts): read when the saved switch is on (always on iOS), again after every write and whenever the file changes, cleared from view when the switch goes off, and two-step clearing.
type history struct {
	cx    *core.Scope
	c     historyClient
	store *prefs.Store
	ios   bool
	fail  func(string)

	entries *core.Signal[[]Entry]
	armed   *core.Signal[bool]
	busy    *core.Signal[bool]
	offset  *core.Signal[int]
	// persisted is the switch as the file has it: the edit once its save landed.
	persisted *core.Signal[bool]
	// changes counts clipboard_history.changed for this history.
	changes *core.Signal[uint64]
	// reads numbers the reads and writes, so an answer older than the latest is dropped.
	reads uint64
}

func newHistory(cx *core.Scope, c historyClient, store *prefs.Store, ios bool, fail func(string)) *history {
	h := &history{cx: cx, c: c, store: store, ios: ios, fail: fail,
		entries: core.NewSignalFunc[[]Entry](cx, nil, slices.Equal), armed: core.NewSignal(cx, false), busy: core.NewSignal(cx, false), offset: core.NewSignal(cx, 0),
		persisted: core.NewSignal(cx, false), changes: core.NewSignal[uint64](cx, 0)}
	saved := core.NewMemo(cx, func() bool {
		if store.State() != prefs.Ready || store.Dirty() {
			return core.Untracked(cx, h.persisted.Get)
		}
		return prefs.Bool(store, KeyHistory, false)()
	})
	first := true
	cx.Effect(func() {
		next := saved.Get()
		core.Untracked(cx, func() bool {
			before := h.persisted.Get()
			h.persisted.Set(next)
			// Only the saved switch going from off to on records the current clipboard; opening the page does not.
			if !first && !before && next && !h.ios && h.c.syncs() && h.enabled() {
				h.runSync()
			}
			// The file now says off. A desktop's save already emptied the saved history with it (msime_client_save_preferences); a phone's save does not reach the history root, so the page asks for it as Android's history page does.
			if !first && before && !next && h.c.mobile && !h.ios {
				h.clearDisabled()
			}
			first = false
			return true
		})
	})
	// The view starts over whenever the switch or the saved switch changes.
	cx.Effect(func() {
		h.enabled()
		h.persisted.Get()
		core.Untracked(cx, func() bool {
			h.entries.Set(nil)
			h.armed.Set(false)
			h.offset.Set(0)
			return true
		})
	})
	return h
}

// follow reads the history while cx lives: when the saved switch is on (always on iOS), after every outside write to the preferences and whenever the history file changes. Desktops follow for the page's life; phones only behind the authentication gate, so nothing is read before the owner proved who they are and nothing after the gate locks again.
func (h *history) follow(cx *core.Scope) {
	cx.Effect(func() {
		on := h.ios || h.persisted.Get()
		h.store.Revision()
		h.changes.Get()
		if on {
			core.Untracked(cx, func() bool { h.read(); return true })
		}
	})
	h.watch(cx)
}

// enabled is the effective switch: always on iOS, where the keyboard's Full Access decides, else the preference with the user's edit, tracked.
func (h *history) enabled() bool {
	return h.ios || prefs.Bool(h.store, KeyHistory, false)()
}

// shown reports whether the list shows, tracked.
func (h *history) shown() bool { return h.enabled() }

func (h *history) read() {
	h.reads++
	gen := h.reads
	var entries []Entry
	rust.Do(h.cx, func(ctx context.Context) (err error) {
		entries, err = h.c.list(ctx)
		return err
	}, func(err error) {
		// A failed read leaves the list as it was; the next change reads again.
		if err == nil && gen == h.reads {
			h.entries.Set(entries)
			h.armed.Set(false)
		}
	})
}

func (h *history) runSync() {
	h.busy.Set(true)
	h.reads++
	gen := h.reads
	var entries []Entry
	rust.Do(h.cx, func(ctx context.Context) (err error) {
		entries, err = h.c.sync(ctx)
		return err
	}, func(err error) {
		h.busy.Set(false)
		if err != nil {
			h.fail(locales.SyncFailed(h.cx))
			return
		}
		if gen == h.reads {
			h.entries.Set(entries)
			h.armed.Set(false)
		}
	})
}

// mutate runs a write and reads the history back, saying failure when the write fails.
func (h *history) mutate(write func(ctx context.Context) error, failure string) {
	if h.busy.GetUntracked() {
		return
	}
	h.busy.Set(true)
	h.reads++
	gen := h.reads
	var entries []Entry
	var readErr error
	rust.Do(h.cx, func(ctx context.Context) error {
		if err := write(ctx); err != nil {
			return err
		}
		entries, readErr = h.c.list(ctx)
		return nil
	}, func(err error) {
		h.busy.Set(false)
		if err != nil {
			h.fail(failure)
			return
		}
		h.armed.Set(false)
		if readErr == nil && gen == h.reads {
			h.entries.Set(entries)
		}
	})
}

// toggle saves the switch; turning it off empties the view at once (use-clipboard-history.ts). The saved history goes only once the file says off: a save that conflicts and is discarded, or a switch turned on again before its save landed, keeps it.
func (h *history) toggle(enabled bool) {
	h.store.Set(KeyHistory, enabled)
	if enabled || h.entries == nil {
		return
	}
	h.entries.Set(nil)
	h.armed.Set(false)
}

// clearDisabled has a phone's core empty the saved history while its switch is off. A failure is not shown, as on Android: the keyboard clears it again the next time it reads the switch off.
func (h *history) clearDisabled() {
	rust.Do(h.cx, func(ctx context.Context) error { return h.c.clearIfDisabled(ctx) }, nil)
}

// clear arms on the first press and clears on the second.
func (h *history) clear() {
	if h.busy.GetUntracked() || !core.Untracked(h.cx, h.enabled) {
		return
	}
	if !h.armed.GetUntracked() {
		h.armed.Set(true)
		return
	}
	h.mutate(h.c.clear, locales.ClearFailed(h.cx))
}

func (h *history) remove(text string) {
	h.mutate(func(ctx context.Context) error { return h.c.remove(ctx, text) }, locales.RemoveFailed(h.cx))
}

func (h *history) setPinned(text string, pinned bool) {
	h.mutate(func(ctx context.Context) error { return h.c.setPinned(ctx, text, pinned) }, locales.PinFailed(h.cx))
}

// copy puts text back on the system clipboard and, while the history records, moves it to the front.
func (h *history) copy(text string) {
	if !CopyableText(text) {
		h.fail(locales.CopyFailed(h.cx))
		return
	}
	h.cx.SetClipboard(text)
	if !core.Untracked(h.cx, h.enabled) {
		return
	}
	h.reads++
	gen := h.reads
	var entries []Entry
	rust.Do(h.cx, func(ctx context.Context) error {
		if err := h.c.capture(ctx, text); err != nil {
			return err
		}
		entries, _ = h.c.list(ctx)
		return nil
	}, func(err error) {
		if err != nil {
			h.fail(locales.CopyFailed(h.cx))
			return
		}
		if entries != nil && gen == h.reads {
			h.entries.Set(entries)
		}
	})
}

// watchTimeout bounds events.watch, which must be known to be ended even when the page went while it was on its way.
const watchTimeout = 30 * time.Second

// watch has the core report clipboard_history.changed for this history and ends the watch with cx; the id arrives on a goroutine and the cleanup runs on the graph, so whichever comes second ends it.
func (h *history) watch(cx *core.Scope) {
	client := h.c.client
	dir := h.c.watched()
	stop := client.On(rust.EventClipboardHistoryChanged, func(ev rust.Event) {
		var d struct {
			Directory string `json:"directory"`
		}
		if json.Unmarshal(ev.Data, &d) == nil && d.Directory == dir {
			h.changes.Set(h.changes.GetUntracked() + 1)
		}
	})
	stopDropped := client.On(rust.EventDropped, func(rust.Event) { h.changes.Set(h.changes.GetUntracked() + 1) })
	var mu sync.Mutex
	var id uint64
	ended := false
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), watchTimeout)
		defer cancel()
		got, err := client.Watch(ctx, h.c.preferences, dir)
		if err != nil {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if ended {
			_ = client.Unwatch(context.Background(), got)
			return
		}
		id = got
	}()
	cx.Cleanup(func() {
		stop()
		stopDropped()
		mu.Lock()
		defer mu.Unlock()
		ended = true
		if id != 0 {
			watched := id
			go func() { _ = client.Unwatch(context.Background(), watched) }()
		}
	})
}
