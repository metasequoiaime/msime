package svc

import (
	"strings"
	"time"

	"msime/core/account"
	"msime/core/base/hostplatform"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/markdown"
	"msime/core/notices"
	"msime/core/wire"
)

const noticesRequestLimit = 65536

func init() { addArea("notices", noticesRegister) }

func noticesRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{Name: "notices", Flags: FlagJobAllowed, Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, func(r *Request) []byte {
		return noticesCall(r, d)
	})
}

func noticesCall(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > noticesRequestLimit {
		return Err("invalid notice input", nil)
	}
	var request struct {
		sjson.DenyUnknownFields
		Directory string `json:"directory"`
		Platform  string `json:"platform"`
		Channel   string `json:"channel"`
	}
	if err := sjson.Unmarshal(r.Params, &request); err != nil || !pathtrust.IsAbs(request.Directory) {
		return Err("invalid notice input", nil)
	}
	channel := account.NoticeApp
	if request.Channel != "" {
		switch request.Channel {
		case "app":
		case "site":
			channel = account.NoticeSite
		default:
			return Err("invalid notice input", nil)
		}
	}
	canonical := canonicalNoticePlatform(request.Platform)
	if _, err := hostplatform.Parse(canonical); err != nil {
		return Err("invalid notice input", nil)
	}
	if d.Network == nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return Err("notice storage is unavailable", nil)
	}
	defer api.Close()
	now := d.Now
	if now == nil {
		now = time.Now
	}
	items, err := notices.Current(request.Directory, channel, request.Platform, now(), func() ([]account.Notice, error) {
		return api.Notices(r.Ctx, channel, request.Platform)
	})
	if err != nil {
		return Err(err.Error(), nil)
	}
	result := make([]noticeValue, 0, len(items))
	for _, item := range items {
		html := markdown.Render(item.Body)
		result = append(result, noticeValue{ID: item.ID, Title: item.Title, HTML: html, Body: item.Body, Targets: item.Targets, Channels: item.Channels, PublishedAt: item.PublishedAt})
	}
	return OK(map[string]any{"items": result})
}

type noticeValue struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	HTML        string   `json:"html"`
	Body        string   `json:"body"`
	Targets     []string `json:"targets"`
	Channels    []string `json:"channels"`
	PublishedAt string   `json:"published_at"`
}

func canonicalNoticePlatform(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "windows", "win":
		return "windows"
	case "macos", "mac", "darwin":
		return "macos"
	case "linux":
		return "linux"
	case "android":
		return "android"
	case "ios", "ipados":
		return "ios"
	case "harmony", "harmonyos", "ohos":
		return "harmony"
	default:
		return ""
	}
}
