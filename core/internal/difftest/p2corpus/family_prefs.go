package main

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// The preferences family: the preference exports of host-api and the settings.* methods over the same store, on every desktop platform, from the six released preference documents, a missing, empty, truncated and non-JSON preferences.json, documents with unknown keys and unknown array elements, a read-only state directory and clipboard histories (the Rust format, the C++ plain array, at the entry and byte limits) with preferences that turn the history on and off.
func init() {
	register(family{
		name:     "prefs",
		goos:     []string{"darwin", "linux", "windows"},
		methods:  func(string) []string { return prefsMethods },
		sessions: prefsSessions,
	})
}

var prefsMethods = []string{
	"load_preferences", "try_load_preferences", "save_preferences", "default_preferences", "restore_default_preferences", "recover_preferences", "repair_preferences", "export_settings", "import_settings",
	"settings.restored_draft", "settings.save_preferences", "settings.oobe_status",
}

// prefsReleased are the released preference documents of crates/client-core/tests/fixtures/released-preferences.
var prefsReleased = []string{"android-v0.6.0", "harmony-v0.3.0-beta", "ios-v0.52.0", "linux-v0.14.0", "macos-v0.55.0", "windows7-v0.3.0"}

const prefsReleasedDir = "crates/client-core/tests/fixtures/released-preferences/"

// prefsDocument reads a released document.
func prefsDocument(name string) ([]byte, error) {
	return repoFile(prefsReleasedDir + name + ".json")
}

// prefsSeed writes preferences.json of the state directory.
func prefsSeed(data func() ([]byte, error)) func(sb *sandbox) error {
	return func(sb *sandbox) error {
		b, err := data()
		if err != nil {
			return err
		}
		return sb.write("state/preferences.json", b, 0o600)
	}
}

// prefsEdit returns a released document with edit applied to its decoded form, re-encoded as the Rust writer lays it out.
func prefsEdit(name string, edit func(doc map[string]any)) func() ([]byte, error) {
	return func() ([]byte, error) {
		b, err := prefsDocument(name)
		if err != nil {
			return nil, err
		}
		var doc map[string]any
		if err := json.Unmarshal(b, &doc); err != nil {
			return nil, err
		}
		edit(doc)
		return mustJSON(doc), nil
	}
}

func prefsSessions(goos string) []spec {
	var out []spec
	// The released documents, each through a whole round of the page's calls.
	for _, name := range prefsReleased {
		out = append(out, spec{setup: prefsSeed(func() ([]byte, error) { return prefsDocument(name) }), run: func(s *session) {
			prefsRound(s, s.state)
			prefsRepairs(s, s.state)
		}})
	}
	// No preferences yet: the defaults, a first save, a stale save and imports of good and bad documents.
	out = append(out, spec{run: func(s *session) {
		s.call("default_preferences", nil)
		prefsRound(s, s.state)
		def := s.call("default_preferences", nil)
		var snap map[string]any
		if decodeValue(def, &snap) == nil {
			s.call("save_preferences", map[string]any{"directory": s.state, "expected_revision": 0, "snapshot": prefsSnapshot(snap)})
		}
		for _, doc := range []string{"", "not a settings document", "{}", `{"format":"msime-settings","version":99}`} {
			s.call("import_settings", map[string]any{"directory": s.state, "expected_revision": prefsRevision(s, s.state), "document": doc})
		}
		s.call("settings.oobe_status", map[string]any{"directory": s.path("missing")})
	}})
	// Broken documents: what the page reads, a save and a restore at revision 0, the repairs, and what the repairs left.
	broken := []func() ([]byte, error){
		func() ([]byte, error) { return []byte{}, nil },
		func() ([]byte, error) {
			b, err := prefsDocument("macos-v0.55.0")
			return b[:len(b)/2], err
		},
		func() ([]byte, error) { return []byte("not json\n"), nil },
		func() ([]byte, error) { return []byte(`{"format_version":2,"revision":7,"preferences":{}}`), nil },
		func() ([]byte, error) { return []byte(`[1,2,3]`), nil },
	}
	for _, data := range broken {
		out = append(out, spec{setup: prefsSeed(data), run: func(s *session) {
			prefsReads(s, s.state)
			def := s.call("default_preferences", nil)
			var snap map[string]any
			if decodeValue(def, &snap) == nil {
				s.call("save_preferences", map[string]any{"directory": s.state, "expected_revision": 0, "snapshot": prefsSnapshot(snap)})
			}
			s.call("restore_default_preferences", map[string]any{"directory": s.state, "expected_revision": 0})
			prefsRepairs(s, s.state)
			// What a repair writes over a damaged document takes its revision from the clock, which a replay cannot send back, so nothing after it saves.
			prefsReads(s, s.state)
			prefsDropClockRevision(s)
		}})
	}
	// Unknown keys at every level and unknown elements in the arrays: the store must keep what it does not know.
	out = append(out, spec{setup: prefsSeed(prefsEdit("macos-v0.55.0", func(doc map[string]any) {
		doc["p2corpus_future"] = map[string]any{"nested": []any{1, "two"}}
		prefs := doc["preferences"].(map[string]any)
		prefs["p2corpus_future_key"] = "kept"
		for _, v := range prefs {
			if m, ok := v.(map[string]any); ok {
				m["p2corpus_future_member"] = true
			}
		}
	})), run: func(s *session) {
		prefsRound(s, s.state)
		prefsRepairs(s, s.state)
	}})
	out = append(out, spec{setup: prefsSeed(prefsEdit("macos-v0.55.0", func(doc map[string]any) {
		prefsAppendUnknownElements(doc["preferences"].(map[string]any))
	})), run: func(s *session) {
		prefsRound(s, s.state)
		prefsRepairs(s, s.state)
	}})
	// A read-only state directory, empty, and one whose preferences.json is read-only.
	out = append(out, spec{setup: func(sb *sandbox) error { return sb.mkdir("state", 0o500) }, run: func(s *session) {
		prefsReads(s, s.state)
		prefsRound(s, s.state)
		prefsRepairs(s, s.state)
	}})
	out = append(out, spec{setup: func(sb *sandbox) error {
		b, err := prefsDocument("linux-v0.14.0")
		if err != nil {
			return err
		}
		return sb.write("state/preferences.json", b, 0o400)
	}, run: func(s *session) {
		prefsRound(s, s.state)
	}})
	// Clipboard histories with the history on, then off: a save or restore that leaves it off clears the history.
	historyOn := prefsEdit("macos-v0.55.0", func(doc map[string]any) {
		prefs := doc["preferences"].(map[string]any)
		prefs["clipboard_history"] = true
		prefs["clipboard_history_limit"] = 1000
	})
	for _, history := range prefsHistories() {
		out = append(out, spec{setup: func(sb *sandbox) error {
			if err := prefsSeed(historyOn)(sb); err != nil {
				return err
			}
			return sb.write("state/clipboard_history.json", history, 0o600)
		}, run: func(s *session) {
			prefsClipboard(s, s.state)
		}})
	}
	// The same histories under preferences that already have it off.
	out = append(out, spec{setup: func(sb *sandbox) error {
		b, err := prefsDocument("macos-v0.55.0")
		if err != nil {
			return err
		}
		if err := sb.write("state/preferences.json", b, 0o600); err != nil {
			return err
		}
		return sb.write("state/clipboard_history.json", prefsHistories()[1], 0o600)
	}, run: func(s *session) {
		load := s.call("load_preferences", s.state)
		var snap map[string]any
		if decodeValue(load, &snap) == nil {
			s.call("settings.save_preferences", map[string]any{"directory": s.state, "expected_revision": load.rev(), "snapshot": prefsSnapshot(snap)})
		}
		prefsRepairs(s, s.state)
	}})
	// Every invalid-params path of the registrations, and the handlers' own refusals.
	out = append(out, spec{run: func(s *session) {
		for _, m := range prefsMethods {
			s.invalid(m)
		}
		long := "/" + strings.Repeat("a", 16384)
		for _, dir := range []string{"", "relative/state", long} {
			s.call("load_preferences", dir)
			s.call("try_load_preferences", dir)
			s.call("recover_preferences", dir)
			s.call("repair_preferences", dir)
			s.call("export_settings", dir)
			s.call("save_preferences", map[string]any{"directory": dir, "expected_revision": 0, "snapshot": map[string]any{}})
			s.call("restore_default_preferences", map[string]any{"directory": dir, "expected_revision": 0})
			s.call("import_settings", map[string]any{"directory": dir, "expected_revision": 0, "document": "{}"})
			s.call("settings.restored_draft", map[string]any{"directory": dir})
			s.call("settings.oobe_status", map[string]any{"directory": dir})
			s.call("settings.save_preferences", map[string]any{"directory": dir, "expected_revision": 0, "snapshot": map[string]any{}})
		}
		def := s.call("default_preferences", nil)
		var snap map[string]any
		if decodeValue(def, &snap) != nil {
			s.fail(fmt.Errorf("default_preferences: %s", clip(def.raw)))
			return
		}
		good := prefsSnapshot(snap)
		bad := []any{
			map[string]any{},
			map[string]any{"format_version": 2, "revision": 0, "preferences": good["preferences"]},
			map[string]any{"format_version": 1, "revision": 0, "preferences": good["preferences"], "extra": 1},
			map[string]any{"format_version": 1, "revision": 0, "preferences": map[string]any{"candidate_page_size": 0}},
			map[string]any{"format_version": 1, "revision": 0, "preferences": "x"},
			"snapshot",
		}
		for _, method := range []string{"save_preferences", "settings.save_preferences"} {
			for _, b := range bad {
				s.call(method, map[string]any{"directory": s.state, "expected_revision": 0, "snapshot": b})
			}
			s.call(method, map[string]any{"directory": s.state, "expected_revision": 5, "snapshot": good})
		}
		s.call("restore_default_preferences", map[string]any{"directory": s.state, "expected_revision": 5})
		s.call("import_settings", map[string]any{"directory": s.state, "expected_revision": 5, "document": "{}"})
	}})
	return out
}

// prefsSnapshot is the snapshot save_preferences takes, from what load_preferences or default_preferences answered.
func prefsSnapshot(v map[string]any) map[string]any {
	return map[string]any{"format_version": v["format_version"], "revision": v["revision"], "preferences": v["preferences"]}
}

// prefsRevision is the directory's current revision, by load_preferences.
func prefsRevision(s *session, dir string) uint64 {
	return s.call("load_preferences", dir).rev()
}

// prefsDropClockRevision removes preferences.json, whose revision a repair of a damaged document took from the clock, before a last call that only reads: the replay compares the file byte for byte, and two backends that wrote it in different seconds would differ. The backup of the damaged document stays.
func prefsDropClockRevision(s *session) {
	s.remove("state/preferences.json")
	s.call("settings.oobe_status", map[string]any{"directory": s.state})
}

// prefsReads are the calls that only read.
func prefsReads(s *session, dir string) {
	s.call("load_preferences", dir)
	s.call("try_load_preferences", dir)
	s.call("settings.restored_draft", map[string]any{"directory": dir})
	s.call("settings.oobe_status", map[string]any{"directory": dir})
	s.call("export_settings", dir)
}

// prefsRepairs are the two repairs, each followed by a load.
func prefsRepairs(s *session, dir string) {
	s.call("recover_preferences", dir)
	s.call("load_preferences", dir)
	s.call("repair_preferences", dir)
	s.call("try_load_preferences", dir)
}

// prefsRound is what the settings pages do with a store: read it, save it back as loaded, save it again with the old revision (a conflict), save a change through settings.save_preferences, restore the defaults, and import the document exported at the start.
func prefsRound(s *session, dir string) {
	prefsReads(s, dir)
	exported := s.call("export_settings", dir)
	load := s.call("load_preferences", dir)
	var snap map[string]any
	if decodeValue(load, &snap) != nil {
		return
	}
	first := load.rev()
	saved := s.call("save_preferences", map[string]any{"directory": dir, "expected_revision": first, "snapshot": prefsSnapshot(snap)})
	s.call("save_preferences", map[string]any{"directory": dir, "expected_revision": first + 1000, "snapshot": prefsSnapshot(snap)})
	if prefs, ok := snap["preferences"].(map[string]any); ok && saved.OK {
		prefs["candidate_page_size"] = json.Number("7")
		snap["revision"] = json.Number(fmt.Sprint(saved.rev()))
		s.call("settings.save_preferences", map[string]any{"directory": dir, "expected_revision": saved.rev(), "snapshot": prefsSnapshot(snap)})
	}
	s.call("restore_default_preferences", map[string]any{"directory": dir, "expected_revision": prefsRevision(s, dir)})
	var doc string
	if decodeValue(exported, &doc) == nil {
		s.call("import_settings", map[string]any{"directory": dir, "expected_revision": prefsRevision(s, dir), "document": doc})
	}
	s.call("settings.oobe_status", map[string]any{"directory": dir})
}

// prefsClipboard saves the preferences as they are (history on), then with the history off through settings.save_preferences, then restores the defaults.
func prefsClipboard(s *session, dir string) {
	load := s.call("load_preferences", dir)
	var snap map[string]any
	if decodeValue(load, &snap) != nil {
		return
	}
	saved := s.call("save_preferences", map[string]any{"directory": dir, "expected_revision": load.rev(), "snapshot": prefsSnapshot(snap)})
	prefs, _ := snap["preferences"].(map[string]any)
	if prefs == nil || !saved.OK {
		return
	}
	prefs["clipboard_history_limit"] = json.Number("50")
	saved = s.call("save_preferences", map[string]any{"directory": dir, "expected_revision": saved.rev(), "snapshot": prefsSnapshot(snap)})
	prefs["clipboard_history"] = false
	s.call("settings.save_preferences", map[string]any{"directory": dir, "expected_revision": saved.rev(), "snapshot": prefsSnapshot(snap)})
	s.call("restore_default_preferences", map[string]any{"directory": dir, "expected_revision": prefsRevision(s, dir)})
	prefsRepairs(s, dir)
}

// prefsAppendUnknownElements adds an element this version does not know to the arrays of the preferences: a string to the first array of strings and an object to the first array of objects, in key order, in each object.
func prefsAppendUnknownElements(v map[string]any) {
	strs, objs := false, false
	for _, k := range sortedKeys(v) {
		switch x := v[k].(type) {
		case []any:
			if len(x) == 0 {
				continue
			}
			switch x[0].(type) {
			case string:
				if !strs {
					v[k] = append(x, "p2corpus_future_value")
					strs = true
				}
			case map[string]any:
				if !objs {
					v[k] = append(x, map[string]any{"p2corpus_future": true})
					objs = true
				}
			}
		case map[string]any:
			prefsAppendUnknownElements(x)
		}
	}
}

// prefsHistories are clipboard_history.json documents: the Rust format with a pinned and a categorised entry, the C++ plain array of the Windows server (with a duplicate), 1000 entries (the most kept) in the Rust format, and entries at and over the 4000 UTF-16 unit text limit.
func prefsHistories() [][]byte {
	newest := json.Number("1763251200000")
	pinned := json.Number("1763251100000")
	classified := json.Number("1763251000000")
	rust := mustJSON([]any{
		map[string]any{"text": "newest", "timestampMs": newest, "pinned": false},
		map[string]any{"text": "pinned entry", "timestampMs": pinned, "pinned": true},
		map[string]any{"text": "分类条目", "timestampMs": classified, "pinned": false, "categoryId": "work"},
	})
	plain := mustJSON([]any{"first", "second", "first", "第三"})
	many := make([]any, 1000)
	for i := range many {
		timestamp := json.Number(fmt.Sprintf("%d", int64(1763251200000)-int64(i)))
		many[i] = map[string]any{"text": fmt.Sprintf("entry %04d", i), "timestampMs": timestamp, "pinned": i%100 == 0}
	}
	long := mustJSON([]any{
		map[string]any{"text": strings.Repeat("字", 4000), "timestampMs": newest, "pinned": false},
		map[string]any{"text": strings.Repeat("😀", 2000), "timestampMs": pinned, "pinned": false},
		map[string]any{"text": strings.Repeat("x", 4001), "timestampMs": classified, "pinned": false},
	})
	return [][]byte{rust, plain, mustJSON(many), long}
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
