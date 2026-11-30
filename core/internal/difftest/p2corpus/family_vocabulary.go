package main

// The vocabulary family: settings.export_personal_vocabulary over no word book library, a library the session fills through personal_wordbook_add, and a library whose index is broken.
func init() {
	register(family{
		name:    "vocabulary",
		goos:    []string{"darwin", "linux", "windows"},
		methods: func(string) []string { return []string{"settings.export_personal_vocabulary"} },
		sessions: func(string) []spec {
			export := func(s *session) { s.call("settings.export_personal_vocabulary", map[string]any{"directory": s.state}) }
			return []spec{
				{run: func(s *session) {
					export(s)
					for _, w := range [][3]string{{"apple", "n. 苹果", "ˈæp.əl"}, {"banana", "n. 香蕉", ""}, {"comma,quote\"", "带逗号和引号的词", ""}, {"apple", "n. 苹果；苹果树", ""}} {
						s.call("personal_wordbook_add", map[string]any{"directory": s.state, "candidate": w[0], "gloss": w[1], "pronunciation": w[2]})
					}
					export(s)
					s.call("settings.export_personal_vocabulary", map[string]any{"directory": s.path("missing")})
				}},
				{setup: func(sb *sandbox) error {
					return sb.write("state/vocabulary-wordbooks/index.json", []byte("{broken"), 0o600)
				}, run: export},
				{setup: func(sb *sandbox) error {
					if err := sb.write("state/vocabulary-wordbooks/index.json", []byte(`{"books":[{"id":"personal","name":"生词本","personal":true}]}`), 0o600); err != nil {
						return err
					}
					return sb.write("state/vocabulary-wordbooks/personal.json", []byte("not a word book"), 0o600)
				}, run: export},
				{run: func(s *session) {
					s.invalid("settings.export_personal_vocabulary")
					for _, dir := range []string{"", "relative", "/x/../y"} {
						s.call("settings.export_personal_vocabulary", map[string]any{"directory": dir})
					}
					// The unknown key sorts before the path, so serde's error column does not depend on where HOME is.
					s.call("settings.export_personal_vocabulary", map[string]any{"a_unknown": 1, "directory": s.state})
				}},
			}
		},
	})
}
