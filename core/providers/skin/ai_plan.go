// Package skin 包含 AI 皮肤计划的共享校验与请求构造。
package skin

import (
	"encoding/base64"
	"encoding/json"
	"math"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf8"

	"msime/core/base/sjson"
	"msime/core/base/text"
	"msime/core/theme"
)

const (
	MaxPromptCharacters   = 500
	MaxChatResponseBytes  = 16 * 1024
	MaxArtworkBase64Bytes = 11 * 1024 * 1024
	MaxArtworkBytes       = 8 * 1024 * 1024
)

// AiSkinArtwork 是 AI 皮肤服务返回的插画。
type AiSkinArtwork struct {
	_        sjson.DenyUnknownFields
	B64JSON  string `json:"b64_json"`
	MimeType string `json:"mime_type"`
	Width    uint32 `json:"width"`
	Height   uint32 `json:"height"`
}

// AiSkinDesign 是触屏键盘皮肤的可绘制设计。
type AiSkinDesign struct {
	Background         uint32   `json:"background"`
	KeyBackground      uint32   `json:"keyBackground"`
	KeyForeground      uint32   `json:"keyForeground"`
	Accent             uint32   `json:"accent"`
	ActionBackground   uint32   `json:"actionBackground"`
	CornerRadius       float64  `json:"cornerRadius"`
	BorderWidth        float64  `json:"borderWidth"`
	Shadow             float64  `json:"shadow"`
	Pattern            uint8    `json:"pattern"`
	Monospaced         bool     `json:"monospaced"`
	KeyShape           *string  `json:"keyShape"`
	KeyMaterial        *string  `json:"keyMaterial"`
	KeyOpacity         *float64 `json:"keyOpacity"`
	GradientEnd        *uint32  `json:"gradientEnd"`
	GradientHorizontal *bool    `json:"gradientHorizontal"`
	PatternOpacity     *float64 `json:"patternOpacity"`
	CustomBorderColor  *uint32  `json:"customBorderColor"`
	Photo              *string  `json:"photo"`
	PhotoShade         *float64 `json:"photoShade"`
	PhotoPosition      *float64 `json:"photoPosition"`
}

// AiSkinPlan 是模型提出的一套皮肤方案，插画在后续请求中取得。
type AiSkinPlan struct {
	Name          string       `json:"name"`
	Description   string       `json:"description"`
	ArtworkPrompt string       `json:"artworkPrompt"`
	Design        AiSkinDesign `json:"design"`
}

// AISystemPrompt 与解析器共用，宿主不能自行拼出不兼容的请求。
const AISystemPrompt = "你是输入法皮肤设计师。根据用户描述生成恰好三套明显不同、精致且文字清晰的键盘皮肤。只返回 JSON 对象，不要 Markdown。格式：{\"skins\":[{\"name\":\"中文名称\",\"description\":\"中文设计说明\",\"artworkPrompt\":\"原创背景场景、角色、画风和装饰，主体位于画面边缘，中央留白\",\"background\":\"#E8F0EB\",\"keyBackground\":\"#FFFFFF\",\"keyForeground\":\"#17251D\",\"accent\":\"#185C47\",\"actionBackground\":\"#185C47\",\"gradientEnd\":null,\"gradientHorizontal\":false,\"keyShape\":\"pebble\",\"keyMaterial\":\"raised\",\"cornerRadius\":8,\"borderWidth\":0,\"shadow\":0.1,\"pattern\":0,\"monospaced\":false}]}。每套必须包含所有字段。name 为 1–32 字，description 为 1–280 字，artworkPrompt 为 40–100 字。颜色为 #RRGGBB；keyShape 只能为 rounded、capsule、ticket、pebble；keyMaterial 只能为 flat、raised、glass、paper；三套造型与材质都必须不同。不要生成照片、URL、代码或外部资源；artworkPrompt 不得描述键盘、键帽、按钮、按键、布局、界面或文字设计。"

// ComposeRequest 为给定提示词和模型构造对话请求体。
func ComposeRequest(prompt, model string) (any, bool) {
	if prompt == "" || !text.IsBoundedChars(prompt, MaxPromptCharacters) || model == "" || !text.IsBoundedText(model, 200) {
		return nil, false
	}
	return composeResponse{
		Path: "/v1/chat/completions",
		Body: composeBody{
			Messages: []composeMessage{{Role: "system", Content: AISystemPrompt}, {Role: "user", Content: prompt}},
			Model:    model, MaxTokens: 2048, Stream: false,
		},
	}, true
}

type composeResponse struct {
	Path string      `json:"path"`
	Body composeBody `json:"body"`
}

type composeBody struct {
	Messages  []composeMessage `json:"messages"`
	Model     string           `json:"model"`
	MaxTokens int              `json:"max_tokens"`
	Stream    bool             `json:"stream"`
}

type composeMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ParsePlans 校验模型文档，并应用与 Rust 相同的对比度修复。
func ParsePlans(raw []byte) ([]AiSkinPlan, bool) {
	if len(raw) > MaxChatResponseBytes {
		return nil, false
	}
	var rawEnvelope struct {
		Skins []json.RawMessage `json:"skins"`
	}
	if err := json.Unmarshal(raw, &rawEnvelope); err != nil || len(rawEnvelope.Skins) != 3 {
		return nil, false
	}
	var response struct {
		_     sjson.DenyUnknownFields
		Skins []rawDesign `json:"skins"`
	}
	if err := sjson.Unmarshal(raw, &response); err != nil || len(response.Skins) != 3 {
		return nil, false
	}
	plans := make([]AiSkinPlan, 0, 3)
	for i, source := range response.Skins {
		// serde_json 要求模型文档包含每个成员，包括可为空的 gradientEnd。类型解码器无法区分
		// 缺少的标量和零值，因此先检查成员集合再解码具体值。
		var members map[string]json.RawMessage
		if json.Unmarshal(rawEnvelope.Skins[i], &members) != nil || !hasAllDesignMembers(members) {
			return nil, false
		}
		design, ok := source.design()
		if !ok || utf8.RuneCountInString(strings.TrimSpace(source.Name)) < 1 || utf8.RuneCountInString(strings.TrimSpace(source.Name)) > 32 ||
			utf8.RuneCountInString(source.Description) < 1 || utf8.RuneCountInString(source.Description) > 280 ||
			utf8.RuneCountInString(strings.TrimSpace(source.ArtworkPrompt)) < 40 || utf8.RuneCountInString(strings.TrimSpace(source.ArtworkPrompt)) > 100 ||
			text.HasDisallowedControlWithOptions(source.Name, false) || text.HasDisallowedControlWithOptions(source.Description, false) || text.HasDisallowedControlWithOptions(source.ArtworkPrompt, false) {
			return nil, false
		}
		plans = append(plans, AiSkinPlan{Name: source.Name, Description: source.Description, ArtworkPrompt: source.ArtworkPrompt, Design: design})
	}
	if distinctPlans(plans) {
		return plans, true
	}
	return nil, false
}

func hasAllDesignMembers(members map[string]json.RawMessage) bool {
	for _, name := range []string{"name", "description", "artworkPrompt", "background", "keyBackground", "keyForeground", "accent", "actionBackground", "gradientEnd", "gradientHorizontal", "keyShape", "keyMaterial", "cornerRadius", "borderWidth", "shadow", "pattern", "monospaced"} {
		if _, ok := members[name]; !ok {
			return false
		}
	}
	return true
}

type rawDesign struct {
	_                  sjson.DenyUnknownFields
	Name               string  `json:"name"`
	Description        string  `json:"description"`
	ArtworkPrompt      string  `json:"artworkPrompt"`
	Background         string  `json:"background"`
	KeyBackground      string  `json:"keyBackground"`
	KeyForeground      string  `json:"keyForeground"`
	Accent             string  `json:"accent"`
	ActionBackground   string  `json:"actionBackground"`
	GradientEnd        *string `json:"gradientEnd"`
	GradientHorizontal bool    `json:"gradientHorizontal"`
	KeyShape           string  `json:"keyShape"`
	KeyMaterial        string  `json:"keyMaterial"`
	CornerRadius       float64 `json:"cornerRadius"`
	BorderWidth        float64 `json:"borderWidth"`
	Shadow             float64 `json:"shadow"`
	Pattern            uint8   `json:"pattern"`
	Monospaced         bool    `json:"monospaced"`
}

func (r rawDesign) design() (AiSkinDesign, bool) {
	background, ok := parseColor(r.Background)
	if !ok {
		return AiSkinDesign{}, false
	}
	keyBackground, ok := parseColor(r.KeyBackground)
	if !ok {
		return AiSkinDesign{}, false
	}
	keyForeground, ok := parseColor(r.KeyForeground)
	if !ok {
		return AiSkinDesign{}, false
	}
	accent, ok := parseColor(r.Accent)
	if !ok {
		return AiSkinDesign{}, false
	}
	actionBackground, ok := parseColor(r.ActionBackground)
	if !ok {
		return AiSkinDesign{}, false
	}
	if !validShape(r.KeyShape) || !validMaterial(r.KeyMaterial) || !finiteRange(r.CornerRadius, 0, 20) || !finiteRange(r.BorderWidth, 0, 2) || !finiteRange(r.Shadow, 0, 0.4) || r.Pattern > 3 {
		return AiSkinDesign{}, false
	}
	var gradientEnd *uint32
	if r.GradientEnd != nil {
		value, ok := parseColor(*r.GradientEnd)
		if !ok {
			return AiSkinDesign{}, false
		}
		gradientEnd = &value
	}
	design := AiSkinDesign{Background: background, KeyBackground: keyBackground, KeyForeground: keyForeground, Accent: accent, ActionBackground: actionBackground, CornerRadius: r.CornerRadius, BorderWidth: r.BorderWidth, Shadow: r.Shadow, Pattern: r.Pattern, Monospaced: r.Monospaced, KeyShape: stringPtr(r.KeyShape), KeyMaterial: stringPtr(r.KeyMaterial), GradientEnd: gradientEnd, GradientHorizontal: boolPtr(r.GradientHorizontal)}
	if contrast(design.KeyForeground, design.KeyBackground) < 4.5 {
		design.KeyForeground = theme.ReadableText(design.KeyBackground)
	}
	if contrast(design.Accent, design.Background) < 4.5 || contrast(design.Accent, design.KeyBackground) < 4.5 || (design.GradientEnd != nil && contrast(design.Accent, *design.GradientEnd) < 4.5) {
		surfaces := []uint32{design.Background, design.KeyBackground, design.Background}
		if design.GradientEnd != nil {
			surfaces[2] = *design.GradientEnd
		}
		black, white := math.Inf(1), math.Inf(1)
		for _, surface := range surfaces {
			black = min(black, contrast(0, surface))
			white = min(white, contrast(0xFFFFFF, surface))
		}
		if black >= white {
			design.Accent = 0
		} else {
			design.Accent = 0xFFFFFF
		}
	}
	if !readable(design) || design.ActionBackground > 0xFFFFFF {
		return AiSkinDesign{}, false
	}
	return design, true
}

func parseColor(value string) (uint32, bool) {
	if !text.IsHexColor(value, []int{6}) {
		return 0, false
	}
	parsed, err := strconv.ParseUint(value[1:], 16, 32)
	return uint32(parsed), err == nil
}
func validShape(value string) bool {
	switch value {
	case "rounded", "capsule", "ticket", "pebble":
		return true
	}
	return false
}
func validMaterial(value string) bool {
	switch value {
	case "flat", "raised", "glass", "paper":
		return true
	}
	return false
}
func finiteRange(value, low, high float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && value >= low && value <= high
}
func contrast(first, second uint32) float64 {
	a, b := theme.Luminance(first), theme.Luminance(second)
	if a < b {
		a, b = b, a
	}
	return (a + 0.05) / (b + 0.05)
}
func readable(design AiSkinDesign) bool {
	return contrast(design.KeyForeground, design.KeyBackground) >= 4.5 && contrast(design.Accent, design.Background) >= 4.5 && contrast(design.Accent, design.KeyBackground) >= 4.5 && (design.GradientEnd == nil || contrast(design.Accent, *design.GradientEnd) >= 4.5)
}
func distinctPlans(plans []AiSkinPlan) bool {
	shapes, materials, prompts := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for i, plan := range plans {
		for _, previous := range plans[:i] {
			if reflect.DeepEqual(previous.Design, plan.Design) {
				return false
			}
		}
		shapes[*plan.Design.KeyShape] = true
		materials[*plan.Design.KeyMaterial] = true
		prompts[plan.ArtworkPrompt] = true
	}
	return len(shapes) == 3 && len(materials) == 3 && len(prompts) == 3
}
func stringPtr(value string) *string { return &value }
func boolPtr(value bool) *bool       { return &value }

// ValidateArtwork 校验 MIME、尺寸、base64 和实际图片签名。
func ValidateArtwork(artwork AiSkinArtwork) bool {
	if (artwork.MimeType != "image/png" && artwork.MimeType != "image/jpeg") || artwork.Width < 1 || artwork.Width > 2048 || artwork.Height < 1 || artwork.Height > 2048 || len(artwork.B64JSON) > MaxArtworkBase64Bytes {
		return false
	}
	decoded, err := base64.StdEncoding.DecodeString(artwork.B64JSON)
	if err != nil || len(decoded) == 0 || len(decoded) > MaxArtworkBytes {
		return false
	}
	if artwork.MimeType == "image/png" {
		return len(decoded) >= 8 && string(decoded[:8]) == "\x89PNG\r\n\x1a\n"
	}
	return len(decoded) >= 3 && decoded[0] == 0xff && decoded[1] == 0xd8 && decoded[2] == 0xff
}
