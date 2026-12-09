//go:build !android

package main

import (
	"context"
	"encoding/json"

	"msime/core/base/sjson"
	inputcommand "msime/core/input/command"
	"msime/core/wire"
)

type inputCommandTextRequest struct {
	sjson.DenyUnknownFields
	Code string `json:"code"`
}

type inputCommandTableRequest struct {
	sjson.DenyUnknownFields
	Code  string                           `json:"code"`
	Table []inputcommand.CommandTableEntry `json:"table"`
}

type inputCommandPluginRequest struct {
	sjson.DenyUnknownFields
	Code    string                           `json:"code"`
	Table   []inputcommand.CommandTableEntry `json:"table"`
	Plugins []inputcommand.PluginCommand     `json:"plugins"`
}

func registerCommandMethods(core *wire.Core) {
	core.Handle(wire.Method{Name: "input_command_translation_source"}, func(_ context.Context, params json.RawMessage) (any, error) {
		var request inputCommandTableRequest
		if sjson.Unmarshal(params, &request) != nil {
			return nil, wire.Fail("input_invalid", nil)
		}
		trigger, text, ok := inputcommand.TranslationSource(request.Code, request.Table)
		return map[string]any{"trigger": trigger, "text": text, "ok": ok}, nil
	})
	core.Handle(wire.Method{Name: "input_command_takes_word_separator"}, func(_ context.Context, params json.RawMessage) (any, error) {
		var request inputCommandTextRequest
		if sjson.Unmarshal(params, &request) != nil {
			return nil, wire.Fail("input_invalid", nil)
		}
		return inputcommand.TakesWordSeparator(request.Code), nil
	})
	core.Handle(wire.Method{Name: "input_command_plugin_source"}, func(_ context.Context, params json.RawMessage) (any, error) {
		var request inputCommandPluginRequest
		if sjson.Unmarshal(params, &request) != nil {
			return nil, wire.Fail("input_invalid", nil)
		}
		trigger, argument, ok := inputcommand.PluginCommandSource(request.Code, request.Plugins)
		return map[string]any{"trigger": trigger, "argument": argument, "ok": ok}, nil
	})
	core.Handle(wire.Method{Name: "input_command_usable_plugins"}, func(_ context.Context, params json.RawMessage) (any, error) {
		var request struct {
			sjson.DenyUnknownFields
			Table   []inputcommand.CommandTableEntry `json:"table"`
			Plugins []inputcommand.PluginCommand     `json:"plugins"`
		}
		if sjson.Unmarshal(params, &request) != nil {
			return nil, wire.Fail("input_invalid", nil)
		}
		return inputcommand.UsablePluginCommands(request.Table, request.Plugins), nil
	})
}
