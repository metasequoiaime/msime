package svc

import (
	"encoding/json"
	"strings"
	"unicode/utf8"

	"msime/core/base/hostplatform"
	"msime/core/base/text"
	"msime/core/hostsurface"
	"msime/core/providers/credentials"
	"msime/core/providers/voice"
	"msime/core/vocabulary"
	"msime/core/wire"
)

// This file is the pure area: the stateless C export rows of crates/host-api/src/dispatch/table.rs whose answer depends only on their params, which design section 6 S2 moves first (shadow for pure functions). Each handler decodes its row as builtin::decode does (DecodeRow), then does what the export does after its bytes are taken, with the same bounds and error texts, over the Go ports in core/hostsurface, core/providers/credentials, core/providers/voice and core/vocabulary. None reads or writes a file, the environment or the network.
//
//   - host_capabilities {platform} (table.rs:155, ffi/host.rs:167-185) -> HostCapabilities::for_platform as serde_json::to_value writes it (keys sorted); invalid host platform buffer, route is empty, route is not a known surface.
//   - parse_surface_route {value} (table.rs:190, ffi/host.rs:136-163) -> {panel?, route, surface}; invalid surface route buffer and the RouteError texts.
//   - read_aloud_text {request: {candidate, gloss?}} (table.rs:199, ffi/host.rs:3370-3405) -> the text or null; invalid read aloud buffer, invalid read aloud request.
//   - translation_endpoint_issue {endpoint} (table.rs:245, ffi/credentials.rs:89-111) -> {accepted, issue}; invalid endpoint.
//   - voice_credential_issue {provider, value} (table.rs:258, ffi/voice.rs:35-73) -> {accepted}; invalid voice credential.
//   - voice_endpoint_issue {endpoint, websocket} (table.rs:259, ffi/voice.rs:7-33) -> {accepted, issue}; invalid voice endpoint.
//   - voice_normalize_numbers {request: {text, kind}} (table.rs:267, ffi/voice.rs:780-813) -> {text}; invalid voice request buffer, invalid voice request, invalid voice number normalization request.
//   - voice_punctuation {request: {text, mode}} (table.rs:273, ffi/voice.rs:815-845) -> {text}; invalid voice request buffer, invalid voice request, invalid voice punctuation request.
//   - voice_hotword_correct {request: {text, hotwords}}（table.rs:260、ffi/voice.rs:746-782）返回 {text}，错误为 invalid voice request buffer、invalid voice request 或 invalid voice hotword correction request。
//
// world_clock 的日出算法，以及 codec 和 Engine 相关入口仍由 Rust 持有。公告 Markdown 已由 core/markdown 提供 Go 渲染，markdown_to_html 的 wire 入口在 core/svc/markdown.go。

// The bounds the exports check on their buffers before reading them.
const (
	// pureHostPlatformLimit is msime_client_host_capabilities' bound (ffi/host.rs:177).
	pureHostPlatformLimit = 64
	// pureSurfaceRouteLimit is msime_client_parse_surface_route's bound (ffi/host.rs:146).
	pureSurfaceRouteLimit = 1024
	// pureReadAloudLimit is MAX_REQUEST_BYTES of msime_client_read_aloud_text (ffi/host.rs:3392).
	pureReadAloudLimit = 64 * 1024
	// pureLocalVoiceLimit is LOCAL_VOICE_REQUEST_LIMIT (ffi/voice.rs:644), the bound local_voice_request checks (ffi/voice.rs:652-663).
	pureLocalVoiceLimit = 1 << 20
)

// pureRow is one row of the area: its spec, the args DecodeRow reads, and what the export does with the decoded args, as the export's response closure: a value or an error text.
type pureRow struct {
	spec Spec
	args []RowArg
	call func(args []any) (any, string)
}

// pureRowSpec is a row's Spec as Method::new and the C export rows describe it (table.rs): never a job, no store, no cancel target, the envelope returned.
func pureRowSpec(name, shape string, args []RowArg) Spec {
	return Spec{Name: name, Shape: shape, Args: RowArgs(args)}
}

// pureRows are the area's rows in table.rs order.
var pureRows = func() []pureRow {
	platform := []RowArg{{Name: "platform", Kind: KindText}}
	route := []RowArg{{Name: "value", Kind: KindText}}
	request := []RowArg{{Name: "request", Kind: KindJSON}}
	endpoint := []RowArg{{Name: "endpoint", Kind: KindText}}
	credential := []RowArg{{Name: "provider", Kind: KindText}, {Name: "value", Kind: KindText}}
	voiceEndpoint := []RowArg{{Name: "endpoint", Kind: KindText}, {Name: "websocket", Kind: KindBool}}
	return []pureRow{
		{pureRowSpec("host_capabilities", wire.ShapeBuf, platform), platform, pureHostCapabilities},
		{pureRowSpec("parse_surface_route", wire.ShapeBuf, route), route, pureParseSurfaceRoute},
		{pureRowSpec("read_aloud_text", wire.ShapeBuf, request), request, pureReadAloudText},
		{pureRowSpec("translation_endpoint_issue", wire.ShapeBuf, endpoint), endpoint, pureTranslationEndpointIssue},
		{pureRowSpec("voice_credential_issue", wire.ShapeMulti, credential), credential, pureVoiceCredentialIssue},
		{pureRowSpec("voice_endpoint_issue", wire.ShapeMulti, voiceEndpoint), voiceEndpoint, pureVoiceEndpointIssue},
		{pureRowSpec("voice_normalize_numbers", wire.ShapeBuf, request), request, pureVoiceNormalizeNumbers},
		{pureRowSpec("voice_punctuation", wire.ShapeBuf, request), request, pureVoicePunctuation},
		{pureRowSpec("voice_hotword_correct", wire.ShapeBuf, request), request, pureVoiceHotwordCorrect},
	}
}()

func init() {
	addArea("pure", pureRegister)
}

// pureRegister adds every row. The test-only area (svc_testarea.go, tag msime_svc_testarea) registers parse_surface_route as well; it sorts after this one, so in a build with that tag its handler replaces this one, as the route helper test needs.
func pureRegister(c *wire.Core, _ *Deps) {
	for _, row := range pureRows {
		Handle(c, row.spec, func(r *Request) []byte {
			return pureInvoke(row, r)
		})
	}
}

// pureInvoke is builtin::invoke for a row that returns an envelope (builtin.rs:236-249) over the export's response (lib.rs:3069-3079): params the row cannot decode are dispatch_invalid_params, an export error is {"ok":false,"error":text}, and a value is {"ok":true,"value":value}.
func pureInvoke(row pureRow, r *Request) []byte {
	args, err := DecodeRow(row.spec.Shape, row.args, r.Params)
	if err != nil {
		return InvalidParams(r.Method, err.Error())
	}
	value, failure := row.call(args)
	if failure != "" {
		return Err(failure, nil)
	}
	return OK(value)
}

// pureHostCapabilities is msime_client_host_capabilities: the platform name, at most 64 bytes, parsed as HostPlatform::parse does, and the capabilities written as serde_json::to_value writes the struct, keys sorted at every level.
func pureHostCapabilities(args []any) (any, string) {
	text := args[0].(string)
	if len(text) > pureHostPlatformLimit {
		return nil, "invalid host platform buffer"
	}
	if !utf8.ValidString(text) {
		return nil, "invalid host platform encoding"
	}
	platform, err := hostplatform.Parse(text)
	if err != nil {
		return nil, err.Error()
	}
	raw, err := hostsurface.ForPlatform(platform).MarshalJSON()
	if err != nil {
		return nil, err.Error()
	}
	sorted, err := CanonicalJSON(raw)
	if err != nil {
		return nil, err.Error()
	}
	return json.RawMessage(sorted), ""
}

// pureSurfacePanel is the panel member msime_client_parse_surface_route writes with json! (ffi/host.rs:155-161), its keys in the order serde_json's map sorts them.
type pureSurfacePanel struct {
	Height uint32 `json:"height"`
	Label  string `json:"label"`
	Query  string `json:"query"`
	Title  string `json:"title"`
	Width  uint32 `json:"width"`
}

// pureParseSurfaceRoute is msime_client_parse_surface_route: the route, at most 1024 bytes, parsed as SurfaceRoute::parse does, and {route, surface} with the panel of SurfaceRoute::panel when the route opens one. surface is the route's serde form through serde_json::Value, so its keys are sorted.
func pureParseSurfaceRoute(args []any) (any, string) {
	text := args[0].(string)
	if len(text) > pureSurfaceRouteLimit {
		return nil, "invalid surface route buffer"
	}
	if !utf8.ValidString(text) {
		return nil, "invalid surface route encoding"
	}
	route, err := hostsurface.ParseSurfaceRoute(text)
	if err != nil {
		return nil, err.Error()
	}
	raw, err := route.MarshalJSON()
	if err != nil {
		return nil, err.Error()
	}
	surface, err := CanonicalJSON(raw)
	if err != nil {
		return nil, err.Error()
	}
	document := map[string]any{"route": route.AsArg(), "surface": json.RawMessage(surface)}
	if panel, ok := route.Panel(); ok {
		document["panel"] = pureSurfacePanel{Height: panel.Height, Label: panel.Label, Query: panel.Query, Title: panel.Title, Width: panel.Width}
	}
	return document, ""
}

// pureReadAloudRequest is the request of msime_client_read_aloud_text (ffi/host.rs:3382-3388).
type pureReadAloudRequest struct {
	_         Serde  `serde:"Request,deny_unknown_fields"`
	Candidate string `serde:"candidate"`
	Gloss     string `serde:"gloss,default"`
}

// pureReadAloudText is msime_client_read_aloud_text: a request of at most 64 KiB, and read_aloud_text's answer, null when there is nothing to read.
func pureReadAloudText(args []any) (any, string) {
	bytes := args[0].([]byte)
	if len(bytes) > pureReadAloudLimit {
		return nil, "invalid read aloud buffer"
	}
	var request pureReadAloudRequest
	if Parse(bytes, &request) != nil {
		return nil, "invalid read aloud request"
	}
	text, ok := vocabulary.ReadAloudText(request.Candidate, request.Gloss)
	if !ok {
		return nil, ""
	}
	return text, ""
}

// pureTranslationEndpointIssue is msime_client_translation_endpoint_issue over credentials.TranslationEndpointIssue.
func pureTranslationEndpointIssue(args []any) (any, string) {
	result, err := credentials.TranslationEndpointIssue(args[0].(string))
	if err != nil {
		return nil, err.Error()
	}
	return result, ""
}

// pureVoiceCredentialIssue is msime_client_voice_credential_issue over credentials.VoiceCredentialIssue.
func pureVoiceCredentialIssue(args []any) (any, string) {
	result, err := credentials.VoiceCredentialIssue(args[0].(string), args[1].(string))
	if err != nil {
		return nil, err.Error()
	}
	return result, ""
}

// pureVoiceEndpointIssue is msime_client_voice_endpoint_issue over credentials.VoiceEndpointIssue.
func pureVoiceEndpointIssue(args []any) (any, string) {
	result, err := credentials.VoiceEndpointIssue(args[0].(string), args[1].(bool))
	if err != nil {
		return nil, err.Error()
	}
	return result, ""
}

// pureVoiceText is the {text} answer of the two local voice transforms.
type pureVoiceText struct {
	Text string `json:"text"`
}

// pureVoiceNumbersRequest is NumbersRequest (ffi/voice.rs:794-798), which takes unknown members.
type pureVoiceNumbersRequest struct {
	_    Serde  `serde:"NumbersRequest"`
	Text string `serde:"text"`
	Kind string `serde:"kind"`
}

// pureVoicePunctuationRequest is PunctuationRequest (ffi/voice.rs:827-831), which takes unknown members.
type pureVoicePunctuationRequest struct {
	_    Serde  `serde:"PunctuationRequest"`
	Text string `serde:"text"`
	Mode string `serde:"mode"`
}

type pureVoiceHotwordRequest struct {
	_        Serde           `serde:"CorrectRequest"`
	Text     string          `serde:"text"`
	Hotwords []voice.Hotword `serde:"hotwords,default"`
}

// pureLocalVoiceRequest is local_voice_request (ffi/voice.rs:652-663): a request of 1 to 1 MiB bytes decoded into v; it returns the error text, "" when v holds the request.
func pureLocalVoiceRequest(bytes []byte, v any) string {
	if len(bytes) == 0 || len(bytes) > pureLocalVoiceLimit {
		return "invalid voice request buffer"
	}
	if Parse(bytes, v) != nil {
		return "invalid voice request"
	}
	return ""
}

// pureVoiceNormalizeNumbers is msime_client_voice_normalize_numbers over voice.NormalizeNumbersRequest.
func pureVoiceNormalizeNumbers(args []any) (any, string) {
	var request pureVoiceNumbersRequest
	if failure := pureLocalVoiceRequest(args[0].([]byte), &request); failure != "" {
		return nil, failure
	}
	text, err := voice.NormalizeNumbersRequest(request.Text, request.Kind)
	if err != nil {
		return nil, err.Error()
	}
	return pureVoiceText{Text: text}, ""
}

// pureVoicePunctuation is msime_client_voice_punctuation over voice.PunctuationRequest.
func pureVoicePunctuation(args []any) (any, string) {
	var request pureVoicePunctuationRequest
	if failure := pureLocalVoiceRequest(args[0].([]byte), &request); failure != "" {
		return nil, failure
	}
	text, err := voice.PunctuationRequest(request.Text, request.Mode)
	if err != nil {
		return nil, err.Error()
	}
	return pureVoiceText{Text: text}, ""
}

func pureVoiceHotwordCorrect(args []any) (any, string) {
	var request pureVoiceHotwordRequest
	if failure := pureLocalVoiceRequest(args[0].([]byte), &request); failure != "" {
		return nil, failure
	}
	if !text.IsBoundedCharsWithoutNUL(request.Text, 65_536) || len(request.Hotwords) > 1_000 {
		return nil, "invalid voice hotword correction request"
	}
	for _, hotword := range request.Hotwords {
		if strings.TrimSpace(hotword.Text) == "" || !text.IsBoundedText(hotword.Text, 256) || !text.IsBoundedText(hotword.Pinyin, 1_024) {
			return nil, "invalid voice hotword correction request"
		}
	}
	return pureVoiceText{Text: voice.VoiceHotwordCorrect(request.Text, request.Hotwords)}, ""
}
