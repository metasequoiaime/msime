//go:build unix

package credentials

import (
	"bytes"
	"context"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"msime/core/base/pathtrust/pathtrusttest"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/edition"
)

func ptr(value string) *string { return &value }

// readJSON is the tests' read: the file at path parsed as JSON.
func readJSON(t *testing.T, path string) any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var value any
	if err := sjson.Unmarshal(data, &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func field(value any, keys ...string) any {
	for _, key := range keys {
		object, ok := value.(map[string]any)
		if !ok {
			return nil
		}
		value = object[key]
	}
	return value
}

func assertJSON(t *testing.T, path string, want any) {
	t.Helper()
	if got := readJSON(t, path); !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %#v, want %#v", filepath.Base(path), got, want)
	}
}

func assertMode(t *testing.T, path string, want fs.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Errorf("%s mode = %o, want %o", path, got, want)
	}
}

func assertError(t *testing.T, got error, want Error) {
	t.Helper()
	if got != want {
		t.Errorf("error = %v, want %v", got, want)
	}
}

func mustStatus(t *testing.T, directory string) Status {
	t.Helper()
	status, err := StatusIn(directory)
	if err != nil {
		t.Fatal(err)
	}
	return status
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// TestSavesAnOwnerOnlyAIProfileTheProviderReads ports saves_an_owner_only_ai_profile_the_provider_reads (credentials_file.rs:1062-1101), and checks the bytes are serde_json::to_vec_pretty's with a final line feed.
func TestSavesAnOwnerOnlyAIProfileTheProviderReads(t *testing.T) {
	root := filepath.Join(t.TempDir(), "msime-client")
	if err := SaveAIIn(root, "deepseek", " https://api.deepseek.com/chat/completions ", "deepseek-chat", ptr(" sk-abc\n")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, AIFile)
	assertMode(t, path, 0o600)
	assertMode(t, root, 0o700)
	assertJSON(t, path, map[string]any{"profiles": map[string]any{"deepseek": map[string]any{
		"endpoint": "https://api.deepseek.com/chat/completions",
		"model":    "deepseek-chat",
		"token":    "sk-abc",
	}}})
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"profiles\": {\n    \"deepseek\": {\n      \"endpoint\": \"https://api.deepseek.com/chat/completions\",\n      \"model\": \"deepseek-chat\",\n      \"token\": \"sk-abc\"\n    }\n  }\n}\n"
	if string(data) != want {
		t.Errorf("bytes = %q, want %q", data, want)
	}
	if exists(path + ".new") {
		t.Error("temporary file left behind")
	}
	status := mustStatus(t, root)
	if want := []AICredentialStatus{{Provider: "deepseek", Endpoint: "https://api.deepseek.com/chat/completions", Model: "deepseek-chat"}}; !reflect.DeepEqual(status.AI, want) {
		t.Errorf("status.AI = %+v", status.AI)
	}
	if status.AIInvalid || status.Tencent != nil {
		t.Errorf("status = %+v", status)
	}
}

// TestReportsARetiredArkModelBindingAsItsSuccessor ports reports_a_retired_ark_model_binding_as_its_successor (credentials_file.rs:1103-1148).
func TestReportsARetiredArkModelBindingAsItsSuccessor(t *testing.T) {
	root := filepath.Join(t.TempDir(), "msime-client")
	ark := "https://ark.cn-beijing.volces.com/api/v3/chat/completions"
	if err := SaveAIIn(root, "volcengine", ark, "doubao-seed-1.6-flash", ptr("ark-key")); err != nil {
		t.Fatal(err)
	}
	if err := SaveAIIn(root, "custom", "https://gateway.example/v1/chat/completions", "doubao-seed-1.6", ptr("gateway-key")); err != nil {
		t.Fatal(err)
	}
	// The preferences read the same old name as mini; the settings page compares against this binding, and only when both agree does it not ask for a new save.
	want := []AICredentialStatus{
		{Provider: "custom", Endpoint: "https://gateway.example/v1/chat/completions", Model: "doubao-seed-1.6"},
		{Provider: "volcengine", Endpoint: ark, Model: "doubao-seed-2-0-mini-260428"},
	}
	if got := mustStatus(t, root).AI; !reflect.DeepEqual(got, want) {
		t.Errorf("status.AI = %+v", got)
	}
	// Only the reported value changes; the file is rewritten on the user's next save and the key stays as it is.
	document := readJSON(t, filepath.Join(root, AIFile))
	if got := field(document, "profiles", "volcengine", "model"); got != "doubao-seed-1.6-flash" {
		t.Errorf("stored model = %v", got)
	}
	if got := field(document, "profiles", "volcengine", "token"); got != "ark-key" {
		t.Errorf("stored token = %v", got)
	}
}

// TestKeepsTheTokenWhenRebindingAndFoldsATopLevelEntry ports keeps_the_token_when_rebinding_and_folds_a_top_level_entry (credentials_file.rs:1150-1186).
func TestKeepsTheTokenWhenRebindingAndFoldsATopLevelEntry(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, AIFile)
	if err := os.WriteFile(path, []byte(`{"provider":"openai","endpoint":"https://api.openai.com/v1/chat/completions","model":"gpt-4o","token":"sk-old","note":"mine"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SaveAIIn(root, "openai", "https://api.openai.com/v1/chat/completions", "gpt-4.1", nil); err != nil {
		t.Fatal(err)
	}
	if err := SaveAIIn(root, "kimi", "https://api.moonshot.cn/v1/chat/completions", "kimi-k2", ptr("sk-kimi")); err != nil {
		t.Fatal(err)
	}
	document := readJSON(t, path)
	for _, c := range []struct {
		keys []string
		want any
	}{
		{[]string{"profiles", "openai", "token"}, "sk-old"},
		{[]string{"profiles", "openai", "model"}, "gpt-4.1"},
		{[]string{"profiles", "openai", "note"}, "mine"},
		{[]string{"profiles", "kimi", "token"}, "sk-kimi"},
		{[]string{"provider"}, nil},
	} {
		if got := field(document, c.keys...); got != c.want {
			t.Errorf("%v = %v, want %v", c.keys, got, c.want)
		}
	}
	if err := ClearAIIn(root, "openai"); err != nil {
		t.Fatal(err)
	}
	if err := ClearAIIn(root, "kimi"); err != nil {
		t.Fatal(err)
	}
	if exists(path) {
		t.Error("file still exists after the last profile was cleared")
	}
}

// TestRejectsWhatTheProviderWouldRefuse ports rejects_what_the_provider_would_refuse (credentials_file.rs:1188-1237).
func TestRejectsWhatTheProviderWouldRefuse(t *testing.T) {
	root := t.TempDir()
	save := func(endpoint, model string, token *string) error {
		return SaveAIIn(root, "openai", endpoint, model, token)
	}
	endpoint := "https://api.openai.com/v1/chat/completions"
	assertError(t, save("http://api.openai.com/v1", "m", ptr("sk")), ErrInvalidEndpoint)
	assertError(t, save("https://user:pass@api.openai.com/v1", "m", ptr("sk")), ErrInvalidEndpoint)
	assertError(t, save("https://api.openai.com/v1#x", "m", ptr("sk")), ErrInvalidEndpoint)
	assertError(t, save(endpoint, " ", ptr("sk")), ErrInvalidModel)
	assertError(t, save(endpoint, "m", ptr("sk key")), ErrInvalidToken)
	assertError(t, save(endpoint, "m", ptr("<token>")), ErrInvalidToken)
	assertError(t, save(endpoint, "m", ptr("FAKESECRET_x")), ErrInvalidToken)
	assertError(t, save(endpoint, "m", ptr("密钥")), ErrInvalidToken)
	assertError(t, save(endpoint, "m", nil), ErrTokenRequired)
	assertError(t, SaveAIIn(root, "", endpoint, "m", ptr("sk")), ErrInvalidProvider)
	if exists(filepath.Join(root, AIFile)) {
		t.Error("a refused save wrote the file")
	}
}

// TestAcceptsCleartextOnlyForLocalNetworkEndpoints ports accepts_cleartext_only_for_local_network_endpoints (credentials_file.rs:1239-1261).
func TestAcceptsCleartextOnlyForLocalNetworkEndpoints(t *testing.T) {
	root := t.TempDir()
	assertError(t, SaveAIIn(root, "openai", "http://8.8.8.8/v1", "m", ptr("sk")), ErrInvalidEndpoint)
	if exists(filepath.Join(root, AIFile)) {
		t.Fatal("a refused save wrote the file")
	}
	if err := SaveAIIn(root, "openai", "http://192.168.1.20:1234/v1/chat/completions", "m", ptr("sk")); err != nil {
		t.Fatal(err)
	}
	if got := field(readJSON(t, filepath.Join(root, AIFile)), "profiles", "openai", "endpoint"); got != "http://192.168.1.20:1234/v1/chat/completions" {
		t.Errorf("endpoint = %v", got)
	}
}

// TestLeavesAFileItDidNotWriteAlone ports leaves_a_file_it_did_not_write_alone (credentials_file.rs:1263-1291).
func TestLeavesAFileItDidNotWriteAlone(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, AIFile)
	if err := os.WriteFile(path, []byte(`{"provider":"openai"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	assertError(t, SaveAIIn(root, "openai", "https://a.example/v1", "m", ptr("sk")), ErrExisting)
	if !mustStatus(t, root).AIInvalid {
		t.Error("a group-readable file is not reported invalid")
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	// Owner-only now, but the entry has no token: the provider refuses the whole file, and so does the status.
	if !mustStatus(t, root).AIInvalid {
		t.Error("an entry without a token is not reported invalid")
	}
	assertError(t, SaveAIIn(root, "kimi", "https://a.example/v1", "m", ptr("sk")), ErrExisting)
	// Saving the broken provider itself repairs it.
	if err := SaveAIIn(root, "openai", "https://a.example/v1", "m", ptr("sk")); err != nil {
		t.Fatal(err)
	}
	if mustStatus(t, root).AIInvalid {
		t.Error("the repaired file is reported invalid")
	}

	link := filepath.Join(root, TencentFile)
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if !mustStatus(t, root).TencentInvalid {
		t.Error("a symbolic link is not reported invalid")
	}
	assertError(t, ClearTencentIn(root), ErrExisting)
	if !exists(link) {
		t.Error("the symbolic link was removed")
	}
}

// TestRejectsASymlinkedStorageAncestorBeforeSaving ports rejects_a_symlinked_storage_ancestor_before_saving (credentials_file.rs:1293-1313).
func TestRejectsASymlinkedStorageAncestorBeforeSaving(t *testing.T) {
	outside := t.TempDir()
	parent := t.TempDir()
	real := filepath.Join(parent, "real")
	if err := os.Mkdir(real, 0o700); err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(real, "linked")
	if err := pathtrusttest.UntrustedSymlink(outside, linked); err != nil {
		t.Fatal(err)
	}
	assertError(t, SaveAIIn(filepath.Join(linked, "state"), "openai", "https://a.example/v1", "model", ptr("synthetic-token")), ErrStorage)
	if exists(filepath.Join(outside, "state")) {
		t.Error("the save followed the symbolic link")
	}
}

// TestSavesAndClearsTheTencentCredential ports saves_and_clears_the_tencent_credential (credentials_file.rs:1315-1351).
func TestSavesAndClearsTheTencentCredential(t *testing.T) {
	root := t.TempDir()
	assertError(t, SaveTencentIn(root, nil, ptr("key"), ""), ErrTokenRequired)
	assertError(t, SaveTencentIn(root, ptr("id"), ptr("key"), "AP-Beijing"), ErrInvalidRegion)
	assertError(t, SaveTencentIn(root, ptr("id with space"), ptr("key"), ""), ErrInvalidSecret)
	if err := SaveTencentIn(root, ptr(" AKIDexample "), ptr("secret"), ""); err != nil {
		t.Fatal(err)
	}
	if got := mustStatus(t, root).Tencent; got == nil || *got != (TencentCredentialStatus{Region: "ap-guangzhou"}) {
		t.Errorf("status.Tencent = %+v", got)
	}
	if err := SaveTencentIn(root, nil, nil, "ap-shanghai"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, TencentFile)
	assertJSON(t, path, map[string]any{"secret_id": "AKIDexample", "secret_key": "secret", "region": "ap-shanghai"})
	assertMode(t, path, 0o600)
	if err := ClearTencentIn(root); err != nil {
		t.Fatal(err)
	}
	if exists(path) {
		t.Error("file still exists after clearing")
	}
	if got := mustStatus(t, root).Tencent; got != nil {
		t.Errorf("status.Tencent = %+v", got)
	}
}

func voiceCredential(kind VoiceKind, provider, model string, token *string) VoiceCredential {
	return VoiceCredential{Kind: kind, Provider: provider, Model: model, Token: token}
}

// TestSavesVoiceEntriesInTheLayoutTheVoiceProviderRequires ports saves_voice_entries_in_the_layout_the_voice_provider_requires (credentials_file.rs:1371-1443).
func TestSavesVoiceEntriesInTheLayoutTheVoiceProviderRequires(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, VoiceFile)
	// On-device recognition has no credential to save.
	assertError(t, SaveVoiceIn(root, voiceCredential(VoiceASR, "local", "", ptr("sk"))), ErrInvalidProvider)
	if exists(path) {
		t.Fatal("a refused save wrote the file")
	}
	for _, credential := range []VoiceCredential{
		voiceCredential(VoiceASR, "SiliconFlow", "FunAudioLLM/SenseVoiceSmall", ptr(" sk-s ")),
		voiceCredential(VoiceASR, "openai", "", ptr("sk-o")),
		voiceCredential(VoicePolish, "deepseek", "deepseek-v4-flash", ptr("sk-p")),
	} {
		if err := SaveVoiceIn(root, credential); err != nil {
			t.Fatal(err)
		}
	}
	assertMode(t, path, 0o600)
	assertJSON(t, path, map[string]any{
		"asr":          map[string]any{"provider": "siliconflow", "token": "sk-s", "model": "FunAudioLLM/SenseVoiceSmall"},
		"asr_profiles": map[string]any{"openai": map[string]any{"token": "sk-o"}},
		"polish":       map[string]any{"provider": "deepseek", "token": "sk-p", "model": "deepseek-v4-flash"},
	})
	status := mustStatus(t, root)
	if len(status.VoiceASR) != 2 || len(status.VoicePolish) != 1 || status.VoicePolish[0].Model != "deepseek-v4-flash" || status.VoiceInvalid {
		t.Errorf("status = %+v", status)
	}

	// Rebinding the model keeps the token.
	if err := SaveVoiceIn(root, voiceCredential(VoiceASR, "siliconflow", "TeleAI/TeleSpeechASR", nil)); err != nil {
		t.Fatal(err)
	}
	if got := field(readJSON(t, path), "asr", "token"); got != "sk-s" {
		t.Errorf("asr token = %v", got)
	}

	// Either kind can go on its own, as the provider accepts a file with only one; the last entry of all takes the file.
	if err := ClearVoiceIn(root, VoiceASR, "siliconflow"); err != nil {
		t.Fatal(err)
	}
	if got := field(readJSON(t, path), "asr", "provider"); got != "openai" {
		t.Errorf("asr provider = %v", got)
	}
	if err := ClearVoiceIn(root, VoiceASR, "openai"); err != nil {
		t.Fatal(err)
	}
	assertJSON(t, path, map[string]any{
		"polish": map[string]any{"provider": "deepseek", "token": "sk-p", "model": "deepseek-v4-flash"},
	})
	status = mustStatus(t, root)
	if len(status.VoiceASR) != 0 || status.VoiceInvalid {
		t.Errorf("status = %+v", status)
	}
	if err := ClearVoiceIn(root, VoicePolish, "deepseek"); err != nil {
		t.Fatal(err)
	}
	if exists(path) {
		t.Error("file still exists after the last entry was cleared")
	}
	if mustStatus(t, root).VoiceInvalid {
		t.Error("no file is reported invalid")
	}
}

// TestPolishingNeedsNoRecognitionCredential ports polishing_needs_no_recognition_credential (credentials_file.rs:1445-1478).
func TestPolishingNeedsNoRecognitionCredential(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, VoiceFile)
	// A user on on-device recognition only has polishing to store.
	if err := SaveVoiceIn(root, voiceCredential(VoicePolish, "deepseek", "", ptr("sk-p"))); err != nil {
		t.Fatal(err)
	}
	assertJSON(t, path, map[string]any{"polish": map[string]any{"provider": "deepseek", "token": "sk-p"}})
	status := mustStatus(t, root)
	if len(status.VoiceASR) != 0 || status.VoiceInvalid || len(status.VoicePolish) != 1 || status.VoicePolish[0].Provider != "deepseek" {
		t.Errorf("status = %+v", status)
	}

	// A hand-written local recognition entry is one the provider accepts: it is carried over, not reported as a credential.
	document := readJSON(t, path).(map[string]any)
	document["asr"] = map[string]any{"provider": "local"}
	if err := writePrivate(path, document); err != nil {
		t.Fatal(err)
	}
	status = mustStatus(t, root)
	if status.VoiceInvalid || len(status.VoiceASR) != 0 {
		t.Errorf("status = %+v", status)
	}
	if err := SaveVoiceIn(root, voiceCredential(VoiceASR, "openai", "", ptr("sk-o"))); err != nil {
		t.Fatal(err)
	}
	if got := field(readJSON(t, path), "asr"); !reflect.DeepEqual(got, map[string]any{"provider": "local"}) {
		t.Errorf("asr = %#v", got)
	}
	if got := field(readJSON(t, path), "asr_profiles", "openai", "token"); got != "sk-o" {
		t.Errorf("openai token = %v", got)
	}
	if got := len(mustStatus(t, root).VoiceASR); got != 1 {
		t.Errorf("%d recognition credentials", got)
	}

	// A file with neither kind is not one the provider starts with.
	if err := writePrivate(path, map[string]any{}); err != nil {
		t.Fatal(err)
	}
	if !mustStatus(t, root).VoiceInvalid {
		t.Error("an empty document is not reported invalid")
	}
}

// TestFollowsTheVoiceProvidersDoubaoAndEndpointRules ports follows_the_voice_providers_doubao_and_endpoint_rules (credentials_file.rs:1480-1547).
func TestFollowsTheVoiceProvidersDoubaoAndEndpointRules(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, VoiceFile)
	doubao := voiceCredential(VoiceASR, "doubao", "", ptr("api-key"))
	doubao.AuthMode = "legacy"
	assertError(t, SaveVoiceIn(root, doubao), ErrTokenRequired)
	doubao.AppKey = ptr("<app key>")
	assertError(t, SaveVoiceIn(root, doubao), ErrInvalidSecret)
	doubao.AppKey = ptr("app-1")
	doubao.Endpoint = "https://openspeech.bytedance.com/api/v3/sauc/bigmodel"
	assertError(t, SaveVoiceIn(root, doubao), ErrInvalidEndpoint)
	doubao.Endpoint = "wss://openspeech.bytedance.com/api/v3/sauc/bigmodel"
	doubao.ResourceID = "volc.bigasr.sauc.duration"
	if err := SaveVoiceIn(root, doubao); err != nil {
		t.Fatal(err)
	}
	document := readJSON(t, path).(map[string]any)
	if got := field(document, "asr", "app_key"); got != "app-1" {
		t.Errorf("app_key = %v", got)
	}
	if got := field(document, "asr", "doubao_auth_mode"); got != "legacy" {
		t.Errorf("doubao_auth_mode = %v", got)
	}
	status := mustStatus(t, root)
	if len(status.VoiceASR) != 1 || status.VoiceASR[0].ResourceID == nil || *status.VoiceASR[0].ResourceID != "volc.bigasr.sauc.duration" || status.VoiceASR[0].AuthMode == nil || *status.VoiceASR[0].AuthMode != "legacy" {
		t.Errorf("status.VoiceASR = %+v", status.VoiceASR)
	}
	document["asr"].(map[string]any)["doubao_auth_mode"] = ""
	if err := writePrivate(path, document); err != nil {
		t.Fatal(err)
	}
	if got := mustStatus(t, root).VoiceASR[0].AuthMode; got == nil || *got != "api_key" {
		t.Errorf("auth mode of an empty mode = %v", got)
	}

	// Switching to the single API key drops the stored App Key.
	apiKey := voiceCredential(VoiceASR, "doubao", "", nil)
	apiKey.AuthMode = "api_key"
	if err := SaveVoiceIn(root, apiKey); err != nil {
		t.Fatal(err)
	}
	document = readJSON(t, path).(map[string]any)
	asr := document["asr"].(map[string]any)
	if _, ok := asr["app_key"]; ok {
		t.Error("app_key kept")
	}
	if _, ok := asr["resource_id"]; ok {
		t.Error("resource_id kept")
	}
	if got := mustStatus(t, root).VoiceASR[0].ResourceID; got == nil || *got != doubaoDefaultResource {
		t.Errorf("resource id = %v", got)
	}

	assertError(t, SaveVoiceIn(root, voiceCredential(VoiceASR, "whisper", "", ptr("sk"))), ErrInvalidProvider)
	assertError(t, SaveVoiceIn(root, voiceCredential(VoicePolish, "mistral", "", ptr("sk"))), ErrInvalidProvider)
	http := voiceCredential(VoicePolish, "openai", "", ptr("sk"))
	http.Endpoint = "http://api.openai.com/v1/chat/completions"
	assertError(t, SaveVoiceIn(root, http), ErrInvalidEndpoint)
}

// TestCapsTheProfileCountAtTheProvidersLimit ports caps_the_profile_count_at_the_providers_limit (credentials_file.rs:1549-1568).
func TestCapsTheProfileCountAtTheProvidersLimit(t *testing.T) {
	root := t.TempDir()
	for index := range maxAIProfiles {
		if err := SaveAIIn(root, "p"+strconv.Itoa(index), "https://a.example/v1", "m", ptr("sk")); err != nil {
			t.Fatal(err)
		}
	}
	assertError(t, SaveAIIn(root, "one-more", "https://a.example/v1", "m", ptr("sk")), ErrTooManyProfiles)
	if got := len(mustStatus(t, root).AI); got != maxAIProfiles {
		t.Errorf("%d profiles", got)
	}
}

// TestOversizedPrivateDocumentIsRejectedAfterABoundedRead ports oversized_private_document_is_rejected_after_a_bounded_read (credentials_file.rs:1570-1579).
func TestOversizedPrivateDocumentIsRejectedAfterABoundedRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), AIFile)
	if err := os.WriteFile(path, bytes.Repeat([]byte(" "), maxProviderConfigBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := readPrivate(path); err != ErrExisting {
		t.Errorf("error = %v, want %v", err, ErrExisting)
	}
}

// TestPublishesIntoTheOpenDirectoryAfterItsPathIsReplaced ports publishes_into_the_open_directory_after_its_path_is_replaced (credentials_file.rs:1581-1611).
func TestPublishesIntoTheOpenDirectoryAfterItsPathIsReplaced(t *testing.T) {
	root := t.TempDir()
	original := filepath.Join(root, "original")
	outside := filepath.Join(root, "outside")
	for _, directory := range []string{original, outside} {
		if err := os.Mkdir(directory, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	directory, err := storage.OpenPrivateDirectory(original)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	moved := filepath.Join(root, "moved")
	if err := os.Rename(original, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, original); err != nil {
		t.Fatal(err)
	}
	if err := writePrivateAt(directory, AIFile, []byte("{\"token\":\"synthetic-token\"}\n")); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(filepath.Join(moved, AIFile)); err != nil || !info.Mode().IsRegular() {
		t.Errorf("published file: %v, %v", info, err)
	}
	if exists(filepath.Join(outside, AIFile)) {
		t.Error("the write followed the replaced path")
	}
}

// TestConfigDirectoryResolvesXDGConfigHomeLikeTheProviderSession covers config_directory and config_home (credentials_file.rs:186-195 and :258-275), which have no Rust test.
func TestConfigDirectoryResolvesXDGConfigHomeLikeTheProviderSession(t *testing.T) {
	for _, c := range []struct {
		env  map[string]string
		want string
		err  error
	}{
		{map[string]string{"XDG_CONFIG_HOME": "/x/config", "HOME": "/home/u"}, "/x/config/msime-client", nil},
		{map[string]string{"XDG_CONFIG_HOME": "", "HOME": "/home/u"}, "/home/u/.config/msime-client", nil},
		{map[string]string{"HOME": "/home/u"}, "/home/u/.config/msime-client", nil},
		{map[string]string{"XDG_CONFIG_HOME": "relative", "HOME": "/home/u"}, "", ErrLocation},
		{map[string]string{"HOME": "relative"}, "", ErrLocation},
		{map[string]string{"HOME": ""}, "", ErrLocation},
		{map[string]string{}, "", ErrLocation},
	} {
		lookup := func(key string) (string, bool) {
			value, ok := c.env[key]
			return value, ok
		}
		got, err := configDirectory(lookup, "msime-client")
		if got != c.want || err != c.err {
			t.Errorf("configDirectory(%v) = %q, %v; want %q, %v", c.env, got, err, c.want, c.err)
		}
	}
}

// TestSaveVoiceAndEnableRunsTheEditionsVoiceUnits checks save_voice_and_enable and clear_voice_and_report (credentials_file.rs:895-941) with an injected systemctl: the service's failed state is reset, the socket enabled and started, the file saved even when the user manager refuses, and a removal leaves the unit alone.
func TestSaveVoiceAndEnableRunsTheEditionsVoiceUnits(t *testing.T) {
	root := t.TempDir()
	identity := edition.LinuxPackageIdentityOrFull()
	var calls [][]string
	systemctl := func(args ...string) bool {
		calls = append(calls, args)
		return false
	}
	response, err := SaveVoiceAndEnable(root, voiceCredential(VoicePolish, "deepseek", "", ptr("sk-p")), systemctl)
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"reset-failed", identity.UserUnit("voice.service")}, {"enable", "--now", identity.UserUnit("voice.socket")}}
	if !reflect.DeepEqual(calls, want) {
		t.Errorf("systemctl calls = %v, want %v", calls, want)
	}
	if response.ServiceUpdated || len(response.Status.VoicePolish) != 1 {
		t.Errorf("response = %+v", response)
	}
	calls = nil
	response, err = ClearVoiceAndReport(root, VoicePolish, "deepseek")
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 0 || !response.ServiceUpdated || len(response.Status.VoicePolish) != 0 {
		t.Errorf("clear: calls %v, response %+v", calls, response)
	}
	if _, err := SaveVoiceAndEnable(root, voiceCredential(VoicePolish, "deepseek", "", nil), systemctl); err != ErrTokenRequired || len(calls) != 0 {
		t.Errorf("a refused save: %v, calls %v", err, calls)
	}
}

// TestStatusEncodesTheSettingsPagesFieldNames checks the JSON the settings pages read: serde's camelCase names, null for an absent Tencent credential and for the Doubao-only fields, [] for no entries.
func TestStatusEncodesTheSettingsPagesFieldNames(t *testing.T) {
	encoded, err := sjson.Marshal(VoiceSaveResponse{Status: mustStatus(t, t.TempDir()), ServiceUpdated: true})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"status":{"ai":[],"aiInvalid":false,"tencent":null,"tencentInvalid":false,"voiceAsr":[],"voicePolish":[],"voiceInvalid":false},"serviceUpdated":true}`
	if string(encoded) != want {
		t.Errorf("encoded = %s", encoded)
	}
	encoded, err = sjson.Marshal(VoiceCredentialStatus{Provider: "openai", Model: "m", Endpoint: ""})
	if err != nil || string(encoded) != `{"provider":"openai","model":"m","endpoint":"","resourceId":null,"authMode":null}` {
		t.Errorf("encoded = %s, %v", encoded, err)
	}
	for _, c := range []struct {
		err  Error
		code string
	}{{ErrLocation, "provider_credentials_location"}, {ErrExisting, "provider_credentials_existing_invalid"}, {ErrTooManyProfiles, "provider_credentials_too_many_profiles"}, {ErrInvalidRegion, "provider_credentials_invalid_region"}} {
		if c.err.Code() != c.code || c.err.Error() != c.code {
			t.Errorf("%d code = %q", c.err, c.err.Code())
		}
	}
	if kind, err := ParseVoiceKind("polish"); kind != VoicePolish || err != nil {
		t.Errorf("ParseVoiceKind(polish) = %v, %v", kind, err)
	}
	if _, err := ParseVoiceKind("ASR"); err != ErrInvalidProvider {
		t.Errorf("ParseVoiceKind(ASR) error = %v", err)
	}
}

// credentialsPythonReaders is the driver TestPythonProvidersAcceptGoWrittenFiles runs: it imports the two provider scripts from a copy (their module level only defines functions, constants and locks) and calls their own readers on the files Go wrote.
const credentialsPythonReaders = `import importlib.machinery, importlib.util, json, sys
scripts, ai, tencent, voice = sys.argv[1:5]
sys.path.insert(0, scripts)
def load(name, file):
    loader = importlib.machinery.SourceFileLoader(name, file)
    module = importlib.util.module_from_spec(importlib.util.spec_from_loader(name, loader))
    loader.exec_module(module)
    return module
online = load("msime_linux_online_provider", scripts + "/msime-linux-online-provider")
voice_provider = load("msime_linux_voice_provider", scripts + "/msime-linux-voice-provider")
private = online.load_private_config(ai)
print(json.dumps({
    "private_keys": sorted(private),
    "ai": online.load_ai_config(ai),
    "tencent": online.load_tencent_config(tencent),
    "voice": voice_provider.load_config(voice),
}, sort_keys=True))
`

// TestPythonProvidersAcceptGoWrittenFiles writes all three files through this package and has msime-linux-online-provider (load_private_config, load_ai_config, load_tencent_config) and msime-linux-voice-provider (load_config) read them, under python3 -I.
func TestPythonProvidersAcceptGoWrittenFiles(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Fatal("python3 is required to check the provider scripts' readers: ", err)
	}
	temp := t.TempDir()
	root := filepath.Join(temp, "config", "msime-client")
	ark := "https://ark.cn-beijing.volces.com/api/v3/chat/completions"
	for _, save := range []func() error{
		func() error {
			return SaveAIIn(root, "deepseek", " https://api.deepseek.com/chat/completions ", "deepseek-chat", ptr(" sk-abc\n"))
		},
		func() error { return SaveAIIn(root, "volcengine", ark, "doubao-seed-1.6-flash", ptr("ark-key")) },
		func() error {
			return SaveAIIn(root, "lmstudio", "http://192.168.1.20:1234/v1/chat/completions", "qwen", ptr("sk-local"))
		},
		func() error { return SaveTencentIn(root, ptr(" AKIDexample "), ptr("secret"), "ap-shanghai") },
		func() error {
			return SaveVoiceIn(root, voiceCredential(VoiceASR, "SiliconFlow", "FunAudioLLM/SenseVoiceSmall", ptr(" sk-s ")))
		},
		func() error { return SaveVoiceIn(root, voiceCredential(VoiceASR, "openai", "", ptr("sk-o"))) },
		func() error {
			credential := voiceCredential(VoiceASR, "doubao", "", ptr("api-key"))
			credential.AuthMode, credential.AppKey = "legacy", ptr("app-1")
			credential.Endpoint, credential.ResourceID = "wss://openspeech.bytedance.com/api/v3/sauc/bigmodel", "volc.bigasr.sauc.duration"
			return SaveVoiceIn(root, credential)
		},
		func() error {
			return SaveVoiceIn(root, voiceCredential(VoicePolish, "deepseek", "deepseek-v4-flash", ptr("sk-p")))
		},
	} {
		if err := save(); err != nil {
			t.Fatal(err)
		}
	}

	source := filepath.Join("..", "..", "..", "platforms", "linux", "scripts")
	scripts := filepath.Join(temp, "scripts")
	if err := os.Mkdir(scripts, 0o700); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(source)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".py") && name != "msime-linux-online-provider" && name != "msime-linux-voice-provider" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(source, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(scripts, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	driverDirectory := filepath.Join(temp, "driver")
	if err := os.Mkdir(driverDirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	driver := filepath.Join(driverDirectory, "readers.py")
	if err := os.WriteFile(driver, []byte(credentialsPythonReaders), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, python, "-I", "-B", driver, scripts, filepath.Join(root, AIFile), filepath.Join(root, TencentFile), filepath.Join(root, VoiceFile))
	command.Dir = driverDirectory
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		t.Fatalf("the provider readers refused the Go-written files: %v\n%s", err, stderr.String())
	}
	var read map[string]any
	if err := sjson.Unmarshal(output, &read); err != nil {
		t.Fatalf("%v: %s", err, output)
	}
	if got := read["private_keys"]; !reflect.DeepEqual(got, []any{"profiles"}) {
		t.Errorf("load_private_config keys = %v", got)
	}
	ai := field(read, "ai", "profiles").(map[string]any)
	if got := slices.Sorted(maps.Keys(ai)); !reflect.DeepEqual(got, []string{"deepseek", "lmstudio", "volcengine"}) {
		t.Errorf("AI profiles = %v", got)
	}
	for _, c := range []struct {
		keys []string
		want any
	}{
		{[]string{"ai", "profiles", "deepseek", "token"}, "sk-abc"},
		{[]string{"ai", "profiles", "deepseek", "endpoint"}, "https://api.deepseek.com/chat/completions"},
		// The online provider reads the retired Ark model as its successor, as StatusIn reports it.
		{[]string{"ai", "profiles", "volcengine", "model"}, "doubao-seed-2-0-mini-260428"},
		{[]string{"ai", "profiles", "lmstudio", "endpoint"}, "http://192.168.1.20:1234/v1/chat/completions"},
		{[]string{"tencent", "secret_id"}, "AKIDexample"},
		{[]string{"tencent", "region"}, "ap-shanghai"},
		{[]string{"voice", "asr", "provider"}, "siliconflow"},
		{[]string{"voice", "asr", "token"}, "sk-s"},
		{[]string{"voice", "asr_profiles", "openai", "model"}, "whisper-1"},
		{[]string{"voice", "asr_profiles", "doubao", "app_key"}, "app-1"},
		{[]string{"voice", "asr_profiles", "doubao", "doubao_auth_mode"}, "legacy"},
		{[]string{"voice", "asr_profiles", "doubao", "resource_id"}, "volc.bigasr.sauc.duration"},
		{[]string{"voice", "polish", "model"}, "deepseek-v4-flash"},
	} {
		if got := field(read, c.keys...); got != c.want {
			t.Errorf("%v = %v, want %v", c.keys, got, c.want)
		}
	}
	if status := mustStatus(t, root); status.AIInvalid || status.TencentInvalid || status.VoiceInvalid || len(status.AI) != 3 || len(status.VoiceASR) != 3 || len(status.VoicePolish) != 1 {
		t.Errorf("status = %+v", status)
	}
}
