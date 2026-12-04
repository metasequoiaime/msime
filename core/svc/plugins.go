package svc

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/plugins/mentions"
	"msime/core/router"
	"msime/core/wire"
)

const pluginsRequestLimit = 8 * 1024 * 1024

type pluginsRequest struct {
	_           Serde           `serde:"Request,deny_unknown_fields"`
	StateRoot   string          `serde:"state_root"`
	SoundPacks  *string         `serde:"sound_packs"`
	PluginPacks *string         `serde:"plugin_packs"`
	ScriptPage  bool            `serde:"script_page,default"`
	UserData    *string         `serde:"user_data"`
	Action      json.RawMessage `serde:"action"`
}

type pluginsOperation struct {
	_         Serde  `serde:"PluginAction"`
	Operation string `serde:"operation"`
}

type pluginsMentionsLoad struct {
	_         sjson.DenyUnknownFields
	Operation string `json:"operation"`
}

type pluginsMentionsSave struct {
	_         sjson.DenyUnknownFields
	Operation string           `json:"operation"`
	Entries   []mentions.Entry `json:"entries"`
}

type pluginsRemove struct {
	_         Serde  `serde:"PluginAction,deny_unknown_fields"`
	Operation string `serde:"operation"`
	Kind      string `serde:"kind"`
	ID        string `serde:"id"`
}

type pluginsImport struct {
	_         sjson.DenyUnknownFields
	Operation string `json:"operation"`
	Source    string `json:"source"`
}

type pluginsImportHelpcodeTable struct {
	_         sjson.DenyUnknownFields
	Operation string `json:"operation"`
	FileName  string `json:"file_name"`
	Text      string `json:"text"`
}

type pluginsAuthoringLoad struct {
	_         sjson.DenyUnknownFields
	Operation string `json:"operation"`
	Kind      string `json:"kind"`
	ID        string `json:"id"`
}

func init() { addArea("plugins", pluginsRegister) }

func pluginsRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "plugins",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return pluginsRequestCall(r, d) })
}

func pluginsRequestCall(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > pluginsRequestLimit {
		return Err("invalid", nil)
	}
	var request pluginsRequest
	if Parse(r.Params, &request) != nil || !pathtrust.IsAbs(request.StateRoot) {
		return Err("invalid", nil)
	}
	for _, path := range []*string{request.SoundPacks, request.PluginPacks, request.UserData} {
		if path != nil && !pathtrust.IsAbs(*path) {
			return Err("invalid", nil)
		}
	}
	var operation pluginsOperation
	if action := bytes.TrimSpace(request.Action); len(action) == 0 || action[0] != '{' || Parse(action, &operation) != nil {
		return Err("invalid", nil)
	}
	switch operation.Operation {
	case "script_grants", "reorder_scripts":
		return pluginsScriptGrantsCall(&request, operation.Operation)
	case "script_plugin_state", "set_script_settings", "clear_script_data":
		return pluginsScriptSettingsCall(&request, operation.Operation)
	case "catalog":
		var action pluginsCatalog
		if Parse(request.Action, &action) != nil {
			return Err("invalid", nil)
		}
		if response, handled := pluginsCatalogGo(&request, d.ScriptModuleValidator); handled {
			return response
		}
		return Err("engine_unavailable", nil)
	case "import":
		var action pluginsImport
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation || !pathtrust.IsAbs(action.Source) {
			return Err("invalid", nil)
		}
		if response, handled := pluginsImportGo(&request, action.Source, d.ScriptModuleValidator); handled {
			return response
		}
		return Err("engine_unavailable", nil)
	case "load_mentions":
		var action pluginsMentionsLoad
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err("invalid", nil)
		}
		return pluginsLoadMentions(request.StateRoot)
	case "save_mentions":
		var action pluginsMentionsSave
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err("invalid", nil)
		}
		return pluginsSaveMentions(request.StateRoot, action.Entries)
	case "remove":
		var action pluginsRemove
		if Parse(request.Action, &action) != nil {
			return Err("invalid", nil)
		}
		return pluginsRemoveGo(request.StateRoot, action.Kind, action.ID)
	case "import_helpcode_table":
		var action pluginsImportHelpcodeTable
		if sjson.Unmarshal(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err("invalid", nil)
		}
		return pluginsImportHelpcodeTableGo(request.StateRoot, action.FileName, action.Text)
	case "authoring_save":
		var action pluginsAuthoringSave
		if Parse(request.Action, &action) != nil || action.Operation != operation.Operation {
			return Err("invalid", nil)
		}
		return pluginsAuthoringSaveGo(request.StateRoot, &action.Pack, action.Replace)
	case "authoring_load":
		var action pluginsAuthoringLoad
		if sjson.Unmarshal(request.Action, &action) == nil && action.Operation == operation.Operation {
			return pluginsAuthoringLoadCall(request.StateRoot, action.Kind, action.ID)
		}
		return Err("invalid", nil)
	case "set_script_grant":
		return pluginsSetScriptGrantCall(r, &request, d)
	default:
		return Err("invalid", nil)
	}
}

func pluginsLoadMentions(stateRoot string) []byte {
	entries, err := mentions.New(filepath.Join(stateRoot, "plugins")).Load()
	if err != nil {
		return mentionError(err)
	}
	return OK(entries)
}

func pluginsSaveMentions(stateRoot string, entries []mentions.Entry) []byte {
	if err := mentions.New(filepath.Join(stateRoot, "plugins")).Save(entries); err != nil {
		return mentionError(err)
	}
	return OK(nil)
}

func mentionError(err error) []byte {
	if value, ok := err.(*mentions.Error); ok {
		if value.Detail != "" {
			return Err(value.Code, map[string]string{"detail": value.Detail})
		}
		return Err(value.Code, nil)
	}
	return Err("storage", nil)
}

func pluginsRust(r *Request, rust router.Caller) []byte {
	if rust == nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	answer, err := rust.Call(context.WithoutCancel(r.Ctx), r.Method, r.Params)
	if err != nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	return answer
}
