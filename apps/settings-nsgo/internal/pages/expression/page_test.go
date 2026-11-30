package expression_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/ai/aitest"
	"msime/settings-nsgo/internal/pages/ai/providers"
	"msime/settings-nsgo/internal/pages/expression"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

// shown waits until some text on the page contains want.
func shown(f *aitest.Fixture, want string) {
	f.T.Helper()
	f.App.WaitUntil(5*time.Second, func() bool {
		for _, text := range f.App.Texts() {
			if strings.Contains(text, want) {
				return true
			}
		}
		return false
	})
}

// recorder keeps the params of the calls a handler served.
type recorder struct {
	mu    sync.Mutex
	calls map[string][]map[string]any
}

func (r *recorder) add(method string, raw json.RawMessage) {
	var p map[string]any
	_ = json.Unmarshal(raw, &p)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.calls == nil {
		r.calls = map[string][]map[string]any{}
	}
	r.calls[method] = append(r.calls[method], p)
}

func (r *recorder) last(method string) map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	list := r.calls[method]
	if len(list) == 0 {
		return nil
	}
	return list[len(list)-1]
}

func (r *recorder) count(method string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.calls[method])
}

func checks(r *recorder) func(c *rusttest.Core) {
	return func(c *rusttest.Core) {
		c.HandleJob(aitest.Ext(providers.MethodTest, rust.JobAllowed), func(_ *rusttest.Job, raw json.RawMessage) (any, error) {
			r.add(providers.MethodTest, raw)
			return map[string]any{"ok": true, "message": "翻译配置可用。"}, nil
		})
		c.Handle(aitest.Text(expression.MethodEndpointIssue, "endpoint"), func(raw json.RawMessage) (any, error) {
			var endpoint string
			_ = json.Unmarshal(raw, &endpoint)
			if strings.HasPrefix(endpoint, "http://example") {
				return map[string]any{"issue": "远程翻译服务必须使用 HTTPS；HTTP 仅支持本机回环地址。", "accepted": false}, nil
			}
			return map[string]any{"issue": "", "accepted": true}, nil
		})
	}
}

func punctuation(cx *core.Scope) core.Node { return expression.New(cx) }

func TestThePunctuationChoiceWritesOnlyWhatItMeans(t *testing.T) {
	f := aitest.Start(t, aitest.Setup{Doc: map[string]any{"chinese_punctuation": true, "punctuation_lock": "follow"}}, punctuation)
	f.Choose("punctuation-mode-select", "始终英文标点")
	f.Saved("punctuation_lock", "english")
	// A lock leaves the starting punctuation, which syncs to the user's other devices.
	f.Saved("chinese_punctuation", true)
	f.Choose("punctuation-mode-select", "英文标点")
	f.Saved("punctuation_lock", "follow")
	f.Saved("chinese_punctuation", false)

	f.App.Press("punctuation-more >> label:更多选项")
	f.App.Press("smart-switch")
	f.Saved("smart_punctuation", false)
	f.Saved("smart_punctuation_direct_digit", false)
	f.Saved("smart_punctuation_direct_letter", false)
	if f.App.Enabled("smart-repeat-switch") {
		t.Fatal("a refinement can change while smart punctuation is off")
	}
	// The only enumeration comma key on cannot go off.
	if f.App.Enabled("comma-backslash-switch") {
		t.Fatal("the last enumeration comma key can go off")
	}
	f.App.Press("comma-slash-switch")
	f.Saved("enumeration_comma_slash", true)
	f.Saved("enumeration_comma_backslash", true)
}

func TestMacOSTranslationServicesAndTheirSecrets(t *testing.T) {
	r := &recorder{}
	doc := map[string]any{"candidate_translations": true, "tencent_tmt": map[string]any{"enabled": true, "secret_id": "", "secret_key": "", "region": "ap-guangzhou"},
		"niutrans": map[string]any{"enabled": false, "app_id": "app-1", "apikey": "niu-stored-key"}, "custom_translation": map[string]any{"enabled": false, "endpoint": "", "api_key": ""}}
	f := aitest.Start(t, aitest.Setup{Doc: doc, Core: checks(r)}, expression.New)
	f.App.Press("tab-" + expression.TabProviders)
	// Tencent without secrets is never asked, so it shows as the offline translation.
	f.App.WaitFor("translation-service", 5*time.Second)
	shown(f, "离线翻译（不联网）")
	f.Choose("translation-service-select", "小牛翻译（NiuTrans）")
	f.Saved("niutrans.enabled", true)
	f.Saved("tencent_tmt.enabled", false)
	f.Saved("translation_account", false)
	f.App.WaitFor("niutrans-key-input", 5*time.Second)
	if f.App.Find("niutrans-key-input").Text != "" {
		t.Fatal("the stored NiuTrans key shows")
	}
	for _, s := range f.App.Texts() {
		if strings.Contains(s, "niu-stored-key") {
			t.Fatalf("a stored key shows: %q", s)
		}
	}
	f.App.Press("niutrans-test-button")
	f.WaitText("niutrans-test-status", "翻译配置可用")
	sent := r.last(providers.MethodTest)
	config, _ := sent["config"].(map[string]any)
	if sent["service"] != providers.ServiceNiuTrans || config["apikey"] != "niu-stored-key" || config["app_id"] != "app-1" {
		t.Fatalf("check sent %v", sent)
	}

	f.Choose("translation-service-select", "腾讯云机器翻译")
	f.App.WaitFor("tencent-key-input", 5*time.Second)
	f.WaitText("tencent-warning", "未填写腾讯云凭据，填好之前候选仍用离线翻译")
	f.App.Type("tencent-key-input", "tencent-secret\n")
	f.Saved("tencent_tmt.secret_key", "tencent-secret")
	if f.App.Find("tencent-key-input").Text != "" {
		t.Fatal("the committed key stays visible")
	}

	f.Choose("translation-service-select", "自定义（DeepLX 或 DeepL API）")
	f.App.WaitFor("custom-endpoint-input", 5*time.Second)
	f.App.Type("custom-endpoint-input", "http://example.com/translate\n")
	f.Saved("custom_translation.endpoint", "http://example.com/translate")
	f.WaitText("custom-endpoint-issue", "远程翻译服务必须使用 HTTPS")
	if f.App.Enabled("custom-test-button") {
		t.Fatal("an endpoint with an issue can be checked")
	}
	f.App.Clear("custom-endpoint-input")
	f.App.Type("custom-endpoint-input", "https://api-free.deepl.com/v2/translate\n")
	f.WaitText("custom-key-issue", "DeepL 官方 API 需要填写 Auth Key")
}

func TestLinuxTencentCredentialGoesToTheProviderFile(t *testing.T) {
	r := &recorder{}
	setup := aitest.Setup{Platform: hostenv.PlatformLinux,
		Doc: map[string]any{"candidate_translations": true, "tencent_tmt": map[string]any{"enabled": true, "secret_id": "", "secret_key": "", "region": "ap-guangzhou"}},
		Core: func(c *rusttest.Core) {
			checks(r)(c)
			c.Handle(aitest.Void(providers.MethodLinuxStatus), func(json.RawMessage) (any, error) {
				return map[string]any{"ai": []any{}, "tencent": map[string]any{"region": "ap-beijing"}, "tencentInvalid": false}, nil
			})
			c.Handle(aitest.Ext(providers.MethodLinuxSaveTencent, rust.JobNever), func(raw json.RawMessage) (any, error) {
				r.add(providers.MethodLinuxSaveTencent, raw)
				return map[string]any{"ai": []any{}, "tencent": map[string]any{"region": "ap-beijing"}}, nil
			})
		}}
	f := aitest.Start(t, setup, expression.New)
	f.App.Press("tab-" + expression.TabProviders)
	f.WaitText("tencent-linux-status", "腾讯云凭据已保存")
	// A rebinding keeps both stored secrets: only typed ones travel.
	f.App.Type("tencent-key-input", "new-key")
	f.App.Press("tencent-credential-save")
	f.App.WaitUntil(5*time.Second, func() bool { return r.count(providers.MethodLinuxSaveTencent) == 1 })
	sent := r.last(providers.MethodLinuxSaveTencent)
	if _, id := sent["secret_id"]; id || sent["secret_key"] != "new-key" || sent["region"] != "ap-beijing" {
		t.Fatalf("save sent %v", sent)
	}
	f.App.WaitUntil(5*time.Second, func() bool { return f.App.Find("tencent-key-input").Text == "" })
	f.App.Press("tencent-test-button")
	f.WaitText("tencent-test-status", "翻译配置可用")
	if c, _ := r.last(providers.MethodTest)["config"].(map[string]any); len(c) != 0 {
		t.Fatalf("the Linux check sent %v", c)
	}
}

func TestAndroidTranslatesThroughTheAccountSwitch(t *testing.T) {
	f := aitest.Start(t, aitest.Setup{Platform: hostenv.PlatformAndroid, Doc: map[string]any{"candidate_translations": true}}, expression.New)
	if f.App.Exists("tab-"+expression.TabProviders) || f.App.Exists("service-group") {
		t.Fatal("Android shows the translation services")
	}
	f.App.Press("translation-account-switch")
	f.Saved("translation_account", true)
	f.Saved("tencent_tmt.enabled", false)
	f.App.Press("ai-notice-open")
}

func TestMacOSSaysWhichSystemLanguagesAreMissing(t *testing.T) {
	var mu sync.Mutex
	opened := 0
	setup := aitest.Setup{Doc: map[string]any{"candidate_translations": true, "translation_target_language": "ja"}, Core: func(c *rusttest.Core) {
		c.Handle(aitest.Void(expression.MethodOnDeviceLanguages), func(json.RawMessage) (any, error) { return []string{"ja", "en"}, nil })
		c.Handle(aitest.Void(expression.MethodOpenLanguages), func(json.RawMessage) (any, error) {
			mu.Lock()
			opened++
			mu.Unlock()
			return nil, nil
		})
	}}
	f := aitest.Start(t, setup, expression.New)
	f.App.Press("tab-" + expression.TabGloss)
	shown(f, "中文（简体）→ 日语」")
	f.App.Press("on-device-open")
	f.App.WaitUntil(5*time.Second, func() bool { mu.Lock(); defer mu.Unlock(); return opened == 1 })
	f.Choose("translation-target-select", "英语")
	shown(f, "中文（简体）→ 英语」")
}

func TestLinuxOffersTheReadingDownloads(t *testing.T) {
	setup := aitest.Setup{Platform: hostenv.PlatformLinux, Doc: map[string]any{"candidate_translations": true, "translation_target_language": "fr", "candidate_pronunciation": true},
		Core: func(c *rusttest.Core) {
			c.Handle(rust.Method{Name: expression.MethodResourcePacks, Shape: "multi"}, func(json.RawMessage) (any, error) {
				return []any{map[string]any{"id": expression.PackPronunciations, "state": "missing", "size": 4e6},
					map[string]any{"id": expression.PackTargetPronunciations, "state": "missing", "size": 9e6}}, nil
			})
			c.HandleJob(aitest.JSONMethod(expression.MethodResourcePackInstall, rust.JobRequired), func(*rusttest.Job, json.RawMessage) (any, error) { return nil, nil })
		}}
	f := aitest.Start(t, setup, expression.New)
	f.App.Press("tab-" + expression.TabGloss)
	f.App.WaitFor("pack-"+expression.PackPronunciations, 5*time.Second)
	f.App.WaitFor("pack-"+expression.PackTargetPronunciations, 5*time.Second)
	f.Choose("translation-target-select", "英语")
	f.App.WaitForGone("pack-"+expression.PackTargetPronunciations, 5*time.Second)
}

// startGate holds job.start until hold is closed, so a press lands before the job is known.
type startGate struct {
	*rusttest.Core
	hold chan struct{}
}

func (g startGate) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	if method == "job.start" {
		<-g.hold
	}
	return g.Core.Call(ctx, method, params)
}

// 取消 shows as soon as 下载 is pressed, before job.start answers; a press then still cancels the download once it is known.
func TestCancellingAReadingDownloadBeforeItStartedStillStopsIt(t *testing.T) {
	hold := make(chan struct{})
	release := sync.OnceFunc(func() { close(hold) })
	setup := aitest.Setup{Platform: hostenv.PlatformLinux, Doc: map[string]any{"candidate_translations": true, "translation_target_language": "en", "candidate_pronunciation": true},
		Core: func(c *rusttest.Core) {
			c.Handle(rust.Method{Name: expression.MethodResourcePacks, Shape: "multi"}, func(json.RawMessage) (any, error) {
				return []any{map[string]any{"id": expression.PackPronunciations, "state": "missing", "size": 4e6}}, nil
			})
			c.HandleJob(aitest.JSONMethod(expression.MethodResourcePackInstall, rust.JobRequired), func(job *rusttest.Job, _ json.RawMessage) (any, error) {
				<-job.Cancelled()
				return nil, rusttest.Failf("local_model_cancelled", nil)
			})
		},
		Transport: func(c *rusttest.Core) rust.Transport { return startGate{Core: c, hold: hold} }}
	f := aitest.Start(t, setup, expression.New)
	t.Cleanup(release)
	f.App.Press("tab-" + expression.TabGloss)
	f.App.WaitFor("pack-"+expression.PackPronunciations+"-install", 5*time.Second)
	f.App.Press("pack-" + expression.PackPronunciations + "-install")
	f.App.Press("pack-" + expression.PackPronunciations + "-cancel")
	release()
	f.App.WaitFor("pack-"+expression.PackPronunciations+"-install", 5*time.Second)
	if n := len(f.Core.CallsTo("job.cancel")); n != 1 {
		t.Fatalf("%d job.cancel calls", n)
	}
}

// local is the embedded offline model: its catalog, the settings write and the model pack, and translations that end when released or cancelled.
type local struct {
	recorder
	installed bool
	release   chan struct{}
}

func (l *local) serve(c *rusttest.Core) {
	c.Handle(aitest.Void(expression.MethodLocalCatalog), func(json.RawMessage) (any, error) {
		return map[string]any{"available": true, "source": "https://huggingface.co/pfnet/plamo-3-translate-0.8b-GGUF", "pack": "local-translation",
			"model": "PLaMo 0.8B Q4_K_M", "size": 5e8, "languages": []any{map[string]any{"code": "en", "name": "英语"}, map[string]any{"code": "ja", "name": "日语"}}}, nil
	})
	c.Handle(aitest.JSONMethod(expression.MethodLocalSettings, rust.JobNever), func(raw json.RawMessage) (any, error) {
		l.add(expression.MethodLocalSettings, raw)
		return map[string]any{"revision": 2, "local_translation": map[string]any{"enabled": true, "target_language": "en"}}, nil
	})
	c.Handle(rust.Method{Name: expression.MethodResourcePacks, Shape: "multi"}, func(json.RawMessage) (any, error) {
		l.mu.Lock()
		defer l.mu.Unlock()
		state := "missing"
		if l.installed {
			state = "installed"
		}
		return []any{map[string]any{"id": "local-translation", "state": state, "size": 5e8}}, nil
	})
	c.HandleJob(aitest.JSONMethod(expression.MethodResourcePackInstall, rust.JobRequired), func(job *rusttest.Job, raw json.RawMessage) (any, error) {
		l.add(expression.MethodResourcePackInstall, raw)
		job.Progress(map[string]any{"phase": "download", "done": 1e8, "total": 5e8})
		l.mu.Lock()
		l.installed = true
		l.mu.Unlock()
		return nil, nil
	})
	c.HandleJob(aitest.JSONMethod(expression.MethodLocalTranslate, rust.JobRequired), func(job *rusttest.Job, raw json.RawMessage) (any, error) {
		l.add(expression.MethodLocalTranslate, raw)
		select {
		case <-job.Cancelled():
			return nil, rusttest.Failf("local_translation_cancelled", nil)
		case <-l.release:
			return map[string]any{"translation": "What time is it now?"}, nil
		}
	})
}

func TestTheOfflineModelInstallsTurnsOnAndTranslates(t *testing.T) {
	l := &local{release: make(chan struct{})}
	f := aitest.Start(t, aitest.Setup{Doc: map[string]any{"candidate_translations": true, "local_translation": map[string]any{"enabled": false, "target_language": "en"}},
		Core: l.serve}, expression.New)
	f.App.Press("tab-" + expression.TabProviders)
	f.App.WaitFor("local-enable", 5*time.Second)
	if f.App.Enabled("local-enable-switch") {
		t.Fatal("the model can be turned on before it is installed")
	}
	f.App.Press("local-model-install")
	f.App.WaitUntil(5*time.Second, func() bool { return f.App.Enabled("local-enable-switch") })
	if p := l.last(expression.MethodResourcePackInstall); p["pack"] != "local-translation" || p["state_root"] != aitest.Dir {
		t.Fatalf("install sent %v", p)
	}
	f.App.Press("local-enable-switch")
	f.App.WaitUntil(5*time.Second, func() bool { return l.count(expression.MethodLocalSettings) == 1 })
	update, _ := l.last(expression.MethodLocalSettings)["update"].(map[string]any)
	if update["enabled"] != true || update["target_language"] != "en" || update["expected_revision"] != float64(1) {
		t.Fatalf("settings update %v", update)
	}

	// A translation can be stopped, and one let run answers.
	f.App.Type("local-trial-input", "现在几点了")
	f.App.Press("local-trial-run")
	f.App.WaitFor("local-trial-stop", 5*time.Second)
	f.App.Press("local-trial-stop")
	f.WaitText("local-trial-status", "已停止。")
	close(l.release)
	f.App.Press("local-trial-run")
	f.WaitText("local-trial-output", "What time is it now?")
	if p := l.last(expression.MethodLocalTranslate); p["text"] != "现在几点了" || p["target_language"] != "en" {
		t.Fatalf("translation sent %v", p)
	}
}

func TestModelHelpers(t *testing.T) {
	p := expression.PunctuationOf(func(path string) any {
		return map[string]any{"enumeration_comma_backslash": false, "enumeration_comma_slash": false}[path]
	})
	if !p.CommaBackslash || p.CommaSlash || p.Mode() != expression.ModeChinese {
		t.Fatalf("defaults %+v", p)
	}
	if !expression.IsDeepL("https://api.deepl.com/v2/translate") || expression.IsDeepL("https://api.deepl.com:8443/v2/translate") || expression.IsDeepL("http://api.deepl.com/v2/translate") {
		t.Fatal("DeepL detection")
	}
	if expression.TencentIssue("AKID-1", "key", "ap-guangzhou") != expression.IssueNone || expression.TencentIssue("AKID 1", "", "") != expression.IssueSecretID ||
		expression.TencentIssue("", "", "ap guangzhou") != expression.IssueRegion {
		t.Fatal("Tencent issues")
	}
	tr := expression.Translation{TencentEnabled: true, Account: true}
	if tr.StoredService(expression.Host{MacOS: true}) != expression.ServiceAccount || tr.Service(expression.Host{Linux: true}, false) != expression.ServiceAccount {
		t.Fatal("an unconfigured Tencent hides the account")
	}
	tr.Account = false
	if tr.Service(expression.Host{MacOS: true}, false) != expression.ServiceNone || tr.Service(expression.Host{MacOS: true}, true) != expression.ServiceTencent ||
		tr.Service(expression.Host{Linux: true}, false) != expression.ServiceTencent {
		t.Fatal("Tencent without secrets")
	}
	if !expression.ValidTrial("现在几点了") || expression.ValidTrial(" ") || expression.ValidTrial("a\nb") || expression.ValidTrial(strings.Repeat("字", 257)) {
		t.Fatal("trial validation")
	}
}
