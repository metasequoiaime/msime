package main

import (
	"fmt"
	"os"
	"strings"
)

// The Linux runtime options family: the methods the Linux settings host follows with a publish into the runtime options document the IBus and Fcitx5 hosts read (crates/settings-host/src/linux_runtime.rs), recorded with a HostOptions document in the state directory to publish into, small with installed skins whose catalog goes beside the preferences, padded past the catalog budget and padded past the hosts' 16 KiB limit; the account and community methods it also follows only with params their registration refuses (they reach the network); and linux.data_directory_status and linux.data_directory_move, whose move needs the engine's maintenance lease and is only refused.
func init() {
	register(family{
		name:    "linux_runtime",
		goos:    []string{"linux"},
		methods: func(string) []string { return linuxRuntimeMethods },
		sessions: func(string) []spec {
			env := map[string]string{"MSIME_CLIENT_HOST_OPTIONS": "{{home}}/state/runtime-options.json", "PATH": "{{home}}/empty"}
			out := []spec{
				// A small document, with a catalog of two skins beside the preferences.
				{env: env, setup: linuxRuntimeSeed("alpha", "beta"), run: linuxRuntimeRound},
				// Over the catalog budget and under the limit: the catalog is left out, the document is written.
				{env: env, setup: linuxRuntimeSeed(), run: func(s *session) {
					linuxRuntimePad(s, 15360+512)
					linuxRuntimeRound(s)
				}},
				// Over the limit: every publish is refused and a settings save rolled back.
				{env: env, setup: linuxRuntimeSeed("alpha"), run: func(s *session) {
					linuxRuntimePad(s, 16384+2048)
					linuxRuntimeRound(s)
				}},
			}
			out = append(out, spec{env: env, setup: linuxRuntimeSeed("alpha"), run: func(s *session) {
				for _, m := range linuxRuntimeMethods {
					s.invalid(m)
				}
				s.call("linux.data_directory_move", map[string]any{"target": s.path("moved")})
				s.job("linux.data_directory_move", map[string]any{"target": "relative"})
				s.job("linux.data_directory_move", map[string]any{"target": "/" + strings.Repeat("a", 16385)})
				s.call("linux.data_directory_status", nil)
			}})
			return out
		},
	})
}

var linuxRuntimeMethods = []string{
	"save_preferences", "settings.save_preferences", "restore_default_preferences", "import_settings", "recover_preferences", "repair_preferences",
	"skin_import", "skin_delete", "skin.catalog", "account", "community", "community_skin_install", "candidate_skin_editor",
	"linux.data_directory_status", "linux.data_directory_move",
}

// linuxRuntimeSeed writes the HostOptions document state/runtime-options.json, the released Linux preferences, the installed skins and a skin folder to import.
func linuxRuntimeSeed(skins ...string) func(sb *sandbox) error {
	return func(sb *sandbox) error {
		doc := map[string]any{"preferences_directory": sb.path("state"), "resources": sb.path("resources")}
		if err := sb.write("state/runtime-options.json", mustJSON(doc), 0o600); err != nil {
			return err
		}
		prefs, err := prefsDocument("linux-v0.14.0")
		if err != nil {
			return err
		}
		if err := sb.write("state/preferences.json", prefs, 0o600); err != nil {
			return err
		}
		for _, id := range skins {
			if err := sb.write("state/skins/"+id+"/skin.toml", skinsToml(id, strings.ToUpper(id[:1])+id[1:]), 0o600); err != nil {
				return err
			}
		}
		return sb.write("import/gamma/skin.toml", skinsToml("gamma", "Gamma"), 0o600)
	}
}

// linuxRuntimePad publishes the preferences once (settings.save_preferences as loaded) and then pads the published document, between calls, with an unknown member, which every later publish keeps, so it is about size bytes long. Sizes count HOME as the placeholder {{home}}, so the fixture does not depend on the directory a recording runs in; the sizes the family uses stay 512 bytes or more away from the hosts' 16 KiB limit and the catalog budget 1 KiB below it (crates/client-services/src/skin/linux_runtime_options.rs), more than path lengths and the member's own layout vary by.
func linuxRuntimePad(s *session, size int) {
	load := s.call("load_preferences", s.state)
	var snap map[string]any
	if decodeValue(load, &snap) != nil {
		s.fail(fmt.Errorf("load_preferences: %s", clip(load.raw)))
		return
	}
	s.call("settings.save_preferences", map[string]any{"directory": s.state, "expected_revision": load.rev(), "snapshot": prefsSnapshot(snap)})
	if s.err != nil {
		return
	}
	path := s.path("state/runtime-options.json")
	data, err := os.ReadFile(path)
	if err != nil {
		s.fail(err)
		return
	}
	published := strings.ReplaceAll(string(data), s.home, "{{home}}")
	open := strings.IndexByte(published, '{')
	member := `"p2corpus_padding":"",`
	pad := size - len(published) - len(member)
	if open < 0 || pad <= 0 {
		s.fail(fmt.Errorf("the published runtime options are %d bytes, which cannot be padded to %d", len(published), size))
		return
	}
	padded := string(data[:open+1]) + `"p2corpus_padding":"` + strings.Repeat("p", pad) + `",` + string(data[open+1:])
	s.write("state/runtime-options.json", []byte(padded), 0o600)
}

func linuxRuntimeRound(s *session) {
	dir := s.state
	s.call("linux.data_directory_status", nil)
	s.call("skin.catalog", map[string]any{"preferences_directory": dir})
	load := s.call("load_preferences", dir)
	var snap map[string]any
	if decodeValue(load, &snap) == nil {
		saved := s.call("save_preferences", map[string]any{"directory": dir, "expected_revision": load.rev(), "snapshot": prefsSnapshot(snap)})
		if prefs, ok := snap["preferences"].(map[string]any); ok {
			prefs["clipboard_history"] = false
			prefs["candidate_page_size"] = 6
			saved = s.call("settings.save_preferences", map[string]any{"directory": dir, "expected_revision": saved.rev(), "snapshot": prefsSnapshot(snap)})
			// A save to a directory other than the one published into is save_preferences itself.
			s.call("settings.save_preferences", map[string]any{"directory": s.path("elsewhere"), "expected_revision": 0, "snapshot": prefsSnapshot(snap)})
		}
		s.call("settings.save_preferences", map[string]any{"directory": dir, "expected_revision": saved.rev() + 99, "snapshot": prefsSnapshot(snap)})
	}
	exported := s.call("export_settings", dir)
	s.call("restore_default_preferences", map[string]any{"directory": dir, "expected_revision": prefsRevision(s, dir)})
	var doc string
	if decodeValue(exported, &doc) == nil {
		s.call("import_settings", map[string]any{"directory": dir, "expected_revision": prefsRevision(s, dir), "document": doc})
	}
	s.call("recover_preferences", dir)
	// One damaged document per session: a second backup within the same second would be named by how fast the calls ran.
	s.write("state/preferences.json", []byte("{broken"), 0o600)
	s.call("repair_preferences", dir)
	s.call("recover_preferences", dir)
	skins := s.path("state/skins")
	s.call("skin_import", map[string]any{"source": s.path("import/gamma"), "directory": skins})
	s.call("skin.catalog", map[string]any{"preferences_directory": dir})
	s.call("skin_delete", map[string]any{"directory": skins, "preferences_directory": dir, "id": "alpha"})
	s.call("skin_delete", map[string]any{"directory": skins, "preferences_directory": dir, "id": "alpha"})
	s.call("skin.catalog", map[string]any{"preferences_directory": dir})
	s.call("linux.data_directory_status", map[string]any{})
	prefsDropClockRevision(s)
}
