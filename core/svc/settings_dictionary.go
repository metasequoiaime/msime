package svc

import (
	"context"
	"encoding/json"

	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/wire"
)

// settingsDictionaryRequestLimit 是设置页一次请求的最大字节数：一份导入带着整份文件，最多 MAX_IMPORT_TEXT_BYTES 的文本，JSON 转义最多翻一倍，再加上宿主导项（SETTINGS_DICTIONARY_REQUEST_LIMIT，dictionary.rs:428-431）。
const settingsDictionaryRequestLimit = 2*settingsDictionaryMaxImportTextBytes + 1024*1024

type settingsDictionaryPaths struct {
	APIVersion   uint32 `json:"api_version"`
	Resources    string `json:"resources"`
	UserData     string `json:"user_data"`
	Cache        string `json:"cache"`
	Dictionaries string `json:"dictionaries"`
}

type settingsDictionaryWubiCodesAction struct {
	sjson.DenyUnknownFields
	Operation string `json:"operation"`
	Text      string `json:"text"`
}

func init() { addArea("settings_dictionary", settingsDictionaryRegister) }

func settingsDictionaryRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "settings_dictionary",
		Flags: FlagJobAllowed,
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return settingsDictionary(r, d) })
}

// settingsDictionary 是 msime_client_settings_dictionary（dictionary.rs:434-457）：`{options, action}` 交给 settings_dictionary::request，写动作先让输入宿主放开词库，大文件分批导入并汇总成一份报告，拒绝换成设置页的词。未知的顶层成员被忽略，缺 options 或 action 才是 storage。
func settingsDictionary(r *Request, d *Deps) []byte {
	if len(r.Params) > settingsDictionaryRequestLimit {
		return Err("dictionary_too_large", nil)
	}
	document, err := serde.ParseValue(r.Params)
	if err != nil {
		return Err("storage", nil)
	}
	object, ok := document.(map[string]any)
	if !ok {
		return Err("storage", nil)
	}
	options, hasOptions := object["options"]
	action, hasAction := object["action"]
	if !hasOptions || !hasAction {
		return Err("storage", nil)
	}
	// 五笔查码先走它自己的严格规则：这里不经过共享分发，所以引擎缺失或失败不会被 Rust 的第二个实现悄悄接管。
	if answer, ok := settingsDictionaryWubiCodesAnswer(d, options, action); ok {
		return answer
	}
	value, code := settingsDictionaryAnswer(r.Ctx, d, options, action, nil)
	if code != "" {
		return Err(code, nil)
	}
	return OK(value)
}

// settingsDictionaryAnswer 是 settings_dictionary::request（settings_dictionary.rs:359-388）：把 `{operation, ...}` 的动作交给 dictionary_request_json，写动作先让宿主放开词库并在词库忙时重试，announce 在放开第一次挂上时跑一次。返回值与页面错误码。
func settingsDictionaryAnswer(ctx context.Context, d *Deps, options, action any, announce func()) (any, string) {
	userData := ""
	if object, ok := options.(map[string]any); ok {
		userData, _ = object["user_data"].(string)
	}
	requiresQuiesce := false
	if object, ok := action.(map[string]any); ok {
		requiresQuiesce = settingsDictionaryActionRequiresQuiesce(object)
	}
	hosts := newDictionaryHosts(userData, announce)
	defer hosts.close()
	dispatch := func(request []byte) (json.RawMessage, string) {
		return dictionaryAnswer(ctx, d, request)
	}
	send := func(request []byte) (json.RawMessage, string) {
		if requiresQuiesce {
			return hosts.run(func() (json.RawMessage, string) { return dispatch(request) })
		}
		return dispatch(request)
	}
	value, reason := settingsDictionarySendAction(options, action, send)
	if reason != "" {
		return nil, settingsDictionaryErrorCode(reason)
	}
	return value, ""
}

// settingsDictionaryActionRequiresQuiesce 是 action_requires_quiesce（settings_dictionary.rs:391-396）：只有写动作才需要词库独占；列表、计数、导出和输入会话一起读。
func settingsDictionaryActionRequiresQuiesce(action map[string]any) bool {
	switch operation, _ := action["operation"].(string); operation {
	case "edit", "import", "reset":
		return true
	}
	return false
}

// settingsDictionaryWubiCodesAnswer 保留设置词库五笔查码的显式 Engine 依赖（2026-11-21-settings-dictionary-wubi-fallback-removal）：完整的 wubi_codes 请求在 Engine 缺失时返回 engine_unavailable、调用失败时 engine_error，不静默交给 Rust 的第二个实现；不完整的请求仍按顶层交给 Rust。
func settingsDictionaryWubiCodesAnswer(d *Deps, options, action any) ([]byte, bool) {
	optionsRaw, err := sjson.Marshal(options)
	if err != nil {
		return nil, false
	}
	actionRaw, err := sjson.Marshal(action)
	if err != nil {
		return nil, false
	}
	paths, text, ok := settingsDictionaryWubiCodesRequest(optionsRaw, actionRaw)
	if !ok {
		return nil, false
	}
	if d.WubiCodesEngine == nil {
		return Err("engine_unavailable", nil), true
	}
	value, err := d.WubiCodesEngine.WubiCodes(paths.Resources, paths.UserData, paths.Cache, paths.Dictionaries, text)
	if err != nil {
		return Err("engine_error", map[string]string{"detail": err.Error()}), true
	}
	return OK(value), true
}

func settingsDictionaryWubiCodes(optionsRaw, actionRaw []byte, engine WubiCodesEngine) ([]byte, bool) {
	paths, text, ok := settingsDictionaryWubiCodesRequest(optionsRaw, actionRaw)
	if !ok {
		return nil, false
	}
	if engine == nil {
		return Err("engine_unavailable", nil), true
	}
	value, err := engine.WubiCodes(paths.Resources, paths.UserData, paths.Cache, paths.Dictionaries, text)
	if err != nil {
		return Err("engine_error", map[string]string{"detail": err.Error()}), true
	}
	return OK(value), true
}

func settingsDictionaryWubiCodesRequest(optionsRaw, actionRaw []byte) (settingsDictionaryPaths, string, bool) {
	var options settingsDictionaryPaths
	if sjson.Unmarshal(optionsRaw, &options) != nil || options.APIVersion != 1 || options.Resources == "" || options.UserData == "" || options.Cache == "" || options.Dictionaries == "" {
		return settingsDictionaryPaths{}, "", false
	}
	var action settingsDictionaryWubiCodesAction
	if sjson.Unmarshal(actionRaw, &action) != nil || action.Operation != "wubi_codes" {
		return settingsDictionaryPaths{}, "", false
	}
	return options, action.Text, true
}
