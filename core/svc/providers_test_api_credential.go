package svc

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/text"
	"msime/core/netx"
	"msime/core/prefs"
	"msime/core/providers/credentials"
	"msime/core/providers/translation"
	voiceprovider "msime/core/providers/voice"
	"msime/core/router"
	"msime/core/wire"
)

const providersCredentialRequestLimit = 64 * 1024

func init() { addArea("providers_test_api_credential", providersTestAPICredentialRegister) }
func init() { addArea("test_voice_credential", testVoiceCredentialRegister) }
func init() { addArea("test_api_credential", testAPICredentialRegister) }

type providersTestAPICredentialRequest struct {
	_       serde.Serde    `serde:"ProvidersTestAPICredentialRequest,deny_unknown_fields"`
	Service string         `serde:"service"`
	Config  map[string]any `serde:"config"`
	Options *string        `serde:"options,default"`
}

type providersCredentialResult struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

type providersCredentialHTTPResponse struct {
	Status int
	Body   []byte
}

type testVoiceCredentialRequest struct {
	_                    sjson.DenyUnknownFields
	PreferencesDirectory string `json:"preferences_directory"`
	Service              string `json:"service"`
}

func testAPICredentialRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "test_api_credential",
		Flags: FlagJobAllowed,
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return testAPICredential(r, d) })
}

func testAPICredential(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > providersCredentialRequestLimit {
		return Err("invalid credential test request", nil)
	}
	var document map[string]any
	if err := sjson.Unmarshal(r.Params, &document); err != nil {
		return Err("invalid credential test request", nil)
	}
	service, serviceOK := document["service"].(string)
	config, configOK := document["config"].(map[string]any)
	if !serviceOK || !configOK {
		return Err("invalid credential test request", nil)
	}
	if providersCredentialNeedsRust(service, config) {
		return providersTestAPICredentialRust(r, d.Rust)
	}
	if d.Network == nil {
		return Err("credential_test_unavailable", nil)
	}
	return OK(providersCredentialTest(r.Ctx, d.Network, service, config, d.Now))
}

func testVoiceCredentialRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "test_voice_credential",
		Flags: FlagJobAllowed,
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return testVoiceCredential(r, d) })
}

func testVoiceCredential(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > providersCredentialRequestLimit {
		return InvalidParams(r.Method, "invalid credential test request")
	}
	var request testVoiceCredentialRequest
	if err := sjson.Unmarshal(r.Params, &request); err != nil {
		return InvalidParams(r.Method, "invalid credential test request")
	}
	if request.Service != voiceprovider.ProviderServiceASR && request.Service != voiceprovider.ProviderServicePolish {
		return InvalidParams(r.Method, "invalid credential test request")
	}
	if !filepath.IsAbs(request.PreferencesDirectory) {
		return InvalidParams(r.Method, "invalid preferences directory")
	}
	snapshot, err := prefs.NewPreferencesStore(request.PreferencesDirectory).Load()
	if err != nil {
		return Err("preferences unavailable", nil)
	}
	config, ok := voiceprovider.CredentialTestConfig(snapshot.Preferences, request.Service)
	if !ok {
		return OK(providersCredentialResult{Message: "当前服务不需要测试。"})
	}
	if providersCredentialNeedsRust(request.Service, config) {
		return providersTestAPICredentialRust(r, d.Rust)
	}
	if d.Network == nil {
		return Err("credential_test_unavailable", nil)
	}
	return OK(providersCredentialTest(r.Ctx, d.Network, request.Service, config, d.Now))
}

func providersTestAPICredentialRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "providers.test_api_credential",
		Flags: FlagJobAllowed | FlagCancellable,
		Shape: wire.ShapeMulti,
		Args: []wire.Arg{
			{Name: "service", Enc: wire.EncText},
			{Name: "config", Enc: wire.EncJSON},
			{Name: "options", Enc: wire.EncOptText},
		},
	}, func(r *Request) []byte { return providersTestAPICredential(r, d) })
}

func providersTestAPICredential(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > providersCredentialRequestLimit {
		return InvalidParams(r.Method, "invalid credential test request")
	}
	var request providersTestAPICredentialRequest
	if failure := r.Parse(&request); failure != nil || request.Config == nil {
		return InvalidParams(r.Method, "invalid credential test request")
	}
	if !providersCredentialServiceKnown(request.Service) {
		return InvalidParams(r.Method, "unknown service or config is not an object")
	}
	if request.Options != nil && (!filepath.IsAbs(*request.Options) || len(*request.Options) > 4096) {
		return InvalidParams(r.Method, "options must be an absolute path")
	}
	if providersCredentialNeedsRust(request.Service, request.Config) {
		return providersTestAPICredentialRust(r, d.Rust)
	}
	if d.Network == nil {
		return Err("credential_test_unavailable", nil)
	}
	result := providersCredentialTest(r.Ctx, d.Network, request.Service, request.Config, d.Now)
	return OK(result)
}

func providersCredentialServiceKnown(service string) bool {
	switch service {
	case "translation.ai", "translation.tencent", "translation.niutrans", "translation.custom", "ai.assistant", "voice.asr", "voice.polish":
		return true
	default:
		return false
	}
}

func providersCredentialNeedsRust(service string, config map[string]any) bool {
	return service == "voice.asr" && credentialConfigString(config, "provider") == "doubao"
}

func providersTestAPICredentialRust(r *Request, rust router.Caller) []byte {
	if rust == nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	raw, err := rust.Call(r.Ctx, r.Method, r.Params)
	if err != nil {
		return Err("credential_test_unavailable", nil)
	}
	return raw
}

func providersCredentialTest(ctx context.Context, network *netx.Service, service string, config map[string]any, now func() time.Time) providersCredentialResult {
	switch service {
	case "ai.assistant", "translation.ai", "voice.polish":
		return providersCredentialChat(ctx, network, service, config)
	case "voice.asr":
		return providersCredentialASR(ctx, network, config)
	case "translation.tencent", "translation.niutrans", "translation.custom":
		return providersCredentialTranslation(ctx, network, service, config, now)
	default:
		return providersCredentialResult{Message: "此配置测试类型尚未接入。"}
	}
}

func providersCredentialChat(ctx context.Context, network *netx.Service, service string, config map[string]any) providersCredentialResult {
	provider := credentialConfigString(config, "provider")
	endpoint := credentialConfigString(config, "endpoint")
	model := credentialConfigString(config, "model")
	token := credentialConfigString(config, "token")
	chatService := service
	if chatService == "translation.ai" {
		chatService = "ai.assistant"
	}
	usesToken := chatService != "ai.assistant" || provider != "ollama"
	if usesToken && !prefs.IsValidCredential(token) {
		return providersCredentialResult{Message: "请先填写有效的 API Key。"}
	}
	if problem, _ := credentials.AIEndpointCheck(endpoint); problem.Problem != nil || model == "" || !text.IsBoundedText(model, 256) {
		return providersCredentialResult{Message: "请填写有效的接口地址（https://，或本机、局域网的 http://）和模型名。"}
	}
	body := map[string]any{
		"model":      model,
		"stream":     false,
		"max_tokens": 512,
		"messages":   []any{map[string]any{"role": "user", "content": "Reply OK"}},
	}
	if provider == "deepseek" {
		body["thinking"] = map[string]any{"type": "disabled"}
	}
	if provider == "volcengine" && strings.Contains(strings.ToLower(endpoint), ".volces.com/") && strings.HasPrefix(strings.ToLower(model), "doubao-seed-") {
		body["thinking"] = map[string]any{"type": "disabled"}
	}
	if provider == "siliconflow" {
		body["enable_thinking"] = false
	}
	canonical := model
	if slash := strings.LastIndexByte(canonical, '/'); slash >= 0 {
		canonical = canonical[slash+1:]
	}
	canonical = strings.ToLower(canonical)
	for _, family := range []string{"gpt-6-luna", "gpt-6-sol"} {
		if canonical == family || strings.HasPrefix(canonical, family+"-") {
			delete(body, "max_tokens")
			body["max_completion_tokens"] = 512
			body["reasoning_effort"] = "none"
		}
	}
	for _, family := range []string{"gpt-6-astra", "gpt-6.1-sol", "glm-5.3"} {
		if canonical == family || strings.HasPrefix(canonical, family+"-") {
			delete(body, "max_tokens")
			body["max_completion_tokens"] = 512
			body["reasoning_effort"] = "low"
		}
	}
	rawBody, err := sjson.Marshal(body)
	if err != nil {
		return providersCredentialResult{Message: "连接失败，请检查接口地址和网络后重试。"}
	}
	response, err := providersCredentialHTTP(ctx, network, endpoint, token, rawBody, "application/json", strings.HasPrefix(endpoint, "https://"), nil)
	if err != nil {
		return providersCredentialResult{Message: "连接失败，请检查接口地址和网络后重试。"}
	}
	if response.Status == http.StatusNotFound {
		return providersCredentialResult{Message: "服务找不到所填的接口地址或模型（HTTP 404）。接口地址要填完整的对话接口，通常以 /chat/completions 结尾；模型要填服务商控制台列出的模型 ID，并确认账号已开通该模型。"}
	}
	if response.Status < 200 || response.Status >= 300 {
		return providersCredentialResult{Message: credentialRejectedStatusMessage(response.Status, "服务拒绝请求，请检查接口地址和模型配置")}
	}
	if !credentialChatResponseValid(response.Body) {
		return providersCredentialResult{Message: "服务已响应，但没有返回有效的对话正文，请检查模型与接口格式。"}
	}
	if usesToken {
		return providersCredentialResult{OK: true, Message: "连接成功，API Key 和模型配置有效。"}
	}
	return providersCredentialResult{OK: true, Message: "连接成功，模型配置有效。"}
}

func credentialChatResponseValid(body []byte) bool {
	var document map[string]any
	if sjson.Unmarshal(body, &document) != nil || len(body) > 256*1024 {
		return false
	}
	if value, exists := document["error"]; exists && value != nil {
		return false
	}
	choices, ok := document["choices"].([]any)
	if !ok || len(choices) == 0 {
		return false
	}
	choice, ok := choices[0].(map[string]any)
	if !ok {
		return false
	}
	if choice["finish_reason"] == "length" {
		return false
	}
	message, ok := choice["message"].(map[string]any)
	if !ok {
		return false
	}
	content, ok := message["content"].(string)
	return ok && text.IsBoundedText(strings.TrimSpace(content), 16*1024) && strings.TrimSpace(content) != ""
}

func providersCredentialASR(ctx context.Context, network *netx.Service, config map[string]any) providersCredentialResult {
	provider := credentialConfigString(config, "provider")
	format, ok := voiceprovider.AsrRequestFormat(provider)
	if !ok || format == "local" || format == "doubao_websocket" {
		return providersCredentialResult{Message: "此识别服务的凭据测试尚未接入。"}
	}
	token := credentialConfigString(config, "token")
	endpoint := credentialConfigString(config, "endpoint")
	model := credentialConfigString(config, "model")
	if !prefs.IsValidCredential(token) {
		return providersCredentialResult{Message: "请先填写有效的 API Key。"}
	}
	if !credentials.ValidMobileVoiceEndpoint(endpoint, false) || !text.IsBoundedText(model, 256) || model == "" {
		return providersCredentialResult{Message: "请填写有效的 HTTPS 转写接口地址和模型名。"}
	}
	wav := credentialSilentWAV()
	var body []byte
	contentType := ""
	if format == "chat_audio" {
		data := "data:audio/wav;base64," + base64.StdEncoding.EncodeToString(wav)
		body, _ = sjson.Marshal(map[string]any{"model": model, "stream": false, "messages": []any{map[string]any{"role": "user", "content": []any{map[string]any{"type": "input_audio", "input_audio": map[string]any{"data": data}}}}}})
		contentType = "application/json"
	} else {
		boundary := "msime-credential-test"
		var payload bytes.Buffer
		fmt.Fprintf(&payload, "--%s\r\nContent-Disposition: form-data; name=\"model\"\r\n\r\n%s\r\n", boundary, model)
		fmt.Fprintf(&payload, "--%s\r\nContent-Disposition: form-data; name=\"file\"; filename=\"credential-test.wav\"\r\nContent-Type: audio/wav\r\n\r\n", boundary)
		payload.Write(wav)
		fmt.Fprintf(&payload, "\r\n--%s--\r\n", boundary)
		body = payload.Bytes()
		contentType = "multipart/form-data; boundary=" + boundary
	}
	response, err := providersCredentialHTTP(ctx, network, endpoint, token, body, contentType, true, nil)
	if err != nil {
		return providersCredentialResult{Message: "连接失败或响应超出限制，请检查网络后重试。"}
	}
	if response.Status < 200 || response.Status >= 300 {
		return providersCredentialResult{Message: credentialRejectedStatusMessage(response.Status, "转写测试未成功，请检查接口地址、模型和服务对静音音频的支持")}
	}
	return providersCredentialResult{OK: true, Message: "连接成功，API Key 和模型配置有效。"}
}

func providersCredentialTranslation(ctx context.Context, network *netx.Service, service string, config map[string]any, now func() time.Time) providersCredentialResult {
	request, ok := providersCredentialTranslationRequest(service, config, now)
	if !ok {
		return providersCredentialResult{Message: "请填写有效的翻译服务凭据和接口地址。"}
	}
	response, err := providersCredentialHTTP(ctx, network, request.Endpoint, "", request.Body, request.ContentType, strings.HasPrefix(request.Endpoint, "https://"), request.Headers)
	if err != nil {
		return providersCredentialResult{Message: "测试失败：服务未返回有效译文，请检查凭据、接口地址和网络。"}
	}
	valid := providersCredentialTranslationResponse(service, response.Status, response.Body)
	if valid {
		return providersCredentialResult{OK: true, Message: "连接成功，翻译服务配置有效。"}
	}
	if strings.Contains(strings.ToLower(request.Endpoint), "api.deepl.com") {
		return providersCredentialResult{Message: providersCredentialDeepLFailure(response.Status)}
	}
	return providersCredentialResult{Message: "测试失败：服务未返回有效译文，请检查凭据、接口地址和网络。"}
}

type providersCredentialTranslationRequestData struct {
	Endpoint    string
	Body        []byte
	ContentType string
	Headers     map[string]string
}

func providersCredentialTranslationRequest(service string, config map[string]any, now func() time.Time) (providersCredentialTranslationRequestData, bool) {
	if now == nil {
		now = time.Now
	}
	switch service {
	case "translation.tencent":
		var p prefs.TencentTmtPreferences
		raw, err := sjson.Marshal(config)
		if err != nil || sjson.Unmarshal(raw, &p) != nil {
			return providersCredentialTranslationRequestData{}, false
		}
		p.Enabled = true
		descriptor, failure := translation.BuildTencentDescriptor(p, []string{"测试"}, "zh", "en", now().Unix())
		if failure != "" {
			return providersCredentialTranslationRequestData{}, false
		}
		return providersCredentialDescriptor(descriptor)
	case "translation.niutrans":
		var p prefs.NiuTransPreferences
		raw, err := sjson.Marshal(config)
		if err != nil || sjson.Unmarshal(raw, &p) != nil {
			return providersCredentialTranslationRequestData{}, false
		}
		p.Enabled = true
		descriptor, failure := translation.BuildNiuTransDescriptor(p, "测试", "zh", "en", fmt.Sprintf("%d", now().UnixMilli()))
		if failure != "" {
			return providersCredentialTranslationRequestData{}, false
		}
		return providersCredentialDescriptor(descriptor)
	case "translation.custom":
		var p prefs.CustomTranslationPreferences
		raw, err := sjson.Marshal(config)
		if err != nil || sjson.Unmarshal(raw, &p) != nil {
			return providersCredentialTranslationRequestData{}, false
		}
		p.Enabled = true
		descriptor, failure := translation.BuildCustomDescriptor(p, "测试", "zh", "en")
		if failure != "" {
			return providersCredentialTranslationRequestData{}, false
		}
		return providersCredentialDescriptor(descriptor)
	case "translation.ai":
		return providersCredentialTranslationRequestData{}, false
	default:
		return providersCredentialTranslationRequestData{}, false
	}
}

func providersCredentialDescriptor(value any) (providersCredentialTranslationRequestData, bool) {
	raw, err := sjson.Marshal(value)
	if err != nil {
		return providersCredentialTranslationRequestData{}, false
	}
	var descriptor struct {
		URL      string            `json:"url"`
		Headers  map[string]string `json:"headers"`
		BodyUTF8 string            `json:"body_utf8"`
		Body     any               `json:"body"`
	}
	if sjson.Unmarshal(raw, &descriptor) != nil || descriptor.URL == "" {
		return providersCredentialTranslationRequestData{}, false
	}
	body := []byte(descriptor.BodyUTF8)
	if len(body) == 0 && descriptor.Body != nil {
		body, err = sjson.Marshal(descriptor.Body)
		if err != nil {
			return providersCredentialTranslationRequestData{}, false
		}
	}
	contentType := descriptor.Headers["Content-Type"]
	if contentType == "" {
		contentType = descriptor.Headers["content-type"]
	}
	return providersCredentialTranslationRequestData{Endpoint: descriptor.URL, Body: body, ContentType: contentType, Headers: descriptor.Headers}, true
}

func providersCredentialTranslationResponse(service string, status int, body []byte) bool {
	if status < 200 || status >= 300 {
		return false
	}
	switch service {
	case "translation.tencent":
		values, valid, err := translation.ParseTencentResponse(body, 1)
		return err == nil && valid && len(values) == 1 && values[0] != nil
	case "translation.niutrans":
		value, valid, err := translation.ParseNiuTransResponse(body)
		return err == nil && valid && value != ""
	case "translation.custom":
		value, valid, err := translation.ParseCustomResponse(body)
		return err == nil && valid && value != ""
	default:
		return false
	}
}

func providersCredentialDeepLFailure(status int) string {
	switch status {
	case http.StatusForbidden:
		return "测试失败：DeepL 拒绝了这个 API Key（HTTP 403），请检查密钥是否正确、是否已停用。"
	case 456:
		return "测试失败：DeepL API 的字符额度已用完（HTTP 456）。"
	case http.StatusTooManyRequests:
		return "测试失败：DeepL 请求过于频繁（HTTP 429），请稍后再试。"
	default:
		return "测试失败：DeepL 未返回有效译文，请检查 API Key 和网络。"
	}
}

func providersCredentialHTTP(ctx context.Context, network *netx.Service, endpoint, token string, body []byte, contentType string, httpsOnly bool, headers map[string]string) (providersCredentialHTTPResponse, error) {
	client, err := network.Client(netx.Profile{Endpoint: endpoint, UserAgent: "msime/nsgo", TotalTimeout: 15 * time.Second, ConnectTimeout: 5 * time.Second, ReadIdleTimeout: 15 * time.Second, RedirectLimit: 0, HTTPSOnly: httpsOnly})
	if err != nil {
		return providersCredentialHTTPResponse{}, err
	}
	defer client.Close()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return providersCredentialHTTPResponse{}, err
	}
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := client.Do(request)
	if err != nil {
		return providersCredentialHTTPResponse{}, err
	}
	data, readErr := netx.ReadBounded(response, 256*1024)
	if readErr != nil {
		return providersCredentialHTTPResponse{}, readErr
	}
	return providersCredentialHTTPResponse{Status: response.StatusCode, Body: data}, nil
}

func credentialSilentWAV() []byte {
	const dataBytes = 16000 * 2
	wav := make([]byte, 44+dataBytes)
	copy(wav, []byte("RIFF"))
	copy(wav[8:], []byte("WAVEfmt "))
	copy(wav[36:], []byte("data"))
	putLE32(wav[4:], 36+dataBytes)
	putLE32(wav[16:], 16)
	putLE16(wav[20:], 1)
	putLE16(wav[22:], 1)
	putLE32(wav[24:], 16000)
	putLE32(wav[28:], 32000)
	putLE16(wav[32:], 2)
	putLE16(wav[34:], 16)
	putLE32(wav[40:], dataBytes)
	return wav
}

func putLE16(dst []byte, value int) { dst[0], dst[1] = byte(value), byte(value>>8) }
func putLE32(dst []byte, value int) {
	dst[0], dst[1], dst[2], dst[3] = byte(value), byte(value>>8), byte(value>>16), byte(value>>24)
}

func credentialConfigString(config map[string]any, key string) string {
	value, ok := config[key].(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(value)
}

func credentialRejectedStatusMessage(status int, other string) string {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Sprintf("认证失败（HTTP %d），请检查 API Key 和访问权限。", status)
	case http.StatusPaymentRequired:
		return "账户余额不足（HTTP 402），请到服务商控制台充值后重试。"
	case http.StatusTooManyRequests:
		return "服务限流或额度不足（HTTP 429），请稍后重试。"
	default:
		if status >= 500 && status <= 599 {
			return fmt.Sprintf("服务暂时不可用（HTTP %d），请稍后重试；一直如此时，请确认该服务支持所填的模型。", status)
		}
		return fmt.Sprintf("%s（HTTP %d）", other, status)
	}
}
