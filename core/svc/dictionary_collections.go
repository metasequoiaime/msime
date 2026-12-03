package svc

import (
	"encoding/base64"
	"encoding/json"
	"strings"

	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/base/sjson"
	communityresource "msime/core/community/resource"
	"msime/core/dictionary/collections"
	"msime/core/dictionary/scel"
	"msime/core/router"
	"msime/core/wire"
)

// 与 Rust 入口 `DICTIONARY_COLLECTIONS_REQUEST_LIMIT` 一致：导入文本最多 16 MiB，外加请求本身。
const dictionaryCollectionsRequestLimit = 17 << 20

type dictionaryCollectionsRequest struct {
	sjson.DenyUnknownFields
	Options json.RawMessage `json:"options"`
	Action  json.RawMessage `json:"action"`
}

type dictionaryCollectionsOperation struct {
	Operation string `json:"operation"`
}

// dictionaryCollectionsImportAction 是 `DictionaryCollectionsAction::Import`。必填成员用指针区分「没给」和「给了空值」：
// Rust 的 `kind` 与 `format` 是必填 String，缺了就是整份请求解析失败；`id`、`name`、`text`、`bytes_base64` 是 `Option`。
type dictionaryCollectionsImportAction struct {
	sjson.DenyUnknownFields
	Operation   string  `json:"operation"`
	ID          *string `json:"id"`
	Name        *string `json:"name"`
	Kind        *string `json:"kind"`
	Format      *string `json:"format"`
	Text        *string `json:"text"`
	BytesBase64 *string `json:"bytes_base64"`
}

// dictionaryCollectionsWord 是 `PersonalWord`，四个成员在 Rust 里都是必填。
type dictionaryCollectionsWord struct {
	Kind   *string `json:"kind"`
	Key    *string `json:"key"`
	Value  *string `json:"value"`
	Weight *int64  `json:"weight"`
}

// word 把请求里的词条换成集合包用的词；缺成员说明整份请求在 Rust 里解析不过去。
func (w dictionaryCollectionsWord) word() (collections.Word, bool) {
	if w.Kind == nil || w.Key == nil || w.Value == nil || w.Weight == nil {
		return collections.Word{}, false
	}
	return collections.Word{Kind: *w.Kind, Key: *w.Key, Value: *w.Value, Weight: *w.Weight}, true
}

// dictionaryCollectionsOptional 把 `Option<String>` 换成文字：Rust 的缺席和空串在名称校验上都得到 `collections_name_invalid`。
func dictionaryCollectionsOptional(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func init() { addArea("dictionary_collections", dictionaryCollectionsRegister) }

func dictionaryCollectionsRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "dictionary_collections",
		Flags: FlagJobAllowed,
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return dictionaryCollections(r, d) })
}

func dictionaryCollections(r *Request, d *Deps) []byte {
	rust := d.Rust
	if len(r.Params) == 0 || len(r.Params) > dictionaryCollectionsRequestLimit {
		return Err("invalid dictionary collections buffer", nil)
	}
	if d.DictionaryCollectionsEngine != nil {
		answer, err := d.DictionaryCollectionsEngine.DictionaryCollections(r.Params)
		if err != nil {
			return Err("engine_unavailable", nil)
		}
		return answer
	}
	var request dictionaryCollectionsRequest
	if sjson.Unmarshal(r.Params, &request) != nil || len(request.Options) == 0 || len(request.Action) == 0 {
		return dictionaryCollectionsRust(r, rust)
	}
	var operation dictionaryCollectionsOperation
	if sjson.Unmarshal(request.Action, &operation) != nil || operation.Operation == "" {
		return Err("collections_invalid", nil)
	}
	if operation.Operation != "load" && operation.Operation != "import" && operation.Operation != "create" && operation.Operation != "rename" && operation.Operation != "delete" && operation.Operation != "set_enabled" && operation.Operation != "add_words" && operation.Operation != "remove_words" && operation.Operation != "third_party_matches" && operation.Operation != "queue_words" && operation.Operation != "flush" && operation.Operation != "install_community" && operation.Operation != "synchronize" {
		return Err("collections_invalid", nil)
	}
	// 选项按 Rust `HostOptions` 的完整契约解析：多成员、缺成员、偏好不合法都由 Rust 的入口给出答复，所以解析不了时交回 Rust。
	var options dictionaryHostOptions
	if serde.Parse(request.Options, &options) != nil {
		return dictionaryCollectionsRust(r, rust)
	}
	if options.APIVersion != 1 {
		return Err("unsupported host API version", nil)
	}
	if options.Preferences.Validate() != nil {
		return Err("collections_invalid", nil)
	}
	// 不在版本表里的 `edition` 会让 Rust 整份文档反序列化失败，Go 的解析器只把它读成未知版本，所以在这里补齐。
	if options.Edition != nil && options.edition() == nil {
		return Err("collections_invalid", nil)
	}
	if options.PreferencesDirectory == nil || !pathtrust.IsAbs(*options.PreferencesDirectory) {
		return Err("personal dictionary shared directory unavailable", nil)
	}
	directory := *options.PreferencesDirectory
	if operation.Operation == "synchronize" {
		var action dictionaryCollectionsSynchronizeAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err("collections_invalid", nil)
		}
		return dictionaryCollectionsSynchronize(r, d, options, directory, action)
	}
	if operation.Operation == "import" {
		var action dictionaryCollectionsImportAction
		if sjson.Unmarshal(request.Action, &action) != nil || action.Kind == nil || action.Format == nil {
			return Err("collections_invalid", nil)
		}
		// 与 Rust `DictionaryCollectionsAction::Import` 的匹配臂一致：细胞词库只经 `bytes_base64` 送来、且文本必须缺席或为空；别的格式带着字节一律不支持；文本导入要求文本存在（空串也送来，交给导入给出 `import_empty`）。
		switch {
		case *action.Format == "scel" && action.BytesBase64 != nil && (action.Text == nil || *action.Text == ""):
			if len(*action.BytesBase64) > scel.Base64Limit {
				return Err("collections_too_large", nil)
			}
			bytes, err := base64.StdEncoding.DecodeString(*action.BytesBase64)
			if err != nil {
				return Err("collections_invalid", nil)
			}
			view, err := collections.ImportSCEL(directory, action.ID, dictionaryCollectionsOptional(action.Name), *action.Kind, bytes)
			if err != nil {
				return Err(err.Error(), nil)
			}
			return OK(view)
		case *action.Format == "scel":
			return Err("collections_invalid", nil)
		case action.BytesBase64 != nil:
			return Err("unsupported_format", nil)
		case *action.Format == "hans":
			if *action.Kind != "pinyin" || action.Text == nil {
				return Err("collections_invalid", nil)
			}
			if d.DictionaryHansEngine == nil {
				return Err("engine_unavailable", nil)
			}
			value, err := d.DictionaryHansEngine.DictionaryHansEntries([]byte(*action.Text), options.Resources)
			if err != nil {
				return Err("engine_error", map[string]string{"detail": err.Error()})
			}
			var result struct {
				Entries []collections.Word `json:"entries"`
			}
			if sjson.Unmarshal(value, &result) != nil || len(result.Entries) == 0 || dictionaryCollectionsHansRows(*action.Text) != len(result.Entries) {
				return Err("engine_error", nil)
			}
			view, err := collections.ImportHans(directory, action.ID, dictionaryCollectionsOptional(action.Name), result.Entries)
			if err != nil {
				return Err(err.Error(), nil)
			}
			return OK(view)
		case action.Text != nil:
			view, err := collections.Import(directory, action.ID, dictionaryCollectionsOptional(action.Name), *action.Kind, *action.Format, *action.Text)
			if err != nil {
				return Err(err.Error(), nil)
			}
			return OK(view)
		default:
			return Err("collections_invalid", nil)
		}
	}
	if operation.Operation == "install_community" {
		var action struct {
			sjson.DenyUnknownFields
			Operation string                      `json:"operation"`
			Resource  *communityresource.Resource `json:"resource"`
		}
		if sjson.Unmarshal(request.Action, &action) != nil || action.Resource == nil {
			return Err("collections_invalid", nil)
		}
		view, err := collections.InstallCommunity(directory, *action.Resource)
		if err != nil {
			return Err(err.Error(), nil)
		}
		return OK(view)
	}
	if operation.Operation == "third_party_matches" || operation.Operation == "queue_words" {
		var action struct {
			sjson.DenyUnknownFields
			Operation string                       `json:"operation"`
			Entries   *[]dictionaryCollectionsWord `json:"entries"`
		}
		if sjson.Unmarshal(request.Action, &action) != nil {
			return Err("collections_invalid", nil)
		}
		entries, ok := dictionaryCollectionsWords(action.Entries, 128)
		if !ok {
			return Err("collections_invalid", nil)
		}
		var view collections.View
		var err error
		if operation.Operation == "third_party_matches" {
			view, err = collections.ThirdPartyMatches(directory, entries)
		} else {
			view, err = collections.QueueWords(directory, entries)
		}
		if err != nil {
			return Err(err.Error(), nil)
		}
		// 空的匹配表是 `[]`，Rust 会写出来；sjson 的 omitempty 对指向空表的指针算空，所以单独补上。
		if view.ThirdPartyMatches != nil {
			data, err := sjson.Marshal(view)
			if err != nil {
				return Err("collections_storage", nil)
			}
			var value map[string]any
			if sjson.Unmarshal(data, &value) != nil {
				return Err("collections_storage", nil)
			}
			value["third_party_matches"] = *view.ThirdPartyMatches
			return OK(value)
		}
		return OK(view)
	}
	if operation.Operation == "flush" {
		view, err := collections.Flush(directory)
		if err != nil {
			return Err(err.Error(), nil)
		}
		return OK(view)
	}
	if operation.Operation == "create" {
		var action struct {
			sjson.DenyUnknownFields
			Operation string  `json:"operation"`
			Name      *string `json:"name"`
			Kind      *string `json:"kind"`
		}
		if sjson.Unmarshal(request.Action, &action) != nil || action.Name == nil || action.Kind == nil {
			return Err("collections_invalid", nil)
		}
		view, err := collections.Create(directory, *action.Name, *action.Kind)
		if err != nil {
			return Err(err.Error(), nil)
		}
		return OK(view)
	}
	if operation.Operation == "rename" {
		var action struct {
			sjson.DenyUnknownFields
			Operation string  `json:"operation"`
			ID        *string `json:"id"`
			Name      *string `json:"name"`
		}
		if sjson.Unmarshal(request.Action, &action) != nil || action.ID == nil || action.Name == nil {
			return Err("collections_invalid", nil)
		}
		view, err := collections.Rename(directory, *action.ID, *action.Name)
		if err != nil {
			return Err(err.Error(), nil)
		}
		return OK(view)
	}
	if operation.Operation == "delete" {
		var action struct {
			sjson.DenyUnknownFields
			Operation string  `json:"operation"`
			ID        *string `json:"id"`
		}
		if sjson.Unmarshal(request.Action, &action) != nil || action.ID == nil {
			return Err("collections_invalid", nil)
		}
		view, err := collections.Delete(directory, *action.ID)
		if err != nil {
			return Err(err.Error(), nil)
		}
		return OK(view)
	}
	if operation.Operation == "set_enabled" {
		var action struct {
			sjson.DenyUnknownFields
			Operation string  `json:"operation"`
			ID        *string `json:"id"`
			Enabled   *bool   `json:"enabled"`
		}
		if sjson.Unmarshal(request.Action, &action) != nil || action.ID == nil || action.Enabled == nil {
			return Err("collections_invalid", nil)
		}
		view, err := collections.SetEnabled(directory, *action.ID, *action.Enabled)
		if err != nil {
			return Err(err.Error(), nil)
		}
		return OK(view)
	}
	if operation.Operation == "add_words" || operation.Operation == "remove_words" {
		var action struct {
			sjson.DenyUnknownFields
			Operation string                       `json:"operation"`
			ID        *string                      `json:"id"`
			Entries   *[]dictionaryCollectionsWord `json:"entries"`
		}
		if sjson.Unmarshal(request.Action, &action) != nil || action.ID == nil {
			return Err("collections_invalid", nil)
		}
		entries, ok := dictionaryCollectionsWords(action.Entries, 50_000)
		if !ok {
			return Err("collections_invalid", nil)
		}
		var view collections.View
		var err error
		if operation.Operation == "add_words" {
			view, err = collections.AddWords(directory, *action.ID, entries)
		} else {
			view, err = collections.RemoveWords(directory, *action.ID, entries)
		}
		if err != nil {
			return Err(err.Error(), nil)
		}
		return OK(view)
	}
	view, err := collections.Load(directory)
	if err != nil {
		return Err(err.Error(), nil)
	}
	return OK(view)
}

func dictionaryCollectionsHansRows(text string) int {
	rows := 0
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line != "" && !strings.HasPrefix(line, "#") {
			rows++
		}
	}
	return rows
}

// dictionaryCollectionsWords 把请求里的词条换成集合包用的词；`entries` 缺席或任何词条缺成员时整份请求在 Rust 里解析不过去。
func dictionaryCollectionsWords(list *[]dictionaryCollectionsWord, limit int) ([]collections.Word, bool) {
	if list == nil || len(*list) > limit {
		return nil, false
	}
	entries := make([]collections.Word, len(*list))
	for i, entry := range *list {
		word, ok := entry.word()
		if !ok {
			return nil, false
		}
		entries[i] = word
	}
	return entries, true
}

func dictionaryCollectionsRust(r *Request, rust router.Caller) []byte {
	if rust == nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	answer, err := rust.Call(r.Ctx, r.Method, r.Params)
	if err != nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	return answer
}
