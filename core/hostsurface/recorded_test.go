package hostsurface

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"msime/core/base/hostplatform"
	"msime/core/base/sjson"
	"msime/core/edition"
)

// hostsurfaceRustFieldOrder is the declaration order of the Rust HostCapabilities fields (host_surface.rs:213-514), which serde_json::to_string follows and MarshalJSON must follow too.
var hostsurfaceRustFieldOrder = strings.Fields(`platform mobile_settings korean_romaja restart_input_method panel_windows ime_mode_scope app_input_mode_rules vim_mode_apps typing_statistics fuzzy_pinyin system_fonts window_chrome floating_toolbar floating_toolbar_appearance floating_toolbar_components floating_toolbar_handwriting floating_toolbar_voice floating_toolbar_input_scheme floating_toolbar_idle_behavior mode_switch_shortcuts panel_shortcuts number_row_selection voice_capture_devices candidate_font_controls candidate_preedit_font candidate_page_number app_logo traditional_chinese_variants candidate_row_colors candidate_selection_appearance candidate_border_color candidate_number_color candidate_window_scale candidate_window_opacity candidate_corner_radius candidate_padding candidate_item_geometry candidate_follow_cursor voice_commit_mode shuangpin_preedit shuangpin_keymap_hint character_width maintenance_shortcuts fullwidth_chord toggle_hotkey_chords voice_provider_settings voice_punctuation voice_stream_preedit voice_space_lock_switch voice_cue_switches voice_capture_backends english_suggestions english_online_candidates helpcode_shift_entry helpcode_trigger_key skin_directory_import candidate_skin_editor fixed_candidate_page_size max_candidate_page_size fixed_ai_candidate_limit fixed_effect_intensity fixed_candidate_layout touch_toolbar_components touch_toolbar_tools touch_keyboard_height touch_keyboard_spacing candidate_english_font ai_provider_credentials ai_generation community_contribution input_mode_hud input_mode_status_item expand_candidates surface_themes_follow vocabulary_review wordbook_packs read_aloud symbol_set_packs script_plugins key_sound plugin_triggers music typing_effects caps_lock_punctuation caps_lock_language_switch shift_letter_entry_switch quick_phrase_candidates caret_edit_suffix next_word_prediction japanese_toggle_shortcut trilingual_cycle tab_page_paging_switches mixed_input_minimum_prefix os_version arch kernel_version desktop_session input_method_framework device_model candidate_panel_limit input_schemes edition helpcode_schemas`)

// hostsurfaceEdition is the edition with id from the embedded table.
func hostsurfaceEdition(t *testing.T, id string) *edition.Edition {
	t.Helper()
	e := edition.ByID(id)
	if e == nil {
		t.Fatalf("no %s edition", id)
	}
	return e
}

// hostsurfaceTopLevelKeys are the member names of a JSON object in the order they appear.
func hostsurfaceTopLevelKeys(t *testing.T, text []byte) []string {
	t.Helper()
	var keys []string
	depth := 0
	inString, escaped := false, false
	start := -1
	for i, c := range text {
		switch {
		case inString:
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inString = false
				// A string at depth 1 followed by a colon is a member name.
				if depth == 1 && i+1 < len(text) && text[i+1] == ':' {
					keys = append(keys, string(text[start+1:i]))
				}
			}
		case c == '"':
			inString, start = true, i
		case c == '{' || c == '[':
			depth++
		case c == '}' || c == ']':
			depth--
		}
	}
	return keys
}

// Every field filled, so every member appears: the written order is the Rust declaration order, and the values survive a round trip.
func TestHostsurfaceCapabilitiesKeepTheRustFieldOrder(t *testing.T) {
	capabilities := ForPlatform(hostplatform.Android)
	text := func(value string) *string { return &value }
	limit := PanelLimitKimpanel
	capabilities.FixedCandidatePageSize = hostsurfaceSome(9)
	capabilities.FixedEffectIntensity = hostsurfaceSome(50)
	capabilities.FixedAICandidateLimit = hostsurfaceSome(3)
	capabilities.FixedCandidateLayout = ForPlatform(hostplatform.IOS).FixedCandidateLayout
	capabilities.OSVersion, capabilities.Arch, capabilities.KernelVersion = text("15"), text("aarch64"), text("7.0.0")
	capabilities.DesktopSession, capabilities.InputMethodFramework, capabilities.DeviceModel = text("KDE (x11)"), text("Fcitx5"), text("Synthetic \"Model\"")
	capabilities.CandidatePanelLimit = &limit
	capabilities.NarrowToEdition(hostsurfaceEdition(t, "wubi"))
	encoded, err := sjson.Marshal(capabilities)
	if err != nil {
		t.Fatal(err)
	}
	if keys := hostsurfaceTopLevelKeys(t, encoded); !slices.Equal(keys, hostsurfaceRustFieldOrder) {
		t.Fatalf("member order\n%v\nwant\n%v", keys, hostsurfaceRustFieldOrder)
	}
	if !bytes.HasPrefix(encoded, []byte(`{"platform":"android","mobile_settings":true,"korean_romaja":false,`)) {
		t.Fatalf("prefix %s", encoded[:80])
	}
	var back HostCapabilities
	if err := sjson.Unmarshal(encoded, &back); err != nil {
		t.Fatal(err)
	}
	again, err := sjson.Marshal(back)
	if err != nil || !bytes.Equal(again, encoded) {
		t.Fatalf("round trip: %v\n%s\n%s", err, again, encoded)
	}
	// A platform outside the enum has no serde name.
	if _, err := sjson.Marshal(HostCapabilities{}); err == nil {
		t.Fatal("the zero platform marshals")
	}
}

// hostsurfaceRecordedStep is one recorded call of a Rust session (core/internal/difftest/fixture.go).
type hostsurfaceRecordedStep struct {
	Method   string `json:"method"`
	Params   any    `json:"params"`
	Envelope struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
		Value any    `json:"value"`
	} `json:"envelope"`
}

// hostsurfaceRecordedSteps reads every step of method with a string parameter from the P2 corpus the Rust host-bridge recorded (testdata/difftest/p2/<goos>/<family>.*.jsonl). The methods are pure, so the sessions of every recording platform are used whatever this test runs on.
func hostsurfaceRecordedSteps(t *testing.T, family, method string) []hostsurfaceRecordedStep {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("..", "..", "testdata", "difftest", "p2", "*", family+".*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var steps []hostsurfaceRecordedStep
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		scanner := bufio.NewScanner(bytes.NewReader(data))
		scanner.Buffer(nil, 16<<20)
		for scanner.Scan() {
			line := scanner.Bytes()
			if !bytes.Contains(line, []byte(`"method":"`+method+`"`)) {
				continue
			}
			var step hostsurfaceRecordedStep
			if err := sjson.Unmarshal(line, &step); err != nil {
				t.Fatalf("%s: %v", file, err)
			}
			if _, ok := step.Params.(string); ok && step.Method == method {
				steps = append(steps, step)
			}
		}
		if err := scanner.Err(); err != nil {
			t.Fatal(err)
		}
	}
	if len(steps) == 0 {
		t.Fatalf("no recorded %s step in testdata/difftest/p2", method)
	}
	return steps
}

// hostsurfaceSorted is value written as serde_json::to_value writes it: through a map, so with sorted keys.
func hostsurfaceSorted(t *testing.T, value any) string {
	t.Helper()
	text, err := sjson.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var generic any
	if err := sjson.Unmarshal(text, &generic); err != nil {
		t.Fatal(err)
	}
	sorted, err := sjson.Marshal(generic)
	if err != nil {
		t.Fatal(err)
	}
	return string(sorted)
}

// The capabilities host-api's host_capabilities answered for each recorded platform name (crates/host-api/src/ffi/host.rs:166-186), and its errors, are what ForPlatform and hostplatform.Parse give.
func TestHostsurfaceCapabilitiesMatchTheRecordedRustAnswers(t *testing.T) {
	seen := map[string]bool{}
	for _, step := range hostsurfaceRecordedSteps(t, "hostopts", "host_capabilities") {
		name := step.Params.(string)
		platform, err := hostplatform.Parse(name)
		if !step.Envelope.OK {
			if err == nil || err.Error() != step.Envelope.Error {
				t.Fatalf("%q: got %v, recorded %q", name, err, step.Envelope.Error)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%q: %v", name, err)
		}
		if got, want := hostsurfaceSorted(t, ForPlatform(platform)), hostsurfaceSorted(t, step.Envelope.Value); got != want {
			t.Fatalf("%q:\n got  %s\n want %s", name, got, want)
		}
		seen[name] = true
	}
	if !seen["macos"] || !seen["linux"] {
		t.Fatalf("recorded platforms %v", seen)
	}
}

// The document host-api's parse_surface_route answered for each recorded route (crates/host-api/src/ffi/host.rs:140-163), and its errors, are what ParseSurfaceRoute, AsArg, the serde form and Panel give.
func TestHostsurfaceSurfaceRoutesMatchTheRecordedRustAnswers(t *testing.T) {
	for _, step := range hostsurfaceRecordedSteps(t, "pure", "parse_surface_route") {
		value := step.Params.(string)
		route, err := ParseSurfaceRoute(value)
		if !step.Envelope.OK {
			if err == nil || err.Error() != step.Envelope.Error {
				t.Fatalf("%q: got %v, recorded %q", value, err, step.Envelope.Error)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%q: %v", value, err)
		}
		document := map[string]any{"route": route.AsArg(), "surface": route}
		if panel, ok := route.Panel(); ok {
			document["panel"] = map[string]any{"label": panel.Label, "query": panel.Query, "title": panel.Title, "width": panel.Width, "height": panel.Height}
		}
		if got, want := hostsurfaceSorted(t, document), hostsurfaceSorted(t, step.Envelope.Value); got != want {
			t.Fatalf("%q:\n got  %s\n want %s", value, got, want)
		}
	}
}
