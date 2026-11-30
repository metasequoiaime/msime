package main

import "encoding/json"

func init() {
	register(family{name: "desktop_monitor", goos: []string{"linux"}, methods: func(string) []string { return []string{"desktop.monitor_start", "desktop.monitor_stop"} }, sessions: desktopMonitorCorpusSessions})
}

// desktopMonitorCorpusSessions 只在隔离目录观察历史，既覆盖 Rust 文档也覆盖 C++ 数组及边界长度，不读取系统剪贴板。
func desktopMonitorCorpusSessions(string) []spec {
	var out []spec
	for _, data := range prefsHistories() {
		data := data
		out = append(out, spec{coreWrites: []string{"state/preferences.lock", "state/clipboard_history.json.lock", "other"}, setup: func(sb *sandbox) error {
			preferences, err := prefsEdit("linux-v0.14.0", func(doc map[string]any) {
				p := doc["preferences"].(map[string]any)
				p["clipboard_history"] = true
				p["clipboard_history_limit"] = 50
			})()
			if err != nil {
				return err
			}
			if err := sb.write("state/preferences.json", preferences, 0o600); err != nil {
				return err
			}
			return sb.write("state/clipboard_history.json", data, 0o600)
		}, run: func(s *session) {
			s.call("desktop.monitor_stop", nil)
			params := map[string]any{"preferences_directory": s.state}
			s.call("desktop.monitor_start", params)
			s.call("desktop.monitor_start", params)
			s.call("events.poll", map[string]any{"after": 0, "max": 256, "wait_ms": 1500})
			s.call("desktop.monitor_stop", nil)
			s.call("desktop.monitor_stop", nil)
			s.call("desktop.monitor_start", map[string]any{"preferences_directory": s.path("other")})
			s.call("desktop.monitor_stop", map[string]any{})
		}})
	}
	out = append(out, spec{run: func(s *session) {
		for _, params := range []any{true, []any{}, "path", map[string]any{"preferences_directory": "relative"}, map[string]any{"preferences_directory": 12}, map[string]any{"a_unknown": true}} {
			s.call("desktop.monitor_start", params)
		}
		s.call("desktop.monitor_stop", json.RawMessage(`{"unexpected":true}`))
	}})
	return out
}
