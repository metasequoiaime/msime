package router

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"msime/core/wire"
)

// withTable replaces the generated table and the GOOS routes resolve for until the test ends.
func withTable(t *testing.T, table map[string]Route, goos string) {
	t.Helper()
	savedTable, savedGOOS := generated, hostGOOS
	generated, hostGOOS = table, goos
	t.Cleanup(func() { generated, hostGOOS = savedTable, savedGOOS })
}

func goEcho(c *wire.Core) {
	c.Handle(wire.Method{Name: "echo"}, func(_ context.Context, p json.RawMessage) (any, error) {
		return map[string]any{"from": "go", "params": p}, nil
	})
}

func TestRoutesResolvePerGOOS(t *testing.T) {
	table := map[string]Route{
		"echo":  {State: Go, GOOS: []string{"linux"}},
		"desk":  {State: Shadow, GOOS: []string{"darwin", "linux", "windows"}},
		"plain": {State: Rust, GOOS: []string{"windows"}},
	}
	for goos, want := range map[string]State{"linux": Go, "darwin": Rust, "ios": Rust, "android": Rust, "windows": Rust} {
		if got := table["echo"].On(goos); got != want {
			t.Errorf("echo on %s = %s, want %s", goos, got, want)
		}
	}
	if table["plain"].On("linux") != Rust || table["desk"].On("darwin") != Shadow || table["desk"].On("ios") != Rust {
		t.Fatal("Route.On")
	}

	// On a GOOS a go route excludes, it resolves to rust and needs no handler.
	withTable(t, table, "ios")
	r := newRouter(t, newRust(wire.Options{}), Options{})
	if r.State("echo") != Rust || r.State("desk") != Rust {
		t.Fatalf("on ios: echo %s, desk %s", r.State("echo"), r.State("desk"))
	}
	if got := value[map[string]any](t, r, "echo", "x"); got["from"] != "rust" {
		t.Fatalf("echo on ios = %v", got)
	}
	// MSIME_CORE_ROUTE overrides everything, the GOOS filter too.
	t.Setenv(EnvRoute, "echo=go")
	forced := newRouter(t, newRust(wire.Options{}), Options{Register: goEcho})
	if forced.State("echo") != Go {
		t.Fatalf("the env did not force echo to go on ios: %s", forced.State("echo"))
	}
	t.Setenv(EnvRoute, "")
	// Options.Routes overrides the table whatever its goos.
	if o := newRouter(t, newRust(wire.Options{}), Options{Register: goEcho, Routes: map[string]State{"echo": Go}}); o.State("echo") != Go {
		t.Fatal("Options.Routes did not apply on ios")
	}

	// Where a route applies, a go route without a handler is refused.
	withTable(t, table, "linux")
	if _, err := phase2FirstRustFixtureNew(newRust(wire.Options{}), Options{}); err == nil || !strings.Contains(err.Error(), "no handler") {
		t.Fatalf("a go route on linux without a handler: %v", err)
	}
	r = newRouter(t, newRust(wire.Options{}), Options{Register: func(c *wire.Core) {
		goEcho(c)
		c.Handle(wire.Method{Name: "desk"}, func(context.Context, json.RawMessage) (any, error) { return 1, nil })
	}})
	if r.State("echo") != Go || r.State("desk") != Shadow {
		t.Fatalf("on linux: echo %s, desk %s", r.State("echo"), r.State("desk"))
	}
	if got := value[map[string]any](t, r, "echo", "x"); got["from"] != "go" {
		t.Fatalf("echo on linux = %v", got)
	}
}

func TestGeneratedTableKeepsMobileRustExceptPlatformMigrations(t *testing.T) {
	valid := map[string]bool{"android": true, "darwin": true, "ios": true, "linux": true, "ohos": true, "windows": true}
	for name, rt := range Generated() {
		for _, g := range rt.GOOS {
			if !valid[g] {
				t.Errorf("%s names goos %q", name, g)
			}
		}
		if name == "emoji_catalog_request" {
			if rt.On("ios") != Go || rt.On("android") != Rust || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected emoji catalog routes", name)
			}
			continue
		}
		if name == "english_completions_request" {
			if rt.On("ios") != Go || rt.On("android") != Rust || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected platform routes", name)
			}
			continue
		}
		if name == "pronunciation_request" {
			if rt.On("ios") != Go || rt.On("android") != Rust || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected platform routes", name)
			}
			continue
		}
		if name == "candidate_gloss_request" {
			if rt.On("ios") != Go || rt.On("android") != Rust || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected platform routes", name)
			}
			continue
		}
		if name == "dictionary_hans_entries" {
			if rt.On("ios") != Go || rt.On("android") != Rust || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected platform routes", name)
			}
			continue
		}
		if name == "dictionary_import_entries" {
			if rt.On("ios") != Go || rt.On("android") != Rust || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected platform routes", name)
			}
			continue
		}
		if name == "gloss_breakdown_request" {
			if rt.On("ios") != Go || rt.On("android") != Rust || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected platform routes", name)
			}
			continue
		}
		if name == "learned_translation_request" {
			if rt.On("ios") != Go || rt.On("android") != Rust || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected platform routes", name)
			}
			continue
		}
		if name == "translation_gloss_save" {
			if rt.On("ios") != Go || rt.On("android") != Rust || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected platform routes", name)
			}
			continue
		}
		if name == "desktop_clipboard_history" {
			if rt.On("ios") != Rust || rt.On("android") != Rust || rt.On("darwin") != Go || rt.On("linux") != Go {
				t.Errorf("%s has unexpected platform routes", name)
			}
			continue
		}
		if name == "typing_statistics" || name == "typing_statistics_enabled" {
			if rt.On("ios") != Go || rt.On("ohos") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected typing-statistics routes", name)
			}
			continue
		}
		if name == "input.resource_packs" {
			if rt.On("ios") != Rust || rt.On("android") != Rust || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Rust {
				t.Errorf("%s has unexpected platform routes", name)
			}
			continue
		}
		if name == "resource_pack_verify" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected resource pack verify routes", name)
			}
			continue
		}
		if name == "resource_pack_remove" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected resource pack remove routes", name)
			}
			continue
		}
		if name == "resource_pack_adopt" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected resource pack adopt routes", name)
			}
			continue
		}
		if name == "account_harmony_settings_export" || name == "account_harmony_settings_apply" {
			if rt.On("ohos") != Go || rt.On("android") != Rust || rt.On("ios") != Rust {
				t.Errorf("%s has unexpected HarmonyOS routes", name)
			}
			continue
		}
		if name == "account_ios_settings_export" || name == "account_ios_settings_apply" {
			if rt.On("ios") != Go || rt.On("android") != Rust {
				t.Errorf("%s has unexpected iOS routes", name)
			}
			continue
		}
		if name == "account_settings_export" || name == "account_settings_apply" {
			if rt.On("android") != Go || rt.On("ios") != Rust {
				t.Errorf("%s has unexpected Android routes", name)
			}
			continue
		}
		if name == "resource_pack_check_grammar_updates" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected platform routes", name)
			}
			continue
		}
		if name == "resource_pack_install" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected platform routes", name)
			}
			continue
		}
		if name == "voice_local_model_cancel" || name == "voice_local_model_install" || name == "voice_local_model_remove" || name == "voice_local_models" {
			if rt.On("ios") != Go || rt.On("ohos") != Rust || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected local voice model routes", name)
			}
			continue
		}
		if name == "voice_model_setting_check" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected voice model setting routes", name)
			}
			continue
		}
		if name == "voice_websocket_endpoint" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected voice websocket endpoint routes", name)
			}
			continue
		}
		if name == "account_gloss" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected account gloss routes", name)
			}
			continue
		}
		if name == "diagnostic_bundle" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected diagnostic bundle routes", name)
			}
			continue
		}
		if name == "load_preferences" || name == "try_load_preferences" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("ohos") != Rust || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected load preferences routes", name)
			}
			continue
		}
		if name == "recover_preferences" || name == "repair_preferences" || name == "restore_default_preferences" || name == "save_preferences" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("ohos") != Rust || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected restore preferences routes", name)
			}
			continue
		}
		if name == "settings_dictionary" {
			if rt.On("ios") != Rust || rt.On("android") != Rust || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected desktop routes", name)
			}
			continue
		}
		if name == "dictionary_validate" {
			if rt.On("ios") != Go || rt.On("android") != Rust || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected dictionary validation routes", name)
			}
			continue
		}
		if name == "cloud_sync" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("ohos") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected routes", name)
			}
			continue
		}
		if name == "dictionary" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("ohos") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected routes", name)
			}
			continue
		}
		if name == "plugins" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("ohos") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected routes", name)
			}
			continue
		}
		if name == "events.watch" || name == "events.unwatch" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("ohos") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected routes", name)
			}
			continue
		}
		if name == "snapshot_restore" || name == "debug.echo" || name == "debug.progress" || name == "debug.host_call" || name == "debug.cancel_probe" || name == "ai_skin_cancel" || name == "ai_skin_generate" || name == "ai_skin_job" || name == "cloud_dictionary" || name == "community" || name == "dictionary_sync" || name == "relay_cloud_clipboard" || name == "relay_cloud_clipboard_exchange" || name == "user_words_mirror" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("ohos") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected routes", name)
			}
			continue
		}
		if name == "candidate_skin_editor" {
			if rt.On("ios") != Rust || rt.On("android") != Rust || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected desktop routes", name)
			}
			continue
		}
		if name == "app_theme_catalog" || name == "resolve_app_theme" || name == "resolve_theme" || name == "theme_catalog" {
			if rt.On("ios") != Go || rt.On("ohos") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected theme routes", name)
			}
			continue
		}
		if name == "default_preferences" || name == "text_trackpad_options" || name == "toggle_hotkey_chords" || name == "touch_quick_symbols" {
			if rt.On("ios") != Go || rt.On("ohos") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected preference routes", name)
			}
			continue
		}
		if name == "check_toggle_hotkey" || name == "host_capabilities" || name == "parse_surface_route" || name == "read_aloud_text" || name == "translation_endpoint_issue" || name == "voice_credential_issue" || name == "voice_endpoint_issue" || name == "voice_hotword_correct" || name == "voice_normalize_numbers" || name == "voice_punctuation" {
			if rt.On("ios") != Go || rt.On("ohos") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected pure routes", name)
			}
			continue
		}
		if name == "nine_key_shuangpin_layout" || name == "shuangpin_key_hints" || name == "shuangpin_zero_initials" {
			if rt.On("ios") != Go || rt.On("ohos") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected shuangpin routes", name)
			}
			continue
		}
		if name == "convert_to_traditional" || name == "simplified_to_traditional" {
			if rt.On("ios") != Go || rt.On("ohos") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected conversion routes", name)
			}
			continue
		}
		if name == "common_phrases" {
			if rt.On("ios") != Go || rt.On("ohos") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected common-phrases routes", name)
			}
			continue
		}
		if name == "language_cycle" {
			if rt.On("ios") != Go || rt.On("ohos") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected language-cycle routes", name)
			}
			continue
		}
		if name == "markdown_to_html" {
			if rt.On("ios") != Go || rt.On("ohos") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected Markdown routes", name)
			}
			continue
		}
		if name == "world_clock" {
			if rt.On("ios") != Go || rt.On("ohos") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected world-clock routes", name)
			}
			continue
		}
		if name == "notice_dismiss" || name == "notices" {
			if rt.On("ios") != Go || rt.On("ohos") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected notice routes", name)
			}
			continue
		}
		if name == "mobile_voice_policy" || name == "mobile_voice_polish_status" || name == "mobile_voice_status" {
			if rt.On("ios") != Go || rt.On("ohos") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected mobile voice status routes", name)
			}
			continue
		}
		if name == "format_translation_gloss" || name == "parse_ai_response" || name == "parse_ai_translation_response" || name == "parse_custom_translation_response" || name == "parse_niutrans_translation_response" || name == "parse_tencent_translation_response" {
			if rt.On("ios") != Go || rt.On("ohos") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected mobile parser routes", name)
			}
			continue
		}
		if name == "ai_endpoint_check" {
			if rt.On("ios") != Go || rt.On("ohos") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected mobile endpoint routes", name)
			}
			continue
		}
		if name == "cloud_request_url" {
			if rt.On("ios") != Go || rt.On("ohos") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected mobile cloud URL routes", name)
			}
			continue
		}
		if name == "custom_translation_plan" {
			if rt.On("ios") != Go || rt.On("ohos") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected translation-plan routes", name)
			}
			continue
		}
		if name == "voice_provider_catalog" {
			if rt.On("ios") != Go || rt.On("ohos") != Rust || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected iOS/HarmonyOS routes", name)
			}
			continue
		}
		if name == "load_clipboard_history" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected clipboard load routes", name)
			}
			continue
		}
		if name == "remove_clipboard_history" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected clipboard removal routes", name)
			}
			continue
		}
		if name == "snapshot_version" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected snapshot version routes", name)
			}
			continue
		}
		if name == "snapshot_queue" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected snapshot queue routes", name)
			}
			continue
		}
		if name == "snapshot_inspect" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected snapshot inspect routes", name)
			}
			continue
		}
		if name == "skin_toolbar_image_layout" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected skin toolbar image routes", name)
			}
			continue
		}
		if name == "skin_toolbar_stylesheet" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected skin stylesheet routes", name)
			}
			continue
		}
		if name == "skin_resource" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected skin resource routes", name)
			}
			continue
		}
		if name == "skin_package" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected skin package routes", name)
			}
			continue
		}
		if name == "skin_import" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected skin import routes", name)
			}
			continue
		}
		if name == "skin_delete" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected skin delete routes", name)
			}
			continue
		}
		if name == "skin.catalog" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected skin catalog routes", name)
			}
			continue
		}
		if name == "custom_skin_library" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected custom skin routes", name)
			}
			continue
		}
		if name == "community_skin_install" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected community skin install routes", name)
			}
			continue
		}
		if name == "community_resource_library" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected community resource routes", name)
			}
			continue
		}
		if name == "community_moderation" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected community moderation routes", name)
			}
			continue
		}
		if name == "cloud_clipboard_webdav_probe" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected WebDAV probe routes", name)
			}
			continue
		}
		if name == "personal_dictionary_request" {
			if rt.On("ios") != Go || rt.On("android") != Rust {
				t.Errorf("%s has unexpected personal dictionary routes", name)
			}
			continue
		}
		if name == "personal_dictionary_sync" {
			if rt.On("ios") != Go || rt.On("android") != Go {
				t.Errorf("%s has unexpected personal dictionary sync routes", name)
			}
			continue
		}
		if name == "ai_provider_catalog" {
			if rt.On("ios") != Go || rt.On("ohos") != Rust || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected iOS/HarmonyOS routes", name)
			}
			continue
		}
		if name == "ai_provider_update" || name == "voice_provider_update" {
			if rt.On("ios") != Go || rt.On("ohos") != Rust || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected iOS/HarmonyOS routes", name)
			}
			continue
		}
		if name == "skin_catalog" {
			if rt.On("ios") != Go || rt.On("ohos") != Rust || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected iOS/HarmonyOS routes", name)
			}
			continue
		}
		if name == "resource_packs" {
			if rt.On("ios") != Go || rt.On("ohos") != Rust || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected iOS/HarmonyOS routes", name)
			}
			continue
		}
		if name == "resource_pack_cancel" {
			if rt.On("ios") != Go || rt.On("ohos") != Rust || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected iOS/HarmonyOS routes", name)
			}
			continue
		}
		if name == "resource_pack_install" {
			if rt.On("ios") != Go || rt.On("ohos") != Rust || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected iOS/HarmonyOS routes", name)
			}
			continue
		}
		if name == "export_settings" || name == "import_settings" || name == "telemetry_consent" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected settings document routes", name)
			}
			continue
		}
		if name == "ai_http_request" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected AI HTTP routes", name)
			}
			continue
		}
		if name == "candidate_color_update" || name == "cross_commit_spacing" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected candidate color routes", name)
			}
			continue
		}
		if name == "account_name" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected account name routes", name)
			}
			continue
		}
		if name == "ai_translation_http_request" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected AI translation HTTP routes", name)
			}
			continue
		}
		if name == "niutrans_translation_http_request" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected NiuTrans translation routes", name)
			}
			continue
		}
		if name == "tencent_translation_http_request" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected Tencent translation routes", name)
			}
			continue
		}
		if name == "aliyun_translation" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected Aliyun translation routes", name)
			}
			continue
		}
		if name == "custom_translation_http_request" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected custom translation HTTP routes", name)
			}
			continue
		}
		if name == "doubao_auth_headers" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected Doubao auth routes", name)
			}
			continue
		}
		if name == "mcp_status" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected MCP status routes", name)
			}
			continue
		}
		if name == "mcp_install" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected MCP install routes", name)
			}
			continue
		}
		if name == "personal_wordbook_add" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected personal wordbook add routes", name)
			}
			continue
		}
		if name == "key_sound_pack" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected key sound pack routes", name)
			}
			continue
		}
		if name == "music_pack" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected music pack routes", name)
			}
			continue
		}
		if name == "voice_hotwords" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected voice hotwords routes", name)
			}
			continue
		}
		if name == "dictionary_collections" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected dictionary collections routes", name)
			}
			continue
		}
		if name == "dictionary_scel_text" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected SCEL text routes", name)
			}
			continue
		}
		if name == "dictionary_manifest" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected dictionary manifest routes", name)
			}
			continue
		}
		if name == "capture_clipboard_history" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected clipboard capture routes", name)
			}
			continue
		}
		if name == "cloud_clipboard_e2e" {
			if rt.On("ios") != Go || rt.On("android") != Rust {
				t.Errorf("%s has unexpected mobile routes", name)
			}
			continue
		}
		if name == "cloud_clipboard_source" {
			if rt.On("ios") != Go || rt.On("android") != Go {
				t.Errorf("%s has unexpected mobile routes", name)
			}
			continue
		}
		if name == "keyboard_skin_design" {
			if rt.On("ios") != Go || rt.On("android") != Go {
				t.Errorf("%s has unexpected mobile routes", name)
			}
			continue
		}
		if name == "helpcode_schemas" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected mobile routes", name)
			}
			continue
		}
		if name == "client_agent" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("ohos") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected client agent routes", name)
			}
			continue
		}
		if name == "mobile_clipboard_history" {
			if rt.On("ios") != Go || rt.On("android") != Go {
				t.Errorf("%s has unexpected mobile clipboard routes", name)
			}
			continue
		}
		if name == "account" {
			if rt.On("ios") != Go || rt.On("android") != Rust || rt.On("ohos") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected account routes", name)
			}
			continue
		}
		if name == "account_cloud_clipboard" {
			if rt.On("ios") != Go || rt.On("android") != Rust || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected account cloud clipboard routes", name)
			}
			continue
		}
		if name == "update_check" {
			if rt.On("ios") != Rust || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected update check routes", name)
			}
			continue
		}
		if name == "test_api_credential" || name == "providers.test_api_credential" || name == "test_voice_credential" {
			if rt.On("ios") != Go || rt.On("android") != Rust || rt.On("darwin") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected iOS desktop-provider routes", name)
			}
			continue
		}
		if name == "ai_models" || name == "ai_test" || name == "providers.ai_test" || name == "providers.ai_models" || name == "account_chat_cancel" || name == "account_chat_stream" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected mobile provider routes", name)
			}
			continue
		}
		if name == "account_access_token" || name == "ai_skin_plan" || name == "keyboard_skin_trial" || name == "settings.builtin_shuangpin_table" || name == "settings.validate_shuangpin_custom_profile" || name == "support.app_info" || name == "telemetry_begin" || name == "telemetry_clear" || name == "telemetry_end" || name == "telemetry_flush" || name == "telemetry_record_crash" || name == "vocabulary_due_count" || name == "vocabulary_review" || name == "vocabulary.review" {
			if rt.On("ios") != Go || rt.On("android") != Go || rt.On("darwin") != Go || rt.On("linux") != Go || rt.On("windows") != Go {
				t.Errorf("%s has unexpected cross-platform routes", name)
			}
			continue
		}
		if name == "ai_provider_catalog" || name == "ai_provider_update" || name == "ai_translation_http_request" || name == "app_theme_catalog" || name == "check_toggle_hotkey" || name == "common_phrases" || name == "cross_commit_spacing" || name == "dictionary_collections" || name == "default_preferences" || name == "doubao_auth_headers" || name == "format_translation_gloss" || name == "host_capabilities" || name == "keyboard_skin_design" || name == "language_cycle" || name == "list_font_families" || name == "markdown_to_html" || name == "migrate_android_key_layout" || name == "mobile_voice_configuration" || name == "parse_ai_response" || name == "parse_ai_translation_response" || name == "parse_custom_translation_response" || name == "parse_niutrans_translation_response" || name == "parse_surface_route" || name == "parse_tencent_translation_response" || name == "personal_wordbook_drain" || name == "personal_wordbook_merge" || name == "read_aloud_text" || name == "resolve_app_theme" || name == "resolve_font_families" || name == "resolve_theme" || name == "resource_pack_cancel" || name == "resource_packs" || name == "shuangpin_key_hints" || name == "shuangpin_zero_initials" || name == "skin_catalog" || name == "text_trackpad_options" || name == "theme_catalog" || name == "toggle_hotkey_chords" || name == "touch_quick_symbols" || name == "translation_endpoint_issue" || name == "nine_key_shuangpin_layout" || name == "convert_to_traditional" || name == "simplified_to_traditional" || name == "voice_endpoint_issue" || name == "voice_credential_issue" || name == "voice_hotword_correct" || name == "voice_normalize_numbers" || name == "voice_punctuation" || name == "voice_provider_update" {
			if rt.On("ios") != Rust || rt.On("android") != Go {
				t.Errorf("%s has unexpected mobile routes", name)
			}
			continue
		}
		if rt.On("ios") != Rust || rt.On("android") != Rust {
			t.Errorf("%s is not rust on iOS and Android", name)
		}
	}
	// The table lists the settings-host methods the macOS bridge does not describe, for their own GOOS.
	g := Generated()
	if rt := g["linux.run_setup"]; rt.State != Go || strings.Join(rt.GOOS, ",") != "linux" {
		t.Errorf("linux.run_setup = %+v", rt)
	}
	if rt := g["windows.shell_context"]; rt.State != Go || strings.Join(rt.GOOS, ",") != "windows" {
		t.Errorf("windows.shell_context = %+v", rt)
	}
	// Generated returns a copy.
	g["linux.run_setup"].GOOS[0] = "ios"
	if Generated()["linux.run_setup"].GOOS[0] != "linux" {
		t.Error("Generated shares the table's GOOS slices")
	}
}

// hookLog records hook runs and wraps each envelope as {"ok":true,"value":{"by":name,"prev":envelope}}.
type hookLog struct {
	mu   sync.Mutex
	runs []string // name:method:params
}

func (l *hookLog) hook(name, method string, scope Scope) Hook {
	return Hook{Method: method, Scope: scope, Fn: func(_ context.Context, m string, params, envelope []byte) []byte {
		l.mu.Lock()
		l.runs = append(l.runs, name+":"+m+":"+string(params))
		l.mu.Unlock()
		return fmt.Appendf(nil, `{"ok":true,"value":{"by":%q,"prev":%s}}`, name, envelope)
	}}
}

func (l *hookLog) taken() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := l.runs
	l.runs = nil
	return out
}

func TestPostHooksRunInOrderAndReplaceTheEnvelope(t *testing.T) {
	var log hookLog
	rust := newRust(wire.Options{})
	rust.Handle(wire.Method{Name: "plain"}, func(_ context.Context, p json.RawMessage) (any, error) { return "rust plain", nil })
	r := newRouter(t, rust, Options{
		Register: goEcho,
		Routes:   map[string]State{"echo": Go},
		PostHooks: []Hook{
			log.hook("a", "echo", Always),
			log.hook("other", "unrelated", Always),
			log.hook("b", "echo", GoRouted),
			log.hook("c", "echo", Always),
			log.hook("p1", "plain", GoRouted),
			log.hook("p2", "plain", Always),
		},
	})
	// Answered by Go: every hook of echo, in registration order, each on the one before.
	got := callRaw(t, r, "echo", "x")
	want := `{"ok":true,"value":{"by":"c","prev":{"ok":true,"value":{"by":"b","prev":{"ok":true,"value":{"by":"a","prev":{"ok":true,"value":{"from":"go","params":"x"}}}}}}}}`
	if string(got) != want {
		t.Fatalf("echo = %s\nwant %s", got, want)
	}
	if runs := strings.Join(log.taken(), " "); runs != `a:echo:"x" b:echo:"x" c:echo:"x"` {
		t.Fatalf("runs = %s", runs)
	}
	// Answered by the fallback: only scope Always. Empty params reach the hook as null.
	got, err := r.Call(context.Background(), "plain", nil)
	if err != nil || string(got) != `{"ok":true,"value":{"by":"p2","prev":{"ok":true,"value":"rust plain"}}}` {
		t.Fatalf("plain = %s, %v", got, err)
	}
	if runs := strings.Join(log.taken(), " "); runs != "p2:plain:null" {
		t.Fatalf("runs = %s", runs)
	}
	// A method without hooks, and the adapters, pass through untouched.
	if got := callRaw(t, r, "job.result", map[string]uint64{"job": 77}); !bytes.Contains(got, []byte(wire.CodeUnknownJob)) {
		t.Fatalf("job.result = %s", got)
	}
	if runs := log.taken(); len(runs) != 0 {
		t.Fatalf("runs = %v", runs)
	}
}

func TestAPanickingHookLeavesTheInternalFailure(t *testing.T) {
	var log hookLog
	r := newRouter(t, newRust(wire.Options{}), Options{PostHooks: []Hook{
		{Method: "echo", Scope: Always, Fn: func(context.Context, string, []byte, []byte) []byte { panic("hook") }},
		log.hook("after", "echo", Always),
	}})
	got := callRaw(t, r, "echo", "x")
	if string(got) != `{"ok":true,"value":{"by":"after","prev":{"error":"internal runtime failure","ok":false}}}` {
		t.Fatalf("echo = %s", got)
	}
}

func TestShadowRunsOnlyAlwaysHooksOnTheRustEnvelope(t *testing.T) {
	var log hookLog
	var mismatches []Mismatch
	var mu sync.Mutex
	r := newRouter(t, newRust(wire.Options{}), Options{
		Register: func(c *wire.Core) {
			c.Handle(wire.Method{Name: "echo"}, func(_ context.Context, p json.RawMessage) (any, error) {
				return map[string]any{"from": "rust", "params": p}, nil
			})
		},
		Routes:     map[string]State{"echo": Shadow},
		OnMismatch: func(m Mismatch) { mu.Lock(); mismatches = append(mismatches, m); mu.Unlock() },
		PostHooks:  []Hook{log.hook("go", "echo", GoRouted), log.hook("all", "echo", Always)},
	})
	got := callRaw(t, r, "echo", "x")
	if string(got) != `{"ok":true,"value":{"by":"all","prev":{"ok":true,"value":{"from":"rust","params":"x"}}}}` {
		t.Fatalf("shadow echo = %s", got)
	}
	if runs := strings.Join(log.taken(), " "); runs != `all:echo:"x"` {
		t.Fatalf("runs = %s", runs)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(mismatches) != 0 {
		t.Fatalf("the comparison saw a hooked envelope: %+v", mismatches)
	}
}

func waitRuns(t *testing.T, log *hookLog, n int) []string {
	t.Helper()
	var runs []string
	deadline := time.Now().Add(10 * time.Second)
	for len(runs) < n {
		if time.Now().After(deadline) {
			t.Fatalf("%d hook runs, want %d: %v", len(runs), n, runs)
		}
		runs = append(runs, log.taken()...)
		time.Sleep(time.Millisecond)
	}
	return runs
}

func TestSendRunsHooksAndDropsTheResult(t *testing.T) {
	var log hookLog
	rust := newRust(wire.Options{})
	r := newRouter(t, rust, Options{
		Register:  goEcho,
		Routes:    map[string]State{"echo": Go},
		PostHooks: []Hook{log.hook("go", "echo", GoRouted), log.hook("rust", "plain", Always), log.hook("unseen", "quiet", GoRouted)},
	})
	r.Send("echo", []byte(`"x"`))
	if runs := strings.Join(log.taken(), " "); runs != `go:echo:"x"` {
		t.Fatalf("runs after a Go send = %s", runs)
	}
	// The fallback is a Sender, but a hook of scope Always needs its envelope: it is called on a goroutine.
	r.Send("plain", []byte(`1`))
	if runs := strings.Join(waitRuns(t, &log, 1), " "); runs != "rust:plain:1" {
		t.Fatalf("runs after a fallback send = %s", runs)
	}
	if rust.called("plain") != 1 {
		t.Fatalf("plain reached the fallback %d times", rust.called("plain"))
	}
	// Without a hook that applies, the Sender gets it.
	r.Send("quiet", nil)
	rust.mu.Lock()
	sent := strings.Join(rust.sent, " ")
	rust.mu.Unlock()
	if sent != "quiet" {
		t.Fatalf("sent = %s", sent)
	}
}

// resultWhenDone calls job.result until the job is no longer pending and returns the answer.
func resultWhenDone(t *testing.T, r *Router, id uint64) []byte {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		got := callRaw(t, r, "job.result", map[string]uint64{"job": id})
		if !bytes.Contains(got, []byte(wire.CodeJobPending)) {
			return got
		}
		if time.Now().After(deadline) {
			t.Fatalf("job %d never finished", id)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestHooksRunOncePerJobResultOnBothCores(t *testing.T) {
	var log hookLog
	release := make(chan struct{})
	rust := newRust(wire.Options{})
	r := newRouter(t, rust, Options{
		Register: func(c *wire.Core) {
			c.HandleJob(wire.Method{Name: "slow", RequestID: true}, func(j *wire.Job, p json.RawMessage) (any, error) {
				<-release
				return "go slow", nil
			})
		},
		Routes:    map[string]State{"slow": Go},
		PostHooks: []Hook{log.hook("w", "work", Always), log.hook("wgo", "work", GoRouted), log.hook("s1", "slow", GoRouted), log.hook("s2", "slow", Always)},
	})

	// A Rust job: an untagged id, hooks of scope Always on the envelope job.result returns, once.
	s := value[started](t, r, "job.start", map[string]any{"method": "work", "params": map[string]int{"n": 1}})
	if s.Job&GoTag != 0 {
		t.Fatalf("the Rust job's id %d carries the Go tag", s.Job)
	}
	got := resultWhenDone(t, r, s.Job)
	if string(got) != `{"ok":true,"value":{"ok":true,"value":{"by":"w","prev":{"ok":true,"value":"rust work"}}}}` {
		t.Fatalf("Rust job.result = %s", got)
	}
	if runs := strings.Join(log.taken(), " "); runs != `w:work:{"n":1}` {
		t.Fatalf("runs = %s", runs)
	}
	if again := callRaw(t, r, "job.result", map[string]uint64{"job": s.Job}); !bytes.Contains(again, []byte(wire.CodeUnknownJob)) || len(log.taken()) != 0 {
		t.Fatalf("a second job.result = %s", again)
	}

	// A Go job: a tagged id, every hook, and none while job.result answers pending. Its params carry the request_id the Go core filled in.
	g := value[started](t, r, "job.start", map[string]any{"method": "slow", "params": map[string]int{}})
	if g.Job&GoTag == 0 {
		t.Fatalf("the Go job's id %d carries no tag", g.Job)
	}
	if pending := callRaw(t, r, "job.result", map[string]uint64{"job": g.Job}); !bytes.Contains(pending, []byte(wire.CodeJobPending)) {
		t.Fatalf("job.result before the end = %s", pending)
	}
	if runs := log.taken(); len(runs) != 0 {
		t.Fatalf("hooks ran on a pending answer: %v", runs)
	}
	close(release)
	got = resultWhenDone(t, r, g.Job)
	if string(got) != `{"ok":true,"value":{"ok":true,"value":{"by":"s2","prev":{"ok":true,"value":{"by":"s1","prev":{"ok":true,"value":"go slow"}}}}}}` {
		t.Fatalf("Go job.result = %s", got)
	}
	wantParams := fmt.Sprintf(`{"request_id":"job-%d"}`, g.Job)
	if runs := strings.Join(log.taken(), " "); runs != "s1:slow:"+wantParams+" s2:slow:"+wantParams {
		t.Fatalf("runs = %s", runs)
	}
	r.jobsMu.Lock()
	left := len(r.hookedJobs)
	r.jobsMu.Unlock()
	if left != 0 {
		t.Fatalf("%d hooked jobs remembered after their results", left)
	}
}

func TestCancelForgetsAHookedJobUnlessItGoesOn(t *testing.T) {
	var log hookLog
	rust := newRust(wire.Options{})
	detach, running := make(chan struct{}), make(chan struct{})
	rust.Handle(wire.Method{Name: "stubborn", Job: wire.JobAllowed}, func(context.Context, json.RawMessage) (any, error) {
		close(running)
		<-detach
		return "finished anyway", nil
	})
	r := newRouter(t, rust, Options{
		Register: func(c *wire.Core) {
			c.HandleJob(wire.Method{Name: "stoppable"}, func(j *wire.Job, _ json.RawMessage) (any, error) {
				<-j.Context().Done()
				return nil, wire.Fail(wire.CodeCancelled, nil)
			})
		},
		Routes:    map[string]State{"stoppable": Go},
		PostHooks: []Hook{log.hook("x", "stoppable", GoRouted), log.hook("y", "stubborn", Always)},
	})
	g := value[started](t, r, "job.start", map[string]any{"method": "stoppable"})
	if ack := value[map[string]bool](t, r, "job.cancel", map[string]uint64{"job": g.Job}); !ack["cancelled"] {
		t.Fatalf("job.cancel = %v", ack)
	}
	if got := resultWhenDone(t, r, g.Job); bytes.Contains(got, []byte(`"by"`)) {
		t.Fatalf("a cancelled job's result was hooked: %s", got)
	}
	// A job that cannot stop goes on detached and still finishes: its result is hooked, as the Rust core hooks it.
	s := value[started](t, r, "job.start", map[string]any{"method": "stubborn"})
	<-running
	if ack := value[map[string]bool](t, r, "job.cancel", map[string]uint64{"job": s.Job}); ack["cancelled"] || !ack["detached"] {
		t.Fatalf("job.cancel of a running stubborn job = %v", ack)
	}
	close(detach)
	if got := resultWhenDone(t, r, s.Job); !bytes.Contains(got, []byte(`"by":"y"`)) {
		t.Fatalf("a detached job's result = %s", got)
	}
	if runs := strings.Join(log.taken(), " "); runs != "y:stubborn:null" {
		t.Fatalf("runs = %s", runs)
	}
}

// restartable stands in for a fallback whose Rust core restarts under the same transport, issuing job ids from 1 again, and can answer job.result as if a result was evicted.
type restartable struct {
	mu      sync.Mutex
	core    *rustCore
	evicted map[uint64]bool
}

func (f *restartable) current() *rustCore {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.core
}

func (f *restartable) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	if method == "job.result" {
		if id, ok := jobID(params); ok {
			f.mu.Lock()
			gone := f.evicted[id]
			f.mu.Unlock()
			if gone {
				return wire.EncodeErr(wire.Fail(wire.CodeUnknownJob, map[string]any{"job": id})), nil
			}
		}
	}
	return f.current().Call(ctx, method, params)
}

func (f *restartable) Close() error { return f.current().Close() }

func TestEvictionAndRecycledIdsDropTheHook(t *testing.T) {
	var log hookLog
	f := &restartable{core: newRust(wire.Options{}), evicted: map[uint64]bool{}}
	r := newRouter(t, f, Options{PostHooks: []Hook{log.hook("w", "work", Always)}})
	remembered := func() int {
		r.jobsMu.Lock()
		defer r.jobsMu.Unlock()
		return len(r.hookedJobs)
	}

	// An evicted result: job.result answers dispatch_unknown_job, and the job is forgotten without a hook run.
	s := value[started](t, r, "job.start", map[string]any{"method": "work"})
	f.mu.Lock()
	f.evicted[s.Job] = true
	f.mu.Unlock()
	if got := callRaw(t, r, "job.result", map[string]uint64{"job": s.Job}); !bytes.Contains(got, []byte(wire.CodeUnknownJob)) {
		t.Fatalf("evicted job.result = %s", got)
	}
	if remembered() != 0 || len(log.taken()) != 0 {
		t.Fatal("an evicted job stayed remembered or was hooked")
	}
	f.mu.Lock()
	clear(f.evicted)
	f.mu.Unlock()

	// A hooked job whose result nobody took, then a Rust core that restarts and issues the same id to an unhooked job: the stale hook must not follow the id.
	first := value[started](t, r, "job.start", map[string]any{"method": "work"})
	resultWhenDoneOn(t, f.current(), first.Job)
	old := f.current()
	f.mu.Lock()
	f.core = newRust(wire.Options{})
	f.core.Handle(wire.Method{Name: "plain", Job: wire.JobAllowed}, func(context.Context, json.RawMessage) (any, error) { return "plain", nil })
	f.mu.Unlock()
	_ = old.Close()
	// The fresh core counts from 1 again; start plain jobs until it reaches the id the hooked job had.
	again := value[started](t, r, "job.start", map[string]any{"method": "plain"})
	for again.Job < first.Job {
		again = value[started](t, r, "job.start", map[string]any{"method": "plain"})
	}
	if again.Job != first.Job {
		t.Fatalf("the restarted core issued %d, want %d again", again.Job, first.Job)
	}
	if got := resultWhenDone(t, r, again.Job); string(got) != `{"ok":true,"value":{"ok":true,"value":"plain"}}` {
		t.Fatalf("the recycled id's job.result = %s", got)
	}
	if runs := log.taken(); len(runs) != 0 {
		t.Fatalf("a stale hook ran on a recycled id: %v", runs)
	}
}

// resultWhenDoneOn waits on the core's own ring for job id's job.done, leaving its result untaken.
func resultWhenDoneOn(t *testing.T, c *rustCore, id uint64) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for after := uint64(0); ; {
		raw, err := c.Core.Call(context.Background(), "events.poll", fmt.Appendf(nil, `{"after":%d,"max":256,"wait_ms":200}`, after))
		e, perr := wire.ParseEnvelope(raw)
		if err != nil || perr != nil || !e.OK {
			t.Fatalf("events.poll = %s (%v, %v)", raw, err, perr)
		}
		var p wire.Poll
		if err := json.Unmarshal(e.Value, &p); err != nil {
			t.Fatal(err)
		}
		for _, ev := range p.Events {
			if ev.Type == wire.EventJobDone && ev.Job == id {
				return
			}
		}
		after = p.Next
		if time.Now().After(deadline) {
			t.Fatalf("job %d never finished", id)
		}
	}
}

func TestHookedJobsAreBoundedAndForgottenOnClose(t *testing.T) {
	var log hookLog
	r, err := phase2FirstRustFixtureNew(newRust(wire.Options{}), Options{PostHooks: []Hook{log.hook("w", "work", Always)}})
	if err != nil {
		t.Fatal(err)
	}
	start := []byte(`{"method":"work"}`)
	for id := uint64(1); id <= maxHookedJobs+5; id++ {
		r.noteJobStart(toFallback, start, fmt.Appendf(nil, `{"ok":true,"value":{"job":%d,"cancellable":true}}`, id))
	}
	r.noteJobStart(toCore, start, fmt.Appendf(nil, `{"ok":true,"value":{"job":%d,"cancellable":true}}`, GoTag|1))
	r.jobsMu.Lock()
	n := len(r.hookedJobs)
	_, oldest := r.hookedJobs[5]
	_, kept := r.hookedJobs[6]
	_, goKept := r.hookedJobs[GoTag|1]
	r.jobsMu.Unlock()
	if n != maxHookedJobs+1 || oldest || !kept || !goKept {
		t.Fatalf("%d remembered, oldest %v, 6th %v, Go %v", n, oldest, kept, goKept)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	r.jobsMu.Lock()
	n = len(r.hookedJobs)
	r.jobsMu.Unlock()
	if n != 0 {
		t.Fatalf("%d hooked jobs remembered after Close", n)
	}
}

func TestNewRefusesMalformedHooksAndIdentity(t *testing.T) {
	fn := func(_ context.Context, _ string, _, e []byte) []byte { return e }
	for name, opts := range map[string]Options{
		"adapter":  {PostHooks: []Hook{{Method: "job.result", Fn: fn}}},
		"no name":  {PostHooks: []Hook{{Fn: fn}}},
		"no fn":    {PostHooks: []Hook{{Method: "echo"}}},
		"scope":    {PostHooks: []Hook{{Method: "echo", Scope: 7, Fn: fn}}},
		"identity": {Identity: &Identity{}},
	} {
		if _, err := phase2FirstRustFixtureNew(newRust(wire.Options{}), opts); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestIdentityOverridesDescribe(t *testing.T) {
	rust := newRust(wire.Options{})
	want, _ := rust.Core.Call(context.Background(), "dispatch.describe", nil)

	// An identity the fallback already reports keeps its envelope byte for byte.
	same := newRouter(t, rust, Options{Identity: &Identity{Platform: "test"}})
	if got := callRaw(t, same, "dispatch.describe", nil); !bytes.Equal(got, want) {
		t.Fatalf("describe with a matching identity = %s, want %s", got, want)
	}

	one := 1
	r := newRouter(t, newRust(wire.Options{}), Options{Identity: &Identity{SettingsHost: &one, Platform: "macos"}})
	one = 2 // New copied it
	got := callRaw(t, r, "dispatch.describe", nil)
	var gotTop, wantTop map[string]json.RawMessage
	if err := json.Unmarshal(got, &gotTop); err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal(want, &wantTop)
	var gotValue, wantValue map[string]json.RawMessage
	_ = json.Unmarshal(gotTop["value"], &gotValue)
	_ = json.Unmarshal(wantTop["value"], &wantValue)
	if string(gotValue["settings_host"]) != "1" || string(gotValue["platform"]) != `"macos"` {
		t.Fatalf("identity members = %s, %s", gotValue["settings_host"], gotValue["platform"])
	}
	for _, k := range []string{"abi", "dispatch", "methods"} {
		if !bytes.Equal(gotValue[k], wantValue[k]) {
			t.Errorf("%s = %s, want %s", k, gotValue[k], wantValue[k])
		}
	}
	if len(gotValue) != len(wantValue) {
		t.Errorf("describe members = %d, want %d", len(gotValue), len(wantValue))
	}

	// With a go route as well, both apply.
	both := newRouter(t, newRust(wire.Options{}), Options{
		Register: func(c *wire.Core) {
			c.Handle(wire.Method{Name: "go_only"}, func(context.Context, json.RawMessage) (any, error) { return 1, nil })
		},
		Routes:   map[string]State{"go_only": Go},
		Identity: &Identity{Platform: "linux"},
	})
	d := value[wire.Describe](t, both, "dispatch.describe", nil)
	found := false
	for _, m := range d.Methods {
		found = found || m.Name == "go_only"
	}
	if d.Platform != "linux" || d.SettingsHost != nil || !found {
		t.Fatalf("describe with a go route and an identity = %+v", d)
	}
}

func TestTheRustCallerBypassesRoutesAndHooks(t *testing.T) {
	var log hookLog
	rust := newRust(wire.Options{})
	r := newRouter(t, rust, Options{
		Register: goEcho,
		RegisterWithRust: func(c *wire.Core, fallback Caller) {
			c.Handle(wire.Method{Name: "wake"}, func(ctx context.Context, p json.RawMessage) (any, error) {
				raw, err := fallback.Call(ctx, "echo", p)
				return json.RawMessage(raw), err
			})
		},
		Routes:    map[string]State{"echo": Go, "wake": Go},
		PostHooks: []Hook{log.hook("e", "echo", Always)},
	})
	got := value[map[string]any](t, r, "wake", "x")
	if got["ok"] != true || got["value"].(map[string]any)["from"] != "rust" {
		t.Fatalf("wake = %v", got)
	}
	if rust.called("echo") != 1 {
		t.Fatalf("the fallback got echo %d times", rust.called("echo"))
	}
	if runs := log.taken(); len(runs) != 0 {
		t.Fatalf("hooks ran on the direct call: %v", runs)
	}
	// Through the router, echo still goes to Go and is hooked.
	if got := callRaw(t, r, "echo", "y"); !bytes.Contains(got, []byte(`"from":"go"`)) || len(log.taken()) != 1 {
		t.Fatalf("routed echo = %s", got)
	}
}
