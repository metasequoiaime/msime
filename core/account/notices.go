package account

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"msime/core/base/serde"
	"msime/core/base/text"
)

const (
	maxNoticeResponseBytes = 2 * 1024 * 1024
	maxNotices             = 20
	maxNoticeTitleChars    = 200
	maxNoticeBodyChars     = 20_000
	maxNoticeListEntries   = 16
	maxNoticeListChars     = 32
)

// NoticeChannel 表示公告源面向的渠道。
type NoticeChannel uint8

const (
	NoticeApp NoticeChannel = iota + 1
	NoticeSite
)

func (c NoticeChannel) String() string {
	switch c {
	case NoticeApp:
		return "app"
	case NoticeSite:
		return "site"
	}
	return ""
}

// Notice 是服务端发布的一条公告，正文使用简单 Markdown。
type Notice struct {
	_           serde.Serde `serde:"Notice"`
	ID          string      `json:"id" serde:"id"`
	Title       string      `json:"title" serde:"title"`
	Body        string      `json:"body" serde:"body"`
	Targets     []string    `json:"targets" serde:"targets,default"`
	Channels    []string    `json:"channels" serde:"channels,default"`
	PublishedAt string      `json:"published_at" serde:"published_at"`
}

type noticeFeed struct {
	_     serde.Serde `serde:"NoticeFeed"`
	Items []Notice    `json:"items" serde:"items"`
}

// Notices 匿名获取公告源，并只保留通过 Rust 边界校验的条目。
func (c *BackendClient) Notices(ctx context.Context, channel NoticeChannel, platform string) ([]Notice, error) {
	canonical, ok := canonicalNoticePlatform(platform)
	if !ok || channel.String() == "" {
		return nil, Invalid
	}
	path := "/v1/notices?channel=" + url.QueryEscape(channel.String()) + "&platform=" + url.QueryEscape(canonical)
	policy := requestPolicy{requestLimit: maxJSONBytes, responseLimit: maxNoticeResponseBytes, timeout: 30 * time.Second, accept: "application/json"}
	value, err := requestJSON[noticeFeed](ctx, c, http.MethodGet, path, nil, nil, policy, false)
	if err != nil {
		return nil, err
	}
	return validNotices(value.Items), nil
}

func canonicalNoticePlatform(value string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "windows", "win":
		return "windows", true
	case "macos", "mac", "darwin":
		return "macos", true
	case "linux":
		return "linux", true
	case "android":
		return "android", true
	case "ios", "ipados":
		return "ios", true
	case "harmony", "harmonyos", "ohos":
		return "harmony", true
	default:
		return "", false
	}
}

func validNotices(items []Notice) []Notice {
	valid := make([]Notice, 0, min(len(items), maxNotices))
	for _, item := range items {
		if len(valid) == maxNotices {
			break
		}
		if ValidNotice(item) {
			if item.Targets == nil {
				item.Targets = []string{}
			}
			if item.Channels == nil {
				item.Channels = []string{}
			}
			valid = append(valid, item)
		}
	}
	return valid
}

// ValidNotice 在宿主渲染前重新校验缓存或网络返回的条目。
func ValidNotice(item Notice) bool {
	return text.IsBoundedASCIIIdentifier(item.ID, 64) && validNoticeText(item.Title, 1, maxNoticeTitleChars, false) && validNoticeText(item.Body, 0, maxNoticeBodyChars, true) && validNoticeList(item.Targets) && validNoticeList(item.Channels) && validNoticeText(item.PublishedAt, 1, 64, false)
}

func validNoticeList(values []string) bool {
	if len(values) > maxNoticeListEntries {
		return false
	}
	for _, value := range values {
		if !validNoticeText(value, 1, maxNoticeListChars, false) {
			return false
		}
	}
	return true
}

func validNoticeText(value string, minimum, maximum int, multiline bool) bool {
	if !utf8.ValidString(value) {
		return false
	}
	count := utf8.RuneCountInString(value)
	if count < minimum || count > maximum {
		return false
	}
	if multiline {
		return !text.HasDisallowedControlWithAllowed(value, []rune{'\n', '\t'})
	}
	return !text.HasDisallowedControlWithAllowed(value, nil)
}
