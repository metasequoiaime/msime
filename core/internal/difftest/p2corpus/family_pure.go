package main

import "strings"

// The pure family: methods whose answer depends only on their params (and the build), on every desktop platform, with valid params, the refusals of the export itself and every invalid-params path of the registration.
func init() {
	register(family{
		name:    "pure",
		goos:    []string{"darwin", "linux", "windows"},
		methods: func(string) []string { return pureMethods },
		sessions: func(string) []spec {
			return []spec{{run: pureValid}, {run: pureInvalid}}
		},
	})
}

var pureMethods = []string{
	"text_trackpad_options", "touch_quick_symbols", "check_toggle_hotkey", "toggle_hotkey_chords", "parse_surface_route", "translation_endpoint_issue", "voice_endpoint_issue", "voice_credential_issue", "voice_punctuation", "voice_normalize_numbers", "voice_hotword_correct", "read_aloud_text",
	"settings.validate_shuangpin_custom_profile", "settings.builtin_shuangpin_table", "shuangpin_key_hints", "shuangpin_zero_initials", "support.app_info", "dispatch.describe",
}

func pureValid(s *session) {
	s.call("dispatch.describe", nil)
	s.call("dispatch.describe", map[string]any{})
	s.call("support.app_info", nil)
	s.call("support.app_info", map[string]any{})
	s.call("text_trackpad_options", nil)
	for _, symbols := range [][]string{{}, {"，", "。", "？", "！"}, {"a", "a", "b"}, {"", " ", "toolong-symbol-value"}, strings.Split(strings.Repeat("x,", 40), ",")} {
		s.call("touch_quick_symbols", map[string]any{"symbols": symbols})
	}
	s.call("touch_quick_symbols", map[string]any{"symbols": "x"})
	s.call("touch_quick_symbols", map[string]any{"symbols": []string{}, "extra": 1})
	for _, field := range []string{"toggle_english_candidates", "toggle_full_width", "toggle_punctuation", "toggle_voice_input", "no_such_field"} {
		for _, chord := range []string{"Ctrl+Shift+E", "Ctrl+Space", "Shift", "", "Meta+Alt+F9", "Ctrl+F9", "nonsense"} {
			for _, f9 := range []bool{false, true} {
				s.call("check_toggle_hotkey", map[string]any{"field": field, "chord": chord, "voice_ctrl_f9": f9})
			}
		}
	}
	s.call("check_toggle_hotkey", map[string]any{"field": "toggle_full_width", "chord": "Ctrl+Shift+E", "voice_ctrl_f9": false, "keybindings": map[string]any{"toggle_english_candidates": "Ctrl+Shift+E"}})
	s.call("check_toggle_hotkey", map[string]any{"field": "toggle_full_width", "chord": "Ctrl+Shift+E", "keybindings": "x", "voice_ctrl_f9": false})
	s.call("check_toggle_hotkey", map[string]any{"field": "toggle_full_width", "chord": "Ctrl+Shift+E"})
	for _, req := range []any{map[string]any{}, map[string]any{"keybindings": map[string]any{}}, map[string]any{"keybindings": map[string]any{"toggle_full_width": "Ctrl+Shift+W", "toggle_punctuation": "Ctrl+Period"}}, map[string]any{"keybindings": "x"}, map[string]any{"other": 1}} {
		s.call("toggle_hotkey_chords", req)
	}
	for _, route := range []string{"settings", "settings:input", "settings:vocabulary", "settings:nope", "emoji", "keyboard", "handwriting", "voice", "clipboard", "cloud-clipboard", "cloud-dictionary", "vocabulary", "", " settings ", "SETTINGS", "unknown"} {
		s.call("parse_surface_route", route)
	}
	for _, endpoint := range []string{"https://api.example.com/v1/chat/completions", "https://api.example.com", "http://api.example.com/v1", "https://user:pw@example.com/v1", "ftp://example.com", "", "not a url", "https://127.0.0.1:8080/v1", "https://[::1]/v1", "https://example.com/" + strings.Repeat("a", 5000)} {
		s.call("translation_endpoint_issue", endpoint)
		for _, ws := range []bool{false, true} {
			s.call("voice_endpoint_issue", map[string]any{"endpoint": endpoint, "websocket": ws})
		}
	}
	for _, endpoint := range []string{"wss://voice.example.com/ws", "ws://voice.example.com/ws"} {
		for _, ws := range []bool{false, true} {
			s.call("voice_endpoint_issue", map[string]any{"endpoint": endpoint, "websocket": ws})
		}
	}
	for _, provider := range []string{"doubao", "tencent", "aliyun", "openai", "custom", "no-such-provider", ""} {
		for _, value := range []string{"", "short", "sk-0123456789abcdef0123456789abcdef", " padded ", "line\nbreak", strings.Repeat("k", 5000)} {
			s.call("voice_credential_issue", map[string]any{"provider": provider, "value": value})
		}
	}
	for _, mode := range []string{"auto", "omit_trailing", "omit_all", "space", "unknown", ""} {
		for _, text := range []string{"你好，世界。", "Hello, world.", "一二三！？", "", "末尾句号。"} {
			s.call("voice_punctuation", map[string]any{"text": text, "mode": mode})
		}
	}
	s.call("voice_punctuation", map[string]any{"text": "x"})
	for _, req := range []any{
		map[string]any{"text": "我在名天科技上班", "hotwords": []any{map[string]any{"text": "明天科技", "pinyin": "ming tian ke ji"}}},
		map[string]any{"text": "名天和铭天", "hotwords": []any{map[string]any{"text": "明天", "pinyin": "ming tian"}, map[string]any{"text": "名天", "pinyin": "ming tian"}}},
		map[string]any{"text": "名天", "hotwords": []any{map[string]any{"text": "明天", "pinyin": "not-a-syllable"}}},
		map[string]any{"text": "x"},
	} {
		s.call("voice_hotword_correct", req)
	}
	for _, kind := range []string{"online_transducer", "offline_transducer", "online_paraformer", ""} {
		for _, text := range []string{"一百二十三", "二百五", "三点一四", "两千零二十六年十一月十六日", "abc", ""} {
			s.call("voice_normalize_numbers", map[string]any{"text": text, "kind": kind})
		}
	}
	s.call("voice_normalize_numbers", map[string]any{"text": "一"})
	for _, req := range []any{
		map[string]any{"candidate": "apple"},
		map[string]any{"candidate": "apple", "gloss": "n. 苹果"},
		map[string]any{"candidate": "苹果", "gloss": "apple"},
		map[string]any{"candidate": "", "gloss": ""},
		map[string]any{"candidate": strings.Repeat("a", 70000)},
		map[string]any{"gloss": "x"},
		map[string]any{"candidate": "a", "other": 1},
	} {
		s.call("read_aloud_text", req)
	}
	var table map[string]any
	for _, name := range []string{"xiaohe", "ziranma", "shoudao", "microsoft", "smart_abc", "migala2", "migala3", "custom", "no_such", ""} {
		a := s.call("settings.builtin_shuangpin_table", map[string]any{"name": name})
		if table == nil && name == "xiaohe" {
			_ = decodeValue(a, &table)
		}
	}
	for _, name := range []string{"xiaohe", "ziranma", "shoudao", "microsoft", "smart_abc", "custom", "no_such", ""} {
		s.call("shuangpin_key_hints", name)
		s.call("shuangpin_zero_initials", name)
	}
	if table != nil {
		s.call("settings.validate_shuangpin_custom_profile", map[string]any{"profile": table})
		broken := map[string]any{}
		for k, v := range table {
			broken[k] = v
		}
		for _, k := range sortedKeys(table) {
			if m, ok := table[k].(map[string]any); ok {
				copied := map[string]any{}
				for kk, vv := range m {
					copied[kk] = vv
				}
				for _, kk := range sortedKeys(m) {
					copied[kk] = "zz"
					break
				}
				broken[k] = copied
				break
			}
		}
		s.call("settings.validate_shuangpin_custom_profile", map[string]any{"profile": broken})
	}
	s.call("settings.validate_shuangpin_custom_profile", map[string]any{"profile": map[string]any{}})
	s.call("settings.validate_shuangpin_custom_profile", map[string]any{"profile": "x"})
}

func pureInvalid(s *session) {
	for _, m := range pureMethods {
		s.invalid(m)
	}
}
