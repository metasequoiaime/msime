package svc

import (
	"encoding/json"

	"uuid"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/phrases"
	"msime/core/wire"
)

const commonPhrasesRequestLimit = 4 * 1024 * 1024

type commonPhrasesRequest struct {
	_         sjson.DenyUnknownFields
	Directory *string         `json:"directory"`
	Action    json.RawMessage `json:"action"`
}

type commonPhrasesOperation struct {
	Operation string `json:"operation"`
}

type commonPhrasesAction struct {
	Operation        string                   `json:"operation"`
	Text             string                   `json:"text"`
	Note             *string                  `json:"note"`
	ID               uuid.UUID                `json:"id"`
	Index            int                      `json:"index"`
	Resource         *phrases.Resource        `json:"resource"`
	Name             string                   `json:"name"`
	Category         json.RawMessage          `json:"category"`
	Categories       []phrases.CategoryBackup `json:"categories"`
	ExpandedCategory string                   `json:"expanded_category"`
	PhraseIDs        []uuid.UUID              `json:"phrase_ids"`
}

func init() { addArea("common_phrases", commonPhrasesRegister) }

func commonPhrasesRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{Name: "common_phrases", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, func(r *Request) []byte { return commonPhrases(r, d) })
}

func commonPhrases(r *Request, d ...*Deps) []byte {
	if len(r.Params) > commonPhrasesRequestLimit {
		return Err("common_phrases_invalid", nil)
	}
	if len(d) > 0 && d[0] != nil && d[0].CommonPhrasesEngine != nil {
		answer, err := d[0].CommonPhrasesEngine.CommonPhrases(r.Params)
		if err != nil {
			return Err("common_phrases_io", nil)
		}
		return answer
	}
	var request commonPhrasesRequest
	if sjson.Unmarshal(r.Params, &request) != nil || request.Directory == nil || len(request.Action) == 0 {
		return Err("common_phrases_invalid", nil)
	}
	// 注册层只要求目录是绝对路径；它先于动作被检查，并像 Rust 的 absolute_directory 一样把这条消息原样交给宿主。
	if !pathtrust.IsAbs(*request.Directory) {
		return Err("directory must be absolute", nil)
	}
	var operation commonPhrasesOperation
	if sjson.Unmarshal(request.Action, &operation) != nil || operation.Operation == "" {
		return Err("common_phrases_invalid", nil)
	}
	if !commonPhrasesActionShapeValid(request.Action, operation.Operation) {
		return Err("common_phrases_invalid", nil)
	}
	var action commonPhrasesAction
	if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
		return Err("common_phrases_invalid", nil)
	}
	store := phrases.Open(*request.Directory)
	var value any
	var err error
	switch operation.Operation {
	case "load":
		value, err = store.Load()
	case "add":
		if action.Note == nil {
			action.Note = new(string)
		}
		value, err = store.Add(action.Text, *action.Note)
	case "remove":
		value, err = store.Remove(action.ID)
	case "replace":
		value, err = store.Replace(action.ID, action.Text, action.Note)
	case "move":
		if action.Index < 0 {
			return Err(phrases.ErrorCode(phrases.ErrInvalid), nil)
		}
		value, err = store.Move(action.ID, action.Index)
	case "install_pack":
		if action.Resource == nil {
			return Err("common_phrases_invalid", nil)
		}
		value, err = store.InstallPack(*action.Resource)
	case "remove_pack":
		value, err = store.RemovePack(action.ID)
	case "add_category":
		value, err = store.AddCategory(action.Name)
	case "rename_category":
		value, err = store.RenameCategory(action.ID, action.Name)
	case "remove_category":
		value, err = store.RemoveCategory(action.ID)
	case "categorize":
		var category *uuid.UUID
		if len(action.Category) != 0 && sjson.Unmarshal(action.Category, &category) != nil {
			return Err("common_phrases_invalid", nil)
		}
		value, err = store.Categorize(action.ID, category)
	case "set_expanded_category":
		var category string
		if sjson.Unmarshal(action.Category, &category) != nil {
			return Err("common_phrases_invalid", nil)
		}
		value, err = store.SetExpandedCategory(category)
	case "import_categories":
		value, err = store.ImportCategories(action.Categories, action.ExpandedCategory, action.PhraseIDs)
	default:
		return Err("common_phrases_invalid", nil)
	}
	if err != nil {
		return Err(phrases.ErrorCode(err), nil)
	}
	if outcome, ok := value.(phrases.Outcome); ok {
		return OK(outcome)
	}
	return OK(value)
}

func commonPhrasesActionShapeValid(raw []byte, operation string) bool {
	// 内部标记（tag）的枚举里，单元变体（load）会忽略多余成员，带字段的变体保留 deny_unknown_fields。
	type empty struct {
		Operation string `json:"operation"`
	}
	type add struct {
		_         sjson.DenyUnknownFields
		Operation string  `json:"operation"`
		Text      *string `json:"text"`
		Note      string  `json:"note,omitzero"`
	}
	type replace struct {
		_         sjson.DenyUnknownFields
		Operation string     `json:"operation"`
		ID        *uuid.UUID `json:"id"`
		Text      *string    `json:"text"`
		Note      *string    `json:"note"`
	}
	type move struct {
		_         sjson.DenyUnknownFields
		Operation string     `json:"operation"`
		ID        *uuid.UUID `json:"id"`
		Index     *int       `json:"index"`
	}
	type id struct {
		_         sjson.DenyUnknownFields
		Operation string     `json:"operation"`
		ID        *uuid.UUID `json:"id"`
	}
	type install struct {
		_         sjson.DenyUnknownFields
		Operation string            `json:"operation"`
		Resource  *phrases.Resource `json:"resource"`
	}
	type name struct {
		_         sjson.DenyUnknownFields
		Operation string  `json:"operation"`
		Name      *string `json:"name"`
	}
	type categorize struct {
		_         sjson.DenyUnknownFields
		Operation string     `json:"operation"`
		ID        *uuid.UUID `json:"id"`
		Category  *uuid.UUID `json:"category"`
	}
	type expanded struct {
		_         sjson.DenyUnknownFields
		Operation string  `json:"operation"`
		Category  *string `json:"category"`
	}
	type importCategories struct {
		_                sjson.DenyUnknownFields
		Operation        string                    `json:"operation"`
		Categories       *[]phrases.CategoryBackup `json:"categories"`
		ExpandedCategory *string                   `json:"expanded_category"`
		PhraseIDs        *[]uuid.UUID              `json:"phrase_ids"`
	}
	type rename struct {
		_         sjson.DenyUnknownFields
		Operation string     `json:"operation"`
		ID        *uuid.UUID `json:"id"`
		Name      *string    `json:"name"`
	}
	var target any
	switch operation {
	case "load":
		target = new(empty)
	case "add":
		target = new(add)
	case "replace":
		target = new(replace)
	case "move":
		target = new(move)
	case "remove", "remove_pack", "remove_category":
		target = new(id)
	case "install_pack":
		target = new(install)
	case "add_category":
		target = new(name)
	case "rename_category":
		target = new(rename)
	case "categorize":
		target = new(categorize)
	case "set_expanded_category":
		target = new(expanded)
	case "import_categories":
		target = new(importCategories)
	default:
		return false
	}
	if sjson.Unmarshal(raw, target) != nil {
		return false
	}
	switch value := target.(type) {
	case *add:
		return value.Text != nil
	case *replace:
		return value.ID != nil && value.Text != nil
	case *move:
		return value.ID != nil && value.Index != nil
	case *id:
		return value.ID != nil
	case *install:
		return value.Resource != nil
	case *name:
		return value.Name != nil
	case *rename:
		return value.ID != nil && value.Name != nil
	case *categorize:
		return value.ID != nil
	case *expanded:
		return value.Category != nil
	case *importCategories:
		return value.Categories != nil && value.ExpandedCategory != nil && value.PhraseIDs != nil
	default:
		return true
	}
}
