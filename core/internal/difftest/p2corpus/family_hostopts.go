package main

// The HostOptions family: what the settings host derives from the HostOptions document init was given (MSIME_CLIENT_HOST_OPTIONS) and MSIME_CLIENT_STATE_DIR, one session per document: none, absolute paths with the language dictionaries installed, relative paths, each edition kind, an unknown edition, one that is not JSON, one that is missing, and a state directory override, absolute and relative.
func init() {
	register(family{
		name:     "hostopts",
		goos:     []string{"darwin", "linux", "windows"},
		methods:  func(string) []string { return hostoptsMethods },
		sessions: hostoptsSessions,
	})
}

var hostoptsMethods = []string{"settings.host_capabilities", "settings.host_paths", "desktop.voice_model_root", "host_capabilities", "settings.oobe_status"}

// hostoptsPlatform is the HostPlatform name of goos.
func hostoptsPlatform(goos string) string {
	switch goos {
	case "darwin":
		return "macos"
	}
	return goos
}

const hostoptsFile = "options/runtime-options.json"

func hostoptsSessions(goos string) []spec {
	optionsEnv := map[string]string{"MSIME_CLIENT_HOST_OPTIONS": "{{home}}/" + hostoptsFile}
	document := func(doc func(sb *sandbox) map[string]any) func(sb *sandbox) error {
		return func(sb *sandbox) error {
			if err := sb.mkdir("state", 0o700); err != nil {
				return err
			}
			return sb.write(hostoptsFile, mustJSON(doc(sb)), 0o600)
		}
	}
	absolute := func(sb *sandbox) map[string]any {
		return map[string]any{"preferences_directory": sb.path("state"), "resources": sb.path("resources"), "language_dictionaries": sb.path("language-dictionaries")}
	}
	run := func(s *session) { hostoptsCalls(s, goos) }
	out := []spec{
		{run: func(s *session) {
			hostoptsCalls(s, goos)
			for _, m := range hostoptsMethods {
				s.invalid(m)
			}
			for _, p := range []string{"", "MacOS", "x"} {
				s.call("settings.host_capabilities", map[string]any{"platform": p})
				s.call("host_capabilities", p)
			}
		}},
		{env: optionsEnv, setup: func(sb *sandbox) error {
			if err := document(absolute)(sb); err != nil {
				return err
			}
			for _, db := range []string{"msime-cantonese.db", "msime-zhuyin.db"} {
				if err := sb.write("language-dictionaries/"+db, nil, 0o600); err != nil {
					return err
				}
			}
			return sb.mkdir("resources", 0o700)
		}, run: run},
		{env: optionsEnv, setup: document(func(*sandbox) map[string]any {
			return map[string]any{"preferences_directory": "state", "resources": "resources", "language_dictionaries": "language-dictionaries"}
		}), run: run},
		{env: optionsEnv, setup: document(func(*sandbox) map[string]any { return map[string]any{} }), run: run},
	}
	for _, edition := range []string{"japanese", "wubi", "tibetan", "no-such-edition"} {
		out = append(out, spec{env: optionsEnv, setup: document(func(sb *sandbox) map[string]any {
			doc := absolute(sb)
			doc["edition"] = edition
			return doc
		}), run: run})
	}
	out = append(out,
		spec{env: optionsEnv, setup: func(sb *sandbox) error { return sb.write(hostoptsFile, []byte("not json"), 0o600) }, run: run},
		spec{env: optionsEnv, run: run},
		spec{env: map[string]string{"MSIME_CLIENT_HOST_OPTIONS": "{{home}}/" + hostoptsFile, "MSIME_CLIENT_STATE_DIR": "{{home}}/override"}, setup: document(absolute), run: run},
		spec{env: map[string]string{"MSIME_CLIENT_HOST_OPTIONS": "{{home}}/" + hostoptsFile, "MSIME_CLIENT_STATE_DIR": "relative-override"}, setup: document(absolute), run: run},
	)
	return out
}

// hostoptsCalls are the calls whose answers the document decides.
func hostoptsCalls(s *session, goos string) {
	native := hostoptsPlatform(goos)
	s.call("settings.host_capabilities", map[string]any{"platform": native})
	s.call("host_capabilities", native)
	for _, p := range []string{"macos", "linux", "windows", "ios", "android", "harmony"} {
		if p != native {
			s.call("settings.host_capabilities", map[string]any{"platform": p})
		}
	}
	s.call("settings.host_paths", nil)
	s.call("settings.host_paths", map[string]any{})
	s.call("desktop.voice_model_root", nil)
	s.call("desktop.voice_model_root", map[string]any{})
	s.call("settings.oobe_status", map[string]any{"directory": s.state})
}
