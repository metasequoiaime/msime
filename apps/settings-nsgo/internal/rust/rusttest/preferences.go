package rusttest

import (
	"bytes"
	"encoding/json"
	"strings"
	"sync"

	"msime/settings-nsgo/internal/rust"
)

// ConflictError is the error save_preferences fails with when the revision moved (client-core's PreferencesError::Conflict).
const ConflictError = "preferences changed; reload before saving"

// Preferences is one preferences directory the core serves: load_preferences and settings.save_preferences (save_preferences on phones) with compare-and-swap on the revision, as client-core's PreferencesStore does, and preferences.changed for every new revision while the directory is watched, as events.watch reports it.
type Preferences struct {
	core *Core
	dir  string

	mu       sync.Mutex
	revision uint64
	doc      map[string]any
	reject   error
}

// ServePreferences serves dir starting at revision 1 with doc, saving through settings.save_preferences as the desktop library and bridge (msime-settings-host) do.
func (c *Core) ServePreferences(dir string, doc map[string]any) *Preferences {
	return c.servePreferences(dir, doc, "settings.save_preferences")
}

// ServePhonePreferences serves dir like ServePreferences, but as a phone's core does: msime-settings-host is desktop only, so there is no settings.save_preferences and saves go to the built-in save_preferences export, which takes the same {directory, expected_revision, snapshot}.
func (c *Core) ServePhonePreferences(dir string, doc map[string]any) *Preferences {
	return c.servePreferences(dir, doc, "save_preferences")
}

func (c *Core) servePreferences(dir string, doc map[string]any, save string) *Preferences {
	p := &Preferences{core: c, dir: dir, revision: 1, doc: doc}
	if p.doc == nil {
		p.doc = map[string]any{}
	}
	c.Handle(rust.Method{Name: "load_preferences", Shape: "buf", Args: []rust.Arg{{Name: "directory", Enc: rust.EncText}}, Ret: "envelope"},
		func(params json.RawMessage) (any, error) {
			var d string
			if err := json.Unmarshal(params, &d); err != nil {
				return nil, invalid("load_preferences", "directory must be a JSON string")
			}
			if d != dir {
				return nil, Failf("preferences directory not found", nil)
			}
			return p.Snapshot(), nil
		})
	saveMethod := rust.Method{Name: save, WritesPreferences: true}
	if save == "save_preferences" {
		saveMethod.Shape = "multi"
		saveMethod.Args = []rust.Arg{{Name: "directory", Enc: rust.EncText}, {Name: "expected_revision", Enc: rust.EncU64}, {Name: "snapshot", Enc: rust.EncJSON}}
		saveMethod.Ret = "envelope"
	}
	c.Handle(saveMethod, func(params json.RawMessage) (any, error) {
		var req struct {
			Directory        string `json:"directory"`
			ExpectedRevision uint64 `json:"expected_revision"`
			Snapshot         struct {
				FormatVersion int            `json:"format_version"`
				Revision      uint64         `json:"revision"`
				Preferences   map[string]any `json:"preferences"`
			} `json:"snapshot"`
		}
		d := json.NewDecoder(bytes.NewReader(params))
		d.UseNumber()
		if err := d.Decode(&req); err != nil || req.Directory != dir || req.Snapshot.Preferences == nil {
			return nil, invalid(save, "directory, expected_revision and snapshot")
		}
		p.mu.Lock()
		if p.reject != nil {
			err := p.reject
			p.reject = nil
			p.mu.Unlock()
			return nil, err
		}
		if req.ExpectedRevision != p.revision {
			p.mu.Unlock()
			return nil, Failf(ConflictError, nil)
		}
		p.revision++
		p.doc = req.Snapshot.Preferences
		p.mu.Unlock()
		p.changed()
		return p.Snapshot(), nil
	})
	return p
}

// Snapshot is the PreferencesSnapshot load_preferences returns now.
func (p *Preferences) Snapshot() map[string]any {
	p.mu.Lock()
	defer p.mu.Unlock()
	return map[string]any{"format_version": 1, "revision": p.revision, "preferences": p.doc}
}

// Revision is the current revision.
func (p *Preferences) Revision() uint64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.revision
}

// Get returns the member at a dot-separated path of the saved document.
func (p *Preferences) Get(path string) any {
	p.mu.Lock()
	defer p.mu.Unlock()
	var cur any = p.doc
	for _, k := range strings.Split(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = m[k]
	}
	return cur
}

// Write changes path as another process would (the IME, Tauri, another settings window): a new revision, and preferences.changed while watched.
func (p *Preferences) Write(path string, value any) {
	p.mu.Lock()
	keys := strings.Split(path, ".")
	// A copy: Snapshot and Get hand out the document itself, which a caller may still be encoding or reading.
	p.doc = cloneDoc(p.doc)
	m := p.doc
	for _, k := range keys[:len(keys)-1] {
		next, ok := m[k].(map[string]any)
		if !ok {
			next = map[string]any{}
			m[k] = next
		}
		m = next
	}
	m[keys[len(keys)-1]] = value
	p.revision++
	p.mu.Unlock()
	p.changed()
}

// RejectNextSave makes the next save fail with err, as a validation error would.
func (p *Preferences) RejectNextSave(err error) {
	p.mu.Lock()
	p.reject = err
	p.mu.Unlock()
}

// changed emits preferences.changed when the directory is watched.
func (p *Preferences) changed() {
	watched := false
	for _, d := range p.core.Watched() {
		if d == p.dir {
			watched = true
		}
	}
	if watched {
		p.core.Emit(rust.EventPreferencesChanged, map[string]any{"directory": p.dir, "revision": p.Revision()})
	}
}

// cloneDoc copies the objects of a document; arrays and scalars are never changed in place, so they are shared.
func cloneDoc(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		if obj, ok := v.(map[string]any); ok {
			v = cloneDoc(obj)
		}
		out[k] = v
	}
	return out
}
