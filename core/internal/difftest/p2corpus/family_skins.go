package main

import "strings"

// The skins family: settings.read_skin_stylesheet over a skins folder with stylesheets (one starting with a byte order mark), a resource that is no stylesheet and a broken package, and the skin methods the Linux settings host follows with a republish of the runtime options' catalog (skin.catalog, skin_import, skin_delete; family linux_runtime records them with a document to publish into).
func init() {
	register(family{
		name:     "skins",
		goos:     []string{"darwin", "linux", "windows"},
		methods:  func(string) []string { return skinsMethods },
		sessions: func(string) []spec { return []spec{{setup: skinsSeed, run: skinsCalls}, {run: skinsInvalid}} },
	})
}

var skinsMethods = []string{"settings.read_skin_stylesheet", "skin.catalog", "skin_import", "skin_delete"}

const skinsManifest = "schema_version = 1\nid = \"%s\"\nname = \"%s\"\nversion = \"1.0\"\nbase = \"system\"\n\n[supports]\nlayouts = [\"horizontal\", \"vertical\"]\nthemes = [\"light\", \"dark\"]\n\n[candidate_window]\nmin_width_dip = 0\n"

func skinsToml(id, name string) []byte {
	return []byte(strings.Replace(strings.Replace(skinsManifest, "%s", id, 1), "%s", name, 1))
}

// skinsSeed writes state/skins with an installed skin "sample" (style.css with a BOM, theme/dark.css, an empty and a Latin-1 stylesheet, notes.txt), a package without skin.toml ("broken"), and a folder "import/fresh" to import.
func skinsSeed(sb *sandbox) error {
	files := []struct {
		rel  string
		data []byte
	}{
		{"state/skins/sample/skin.toml", skinsToml("sample", "Sample")},
		{"state/skins/sample/style.css", []byte("\ufeff.candidate { color: #102030; }\n")},
		{"state/skins/sample/theme/dark.css", []byte(".candidate { color: #f0f0f0; }\n")},
		{"state/skins/sample/notes.txt", []byte("not a stylesheet\n")},
		{"state/skins/sample/empty.css", nil},
		{"state/skins/sample/latin1.css", []byte{0x2e, 0x61, 0x20, 0x7b, 0x20, 0x63, 0x6f, 0x6e, 0x74, 0x65, 0x6e, 0x74, 0x3a, 0x20, 0x22, 0xe9, 0x22, 0x20, 0x7d, 0x0a}},
		{"state/skins/broken/style.css", []byte(".x {}\n")},
		{"import/fresh/skin.toml", skinsToml("fresh", "Fresh")},
		{"import/fresh/style.css", []byte(".fresh { margin: 0; }\n")},
		{"import/nomanifest/style.css", []byte(".x {}\n")},
	}
	for _, f := range files {
		if err := sb.write(f.rel, f.data, 0o600); err != nil {
			return err
		}
	}
	return nil
}

func skinsCalls(s *session) {
	skins := s.path("state/skins")
	s.call("skin.catalog", map[string]any{"preferences_directory": s.state})
	for _, p := range [][2]string{{"sample", "style.css"}, {"sample", "theme/dark.css"}, {"sample", "notes.txt"}, {"sample", "empty.css"}, {"sample", "latin1.css"}, {"sample", "missing.css"}, {"sample", "../broken/style.css"}, {"sample", "/etc/hosts.css"}, {"sample", "theme"}, {"broken", "style.css"}, {"nope", "style.css"}, {"../state", "style.css"}, {"", "style.css"}, {"sample", ""}, {"sample", strings.Repeat("a", 300) + ".css"}} {
		s.call("settings.read_skin_stylesheet", map[string]any{"directory": s.state, "id": p[0], "relative": p[1]})
	}
	s.call("settings.read_skin_stylesheet", map[string]any{"directory": s.path("missing"), "id": "sample", "relative": "style.css"})
	s.call("settings.read_skin_stylesheet", map[string]any{"directory": "relative", "id": "sample", "relative": "style.css"})
	s.call("skin_import", map[string]any{"source": s.path("import/fresh"), "directory": skins})
	s.call("skin.catalog", map[string]any{"preferences_directory": s.state})
	s.call("settings.read_skin_stylesheet", map[string]any{"directory": s.state, "id": "fresh", "relative": "style.css"})
	s.call("skin_import", map[string]any{"source": s.path("import/fresh"), "directory": skins})
	s.call("skin_import", map[string]any{"source": s.path("import/nomanifest"), "directory": skins})
	s.call("skin_import", map[string]any{"source": s.path("import/missing"), "directory": skins})
	s.call("skin_import", map[string]any{"source": "import/fresh", "directory": skins})
	s.call("skin_delete", map[string]any{"directory": skins, "preferences_directory": s.state, "id": "fresh"})
	s.call("skin_delete", map[string]any{"directory": skins, "preferences_directory": s.state, "id": "fresh"})
	s.call("skin_delete", map[string]any{"directory": skins, "preferences_directory": s.state, "id": "../sample"})
	s.call("skin_delete", map[string]any{"directory": "relative", "preferences_directory": s.state, "id": "sample"})
	s.call("skin.catalog", map[string]any{"preferences_directory": s.state})
	s.call("skin.catalog", map[string]any{"preferences_directory": s.path("missing")})
}

func skinsInvalid(s *session) {
	for _, m := range skinsMethods {
		s.invalid(m)
	}
	s.call("skin.catalog", map[string]any{"preferences_directory": "relative"})
	s.call("skin.catalog", map[string]any{"preferences_directory": "/" + strings.Repeat("a", 16*1024)})
	s.call("skin.catalog", map[string]any{"preferences_directory": "/x", "other": 1})
	s.call("skin_import", map[string]any{"source": "/x"})
	s.call("skin_delete", map[string]any{"directory": "/x", "id": "a"})
	s.call("settings.read_skin_stylesheet", map[string]any{"directory": "/x", "id": "a"})
	s.call("settings.read_skin_stylesheet", map[string]any{"directory": "/" + strings.Repeat("a", 16385), "id": "a", "relative": "a.css"})
}
