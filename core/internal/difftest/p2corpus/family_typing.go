package main

// The typing statistics family: typing_statistics, whose set_enabled the macOS settings host follows with a distributed notification to the installed input method only when it runs from the app bundle (crates/settings-host/src/macos_typing_statistics.rs), never from msime-host-bridge, so the switch is recorded with valid params.
func init() {
	register(family{
		name:    "typing",
		goos:    []string{"darwin", "linux", "windows"},
		methods: func(string) []string { return []string{"typing_statistics"} },
		sessions: func(string) []spec {
			return []spec{{run: func(s *session) {
				stats := func(action map[string]any, status bool) {
					s.call("typing_statistics", map[string]any{"directory": s.state, "status": status, "action": action})
				}
				stats(map[string]any{"operation": "load"}, true)
				stats(map[string]any{"operation": "load"}, false)
				stats(map[string]any{"operation": "set_enabled", "enabled": true}, true)
				stats(map[string]any{"operation": "record", "text": "你好", "source": "keyboard", "day": "2026-11-16", "hour": 9}, false)
				stats(map[string]any{"operation": "record_voice", "day": "2026-11-16", "milliseconds": 1500}, false)
				stats(map[string]any{"operation": "record_skin", "id": "p2corpus"}, false)
				stats(map[string]any{"operation": "record_keys", "day": "2026-11-16", "keys": map[string]any{"KeyA": 3, "Backspace": 1, "Nine1": 2}}, false)
				stats(map[string]any{"operation": "set_retention", "retention": "30d", "day": "2026-11-16"}, true)
				stats(map[string]any{"operation": "summary", "day": "2026-11-16", "user_words": 3}, false)
				stats(map[string]any{"operation": "flush"}, false)
				stats(map[string]any{"operation": "set_enabled", "enabled": false}, true)
				stats(map[string]any{"operation": "set_enabled", "enabled": false}, false)
				stats(map[string]any{"operation": "set_enabled", "enabled": true}, false)
				stats(map[string]any{"operation": "set_enabled"}, true)
				stats(map[string]any{"operation": "set_enabled", "enabled": "yes"}, true)
				stats(map[string]any{"operation": "no_such_operation"}, true)
				s.call("typing_statistics", map[string]any{"directory": "relative", "action": map[string]any{"operation": "set_enabled", "enabled": true}})
				s.call("typing_statistics", map[string]any{"directory": s.state, "action": map[string]any{"operation": "load"}, "other": 1})
				s.call("typing_statistics", map[string]any{"action": map[string]any{"operation": "load"}})
				s.invalid("typing_statistics")
			}}}
		},
	})
}
