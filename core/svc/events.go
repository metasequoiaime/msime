package svc

import (
	"os"
	"path/filepath"
	"sync"
	"time"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/prefs"
	"msime/core/wire"
)

const (
	eventsWatchInterval  = time.Second
	eventsWatchPathLimit = 16 * 1024
)

type eventsWatchRequest struct {
	_                    sjson.DenyUnknownFields
	PreferencesDirectory string  `json:"preferences_directory"`
	ClipboardDirectory   *string `json:"clipboard_directory"`
}

type eventsUnwatchRequest struct {
	_     sjson.DenyUnknownFields
	Watch *uint64 `json:"watch"`
}

type eventsFileStamp struct {
	present  bool
	modified time.Time
	size     int64
}

type eventsWatch struct {
	preferencesDirectory string
	preferencesStamp     eventsFileStamp
	revision             *uint64
	clipboardDirectory   string
	clipboardStamp       eventsFileStamp
}

type eventsWatchManager struct {
	mu      sync.Mutex
	core    *wire.Core
	nextID  uint64
	watches map[uint64]eventsWatch
	running bool
	stop    chan struct{}
	done    chan struct{}
}

func init() { addArea("events", eventsRegister) }

func eventsRegister(c *wire.Core, _ *Deps) {
	manager := &eventsWatchManager{core: c, nextID: 1, watches: map[uint64]eventsWatch{}}
	c.OnClose(manager.close)
	Handle(c, Spec{
		Name:  "events.watch",
		Shape: wire.ShapeMulti,
		Args: []wire.Arg{
			{Name: "preferences_directory", Enc: wire.EncText},
			{Name: "clipboard_directory", Enc: wire.EncOptText},
		},
	}, func(r *Request) []byte { return manager.watch(r) })
	Handle(c, Spec{
		Name:  "events.unwatch",
		Shape: wire.ShapeMulti,
		Args:  []wire.Arg{{Name: "watch", Enc: wire.EncU64}},
	}, func(r *Request) []byte { return manager.unwatch(r) })
}

func (m *eventsWatchManager) watch(r *Request) []byte {
	var request eventsWatchRequest
	if sjson.Unmarshal(r.Params, &request) != nil || !eventsWatchPathValid(request.PreferencesDirectory) {
		return InvalidParams(r.Method, "preferences_directory must be absolute")
	}
	clipboard := ""
	if request.ClipboardDirectory != nil {
		if !eventsWatchPathValid(*request.ClipboardDirectory) {
			return InvalidParams(r.Method, "clipboard_directory must be absolute")
		}
		clipboard = *request.ClipboardDirectory
	}
	value := eventsWatchNew(request.PreferencesDirectory, clipboard)
	m.mu.Lock()
	id := m.nextID
	m.nextID++
	m.watches[id] = value
	if !m.running {
		m.running = true
		m.stop = make(chan struct{})
		m.done = make(chan struct{})
		go m.run(m.stop, m.done)
	}
	m.mu.Unlock()
	return OK(map[string]uint64{"watch": id})
}

func (m *eventsWatchManager) unwatch(r *Request) []byte {
	var request eventsUnwatchRequest
	if sjson.Unmarshal(r.Params, &request) != nil || request.Watch == nil || *request.Watch > wire.MaxU53 {
		return InvalidParams(r.Method, "watch must be an unsigned integer")
	}
	m.mu.Lock()
	delete(m.watches, *request.Watch)
	m.mu.Unlock()
	return OK(nil)
}

func (m *eventsWatchManager) close() {
	m.mu.Lock()
	if !m.running {
		m.mu.Unlock()
		return
	}
	stop, done := m.stop, m.done
	m.running = false
	m.watches = map[uint64]eventsWatch{}
	close(stop)
	m.mu.Unlock()
	<-done
}

func (m *eventsWatchManager) run(stop <-chan struct{}, done chan<- struct{}) {
	defer close(done)
	ticker := time.NewTicker(eventsWatchInterval)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
		}
		m.mu.Lock()
		if len(m.watches) == 0 {
			m.running = false
			m.mu.Unlock()
			return
		}
		round := make(map[uint64]eventsWatch, len(m.watches))
		for id, watch := range m.watches {
			round[id] = watch
		}
		m.mu.Unlock()
		for id, watch := range round {
			round[id] = m.check(watch)
		}
		m.mu.Lock()
		for id, watch := range round {
			if _, ok := m.watches[id]; ok {
				m.watches[id] = watch
			}
		}
		m.mu.Unlock()
	}
}

func (m *eventsWatchManager) check(watch eventsWatch) eventsWatch {
	path := filepath.Join(watch.preferencesDirectory, "preferences.json")
	stamp := eventsFileStampOf(path)
	if !stamp.equal(watch.preferencesStamp) {
		watch.preferencesStamp = stamp
		if stamp.present {
			if snapshot, err := prefs.NewPreferencesStore(watch.preferencesDirectory).Load(); err == nil {
				if watch.revision == nil || *watch.revision != snapshot.Revision {
					revision := snapshot.Revision
					watch.revision = &revision
					m.core.Emit("preferences.changed", map[string]any{
						"directory": watch.preferencesDirectory,
						"revision":  snapshot.Revision,
					})
				}
			}
		}
	}
	if watch.clipboardDirectory != "" {
		path = filepath.Join(watch.clipboardDirectory, "clipboard_history.json")
		stamp = eventsFileStampOf(path)
		if !stamp.equal(watch.clipboardStamp) {
			watch.clipboardStamp = stamp
			m.core.Emit("clipboard_history.changed", map[string]string{"directory": watch.clipboardDirectory})
		}
	}
	return watch
}

func eventsWatchNew(preferencesDirectory, clipboardDirectory string) eventsWatch {
	preferencesStamp := eventsFileStampOf(filepath.Join(preferencesDirectory, "preferences.json"))
	var revision *uint64
	if preferencesStamp.present {
		if snapshot, err := prefs.NewPreferencesStore(preferencesDirectory).Load(); err == nil {
			revision = new(uint64)
			*revision = snapshot.Revision
		}
	}
	watch := eventsWatch{
		preferencesDirectory: preferencesDirectory,
		preferencesStamp:     preferencesStamp,
		revision:             revision,
		clipboardDirectory:   clipboardDirectory,
	}
	if clipboardDirectory != "" {
		watch.clipboardStamp = eventsFileStampOf(filepath.Join(clipboardDirectory, "clipboard_history.json"))
	}
	return watch
}

func eventsFileStampOf(path string) eventsFileStamp {
	info, err := os.Stat(path)
	if err != nil {
		return eventsFileStamp{}
	}
	return eventsFileStamp{present: true, modified: info.ModTime(), size: info.Size()}
}

func (stamp eventsFileStamp) equal(other eventsFileStamp) bool {
	return stamp.present == other.present && stamp.size == other.size && stamp.modified.Equal(other.modified)
}

func eventsWatchPathValid(path string) bool {
	return len(path) <= eventsWatchPathLimit && path != "" && pathtrust.IsAbs(path)
}
