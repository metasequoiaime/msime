package router

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"msime/core/wire"
)

// rustCore is a stand-in for the Rust core: a wire.Core with plain ids, which records the methods it is called with and can hold the forwarder's long polls at a gate.
type rustCore struct {
	*wire.Core

	mu     sync.Mutex
	calls  []string
	sent   []string
	gate   chan struct{} // while non-nil, long polls wait for it to close
	failEv bool          // events.poll answers a failed envelope
}

func newRust(opts wire.Options) *rustCore {
	if opts.Platform == "" {
		opts.Platform = "test"
	}
	c := &rustCore{Core: wire.New(opts)}
	c.Handle(wire.Method{Name: "echo"}, func(_ context.Context, p json.RawMessage) (any, error) {
		return map[string]any{"from": "rust", "params": p}, nil
	})
	c.HandleJob(wire.Method{Name: "work"}, func(j *wire.Job, _ json.RawMessage) (any, error) {
		j.Progress(1)
		return "rust work", nil
	})
	return c
}

func (c *rustCore) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	c.mu.Lock()
	c.calls = append(c.calls, method)
	gate, fail := c.gate, c.failEv
	c.mu.Unlock()
	if method == "events.poll" {
		if fail {
			return wire.EncodeErr(wire.Fail("dispatch_excluded", nil)), nil
		}
		if gate != nil && bytes.Contains(params, []byte(fmt.Sprintf(`"wait_ms":%d`, wire.MaxPollWaitMS))) {
			select {
			case <-gate:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
	}
	return c.Core.Call(ctx, method, params)
}

func (c *rustCore) Send(method string, params []byte) {
	c.mu.Lock()
	c.sent = append(c.sent, method)
	c.mu.Unlock()
}

func (c *rustCore) called(method string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, m := range c.calls {
		if m == method {
			n++
		}
	}
	return n
}

func newRouter(t *testing.T, rust Fallback, opts Options) *Router {
	t.Helper()
	r, err := phase2FirstRustFixtureNew(rust, opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	return r
}

func callRaw(t *testing.T, r *Router, method string, params any) []byte {
	t.Helper()
	var raw []byte
	if params != nil {
		var err error
		if raw, err = json.Marshal(params); err != nil {
			t.Fatal(err)
		}
	}
	out, err := r.Call(context.Background(), method, raw)
	if err != nil {
		t.Fatalf("%s: %v", method, err)
	}
	return out
}

func value[T any](t *testing.T, r *Router, method string, params any) T {
	t.Helper()
	raw := callRaw(t, r, method, params)
	e, err := wire.ParseEnvelope(raw)
	if err != nil || !e.OK {
		t.Fatalf("%s(%v) = %s (%v)", method, params, raw, err)
	}
	var v T
	if err := json.Unmarshal(e.Value, &v); err != nil {
		t.Fatalf("%s: %v", method, err)
	}
	return v
}

func pollR(t *testing.T, r *Router, after uint64, waitMS int) wire.Poll {
	t.Helper()
	return value[wire.Poll](t, r, "events.poll", map[string]any{"after": after, "max": wire.MaxPollEvents, "wait_ms": waitMS})
}

type started struct {
	Job         uint64 `json:"job"`
	Cancellable bool   `json:"cancellable"`
}

func TestGeneratedTableRoutesOnlyFirstPureMethodsToGo(t *testing.T) {
	g := Generated()
	if len(g) < 200 {
		t.Fatalf("the generated table lists %d methods", len(g))
	}
	consolidatedRoutes := map[string][]string{
		"client_agent":                            {"darwin", "linux", "windows", "android", "ios", "ohos"},
		"custom_translation_plan":                 {"darwin", "linux", "windows", "android", "ios", "ohos"},
		"default_preferences":                     {"darwin", "linux", "windows", "android", "ios", "ohos"},
		"text_trackpad_options":                   {"darwin", "linux", "windows", "android", "ios", "ohos"},
		"toggle_hotkey_chords":                    {"darwin", "linux", "windows", "android", "ios", "ohos"},
		"touch_quick_symbols":                     {"darwin", "linux", "windows", "android", "ios", "ohos"},
		"account":                                 {"darwin", "linux", "windows", "ios", "ohos"},
		"account_access_token":                    {"darwin", "linux", "windows", "android", "ios"},
		"ai_skin_plan":                            {"darwin", "linux", "windows", "android", "ios"},
		"export_settings":                         {"darwin", "linux", "windows", "android", "ios"},
		"helpcode_schemas":                        {"darwin", "linux", "windows", "android", "ios"},
		"import_settings":                         {"darwin", "linux", "windows", "android", "ios"},
		"keyboard_skin_trial":                     {"darwin", "linux", "windows", "android", "ios"},
		"load_preferences":                        {"darwin", "linux", "windows", "android", "ios"},
		"recover_preferences":                     {"darwin", "linux", "windows", "android", "ios"},
		"repair_preferences":                      {"darwin", "linux", "windows", "android", "ios"},
		"restore_default_preferences":             {"darwin", "linux", "windows", "android", "ios"},
		"save_preferences":                        {"darwin", "linux", "windows", "android", "ios"},
		"settings.builtin_shuangpin_table":        {"darwin", "linux", "windows", "android", "ios"},
		"settings.validate_shuangpin_custom_profile": {"darwin", "linux", "windows", "android", "ios"},
		"support.app_info":                        {"darwin", "linux", "windows", "android", "ios"},
		"telemetry_begin":                         {"darwin", "linux", "windows", "android", "ios"},
		"telemetry_clear":                         {"darwin", "linux", "windows", "android", "ios"},
		"telemetry_consent":                       {"darwin", "linux", "windows", "android", "ios"},
		"telemetry_end":                           {"darwin", "linux", "windows", "android", "ios"},
		"telemetry_flush":                         {"darwin", "linux", "windows", "android", "ios"},
		"telemetry_record_crash":                  {"darwin", "linux", "windows", "android", "ios"},
		"try_load_preferences":                    {"darwin", "linux", "windows", "android", "ios"},
		"vocabulary.review":                       {"darwin", "linux", "windows", "android", "ios"},
		"vocabulary_due_count":                    {"darwin", "linux", "windows", "android", "ios"},
		"vocabulary_review":                       {"darwin", "linux", "windows", "android", "ios"},
		"update_check":                            {"darwin", "linux", "windows", "android"},
		"account_cloud_clipboard":                 {"darwin", "linux", "windows", "android", "ios"},
		"account_chat_cancel":                     {"darwin", "windows", "android", "ios"},
		"account_chat_stream":                     {"darwin", "windows", "android", "ios"},
		"ai_test":                                 {"darwin", "windows", "android", "ios"},
		"providers.ai_models":                     {"darwin", "windows", "android", "ios"},
		"providers.ai_test":                       {"darwin", "windows", "android", "ios"},
		"ai_models":                               {"darwin", "windows", "android", "ios"},
		"providers.test_api_credential":           {"darwin", "windows", "ios"},
		"test_api_credential":                     {"darwin", "windows", "android", "ios"},
		"test_voice_credential":                   {"darwin", "windows", "android", "ios"},
		"mobile_clipboard_history":                {"android", "ios"},
	}
	for name, rt := range g {
		if want, ok := consolidatedRoutes[name]; ok {
			if rt.State != Go || strings.Join(rt.GOOS, ",") != strings.Join(want, ",") {
				t.Errorf("%s route = %+v, want go %v", name, rt, want)
			}
			continue
		}
		if phase2IOSResourcePackInstallGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSResourcePackCancelGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSResourcePackVerifyGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSResourcePackRemoveGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSResourcePacksGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSSkinCatalogGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSProviderUpdateGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSAICatalogGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2CatalogGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 4 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSVoiceLocalModelsGoMethods[name] || phase2IOSVoiceCatalogGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2MobileThemeGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 6 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" || rt.GOOS[5] != "ohos" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2ThemeGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 4 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2MobileLanguageCycleGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 6 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" || rt.GOOS[5] != "ohos" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2MobileVoiceGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 6 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" || rt.GOOS[5] != "ohos" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2MobileParserGoMethods[name] || phase2MobileEndpointGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 6 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" || rt.GOOS[5] != "ohos" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2MobileCloudURLGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 6 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" || rt.GOOS[5] != "ohos" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2OhosTranslationPlanGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ohos" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSVoiceModelSettingGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSAccountGlossGoMethods[name] || phase2IOSVoiceWebSocketEndpointGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSAccountNameGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSAIHTTPGoMethods[name] || phase2IOSAITranslationHTTPGoMethods[name] || phase2IOSDoubaoAuthGoMethods[name] || phase2IOSCustomTranslationHTTPGoMethods[name] || phase2IOSAliyunTranslationGoMethods[name] || phase2IOSNiuTransTranslationGoMethods[name] || phase2IOSTencentTranslationGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSCandidateColorGoMethods[name] || phase2IOSCrossCommitSpacingGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSClipboardLoadGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSClipboardRemoveGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSClipboardCaptureGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2ClipboardGoMethods[name] || phase2AndroidProviderGoMethods[name] || phase2AndroidPurePolicyGoMethods[name] || phase2AndroidHTTPGoMethods[name] || phase2AndroidIdentityGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 4 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2AIModelsGoMethods[name] || phase2AITestGoMethods[name] || phase2ProvidersAIModelsGoMethods[name] || phase2ProvidersAITestGoMethods[name] || phase2ProvidersCredentialGoMethods[name] || phase2AccountChatGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 2 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "windows" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if name == "account" {
			if rt.State != Go || len(rt.GOOS) != 4 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "ohos" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSPreferenceRecoveryGoMethods[name] || phase2IOSPreferenceRestoreGoMethods[name] || phase2IOSPreferenceSaveGoMethods[name] || phase2IOSSettingsDocumentGoMethods[name] || phase2IOSTelemetryGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 4 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSLoadPreferencesGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 4 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSEmojiCatalogGoMethods[name] || phase2IOSEnglishCompletionsGoMethods[name] || phase2IOSPronunciationGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 4 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSDictionaryValidateGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 4 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2AndroidPersonalDictionaryRequestGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSPersonalDictionaryRequestGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 4 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2AndroidPersonalDictionarySyncGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSPersonalDictionarySyncGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 4 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSCloudClipboardE2EGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 4 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSHelpcodeGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 4 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSCloudClipboardSourceGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "android" || rt.GOOS[1] != "darwin" || rt.GOOS[2] != "linux" || rt.GOOS[3] != "windows" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2DesktopGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 3 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2InputResourcePacksGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 2 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2DesktopClipboardGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 2 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2DesktopHandwritingGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 2 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2DesktopAllHandwritingGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 3 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2EngineGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 3 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2MobilePureGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 6 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" || rt.GOOS[5] != "ohos" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2AllPureGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 6 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" || rt.GOOS[5] != "ohos" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2MobilePrefsGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "android" || rt.GOOS[3] != "ios" || rt.GOOS[4] != "ohos" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2AndroidPureGoMethods[name] || phase2AndroidPrefsGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 3 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "android" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2FirstGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 2 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2LinuxGoMethods[name] || phase2LinuxCredentialGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 1 || rt.GOOS[0] != "linux" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2MacGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 1 || rt.GOOS[0] != "darwin" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2WindowsGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 1 || rt.GOOS[0] != "windows" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2MobileCommonPhrasesGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 6 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" || rt.GOOS[5] != "ohos" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2CommonPhrasesGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 4 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2AndroidGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 1 || rt.GOOS[0] != "android" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2HarmonyGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 1 || rt.GOOS[0] != "ohos" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSAccountSettingsGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 1 || rt.GOOS[0] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2AndroidAccountSettingsGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 1 || rt.GOOS[0] != "android" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2MobileConversionGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 6 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" || rt.GOOS[5] != "ohos" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2MobileShuangpinGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 6 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" || rt.GOOS[5] != "ohos" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2MobileMarkdownGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 6 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" || rt.GOOS[5] != "ohos" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2MobileWorldClockGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 6 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" || rt.GOOS[5] != "ohos" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2MobileTypingStatisticsGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 6 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" || rt.GOOS[5] != "ohos" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2MobileNoticeGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 6 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" || rt.GOOS[5] != "ohos" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSDiagnosticBundleGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSResourcePackCheckGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSResourcePackAdoptGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSDictionaryManifestGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSDictionaryScelTextGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSDictionaryCollectionsGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSVoiceHotwordsGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSMusicPackGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSKeySoundPackGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSPersonalWordbookAddGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSMCPStatusGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSMCPInstallGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSSnapshotVersionGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSSnapshotQueueGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSSnapshotInspectGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSSkinToolbarImageGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSSkinStylesheetGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSSkinResourceGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSSkinPackageGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSSkinImportGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSSkinDeleteGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSSkinCatalogExtensionGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSCustomSkinGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSCommunitySkinGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSCommunityResourceGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSCommunityModerationGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSWebDAVProbeGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if name == "keyboard_skin_design" {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2AllPlatformGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 4 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2CloudSyncGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 6 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" || rt.GOOS[5] != "ohos" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2DictionaryGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 6 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" || rt.GOOS[5] != "ohos" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2PluginsGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 6 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" || rt.GOOS[5] != "ohos" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2EventsGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 6 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" || rt.GOOS[5] != "ohos" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2CrossPlatformGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 6 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" || rt.GOOS[5] != "ohos" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2AndroidDictionaryHansGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 5 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "android" || rt.GOOS[4] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSCandidateGlossGoMethods[name] || phase2IOSDictionaryHansGoMethods[name] || phase2IOSDictionaryImportGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 4 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2IOSGlossBreakdownGoMethods[name] || phase2IOSLearnedTranslationGoMethods[name] || phase2IOSTranslationGlossSaveGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 4 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" || rt.GOOS[3] != "ios" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if phase2DesktopSaveGoMethods[name] {
			if rt.State != Go || len(rt.GOOS) != 3 || rt.GOOS[0] != "darwin" || rt.GOOS[1] != "linux" || rt.GOOS[2] != "windows" {
				t.Errorf("%s route = %+v", name, rt)
			}
		} else if rt.State != Rust {
			t.Errorf("%s unexpectedly routes %s", name, rt.State)
		}
	}
	for name := range phase2FirstGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing first Go route %s", name)
		}
	}
	for name := range phase2AIModelsGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing AI models Go route %s", name)
		}
	}
	for name := range phase2AITestGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing AI test Go route %s", name)
		}
	}
	for name := range phase2ProvidersAIModelsGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing providers AI models Go route %s", name)
		}
	}
	for name := range phase2ProvidersAITestGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing providers AI test Go route %s", name)
		}
	}
	for name := range phase2ProvidersCredentialGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing providers credential Go route %s", name)
		}
	}
	for name := range phase2AccountChatGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing account chat Go route %s", name)
		}
	}
	for name := range phase2DesktopGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing desktop Go route %s", name)
		}
	}
	for name := range phase2IOSPersonalDictionaryRequestGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing iOS personal dictionary Go route %s", name)
		}
	}
	for name := range phase2AndroidPersonalDictionaryRequestGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing Android personal dictionary Go route %s", name)
		}
	}
	for name := range phase2IOSPersonalDictionarySyncGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing iOS personal dictionary sync Go route %s", name)
		}
	}
	for name := range phase2AndroidPersonalDictionarySyncGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing Android personal dictionary sync Go route %s", name)
		}
	}
	for name := range phase2IOSCloudClipboardSourceGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing iOS cloud clipboard source Go route %s", name)
		}
	}
	for name := range phase2InputResourcePacksGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing input resource pack Go route %s", name)
		}
	}
	for name := range phase2DesktopClipboardGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing desktop clipboard Go route %s", name)
		}
	}
	for name := range phase2ClipboardGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing clipboard Go route %s", name)
		}
	}
	for name := range phase2ThemeGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing theme Go route %s", name)
		}
	}
	for name := range phase2EngineGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing Engine Go route %s", name)
		}
	}
	for name := range phase2LinuxGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing Linux Go route %s", name)
		}
	}
	for name := range phase2LinuxCredentialGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing Linux credential Go route %s", name)
		}
	}
	for name := range phase2MacGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing macOS Go route %s", name)
		}
	}
	for name := range phase2WindowsGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing Windows Go route %s", name)
		}
	}
	for name := range phase2CommonPhrasesGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing darwin and Android Go route %s", name)
		}
	}
	for name := range phase2AndroidGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing Android Go route %s", name)
		}
	}
	for name := range phase2MobileParserGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing mobile parser Go route %s", name)
		}
	}
	for name := range phase2MobileEndpointGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing mobile endpoint Go route %s", name)
		}
	}
	for name := range phase2MobileCloudURLGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing mobile cloud URL Go route %s", name)
		}
	}
	for name := range phase2OhosTranslationPlanGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing HarmonyOS translation-plan Go route %s", name)
		}
	}
	for name := range phase2HarmonyGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing HarmonyOS Go route %s", name)
		}
	}
	for name := range phase2IOSAccountSettingsGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing iOS account settings Go route %s", name)
		}
	}
	for name := range phase2AndroidAccountSettingsGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing Android account settings Go route %s", name)
		}
	}
	for name := range phase2AllPlatformGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing all-platform Go route %s", name)
		}
	}
	for name := range phase2CloudSyncGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing cloud sync Go route %s", name)
		}
	}
	for name := range phase2DictionaryGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing dictionary Go route %s", name)
		}
	}
	for name := range phase2PluginsGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing plugins Go route %s", name)
		}
	}
	for name := range phase2EventsGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing events Go route %s", name)
		}
	}
	for name := range phase2CrossPlatformGoMethods {
		if _, ok := g[name]; !ok {
			t.Errorf("missing cross-platform Go route %s", name)
		}
	}
}

var phase2FirstGoMethods = map[string]bool{
	"desktop.monitor_start": true, "desktop.monitor_stop": true, "desktop.voice_capture_devices": true, "desktop.voice_model_root": true, "voice_capture_devices": true,
}

var phase2AndroidPureGoMethods = map[string]bool{
	"host_capabilities": true, "parse_surface_route": true, "read_aloud_text": true, "translation_endpoint_issue": true,
	"voice_credential_issue": true, "voice_endpoint_issue": true, "voice_normalize_numbers": true, "voice_punctuation": true,
}

var phase2AllPureGoMethods = map[string]bool{
	"check_toggle_hotkey": true, "host_capabilities": true, "parse_surface_route": true, "read_aloud_text": true, "translation_endpoint_issue": true,
	"voice_credential_issue": true, "voice_endpoint_issue": true, "voice_normalize_numbers": true, "voice_punctuation": true,
}

var phase2MobilePureGoMethods = map[string]bool{
	"voice_hotword_correct": true,
}

var phase2AndroidPrefsGoMethods = map[string]bool{
	"check_toggle_hotkey": true, "default_preferences": true, "text_trackpad_options": true, "toggle_hotkey_chords": true, "touch_quick_symbols": true,
}

var phase2MobilePrefsGoMethods = map[string]bool{
	"default_preferences": true, "text_trackpad_options": true, "toggle_hotkey_chords": true, "touch_quick_symbols": true,
}

var phase2EngineGoMethods = map[string]bool{
	"settings.builtin_shuangpin_table": true, "settings.validate_shuangpin_custom_profile": true,
}

var phase2AIModelsGoMethods = map[string]bool{"ai_models": true}

var phase2AITestGoMethods = map[string]bool{"ai_test": true}

var phase2ProvidersAIModelsGoMethods = map[string]bool{"providers.ai_models": true}

var phase2ProvidersAITestGoMethods = map[string]bool{"providers.ai_test": true}

var phase2ProvidersCredentialGoMethods = map[string]bool{"providers.test_api_credential": true, "test_api_credential": true, "test_voice_credential": true}

var phase2AccountChatGoMethods = map[string]bool{"account_chat_cancel": true, "account_chat_stream": true}

var phase2IOSLoadPreferencesGoMethods = map[string]bool{"load_preferences": true, "try_load_preferences": true}

var phase2IOSPreferenceRecoveryGoMethods = map[string]bool{"recover_preferences": true, "repair_preferences": true}

var phase2IOSPreferenceRestoreGoMethods = map[string]bool{"restore_default_preferences": true}

var phase2IOSPreferenceSaveGoMethods = map[string]bool{"save_preferences": true}

var phase2IOSSettingsDocumentGoMethods = map[string]bool{"export_settings": true, "import_settings": true}

var phase2IOSTelemetryGoMethods = map[string]bool{"telemetry_consent": true}

var phase2DesktopGoMethods = map[string]bool{
	"account": true, "account_cloud_clipboard": true, "cloud_clipboard_e2e": true, "cloud_clipboard_source": true, "export_settings": true, "import_settings": true, "recover_preferences": true, "repair_preferences": true, "save_preferences": true, "settings.export_personal_vocabulary": true, "settings.host_capabilities": true, "settings.host_paths": true, "settings.oobe_status": true, "settings.read_skin_stylesheet": true, "settings.restored_draft": true, "telemetry_consent": true, "try_load_preferences": true,
	"support.app_info": true, "account_access_token": true, "ensure_anonymous_account": true, "ensure_anonymous_account_with_agent": true, "local_translation": true, "local_translation_batch": true, "local_translation_cancel": true, "local_translation_catalog": true, "local_translation_query": true, "local_translation_settings": true, "ai_skin_plan": true, "telemetry_begin": true, "telemetry_clear": true, "telemetry_end": true, "telemetry_flush": true, "telemetry_record_crash": true, "update_check": true,
	"dictionary_validate": true, "settings_dictionary": true, "personal_dictionary_request": true, "personal_dictionary_sync": true, "candidate_skin_editor": true, "dictionary.settings": true,
}

var phase2IOSHelpcodeGoMethods = map[string]bool{"helpcode_schemas": true}

var phase2InputResourcePacksGoMethods = map[string]bool{"input.resource_packs": true}

var phase2DesktopClipboardGoMethods = map[string]bool{
	"desktop_clipboard_history": true,
}

var phase2DesktopHandwritingGoMethods = map[string]bool{
	"handwriting_local_request": true,
}

var phase2DesktopAllHandwritingGoMethods = map[string]bool{"handwriting": true}

var phase2MobileVoiceGoMethods = map[string]bool{
	"mobile_voice_policy": true, "mobile_voice_polish_status": true, "mobile_voice_status": true,
}

var phase2ClipboardGoMethods = map[string]bool{
	"capture_clipboard_history": true,
}

var phase2IOSClipboardCaptureGoMethods = map[string]bool{"capture_clipboard_history": true}

var phase2IOSClipboardLoadGoMethods = map[string]bool{"load_clipboard_history": true}

var phase2IOSClipboardRemoveGoMethods = map[string]bool{"remove_clipboard_history": true}

var phase2AndroidProviderGoMethods = map[string]bool{
	"ai_provider_update": true, "doubao_auth_headers": true, "voice_provider_update": true,
}

var phase2IOSVoiceModelSettingGoMethods = map[string]bool{"voice_model_setting_check": true}

var phase2IOSVoiceWebSocketEndpointGoMethods = map[string]bool{"voice_websocket_endpoint": true}

var phase2IOSAccountGlossGoMethods = map[string]bool{"account_gloss": true}

var phase2MobileParserGoMethods = map[string]bool{
	"format_translation_gloss": true, "parse_ai_response": true, "parse_ai_translation_response": true, "parse_custom_translation_response": true, "parse_niutrans_translation_response": true, "parse_tencent_translation_response": true,
}

var phase2MobileEndpointGoMethods = map[string]bool{"ai_endpoint_check": true}

var phase2MobileCloudURLGoMethods = map[string]bool{"cloud_request_url": true}

var phase2OhosTranslationPlanGoMethods = map[string]bool{"custom_translation_plan": true}

var phase2AndroidPurePolicyGoMethods = map[string]bool{
	"cross_commit_spacing": true,
}

var phase2IOSCandidateColorGoMethods = map[string]bool{"candidate_color_update": true}

var phase2IOSCrossCommitSpacingGoMethods = map[string]bool{"cross_commit_spacing": true}

var phase2IOSAIHTTPGoMethods = map[string]bool{"ai_http_request": true}

var phase2IOSAITranslationHTTPGoMethods = map[string]bool{"ai_translation_http_request": true}

var phase2IOSDoubaoAuthGoMethods = map[string]bool{"doubao_auth_headers": true}

var phase2IOSCustomTranslationHTTPGoMethods = map[string]bool{"custom_translation_http_request": true}

var phase2IOSAliyunTranslationGoMethods = map[string]bool{"aliyun_translation": true}

var phase2IOSNiuTransTranslationGoMethods = map[string]bool{"niutrans_translation_http_request": true}

var phase2IOSTencentTranslationGoMethods = map[string]bool{"tencent_translation_http_request": true}

var phase2MobileLanguageCycleGoMethods = map[string]bool{"language_cycle": true}

var phase2AndroidHTTPGoMethods = map[string]bool{
	"ai_http_request": true, "ai_translation_http_request": true, "aliyun_translation": true, "custom_translation_http_request": true, "niutrans_translation_http_request": true,
}

var phase2AndroidIdentityGoMethods = map[string]bool{
	"client_agent": true,
}

var phase2IOSAccountNameGoMethods = map[string]bool{"account_name": true}

var phase2ThemeGoMethods = map[string]bool{
	"app_theme_catalog": true, "resolve_app_theme": true, "resolve_theme": true, "theme_catalog": true,
}

var phase2MobileThemeGoMethods = map[string]bool{
	"app_theme_catalog": true, "resolve_app_theme": true, "resolve_theme": true, "theme_catalog": true,
}

var phase2CatalogGoMethods = map[string]bool{
	"ai_provider_catalog": true,
}

var phase2IOSAICatalogGoMethods = map[string]bool{"ai_provider_catalog": true}

var phase2IOSProviderUpdateGoMethods = map[string]bool{
	"ai_provider_update": true, "voice_provider_update": true,
}

var phase2IOSSkinCatalogGoMethods = map[string]bool{"skin_catalog": true}

var phase2IOSResourcePackCheckGoMethods = map[string]bool{"resource_pack_check_grammar_updates": true}

var phase2IOSResourcePackAdoptGoMethods = map[string]bool{"resource_pack_adopt": true}

var phase2IOSResourcePackVerifyGoMethods = map[string]bool{"resource_pack_verify": true}

var phase2IOSResourcePackRemoveGoMethods = map[string]bool{"resource_pack_remove": true}

var phase2IOSDictionaryManifestGoMethods = map[string]bool{"dictionary_manifest": true}

var phase2IOSDictionaryScelTextGoMethods = map[string]bool{"dictionary_scel_text": true}

var phase2IOSDictionaryCollectionsGoMethods = map[string]bool{"dictionary_collections": true}

var phase2IOSVoiceHotwordsGoMethods = map[string]bool{"voice_hotwords": true}

var phase2IOSMusicPackGoMethods = map[string]bool{"music_pack": true}

var phase2IOSKeySoundPackGoMethods = map[string]bool{"key_sound_pack": true}

var phase2IOSPersonalWordbookAddGoMethods = map[string]bool{"personal_wordbook_add": true}

var phase2IOSMCPStatusGoMethods = map[string]bool{"mcp_status": true}

var phase2IOSMCPInstallGoMethods = map[string]bool{"mcp_install": true}

var phase2IOSResourcePacksGoMethods = map[string]bool{"resource_packs": true}

var phase2IOSResourcePackCancelGoMethods = map[string]bool{"resource_pack_cancel": true}

var phase2IOSResourcePackInstallGoMethods = map[string]bool{"resource_pack_install": true}

var phase2IOSVoiceCatalogGoMethods = map[string]bool{"voice_provider_catalog": true}

var phase2LinuxGoMethods = map[string]bool{
	"update_background_check":   true,
	"linux.data_directory_move": true, "linux.data_directory_status": true, "linux.dictionary_downloads": true, "linux.open_directory": true, "linux.open_fcitx5_configtool": true, "linux.open_input_method_settings": true, "linux.open_url": true, "linux.read_aloud": true,
	"linux.restart_input_method": true, "linux.run_dictionary_update": true, "linux.run_setup": true, "linux.setup_status": true, "cloud_clipboard_provider_request": true, "cloud_dictionary_provider_request": true, "emoji_provider_request": true, "handwriting_provider_request": true, "online_provider_request": true, "translation_provider_request": true, "update_pending": true, "voice_provider_cancel": true, "voice_provider_request": true, "voice_provider_stop": true,
}

var phase2LinuxCredentialGoMethods = map[string]bool{
	"linux.clear_ai_credential": true, "linux.clear_tencent_credential": true, "linux.clear_voice_credential": true,
	"linux.provider_credentials_status": true, "linux.save_ai_credential": true, "linux.save_tencent_credential": true, "linux.save_voice_credential": true,
}

var phase2MacGoMethods = map[string]bool{
	"dictionary.sync": true, "macos.application_info": true, "macos.application_names": true, "macos.enabled_input_modes": true, "macos.on_device_translation_languages": true, "macos.open_directory": true, "macos.open_input_source_settings": true, "macos.open_translation_language_settings": true, "macos.shuangpin_keymap_legacy": true,
}

var phase2WindowsGoMethods = map[string]bool{
	"windows.open_directory": true, "windows.restart_input_method": true, "windows.shell_context": true,
}

var phase2AndroidGoMethods = map[string]bool{
	"list_font_families": true, "migrate_android_key_layout": true, "mobile_clipboard_history": true, "personal_wordbook_drain": true, "personal_wordbook_merge": true, "mobile_voice_configuration": true, "mobile_voice_policy": true, "mobile_voice_polish_status": true, "mobile_voice_status": true, "resolve_font_families": true,
}

var phase2CommonPhrasesGoMethods = map[string]bool{}

var phase2MobileCommonPhrasesGoMethods = map[string]bool{"common_phrases": true}

var phase2HarmonyGoMethods = map[string]bool{
	"account_harmony_settings_export": true, "account_harmony_settings_apply": true,
}

var phase2IOSAccountSettingsGoMethods = map[string]bool{
	"account_ios_settings_export": true, "account_ios_settings_apply": true,
}

var phase2AndroidAccountSettingsGoMethods = map[string]bool{
	"account_settings_export": true, "account_settings_apply": true,
}

var phase2MobileConversionGoMethods = map[string]bool{
	"convert_to_traditional": true, "simplified_to_traditional": true,
}

var phase2MobileShuangpinGoMethods = map[string]bool{
	"nine_key_shuangpin_layout": true, "shuangpin_key_hints": true, "shuangpin_zero_initials": true,
}

var phase2MobileMarkdownGoMethods = map[string]bool{"markdown_to_html": true}

var phase2MobileNoticeGoMethods = map[string]bool{"notice_dismiss": true, "notices": true}

var phase2MobileWorldClockGoMethods = map[string]bool{"world_clock": true}

var phase2MobileTypingStatisticsGoMethods = map[string]bool{"typing_statistics": true, "typing_statistics_enabled": true}

var phase2IOSVoiceLocalModelsGoMethods = map[string]bool{
	"voice_local_model_cancel": true, "voice_local_model_install": true, "voice_local_model_remove": true, "voice_local_models": true,
}

var phase2IOSDiagnosticBundleGoMethods = map[string]bool{"diagnostic_bundle": true}

var phase2IOSWebDAVProbeGoMethods = map[string]bool{"cloud_clipboard_webdav_probe": true}

var phase2IOSCommunityModerationGoMethods = map[string]bool{"community_moderation": true}

var phase2IOSCommunityResourceGoMethods = map[string]bool{"community_resource_library": true}

var phase2IOSCommunitySkinGoMethods = map[string]bool{"community_skin_install": true}

var phase2IOSCustomSkinGoMethods = map[string]bool{"custom_skin_library": true}

var phase2IOSSkinCatalogExtensionGoMethods = map[string]bool{"skin.catalog": true}

var phase2IOSSkinDeleteGoMethods = map[string]bool{"skin_delete": true}

var phase2IOSSkinImportGoMethods = map[string]bool{"skin_import": true}

var phase2IOSSkinPackageGoMethods = map[string]bool{"skin_package": true}

var phase2IOSSkinResourceGoMethods = map[string]bool{"skin_resource": true}

var phase2IOSSkinStylesheetGoMethods = map[string]bool{"skin_toolbar_stylesheet": true}

var phase2IOSSkinToolbarImageGoMethods = map[string]bool{"skin_toolbar_image_layout": true}

var phase2IOSSnapshotInspectGoMethods = map[string]bool{"snapshot_inspect": true}

var phase2IOSSnapshotQueueGoMethods = map[string]bool{"snapshot_queue": true}

var phase2IOSSnapshotVersionGoMethods = map[string]bool{"snapshot_version": true}

var phase2IOSDictionaryValidateGoMethods = map[string]bool{"dictionary_validate": true}

var phase2IOSPersonalDictionaryRequestGoMethods = map[string]bool{"personal_dictionary_request": true}

var phase2AndroidPersonalDictionaryRequestGoMethods = map[string]bool{"personal_dictionary_request": true}

var phase2IOSPersonalDictionarySyncGoMethods = map[string]bool{"personal_dictionary_sync": true}

var phase2AndroidPersonalDictionarySyncGoMethods = map[string]bool{"personal_dictionary_sync": true}

var phase2IOSEmojiCatalogGoMethods = map[string]bool{"emoji_catalog_request": true}

var phase2IOSEnglishCompletionsGoMethods = map[string]bool{"english_completions_request": true}

var phase2IOSPronunciationGoMethods = map[string]bool{"pronunciation_request": true}

var phase2IOSCandidateGlossGoMethods = map[string]bool{"candidate_gloss_request": true}

var phase2IOSDictionaryHansGoMethods = map[string]bool{"dictionary_hans_entries": true}

var phase2AndroidDictionaryHansGoMethods = map[string]bool{"dictionary_hans_entries": true}

var phase2IOSGlossBreakdownGoMethods = map[string]bool{"gloss_breakdown_request": true}

var phase2IOSLearnedTranslationGoMethods = map[string]bool{"learned_translation_request": true}

var phase2IOSTranslationGlossSaveGoMethods = map[string]bool{"translation_gloss_save": true}

var phase2IOSDictionaryImportGoMethods = map[string]bool{"dictionary_import_entries": true}

var phase2AllPlatformGoMethods = map[string]bool{
	"skin_catalog":                        true,
	"dictionary_scel_text":                true,
	"resource_pack_cancel":                true,
	"resource_pack_check_grammar_updates": true,
	"resource_pack_install":               true,
	"resource_packs":                      true,
	"dictionary_manifest":                 true,
	"keyboard_skin_design":                true,
	"keyboard_skin_trial":                 true,
	"convert_to_traditional":              true,
	"simplified_to_traditional":           true,
	"vocabulary_due_count":                true,
	"vocabulary_review":                   true,
	"vocabulary.review":                   true,
}

var phase2CloudSyncGoMethods = map[string]bool{"cloud_sync": true}

var phase2DictionaryGoMethods = map[string]bool{"dictionary": true}

var phase2PluginsGoMethods = map[string]bool{"plugins": true}

var phase2EventsGoMethods = map[string]bool{"events.watch": true, "events.unwatch": true}

var phase2CrossPlatformGoMethods = map[string]bool{
	"ai_skin_cancel":                 true,
	"ai_skin_generate":               true,
	"ai_skin_job":                    true,
	"cloud_dictionary":               true,
	"community":                      true,
	"debug.cancel_probe":             true,
	"debug.echo":                     true,
	"debug.host_call":                true,
	"debug.progress":                 true,
	"dictionary_sync":                true,
	"relay_cloud_clipboard":          true,
	"relay_cloud_clipboard_exchange": true,
	"snapshot_restore":               true,
	"user_words_mirror":              true,
}

var phase2DesktopSaveGoMethods = map[string]bool{
	"emoji_catalog_request": true, "english_completions_request": true, "handwriting_local_request": true, "pronunciation_request": true, "settings.save_preferences": true,
}

var phase2IOSCloudClipboardSourceGoMethods = map[string]bool{"cloud_clipboard_source": true}

var phase2IOSCloudClipboardE2EGoMethods = map[string]bool{"cloud_clipboard_e2e": true}

// 既有合成 fixture 只注册每例关心的 echo/work 等方法，明确覆盖本批生产默认路由为 Rust；每例 Options 和环境变量仍优先，missing-handler 负例仍检查它们指定的未注册方法。生产默认的真实 svc 注册由外部包 phase2_first_routes_test.go 独立验证。
func phase2FirstRustFixtureNew(fallback Fallback, opts Options) (*Router, error) {
	routes := make(map[string]State, len(opts.Routes)+len(phase2FirstGoMethods)+len(phase2AndroidPureGoMethods)+len(phase2AllPureGoMethods)+len(phase2MobilePureGoMethods)+len(phase2AndroidPrefsGoMethods)+len(phase2MobilePrefsGoMethods)+len(phase2AndroidGoMethods)+len(phase2CommonPhrasesGoMethods)+len(phase2MobileCommonPhrasesGoMethods)+len(phase2MobileConversionGoMethods)+len(phase2MobileShuangpinGoMethods)+len(phase2MobileMarkdownGoMethods)+len(phase2MobileNoticeGoMethods)+len(phase2MobileWorldClockGoMethods)+len(phase2MobileTypingStatisticsGoMethods)+len(phase2HarmonyGoMethods)+len(phase2IOSAccountSettingsGoMethods)+len(phase2AndroidAccountSettingsGoMethods)+len(phase2AllPlatformGoMethods)+len(phase2CrossPlatformGoMethods)+len(phase2CloudSyncGoMethods)+len(phase2DictionaryGoMethods)+len(phase2PluginsGoMethods)+len(phase2EventsGoMethods)+len(phase2EngineGoMethods)+len(phase2DesktopGoMethods)+len(phase2IOSPersonalDictionaryRequestGoMethods)+len(phase2IOSPersonalDictionarySyncGoMethods)+len(phase2IOSCloudClipboardE2EGoMethods)+len(phase2IOSCloudClipboardSourceGoMethods)+len(phase2InputResourcePacksGoMethods)+len(phase2DesktopClipboardGoMethods)+len(phase2DesktopHandwritingGoMethods)+len(phase2DesktopAllHandwritingGoMethods)+len(phase2ClipboardGoMethods)+len(phase2MobileVoiceGoMethods)+len(phase2MobileParserGoMethods)+len(phase2MobileEndpointGoMethods)+len(phase2MobileCloudURLGoMethods)+len(phase2OhosTranslationPlanGoMethods)+len(phase2AndroidProviderGoMethods)+len(phase2AndroidPurePolicyGoMethods)+len(phase2MobileLanguageCycleGoMethods)+len(phase2AndroidHTTPGoMethods)+len(phase2AndroidIdentityGoMethods)+len(phase2ThemeGoMethods)+len(phase2MobileThemeGoMethods)+len(phase2CatalogGoMethods)+len(phase2LinuxGoMethods)+len(phase2LinuxCredentialGoMethods)+len(phase2MacGoMethods)+len(phase2WindowsGoMethods)+len(phase2DesktopSaveGoMethods))
	for name := range phase2FirstGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2AndroidPureGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2AllPureGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2MobilePureGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2AndroidPrefsGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2MobilePrefsGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2AndroidGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2CommonPhrasesGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2HarmonyGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSAccountSettingsGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2AndroidAccountSettingsGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2MobileConversionGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2MobileShuangpinGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2MobileMarkdownGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2MobileNoticeGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2MobileWorldClockGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2MobileTypingStatisticsGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2MobileCommonPhrasesGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSSnapshotVersionGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSDictionaryValidateGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSEmojiCatalogGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSEnglishCompletionsGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSPronunciationGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSCandidateGlossGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSDictionaryHansGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2AndroidDictionaryHansGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSGlossBreakdownGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSLearnedTranslationGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSTranslationGlossSaveGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSDictionaryImportGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSSnapshotQueueGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSSnapshotInspectGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSSkinToolbarImageGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSSkinStylesheetGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSSkinResourceGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSSkinPackageGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSSkinImportGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSSkinDeleteGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSSkinCatalogExtensionGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSCustomSkinGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSCommunitySkinGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSCommunityResourceGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSCommunityModerationGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSWebDAVProbeGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2AllPlatformGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSDiagnosticBundleGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSVoiceLocalModelsGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2CrossPlatformGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2CloudSyncGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2DictionaryGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2PluginsGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2EventsGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2EngineGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2AIModelsGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2AITestGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2ProvidersAIModelsGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2ProvidersAITestGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2ProvidersCredentialGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2AccountChatGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2DesktopGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSPersonalDictionaryRequestGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2AndroidPersonalDictionaryRequestGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSPersonalDictionarySyncGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2AndroidPersonalDictionarySyncGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSHelpcodeGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSCloudClipboardE2EGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSCloudClipboardSourceGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSLoadPreferencesGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSPreferenceRestoreGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSPreferenceRecoveryGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSPreferenceSaveGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSSettingsDocumentGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSTelemetryGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2InputResourcePacksGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2DesktopClipboardGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2DesktopHandwritingGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2DesktopAllHandwritingGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2MobileVoiceGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2MobileParserGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2MobileEndpointGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2MobileCloudURLGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2OhosTranslationPlanGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSClipboardCaptureGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSClipboardLoadGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSClipboardRemoveGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2ClipboardGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2AndroidProviderGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSVoiceModelSettingGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSVoiceWebSocketEndpointGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSAccountGlossGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2MobileLanguageCycleGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSCandidateColorGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSCrossCommitSpacingGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSAIHTTPGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSAITranslationHTTPGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSDoubaoAuthGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSCustomTranslationHTTPGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSAliyunTranslationGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSNiuTransTranslationGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSTencentTranslationGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2AndroidPurePolicyGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2AndroidHTTPGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSAccountNameGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2AndroidIdentityGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2ThemeGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2MobileThemeGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2CatalogGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSAICatalogGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSProviderUpdateGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSSkinCatalogGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSResourcePackCheckGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSResourcePackAdoptGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSResourcePackVerifyGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSResourcePackRemoveGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSDictionaryManifestGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSDictionaryScelTextGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSDictionaryCollectionsGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSVoiceHotwordsGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSMusicPackGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSKeySoundPackGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSPersonalWordbookAddGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSMCPStatusGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSMCPInstallGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSResourcePacksGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSResourcePackCancelGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSResourcePackInstallGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2IOSVoiceCatalogGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2LinuxGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2LinuxCredentialGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2MacGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2WindowsGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name := range phase2DesktopSaveGoMethods {
		if _, ok := generated[name]; ok {
			routes[name] = Rust
		}
	}
	for name, state := range opts.Routes {
		routes[name] = state
	}
	opts.Routes = routes
	return New(fallback, opts)
}

func TestAllRustIsAPassThrough(t *testing.T) {
	rust := newRust(wire.Options{})
	r := newRouter(t, rust, Options{})
	want, _ := rust.Core.Call(context.Background(), "dispatch.describe", nil)
	if got := callRaw(t, r, "dispatch.describe", nil); !bytes.Equal(got, want) {
		t.Fatalf("describe through the router = %s, want the fallback's %s", got, want)
	}
	if got := value[map[string]any](t, r, "echo", "x"); got["from"] != "rust" {
		t.Fatalf("echo = %v", got)
	}
	head := pollR(t, r, 0, 0)
	s := value[started](t, r, "job.start", map[string]any{"method": "work"})
	if s.Job&GoTag != 0 || !s.Cancellable {
		t.Fatalf("job.start = %+v", s)
	}
	var seen []wire.Event
	after := head.Next
	for len(seen) < 2 {
		p := pollR(t, r, after, 5000)
		seen = append(seen, p.Events...)
		after = p.Next
	}
	if seen[0].Type != wire.EventJobProgress || seen[0].Job != s.Job || seen[1].Type != wire.EventJobDone || seen[1].Job != s.Job {
		t.Fatalf("job events = %+v", seen)
	}
	if got := callRaw(t, r, "job.result", map[string]uint64{"job": s.Job}); string(got) != `{"ok":true,"value":{"ok":true,"value":"rust work"}}` {
		t.Fatalf("job.result = %s", got)
	}
	value[any](t, r, "host.serve", map[string]any{"ops": []string{"open_url"}})
	if !rust.Serves("open_url") || !r.core.Serves("open_url") {
		t.Fatal("host.serve did not reach both cores")
	}
	value[any](t, r, "host.unserve", map[string]any{"ops": []string{"open_url"}})
	if rust.Serves("open_url") || r.core.Serves("open_url") {
		t.Fatal("host.unserve did not reach both cores")
	}
	// Malformed adapter params still get the fallback's own answer.
	if got := callRaw(t, r, "job.result", "nonsense"); !bytes.Contains(got, []byte(wire.CodeInvalidParams)) || rust.called("job.result") != 2 {
		t.Fatalf("malformed job.result = %s", got)
	}
	if rust.called("echo") != 1 || rust.called("dispatch.describe") != 1 {
		t.Fatalf("fallback calls = %v", rust.calls)
	}
}

func TestRustHostCallReachesTheCallerThroughTheGoRing(t *testing.T) {
	rust := newRust(wire.Options{})
	r := newRouter(t, rust, Options{})
	head := pollR(t, r, 0, 0)
	value[any](t, r, "host.serve", map[string]any{"ops": []string{"pick"}})
	go func() {
		p := pollR(t, r, head.Next, 5000)
		var d struct {
			Call uint64 `json:"call"`
		}
		_ = json.Unmarshal(p.Events[0].Data, &d)
		value[any](t, r, "host.reply", map[string]any{"call": d.Call, "result": "picked"})
	}()
	got, err := rust.HostCall(context.Background(), "pick", nil, 5*time.Second)
	if err != nil || string(got) != `"picked"` {
		t.Fatalf("Rust host call = %s, %v", got, err)
	}
}

func TestGoRouteIsServedByGoAndTheEnvForcesItBack(t *testing.T) {
	register := func(c *wire.Core) {
		c.Handle(wire.Method{Name: "echo", Args: []wire.Arg{{Name: "text", Enc: wire.EncText}}}, func(_ context.Context, p json.RawMessage) (any, error) {
			return map[string]any{"from": "go", "params": p}, nil
		})
		c.HandleJob(wire.Method{Name: "work"}, func(j *wire.Job, _ json.RawMessage) (any, error) {
			j.Progress(2)
			return "go work", nil
		})
		c.Handle(wire.Method{Name: "go_only"}, func(context.Context, json.RawMessage) (any, error) { return 1, nil })
	}
	routes := map[string]State{"echo": Go, "work": Go, "go_only": Go}
	rust := newRust(wire.Options{})
	r := newRouter(t, rust, Options{Register: register, Routes: routes})
	if r.State("echo") != Go || r.State("account") != Rust || r.State("never_heard_of") != Rust {
		t.Fatalf("states: echo %s, account %s", r.State("echo"), r.State("account"))
	}
	if got := value[map[string]any](t, r, "echo", "x"); got["from"] != "go" {
		t.Fatalf("echo routed go = %v", got)
	}
	if rust.called("echo") != 0 {
		t.Fatal("a go method reached the fallback")
	}
	d := value[wire.Describe](t, r, "dispatch.describe", nil)
	if d.ABI != wire.ABI || d.Dispatch != wire.Dispatch || d.Platform != "test" {
		t.Fatalf("merged describe header = %+v", d)
	}
	var names []string
	for _, m := range d.Methods {
		names = append(names, m.Name)
		if m.Name == "echo" && (len(m.Args) != 1 || m.Args[0].Name != "text") {
			t.Errorf("echo is described by %+v, want the Go description", m)
		}
	}
	if !strings.Contains(strings.Join(names, " "), "echo events.poll go_only host.reply") {
		t.Errorf("merged methods = %v", names)
	}
	head := pollR(t, r, 0, 0)
	s := value[started](t, r, "job.start", map[string]any{"method": "work"})
	if s.Job&GoTag == 0 {
		t.Fatalf("a Go job's id %d carries no tag", s.Job)
	}
	for after := head.Next; ; {
		p := pollR(t, r, after, 5000)
		after = p.Next
		if len(p.Events) > 0 && p.Events[len(p.Events)-1].Type == wire.EventJobDone {
			break
		}
	}
	if got := callRaw(t, r, "job.result", map[string]uint64{"job": s.Job}); string(got) != `{"ok":true,"value":{"ok":true,"value":"go work"}}` {
		t.Fatalf("Go job.result = %s", got)
	}
	if rust.called("job.start") != 0 || rust.called("job.result") != 0 {
		t.Fatal("a Go job reached the fallback")
	}

	t.Setenv(EnvRoute, "echo=rust, work = rust")
	forced := newRouter(t, newRust(wire.Options{}), Options{Register: register, Routes: routes})
	if got := value[map[string]any](t, forced, "echo", "x"); got["from"] != "rust" {
		t.Fatalf("echo forced back to rust = %v", got)
	}
	if s := value[started](t, forced, "job.start", map[string]any{"method": "work"}); s.Job&GoTag != 0 {
		t.Fatalf("work forced back to rust started Go job %d", s.Job)
	}
	if forced.State("go_only") != Go {
		t.Fatal("the env changed a method it does not name")
	}
}

func TestRoutesAreChecked(t *testing.T) {
	rust := newRust(wire.Options{})
	if _, err := phase2FirstRustFixtureNew(rust, Options{Routes: map[string]State{"echo": Go}}); err == nil || !strings.Contains(err.Error(), "no handler") {
		t.Fatalf("go route without a handler: %v", err)
	}
	if _, err := phase2FirstRustFixtureNew(rust, Options{Routes: map[string]State{"echo": "fast"}}); err == nil {
		t.Fatal("an unknown state was accepted")
	}
	for _, env := range []string{"echo", "=rust", "echo=later"} {
		t.Setenv(EnvRoute, env)
		if _, err := phase2FirstRustFixtureNew(rust, Options{}); err == nil {
			t.Errorf("%s=%q was accepted", EnvRoute, env)
		}
	}
	t.Setenv(EnvRoute, "echo=go")
	if _, err := phase2FirstRustFixtureNew(rust, Options{}); err == nil {
		t.Fatal("the env sent a method without a Go handler to Go")
	}
	if _, err := phase2FirstRustFixtureNew(nil, Options{}); err == nil {
		t.Fatal("a nil fallback was accepted")
	}
	if got, err := ParseEnv(" a=rust,,b=shadow "); err != nil || got["a"] != Rust || got["b"] != Shadow || len(got) != 2 {
		t.Fatalf("ParseEnv = %v, %v", got, err)
	}
}

func TestFailedConstructionClosesTheRegisteredCore(t *testing.T) {
	for _, environment := range []string{"echo=later", ""} {
		t.Run(environment, func(t *testing.T) {
			t.Setenv(EnvRoute, environment)
			fallback := wire.New(wire.Options{})
			defer fallback.Close()
			var owned *wire.Core
			closed := 0
			_, err := phase2FirstRustFixtureNew(fallback, Options{Routes: map[string]State{"echo": Go}, Register: func(core *wire.Core) {
				owned = core
				core.OnClose(func() { closed++ })
			}})
			if err == nil {
				t.Fatal("invalid route construction succeeded")
			}
			if owned == nil || closed != 1 {
				t.Fatal("registered owner was not closed on construction error", closed)
			}
			if _, err := owned.Call(context.Background(), "dispatch.describe", nil); !errors.Is(err, wire.ErrClosed) {
				t.Fatal("failed construction retained a callable core", err)
			}
			if _, err := fallback.Call(context.Background(), "dispatch.describe", nil); err != nil {
				t.Fatal("constructor took ownership of the caller's fallback on failure", err)
			}
		})
	}
}

func TestShadowAnswersWithRustAndReportsADifference(t *testing.T) {
	var mu sync.Mutex
	var mismatches []Mismatch
	rust := newRust(wire.Options{})
	r := newRouter(t, rust, Options{
		Register: func(c *wire.Core) {
			c.Handle(wire.Method{Name: "echo"}, func(_ context.Context, p json.RawMessage) (any, error) {
				if string(p) == `"same"` {
					return map[string]any{"params": "same", "from": "rust"}, nil
				}
				return map[string]any{"from": "go", "params": p}, nil
			})
		},
		Routes:     map[string]State{"echo": Shadow},
		OnMismatch: func(m Mismatch) { mu.Lock(); mismatches = append(mismatches, m); mu.Unlock() },
	})
	if got := value[map[string]any](t, r, "echo", "same"); got["from"] != "rust" {
		t.Fatalf("shadow echo = %v", got)
	}
	if got := value[map[string]any](t, r, "echo", "differs"); got["from"] != "rust" {
		t.Fatalf("shadow echo = %v", got)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(mismatches) != 1 || mismatches[0].Method != "echo" || !bytes.Contains(mismatches[0].Go, []byte(`"go"`)) {
		t.Fatalf("mismatches = %+v", mismatches)
	}
	// describe stays Rust's for a shadowed method.
	want, _ := rust.Core.Call(context.Background(), "dispatch.describe", nil)
	if got := callRaw(t, r, "dispatch.describe", nil); !bytes.Equal(got, want) {
		t.Fatalf("describe with a shadowed method = %s", got)
	}
}

// eventSource reads an event's data as {src, i}.
type eventSource struct {
	Src string `json:"src"`
	I   int    `json:"i"`
}

// readAll polls r from after until it has n events of the given sources, failing on any dropped poll, and checks that each source's events arrive in order with none missing and sequence numbers strictly growing.
func readAll(t *testing.T, r *Router, after uint64, want map[string]int) {
	t.Helper()
	next := map[string]int{}
	total, n := 0, 0
	for _, c := range want {
		n += c
	}
	var lastSeq uint64
	deadline := time.Now().Add(60 * time.Second)
	for total < n {
		if time.Now().After(deadline) {
			t.Fatalf("read %d of %d events: %v", total, n, next)
		}
		p := pollR(t, r, after, 1000)
		if p.Dropped {
			t.Fatalf("dropped after %d events", total)
		}
		for _, ev := range p.Events {
			if ev.Seq <= lastSeq {
				t.Fatalf("seq %d after %d", ev.Seq, lastSeq)
			}
			lastSeq = ev.Seq
			var d eventSource
			if err := json.Unmarshal(ev.Data, &d); err != nil {
				t.Fatalf("event %s: %v", ev.Data, err)
			}
			if d.I != next[d.Src] {
				t.Fatalf("%s: event %d arrived when %d was due", d.Src, d.I, next[d.Src])
			}
			next[d.Src]++
			total++
		}
		after = p.Next
	}
	for src, c := range want {
		if next[src] != c {
			t.Fatalf("%s: %d events, want %d", src, next[src], c)
		}
	}
}

func TestTenThousandRustEventsArriveInOrder(t *testing.T) {
	const n = 10000
	rust := newRust(wire.Options{RingCapacity: 2 * n})
	var goCore *wire.Core
	r := newRouter(t, rust, Options{RingCapacity: 3 * n, Register: func(c *wire.Core) { goCore = c }})
	head := pollR(t, r, 0, 0)
	var wg sync.WaitGroup
	wg.Go(func() {
		for i := range n {
			rust.Emit("rust", eventSource{"rust", i})
		}
	})
	wg.Go(func() {
		for i := range n / 4 {
			goCore.Emit("go", eventSource{"go", i})
		}
	})
	readAll(t, r, head.Next, map[string]int{"rust": n, "go": n / 4})
	wg.Wait()
}

func TestTenThousandRustEventsWithDefaultRings(t *testing.T) {
	// Default capacities on both rings: the emitter waits whenever it is 512 events ahead of the reader, which the forwarder and a reader keeping up never let either ring overflow.
	const n = 10000
	rust := newRust(wire.Options{})
	r := newRouter(t, rust, Options{})
	head := pollR(t, r, 0, 0)
	progress := make(chan int, n)
	failed := make(chan string, 1)
	go func() {
		after, got := head.Next, 0
		for got < n {
			p := pollR(t, r, after, 1000)
			if p.Dropped {
				failed <- fmt.Sprintf("dropped after %d events", got)
				return
			}
			for _, ev := range p.Events {
				var d eventSource
				_ = json.Unmarshal(ev.Data, &d)
				if d.I != got {
					failed <- fmt.Sprintf("event %d arrived when %d was due", d.I, got)
					return
				}
				got++
				progress <- got
			}
			after = p.Next
		}
	}()
	readUpTo := 0
	wait := func() {
		select {
		case readUpTo = <-progress:
		case msg := <-failed:
			t.Fatal(msg)
		case <-time.After(60 * time.Second):
			t.Fatalf("the reader stopped at %d", readUpTo)
		}
	}
	for i := range n {
		for i-readUpTo >= 512 {
			wait()
		}
		rust.Emit("rust", eventSource{"rust", i})
	}
	for readUpTo < n {
		wait()
	}
}

func TestRustLossIsReportedAsDropped(t *testing.T) {
	rust := newRust(wire.Options{RingCapacity: 8})
	rust.Emit("stale", eventSource{"stale", 0})
	gate := make(chan struct{})
	rust.mu.Lock()
	rust.gate = gate
	rust.mu.Unlock()
	r := newRouter(t, rust, Options{})
	head := pollR(t, r, 0, 0)
	if len(head.Events) != 1 || head.Events[0].Type != "stale" || head.Dropped {
		t.Fatalf("the first poll from the start = %+v, want the one event the Rust ring held", head)
	}
	// The forwarder now waits at the gate while the Rust ring overflows.
	for i := range 50 {
		rust.Emit("rust", eventSource{"rust", i})
	}
	close(gate)
	var got []int
	dropped := false
	after := head.Next
	for len(got) < 8 {
		p := pollR(t, r, after, 5000)
		dropped = dropped || p.Dropped
		for _, ev := range p.Events {
			var d eventSource
			_ = json.Unmarshal(ev.Data, &d)
			got = append(got, d.I)
		}
		after = p.Next
	}
	if !dropped {
		t.Fatal("the Rust ring's loss was not reported")
	}
	for k, i := range got {
		if i != 42+k {
			t.Fatalf("after the loss got %v, want 42..49", got)
		}
	}
	if p := pollR(t, r, after, 0); p.Dropped {
		t.Fatalf("the loss was reported again: %+v", p)
	}
}

// drain polls through call from after without waiting until a poll returns less than a full batch, and returns every event and whether any poll was dropped.
func drain(t *testing.T, call func(context.Context, string, []byte) ([]byte, error), after uint64) ([]wire.Event, bool) {
	t.Helper()
	var events []wire.Event
	dropped := false
	for {
		params, _ := json.Marshal(map[string]any{"after": after, "max": wire.MaxPollEvents, "wait_ms": 0})
		raw, err := call(context.Background(), "events.poll", params)
		if err != nil {
			t.Fatal(err)
		}
		e, err := wire.ParseEnvelope(raw)
		if err != nil || !e.OK {
			t.Fatalf("events.poll = %s (%v)", raw, err)
		}
		var p wire.Poll
		if err := json.Unmarshal(e.Value, &p); err != nil {
			t.Fatal(err)
		}
		events = append(events, p.Events...)
		dropped = dropped || p.Dropped
		after = p.Next
		if len(p.Events) < wire.MaxPollEvents {
			return events, dropped
		}
	}
}

// TestAPollFromTheStartSeesWhatTheRustRingHeld is msime-core-bridge's case: it stands in for crates/host-bridge, whose ring starts with the process, so a raw protocol client polling from 0 must get the events the Rust core emitted before its first poll, over more than one batch, and a loss the Rust ring had before that poll, as the Rust core itself answers them.
func TestAPollFromTheStartSeesWhatTheRustRingHeld(t *testing.T) {
	for _, c := range []struct {
		name     string
		capacity int
		n        int
		dropped  bool
	}{
		{"held", 0, 600, false},
		{"overflowed", 300, 700, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			rust := newRust(wire.Options{RingCapacity: c.capacity})
			for i := range c.n {
				rust.Emit("early", eventSource{"early", i})
			}
			want, wantDropped := drain(t, rust.Core.Call, 0)
			if wantDropped != c.dropped {
				t.Fatalf("the Rust ring answers dropped %v", wantDropped)
			}
			r := newRouter(t, rust, Options{})
			got, gotDropped := drain(t, r.Call, 0)
			if gotDropped != wantDropped || len(got) != len(want) {
				t.Fatalf("through the router: %d events, dropped %v; the Rust ring: %d events, dropped %v", len(got), gotDropped, len(want), wantDropped)
			}
			for k := range want {
				if got[k].Type != want[k].Type || !bytes.Equal(got[k].Data, want[k].Data) {
					t.Fatalf("event %d through the router = %+v, the Rust ring's = %+v", k, got[k], want[k])
				}
			}
			rust.Emit("late", eventSource{"late", 0})
			if p := pollR(t, r, got[len(got)-1].Seq, 5000); len(p.Events) != 1 || p.Events[0].Type != "late" {
				t.Fatalf("after the held events = %+v, want the late one", p)
			}
		})
	}
}

// TestAClientReadingTheHeadSkipsWhatTheRustRingHeld is the settings client's case: it reads the head of the ring before its pump starts (apps/settings-nsgo/internal/rust/client.go head, mirrored here), so the events another caller left in the Rust core never reach its pump.
func TestAClientReadingTheHeadSkipsWhatTheRustRingHeld(t *testing.T) {
	rust := newRust(wire.Options{})
	for i := range 300 {
		rust.Emit("stale", eventSource{"stale", i})
	}
	r := newRouter(t, rust, Options{})
	var head uint64
	for {
		p := pollR(t, r, head, 0)
		advanced := p.Next > head
		if advanced || p.Dropped {
			head = p.Next
		}
		if len(p.Events) < wire.MaxPollEvents || !advanced {
			break
		}
	}
	rust.Emit("fresh", eventSource{"fresh", 0})
	p := pollR(t, r, head, 5000)
	if p.Dropped || len(p.Events) != 1 || p.Events[0].Type != "fresh" {
		t.Fatalf("the pump's first poll from the head = %+v, want only the fresh event", p)
	}
}

// failingPoll fails the failAt-th events.poll it is called with, once.
type failingPoll struct {
	*rustCore
	mu     sync.Mutex
	polls  int
	failAt int
}

func (f *failingPoll) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	if method == "events.poll" {
		f.mu.Lock()
		f.polls++
		fail := f.polls == f.failAt
		f.mu.Unlock()
		if fail {
			return wire.EncodeErr(wire.Fail("dispatch_excluded", nil)), nil
		}
	}
	return f.rustCore.Call(ctx, method, params)
}

func TestACopyThatFailsHalfwayGoesOnWithoutRepeating(t *testing.T) {
	rust := newRust(wire.Options{})
	for i := range 300 {
		rust.Emit("early", eventSource{"early", i})
	}
	r := newRouter(t, &failingPoll{rustCore: rust, failAt: 2}, Options{})
	if got := callRaw(t, r, "events.poll", map[string]any{"after": 0}); !bytes.Contains(got, []byte("dispatch_excluded")) {
		t.Fatalf("a poll whose copy failed halfway = %s", got)
	}
	got, dropped := drain(t, r.Call, 0)
	if dropped || len(got) != 300 {
		t.Fatalf("after the retried copy: %d events, dropped %v", len(got), dropped)
	}
	for k, ev := range got {
		var d eventSource
		if err := json.Unmarshal(ev.Data, &d); err != nil || d.I != k {
			t.Fatalf("event %d = %s", k, ev.Data)
		}
	}
}

func TestAFailedFirstPollIsAnsweredAndRetried(t *testing.T) {
	rust := newRust(wire.Options{})
	rust.failEv = true
	r := newRouter(t, rust, Options{})
	if got := callRaw(t, r, "events.poll", map[string]any{"after": 0}); !bytes.Contains(got, []byte("dispatch_excluded")) {
		t.Fatalf("first poll = %s", got)
	}
	rust.mu.Lock()
	rust.failEv = false
	rust.mu.Unlock()
	head := pollR(t, r, 0, 0)
	rust.Emit("e", eventSource{"e", 0})
	if p := pollR(t, r, head.Next, 5000); len(p.Events) != 1 {
		t.Fatalf("after a retried start = %+v", p)
	}
}

func TestSendRoutesWithoutWaiting(t *testing.T) {
	rust := newRust(wire.Options{})
	r := newRouter(t, rust, Options{})
	value[any](t, r, "host.serve", map[string]any{"ops": []string{"open_url"}})
	r.Send("host.unserve", []byte(`{"ops":["open_url"]}`))
	if r.core.Serves("open_url") {
		t.Fatal("Send did not withdraw the op from the Go core")
	}
	r.Send("events.unwatch", []byte(`{"watch":1}`))
	rust.mu.Lock()
	sent := strings.Join(rust.sent, " ")
	rust.mu.Unlock()
	if sent != "host.unserve events.unwatch" {
		t.Fatalf("sent to the fallback: %s", sent)
	}
}

func TestSendWithoutASenderCallsOnAGoroutine(t *testing.T) {
	rust := newRust(wire.Options{})
	r := newRouter(t, struct{ Fallback }{rust}, Options{})
	value[any](t, r, "host.serve", map[string]any{"ops": []string{"open_url"}})
	r.Send("host.unserve", []byte(`{"ops":["open_url"]}`))
	deadline := time.Now().Add(5 * time.Second)
	for rust.Serves("open_url") {
		if time.Now().After(deadline) {
			t.Fatal("the fallback never got host.unserve")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestCloseStopsTheForwarderAndClosesBoth(t *testing.T) {
	rust := newRust(wire.Options{})
	r, err := phase2FirstRustFixtureNew(rust, Options{})
	if err != nil {
		t.Fatal(err)
	}
	pollR(t, r, 0, 0)
	waiting := make(chan error, 1)
	go func() {
		_, err := r.Call(context.Background(), "events.poll", []byte(`{"after":0,"wait_ms":25000}`))
		waiting <- err
	}()
	time.Sleep(20 * time.Millisecond)
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-waiting:
	case <-time.After(5 * time.Second):
		t.Fatal("a waiting poll outlived Close")
	}
	if _, err := r.Call(context.Background(), "events.poll", []byte(`{"after":0}`)); !errors.Is(err, wire.ErrClosed) {
		t.Fatalf("poll after Close: %v", err)
	}
	if _, err := rust.Core.Call(context.Background(), "echo", nil); !errors.Is(err, wire.ErrClosed) {
		t.Fatalf("the fallback is still open: %v", err)
	}
}
