package main

// The desktop family: the desktop.* methods besides desktop.voice_model_root (family hostopts). desktop.voice_capture_devices lists the machine's real audio hardware and desktop.monitor_start on macOS reads the real pasteboard, so both get only params their registration refuses; desktop.monitor_stop with no monitor running stops nothing. On Linux the monitor's sessions belong to the desktop_monitor family, recorded over temporary state directories.
func init() {
	register(family{
		name:    "desktop",
		goos:    []string{"darwin", "linux"},
		methods: desktopMethods,
		sessions: func(goos string) []spec {
			return []spec{{run: func(s *session) {
				for _, m := range desktopMethods(goos) {
					s.invalid(m)
				}
				if goos != "darwin" {
					return
				}
				s.call("desktop.monitor_stop", nil)
				s.call("desktop.monitor_stop", map[string]any{})
				for _, p := range []any{
					map[string]any{"preferences_directory": "relative"},
					map[string]any{"preferences_directory": ""},
					map[string]any{"preferences_directory": 7},
					map[string]any{"preferences_directory": nil, "other": 1},
					map[string]any{"other": 1},
					[]any{s.state},
					"x",
				} {
					s.call("desktop.monitor_start", p)
				}
			}}}
		},
	})
}

func desktopMethods(goos string) []string {
	if goos == "darwin" {
		return []string{"desktop.voice_capture_devices", "desktop.monitor_start", "desktop.monitor_stop"}
	}
	return []string{"desktop.voice_capture_devices"}
}
