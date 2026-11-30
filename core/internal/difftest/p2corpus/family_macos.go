package main

import "strings"

// The macOS family: the macos.* methods of crates/settings-host and its dictionary.* overrides. The openers (macos.open_directory, macos.open_input_source_settings), the readers of the installed input method and the user's defaults (macos.enabled_input_modes, macos.shuangpin_keymap_legacy) get only params their registration refuses; macos.application_info reads a fabricated bundle below HOME and macos.application_names looks up identifiers no application has. dictionary.settings and dictionary.sync wake the installed input method only once a write raises the quiesce lease, so they are called with HostOptions documents they refuse before that. macos.on_device_translation_languages and macos.open_translation_language_settings take no params they could refuse (any call reads the user's defaults or opens System Settings), so they are not recorded.
func init() {
	register(family{
		name:    "macos",
		goos:    []string{"darwin"},
		methods: func(string) []string { return macosMethods },
		sessions: func(string) []spec {
			return []spec{{setup: macosSeed, run: macosCalls}, {run: macosInvalid}}
		},
	})
}

var macosMethods = []string{
	"macos.open_directory", "macos.open_input_source_settings", "macos.enabled_input_modes", "macos.shuangpin_keymap_legacy", "macos.application_info", "macos.application_names",
	"dictionary.settings", "dictionary.sync",
}

const macosInfoPlist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
%s</dict>
</plist>
`

func macosPlist(entries string) []byte {
	return []byte(strings.Replace(macosInfoPlist, "%s", entries, 1))
}

// macosSeed fabricates applications below HOME: one with an identifier and a name, one with an identifier only, one without an identifier, and a folder that is no bundle.
func macosSeed(sb *sandbox) error {
	files := []struct {
		rel  string
		data []byte
	}{
		{"Apps/Named.app/Contents/Info.plist", macosPlist("\t<key>CFBundleIdentifier</key>\n\t<string>app.msime.p2corpus.named</string>\n\t<key>CFBundleName</key>\n\t<string>P2 Named</string>\n\t<key>CFBundleDisplayName</key>\n\t<string>P2 显示名</string>\n\t<key>CFBundlePackageType</key>\n\t<string>APPL</string>\n")},
		{"Apps/Bare.app/Contents/Info.plist", macosPlist("\t<key>CFBundleIdentifier</key>\n\t<string>app.msime.p2corpus.bare</string>\n")},
		{"Apps/NoIdentifier.app/Contents/Info.plist", macosPlist("\t<key>CFBundleName</key>\n\t<string>No Identifier</string>\n")},
		{"Apps/Folder/readme.txt", []byte("not a bundle\n")},
	}
	for _, f := range files {
		if err := sb.write(f.rel, f.data, 0o600); err != nil {
			return err
		}
	}
	return sb.write("options/empty.json", []byte("{}"), 0o600)
}

func macosCalls(s *session) {
	for _, app := range []string{"Apps/Named.app", "Apps/Bare.app", "Apps/NoIdentifier.app", "Apps/Folder", "Apps/Missing.app"} {
		s.call("macos.application_info", map[string]any{"path": s.path(app)})
	}
	for _, ids := range [][]string{{}, {"app.msime.p2corpus.none", "app.msime.p2corpus.none", ""}, {strings.Repeat("a", 300)}, strings.Split(strings.TrimSuffix(strings.Repeat("app.msime.p2corpus.none.x,", 70), ","), ",")} {
		s.call("macos.application_names", map[string]any{"bundle_identifiers": ids})
	}
	listing := map[string]any{"operation": "list", "offset": 0, "limit": 100}
	for _, options := range []string{s.path("options/missing.json"), s.path("options/empty.json")} {
		s.call("dictionary.settings", map[string]any{"host_options": options, "action": listing})
		s.call("dictionary.sync", map[string]any{"host_options": options, "account_directory": s.path("account"), "action": map[string]any{"operation": "status"}})
	}
}

func macosInvalid(s *session) {
	for _, m := range macosMethods {
		s.invalid(m)
	}
	for _, p := range []string{"", "relative/dir", "/" + strings.Repeat("a", 16384)} {
		s.call("macos.open_directory", map[string]any{"path": p})
		s.call("macos.application_info", map[string]any{"path": p})
	}
	s.call("macos.open_directory", map[string]any{"path": "relative", "other": 1})
	s.call("macos.open_directory", []any{"relative"})
	s.call("macos.application_info", map[string]any{"path": "/x", "other": 1})
	s.call("macos.application_names", map[string]any{"bundle_identifiers": "x"})
	s.call("macos.application_names", map[string]any{"bundle_identifiers": []any{1}})
	s.call("macos.application_names", map[string]any{"bundle_identifiers": []string{}, "other": 1})
	s.call("dictionary.settings", map[string]any{"host_options": "relative.json", "action": map[string]any{"operation": "list"}})
	s.call("dictionary.settings", map[string]any{"action": map[string]any{"operation": "list"}})
	s.call("dictionary.settings", map[string]any{"host_options": "/x.json", "action": map[string]any{}, "extra": 1})
	s.call("dictionary.sync", map[string]any{"host_options": "/x.json", "account_directory": "account", "action": map[string]any{"operation": "status"}})
	s.call("dictionary.sync", map[string]any{"host_options": "/x.json", "action": map[string]any{"operation": "status"}})
	s.call("dictionary.sync", map[string]any{"host_options": "/x.json", "account_directory": "/" + strings.Repeat("a", 16385), "action": map[string]any{"operation": "status"}})
}
