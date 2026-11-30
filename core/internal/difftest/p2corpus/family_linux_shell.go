package main

import "strings"

// The Linux shell family: linux.open_directory and linux.open_url, which start the desktop's opener, with params their registration refuses and URLs the safety rules refuse before any opener runs; linux.read_aloud with a PATH that holds only a stand-in spd-say below HOME (it speaks nothing), with none, and with text too long.
func init() {
	register(family{
		name:    "linux_shell",
		goos:    []string{"linux"},
		methods: func(string) []string { return linuxShellMethods },
		sessions: func(string) []spec {
			return []spec{
				{run: linuxShellInvalid},
				{env: map[string]string{"PATH": "{{home}}/bin"}, setup: func(sb *sandbox) error {
					return sb.write("bin/spd-say", []byte("#!/bin/sh\n# p2corpus stand-in for speech-dispatcher's spd-say: says nothing.\nexit 0\n"), 0o700)
				}, run: linuxShellReadAloud},
				{env: map[string]string{"PATH": "{{home}}/empty"}, run: linuxShellReadAloud},
			}
		},
	})
}

var linuxShellMethods = []string{"linux.open_directory", "linux.open_url", "linux.read_aloud"}

func linuxShellInvalid(s *session) {
	for _, m := range linuxShellMethods {
		s.invalid(m)
	}
	for _, p := range []string{"", "relative/dir", "/" + strings.Repeat("a", 16384)} {
		s.call("linux.open_directory", map[string]any{"path": p})
	}
	s.call("linux.open_directory", map[string]any{"path": "relative", "other": 1})
	s.call("linux.open_directory", []any{"relative"})
	// Every one of these fails external_url_is_safe, so no opener is started.
	for _, u := range []string{"", "http://example.com/", "https://", "https:///path", "https://user:pw@example.com/", "https://user@example.com/", "javascript:alert(1)", "file:///etc/passwd", "https://exa mple.com/", "https://example.com/\"q", "https://example.com/a|b", "https://example.com/<x>", "https://example.com/\\x", "ftp://example.com/", "https://example.com/" + strings.Repeat("a", 4096), "HTTPS://EXAMPLE.COM/"} {
		s.call("linux.open_url", map[string]any{"url": u})
	}
	s.call("linux.open_url", map[string]any{"url": "http://example.com/", "other": 1})
	s.call("linux.read_aloud", map[string]any{"text": strings.Repeat("a", 70000)})
	s.call("linux.read_aloud", map[string]any{"text": "apple", "other": 1})
}

func linuxShellReadAloud(s *session) {
	for _, text := range []string{"apple", "Hello world", "苹果", "", "apple 苹果"} {
		s.call("linux.read_aloud", map[string]any{"text": text})
	}
}
