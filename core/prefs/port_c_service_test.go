package prefs

import (
	"fmt"
	"strings"
	"testing"
)

func TestPortCClipboardRelayConfiguration(t *testing.T) {
	// rust: preferences/tests.rs::cloud_clipboard_relay_is_both_or_nothing_and_left_out_until_configured
	defaults := DefaultPreferences()
	if portHas(portObject(t, defaults), "cloud_clipboard_relay") || defaults.CloudClipboardRelay.IsConfigured() {
		t.Error("未配置中继应省略")
	}
	configured := func(url, token string) Preferences {
		p := DefaultPreferences()
		p.CloudClipboardRelay = CloudClipboardRelayPreferences{URL: url, Token: token}
		return p
	}
	token := "synthetic-relay-token"
	for _, row := range []struct {
		url, token string
		valid      bool
	}{
		{"https://relay.example.test", token, true}, {"https://relay.example.test/msime/", token, true}, {"http://127.0.0.1:8787", token, true}, {"http://localhost:8787/msime", token, true},
		{"http://relay.example.test", token, false}, {"https://relay.example.test/?q=1", token, false}, {"https://user:secret@relay.example.test", token, false}, {"https://relay.example.test#frag", token, false}, {"ftp://relay.example.test", token, false},
		{"https://relay.example.test", "", false}, {"https://relay.example.test", "too-short", false}, {"https://relay.example.test", "has a space in it", false}, {"", token, false},
	} {
		p := configured(row.url, row.token)
		err := p.Validate()
		if (err == nil) != row.valid {
			t.Errorf("合成中继配置有效性: %v，期望 %v", err, row.valid)
		}
		if !row.valid {
			portKind(t, err, PreferencesInvalidCloudClipboardRelay, "中继错误种类")
		}
	}
	p := configured("https://relay.example.test", token)
	back := portRoundTrip(t, p)
	portExpectEqual(t, back.CloudClipboardRelay, p.CloudClipboardRelay, "中继往返")
	if !back.CloudClipboardRelay.IsConfigured() {
		t.Error("中继应已配置")
	}
}

func TestPortCClipboardWebDavConfiguration(t *testing.T) {
	// rust: preferences/tests.rs::cloud_clipboard_webdav_is_all_or_nothing_and_exclusive_with_the_relay
	defaults := DefaultPreferences()
	if portHas(portObject(t, defaults), "cloud_clipboard_webdav") || defaults.CloudClipboardWebDav.IsConfigured() {
		t.Error("未配置网盘应省略")
	}
	configured := func(url, user, password string) Preferences {
		p := DefaultPreferences()
		p.CloudClipboardWebDav = CloudClipboardWebDavPreferences{URL: url, Username: user, Password: password}
		return p
	}
	user, password := "synthetic@example.test", "synthetic-app-password"
	for _, row := range []struct {
		url, user, password string
		valid               bool
	}{
		{"https://dav.example.test/dav/msime", user, password, true}, {"https://dav.example.test/dav/", user, password, true}, {"http://127.0.0.1:8080/dav", user, password, true},
		{"http://dav.example.test/dav", user, password, false}, {"https://user:secret@dav.example.test/dav", user, password, false}, {"https://dav.example.test/dav?x=1", user, password, false},
		{"https://dav.example.test/dav", "", password, false}, {"https://dav.example.test/dav", "has:colon", password, false}, {"https://dav.example.test/dav", "bad\a", password, false},
		{"https://dav.example.test/dav", user, "", false}, {"https://dav.example.test/dav", user, "bad\n", false}, {"https://dav.example.test/dav", strings.Repeat("u", 257), password, false}, {"", user, password, false},
	} {
		p := configured(row.url, row.user, row.password)
		err := p.Validate()
		if (err == nil) != row.valid {
			t.Errorf("合成网盘配置有效性: %v，期望 %v", err, row.valid)
		}
		if !row.valid {
			portKind(t, err, PreferencesInvalidCloudClipboardWebDav, "网盘错误种类")
		}
	}
	both := configured("https://dav.example.test/dav", user, password)
	both.CloudClipboardRelay = CloudClipboardRelayPreferences{URL: "https://relay.example.test", Token: "synthetic-relay-token"}
	portKind(t, both.Validate(), PreferencesInvalidCloudClipboardWebDav, "网盘与中继互斥")
	p := configured("https://dav.example.test/dav", user, password)
	back := portRoundTrip(t, p)
	portExpectEqual(t, back.CloudClipboardWebDav, p.CloudClipboardWebDav, "网盘往返")
	p.CloudClipboardWebDav.URL = "https://dav.example.test/dav?token=secret"
	redacted := p.RedactedForDiagnostics()
	portExpectEqual(t, portAt(redacted, "cloud_clipboard_webdav", "username"), Redacted, "诊断用户名")
	portExpectEqual(t, portAt(redacted, "cloud_clipboard_webdav", "password"), Redacted, "诊断密码")
	portExpectEqual(t, portAt(redacted, "cloud_clipboard_webdav", "url"), "https://dav.example.test/dav", "诊断地址")
	if strings.Contains(string(portMarshal(t, redacted)), "synthetic") {
		t.Error("诊断泄漏合成凭据")
	}
}

func TestPortCDictionaryWebDavConfiguration(t *testing.T) {
	// rust: preferences/tests.rs::dictionary_sync_webdav_is_all_or_nothing_redacted_and_kept_on_reset
	if portHas(portObject(t, DefaultPreferences()), "dictionary_sync_webdav") {
		t.Error("默认词库网盘应省略")
	}
	configured := func(url, user, password string) Preferences {
		p := DefaultPreferences()
		p.DictionarySyncWebDav = DictionarySyncWebDavPreferences{URL: url, Username: user, Password: password}
		return p
	}
	user, password := "synthetic@example.test", "synthetic-app-password"
	for _, row := range []struct {
		url, user, password string
		valid               bool
	}{
		{"https://dav.example.test/dav/", user, password, true}, {"http://127.0.0.1:8080/dav", user, password, true}, {"http://dav.example.test/dav", user, password, false}, {"https://dav.example.test/dav?x=1", user, password, false}, {"https://dav.example.test/dav", "has:colon", password, false}, {"https://dav.example.test/dav", user, "", false}, {"", user, password, false},
	} {
		p := configured(row.url, row.user, row.password)
		err := p.Validate()
		if (err == nil) != row.valid {
			t.Errorf("合成词库网盘有效性: %v，期望 %v", err, row.valid)
		}
		if !row.valid {
			portKind(t, err, PreferencesInvalidDictionarySyncWebDav, "词库网盘错误种类")
		}
	}
	both := configured("https://dav.example.test/dav", user, password)
	both.CloudClipboardWebDav = CloudClipboardWebDavPreferences{URL: "https://dav.example.test/dav", Username: user, Password: password}
	if err := both.Validate(); err != nil {
		t.Error(err)
	}
	p := configured("https://dav.example.test/dav?token=secret", user, password)
	redacted := p.RedactedForDiagnostics()
	portExpectEqual(t, portAt(redacted, "dictionary_sync_webdav", "username"), Redacted, "诊断用户名")
	portExpectEqual(t, portAt(redacted, "dictionary_sync_webdav", "password"), Redacted, "诊断密码")
	portExpectEqual(t, portAt(redacted, "dictionary_sync_webdav", "url"), "https://dav.example.test/dav", "诊断地址")
	if strings.Contains(string(portMarshal(t, redacted)), "synthetic") {
		t.Error("诊断泄漏合成凭据")
	}
	found := false
	for _, slot := range p.CredentialSlots() {
		if slot.Path == "dictionary_sync_webdav.password" {
			found = true
		}
	}
	if !found {
		t.Error("词库网盘密码应列为凭据")
	}
	p.DictionarySyncWebDav.URL = "https://dav.example.test/dav"
	portExpectEqual(t, p.RestoredToDefaults().DictionarySyncWebDav, p.DictionarySyncWebDav, "恢复保留网盘")
}

func TestPortCNetworkDefaultsAndStore(t *testing.T) {
	// rust: preferences/tests.rs::network_proxy_defaults_match_the_windows_release_and_stay_out_of_the_document
	defaults := DefaultPreferences()
	portExpectEqual(t, defaults.Network.ProxyMode, ProxyModeSystem, "默认代理模式")
	if defaults.Network.ProxyServer != "" {
		t.Error("默认代理服务器应为空")
	}
	document := portObject(t, defaults)
	if portHas(document, "network") {
		t.Error("默认代理应省略")
	}
	portExpectEqual(t, portMust[Preferences](t, document).Network, NetworkPreferences{}, "旧文档代理")
	emptyCustom := DefaultPreferences()
	emptyCustom.Network.ProxyMode = ProxyModeCustom
	portExpectEqual(t, portAt(portObject(t, emptyCustom), "network", "proxy_mode"), "custom", "显式 custom 编码")
	portExpectEqual(t, emptyCustom.Network.EffectiveMode(), ProxyModeSystem, "空 custom 生效模式")
	store := portStore(t)
	saved := portSave(t, store, 0, emptyCustom)
	portExpectEqual(t, portLoad(t, store), saved, "代理保存重载")
	portExpectEqual(t, saved.Preferences.Network, emptyCustom.Network, "保存原始代理模式")
}

func TestPortCNetworkServerValidationAndRestore(t *testing.T) {
	// rust: preferences/tests.rs::network_proxy_server_is_validated_and_restored_with_the_services
	valid := func(server string) error {
		p := DefaultPreferences()
		p.Network = NetworkPreferences{ProxyMode: ProxyModeCustom, ProxyServer: server}
		return p.Validate()
	}
	for _, server := range []string{"127.0.0.1:7890", "http://127.0.0.1:7890", ""} {
		if err := valid(server); err != nil {
			t.Error(err)
		}
	}
	for _, server := range []string{"127.0.0.1", "http://user:secret@127.0.0.1:7890"} {
		portKind(t, valid(server), PreferencesInvalidNetwork, "无效合成代理服务器")
	}
	configured := DefaultPreferences()
	configured.Network = NetworkPreferences{ProxyMode: ProxyModeCustom, ProxyServer: "127.0.0.1:7890"}
	portExpectEqual(t, configured.RestoredToDefaults().Network, configured.Network, "恢复保留代理")
}

func TestPortCHelpcodeTriggerKeys(t *testing.T) {
	// rust: preferences/tests.rs::helpcode_trigger_keys_roundtrip_independently_and_validate
	old := portMust[HelpcodePreferences](t, map[string]any{"enabled": true, "schema": "ziranma"})
	if old.TriggerKey != "" {
		t.Error("旧文档触发键应为空")
	}
	directory := t.TempDir()
	store := NewPreferencesStore(directory)
	for revision, key := range []string{"", ";", "/", "\\", "`", "="} {
		p := DefaultPreferences()
		p.QuanpinHelpcode.TriggerKey = key
		p.ShuangpinHelpcode.TriggerKey = "/"
		if err := p.Validate(); err != nil {
			t.Error(err)
		}
		portSave(t, store, uint64(revision), p)
		loaded := portLoad(t, NewPreferencesStore(directory)).Preferences
		portExpectEqual(t, loaded.QuanpinHelpcode.TriggerKey, key, "全拼触发键")
		portExpectEqual(t, loaded.ShuangpinHelpcode.TriggerKey, "/", "双拼触发键")
	}
	for _, key := range []string{"a", "1", " ", "'", "Shift", "Ctrl+;", ";;", "；"} {
		for _, shuangpin := range []bool{false, true} {
			p := DefaultPreferences()
			family := &p.QuanpinHelpcode
			if shuangpin {
				family = &p.ShuangpinHelpcode
			}
			family.TriggerKey = key
			portKind(t, p.Validate(), PreferencesInvalidHelpcodeTriggerKey, "无效触发键")
		}
	}
}

func TestPortCCrossCommitSpacing(t *testing.T) {
	// rust: preferences/tests.rs::cross_commit_spacing_is_independent_and_validates_excluded_apps
	p := DefaultPreferences()
	defaults := portObject(t, p)
	if p.CrossCommitSpacing || portHas(defaults, "cross_commit_spacing") || portHas(defaults, "cross_commit_spacing_excluded_apps") {
		t.Error("跨上屏空格默认应关闭且省略")
	}
	p.CrossCommitSpacing = true
	p.CrossCommitSpacingExcludedApps = []string{"app.example.Editor"}
	if err := p.Validate(); err != nil {
		t.Error(err)
	}
	if p.ChineseEnglishSpacing {
		t.Error("中英空格开关应独立")
	}
	portExpectEqual(t, portRoundTrip(t, p), p, "跨上屏空格往返")
	many := []string{}
	for index := 0; index < 33; index++ {
		many = append(many, fmt.Sprintf("app.example.Editor%d", index))
	}
	for _, invalid := range [][]string{{""}, {" app.example.Editor"}, {"app/example/Editor"}, {"app.example.Editor", "APP.EXAMPLE.EDITOR"}, {strings.Repeat("x", 65)}, many} {
		p.CrossCommitSpacingExcludedApps = invalid
		portKind(t, p.Validate(), PreferencesInvalidCrossCommitSpacingApps, "无效排除应用列表")
	}
}
