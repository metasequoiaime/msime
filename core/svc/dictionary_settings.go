package svc

import (
	"encoding/json"
	"io"
	"os"

	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/wire"
)

// 这里是 dictionary.settings 的 Go 实现（crates/host-api/src/dispatch/ext/dictionary.rs:109-135 的 settings）：设置应用手里是路径，不是文档，这个方法把 HostOptions 文档读出来、交给 settings_dictionary::request，拒绝换成页面认识的错误码。

const (
	// dictionarySettingsMaxPathBytes 是请求里接受的最长路径（MAX_PATH_BYTES，dictionary.rs:21）。
	dictionarySettingsMaxPathBytes = 16 * 1024
	// dictionarySettingsMaxHostOptionsBytes 是读取的 HostOptions 文档上限，即 Tauri 设置壳给 runtime-options.json 的上限（MAX_HOST_OPTIONS_BYTES，dictionary.rs:24）。
	dictionarySettingsMaxHostOptionsBytes = 2 << 20
	// dictionarySettingsCandidateSkinCatalog 是 Linux 桌面发布进同一份文件、Host API 拒绝的字段，由 IBus 和 Fcitx5 宿主同样丢掉（dictionary.rs:95-99）。
	dictionarySettingsCandidateSkinCatalog = "candidate_skin_catalog"
)

func init() { addArea("dictionary_settings", dictionarySettingsRegister) }

func dictionarySettingsRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "dictionary.settings",
		Flags: FlagJobAllowed,
		Shape: wire.ShapeMulti,
		Args: []wire.Arg{
			{Name: "host_options", Enc: wire.EncText},
			{Name: "action", Enc: wire.EncJSON},
		},
	}, func(r *Request) []byte { return dictionarySettings(r, d) })
}

type dictionarySettingsParams struct {
	_           serde.Serde     `serde:"SettingsParams,deny_unknown_fields"`
	HostOptions string          `serde:"host_options"`
	Action      json.RawMessage `serde:"action"`
}

// dictionarySettings 是 dictionary.settings：动作的值，或页面的错误码（dictionary_busy、dictionary_too_large、……、storage）。读不了的 HostOptions 文档是 storage，与 Tauri 命令的回答一致。
func dictionarySettings(r *Request, d *Deps) []byte {
	var params dictionarySettingsParams
	if err := serde.Parse(r.Params, &params); err != nil {
		return InvalidParams(r.Method, err.Error())
	}
	options, reading := dictionarySettingsReadHostOptions(params.HostOptions)
	switch reading {
	case dictionarySettingsHostOptionsPath:
		return InvalidParams(r.Method, "host_options must be absolute")
	case dictionarySettingsHostOptionsUnreadable:
		return Err("storage", nil)
	}
	action, err := serde.ParseValue(params.Action)
	if err != nil {
		return InvalidParams(r.Method, "invalid action")
	}
	value, code := settingsDictionaryAnswer(r.Ctx, d, options, action, dictionarySettingsAnnounce(d))
	if code != "" {
		return Err(code, nil)
	}
	return OK(value)
}

type dictionarySettingsHostOptionsReading int

const (
	dictionarySettingsHostOptionsOK dictionarySettingsHostOptionsReading = iota
	// dictionarySettingsHostOptionsPath：路径是相对的或太长，是调用方的错。
	dictionarySettingsHostOptionsPath
	// dictionarySettingsHostOptionsUnreadable：文件不存在、不是常规文件、太大，或不是 JSON 对象。
	dictionarySettingsHostOptionsUnreadable
)

// dictionarySettingsReadHostOptions 是 read_host_options（dictionary.rs:84-105）：一个绝对路径下的常规文件（符号链接被拒绝），最多 2 MiB，内容是一个 JSON 对象；Linux 桌面发布进同一份文件的候选皮肤目录在这里被丢掉。
func dictionarySettingsReadHostOptions(path string) (any, dictionarySettingsHostOptionsReading) {
	if len(path) > dictionarySettingsMaxPathBytes || !pathtrust.IsAbs(path) {
		return nil, dictionarySettingsHostOptionsPath
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, dictionarySettingsHostOptionsUnreadable
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, dictionarySettingsHostOptionsUnreadable
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, dictionarySettingsMaxHostOptionsBytes+1))
	if err != nil || len(data) > dictionarySettingsMaxHostOptionsBytes {
		return nil, dictionarySettingsHostOptionsUnreadable
	}
	document, err := serde.ParseValue(data)
	if err != nil {
		return nil, dictionarySettingsHostOptionsUnreadable
	}
	object, ok := document.(map[string]any)
	if !ok {
		return nil, dictionarySettingsHostOptionsUnreadable
	}
	delete(object, dictionarySettingsCandidateSkinCatalog)
	return object, dictionarySettingsHostOptionsOK
}
