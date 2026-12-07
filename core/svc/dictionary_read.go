package svc

import (
	"encoding/json"
	"errors"
	"os"

	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/dictionary/query"
	"msime/core/edition"
	"msime/core/resources"
)

type dictionaryBrowseAction struct {
	_         serde.Serde          `serde:"Browse,deny_unknown_fields"`
	Operation string               `serde:"operation"`
	Kind      dictionaryLookupKind `serde:"kind"`
	Query     string               `serde:"query,default"`
	Offset    uint64               `serde:"offset"`
	Limit     uint64               `serde:"limit"`
}

type dictionaryExportAction struct {
	_         serde.Serde    `serde:"Export,deny_unknown_fields"`
	Operation string         `serde:"operation"`
	Kind      dictionaryKind `serde:"kind"`
	Format    string         `serde:"format"`
	Offset    uint64         `serde:"offset"`
	Limit     uint64         `serde:"limit"`
}

type dictionaryCountAction struct {
	_         serde.Serde     `serde:"Count,deny_unknown_fields"`
	Operation string          `serde:"operation"`
	Kind      *dictionaryKind `serde:"kind"`
	UserOnly  bool            `serde:"user_only,default"`
}

func dictionaryReadCall(optionsRaw, actionRaw []byte, engine DictionaryRequestEngine, native DictionaryRequestJSONEngine, countEngine DictionaryCountEngine) ([]byte, bool) {
	var operation struct {
		Operation string `json:"operation"`
	}
	if json.Unmarshal(actionRaw, &operation) != nil {
		return nil, false
	}
	if operation.Operation != "list" && operation.Operation != "browse" && operation.Operation != "export" && operation.Operation != "count" {
		return nil, false
	}
	var options dictionaryHostOptions
	var list dictionaryListAction
	var browse dictionaryBrowseAction
	var export dictionaryExportAction
	var count dictionaryCountAction
	valid := serde.Parse(optionsRaw, &options) == nil && options.edition() != nil
	switch operation.Operation {
	case "list":
		valid = valid && serde.Parse(actionRaw, &list) == nil
	case "browse":
		valid = valid && serde.Parse(actionRaw, &browse) == nil
	case "export":
		valid = valid && serde.Parse(actionRaw, &export) == nil
	case "count":
		valid = valid && serde.Parse(actionRaw, &count) == nil
	}
	if !valid {
		return Err("invalid dictionary request", nil), true
	}
	if options.APIVersion != 1 {
		return Err("unsupported host API version", nil), true
	}
	if options.Preferences.Validate() != nil {
		return Err("invalid dictionary options", nil), true
	}
	paths := options.readPaths()
	// browse/export 的参数错误先于租约错误，不能用缺失引擎掩盖非法页。
	if operation.Operation == "browse" {
		if err := query.ValidateBrowse(browse.Query, browse.Offset, browse.Limit); err != nil {
			return Err(err.Error(), nil), true
		}
	}
	if operation.Operation == "export" {
		if err := query.ValidateExport(export.Format, export.Offset, export.Limit); err != nil {
			return Err(err.Error(), nil), true
		}
	}
	if operation.Operation == "count" && countEngine != nil {
		request, err := json.Marshal(struct {
			Options json.RawMessage `json:"options"`
			Action  json.RawMessage `json:"action"`
		}{Options: optionsRaw, Action: actionRaw})
		if err != nil {
			return Err("invalid dictionary request", nil), true
		}
		answer, err := countEngine.DictionaryCount(request)
		if err != nil {
			return Err("engine_unavailable", nil), true
		}
		return answer, true
	}
	if native != nil && engine == nil {
		request, err := json.Marshal(struct {
			Options json.RawMessage `json:"options"`
			Action  json.RawMessage `json:"action"`
		}{Options: optionsRaw, Action: actionRaw})
		if err != nil {
			return Err("invalid dictionary request", nil), true
		}
		answer, err := native.DictionaryRequest(request)
		if err != nil {
			return Err("engine_unavailable", nil), true
		}
		return answer, true
	}
	if engine == nil {
		return Err("engine_unavailable", nil), true
	}
	var value any
	var err error
	switch operation.Operation {
	case "list":
		action := query.ListAction{Offset: list.Offset, Limit: list.Limit, UserOnly: list.UserOnly}
		if list.Kind != nil {
			action.Kind = string(*list.Kind)
		}
		if list.Query != nil {
			action.Query = *list.Query
		}
		value, err = query.List(engine, paths, action)
	case "browse":
		value, err = query.Browse(engine, paths, string(browse.Kind), browse.Query, browse.Offset, browse.Limit)
	case "export":
		value, err = query.Export(engine, paths, string(export.Kind), export.Format, export.Offset, export.Limit)
	case "count":
		kind := ""
		if count.Kind != nil {
			kind = string(*count.Kind)
		}
		value, err = query.Count(engine, paths, kind, count.UserOnly)
	}
	if err != nil {
		for _, code := range []query.Error{query.ErrAccess, query.ErrBusy, query.ErrRead, query.ErrKind, query.ErrPage, query.ErrExport} {
			if errors.Is(err, code) {
				return Err(string(code), nil), true
			}
		}
		return Err(string(query.ErrRead), nil), true
	}
	return OK(value), true
}

func (options dictionaryHostOptions) readPaths() query.Paths {
	paths := query.Paths{Resources: options.Resources, UserData: options.UserData, Cache: options.Cache, Dictionaries: options.Dictionaries, EnabledSchemes: options.edition().InputSchemes}
	recorded := ""
	if options.LanguageDictionaries != nil {
		recorded = *options.LanguageDictionaries
	}
	if options.PreferencesDirectory == nil || !pathtrust.IsAbs(*options.PreferencesDirectory) {
		languages := resources.ResolveLanguageDictionaries(recorded)
		paths.Cantonese, paths.Zhuyin, paths.Stroke = languages.Cantonese, languages.Zhuyin, languages.Stroke
		return paths
	}
	state := *options.PreferencesDirectory
	resolution := resources.NewDictionaryResolution(state, func() (resources.ResourceSet, bool) {
		e := edition.RecordedIn(state)
		if e == nil {
			e = edition.Full()
		}
		set, err := e.ResourceSet()
		return set, err == nil
	})
	languages := resolution.LanguageDictionaries(recorded)
	paths.Cantonese, paths.Zhuyin, paths.Stroke = languages.Cantonese, languages.Zhuyin, languages.Stroke
	paths.Japanese = resolution.OptionalFile("japanese", "msime-japanese.dat")
	if info, err := os.Stat(pathtrust.Join(options.Resources, "msime-wubi.db")); err != nil || !info.Mode().IsRegular() {
		paths.Wubi = resolution.OptionalFile("wubi", "msime-wubi.db")
	}
	return paths
}
