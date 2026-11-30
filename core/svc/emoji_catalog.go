package svc

import (
	"bytes"
	"encoding/json"

	"msime/core/base/pathtrust"
	"msime/core/plugins/symbols"
	"msime/core/wire"
)

const (
	emojiCatalogQueryLimit     = 16 * 1024
	emojiCatalogResourcesLimit = 4 * 1024
)

func init() { addArea("emoji_catalog", emojiCatalogRegister) }

func emojiCatalogRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "emoji_catalog_request",
		Shape: wire.ShapeMulti,
		Args:  []wire.Arg{{Name: "query", Enc: wire.EncJSON}, {Name: "resources", Enc: wire.EncText}},
	}, func(r *Request) []byte { return emojiCatalogRequest(r, d) })
}

func emojiCatalogRequest(r *Request, d *Deps) []byte {
	args, err := DecodeRow(wire.ShapeMulti, []RowArg{{Name: "query", Kind: KindJSON}, {Name: "resources", Kind: KindText}}, r.Params)
	if err != nil {
		return InvalidParams(r.Method, err.Error())
	}
	query := args[0].([]byte)
	resources := args[1].(string)
	if len(query) > emojiCatalogQueryLimit || len(resources) > emojiCatalogResourcesLimit {
		return Err("invalid local emoji buffer", nil)
	}
	var flags struct {
		Search                 string `json:"search"`
		Category               string `json:"category"`
		Limit                  uint8  `json:"limit"`
		Offset                 uint64 `json:"offset"`
		Group                  string `json:"group"`
		ListGroups             bool   `json:"list_groups"`
		ListSymbolGroups       bool   `json:"list_symbol_groups"`
		Parent                 string `json:"parent"`
		Cursor                 bool   `json:"cursor"`
		Plugins                string `json:"plugins"`
		ListPluginSymbolGroups bool   `json:"list_plugin_symbol_groups"`
	}
	flags.Limit = 48
	var document map[string]json.RawMessage
	if err := json.Unmarshal(query, &document); err != nil || document == nil {
		return Err("invalid emoji query document", nil)
	}
	for _, key := range []string{"search", "category", "limit", "offset", "group", "list_groups", "list_symbol_groups", "parent", "cursor", "list_plugin_symbol_groups"} {
		if value, ok := document[key]; ok && bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return Err("invalid emoji query document", nil)
		}
	}
	if err := json.Unmarshal(query, &flags); err != nil {
		return Err("invalid emoji query document", nil)
	}
	if !pathtrust.IsAbs(resources) {
		return Err("resources path must be absolute", nil)
	}
	if flags.Limit == 0 {
		return Err("invalid emoji page", nil)
	}
	if flags.ListPluginSymbolGroups {
		if flags.Plugins != "" && !pathtrust.IsAbs(flags.Plugins) {
			return Err("plugins path must be absolute", nil)
		}
		groups := []symbols.Group{}
		if flags.Plugins != "" {
			groups = symbols.List(flags.Plugins)
		}
		return OK(map[string]any{"plugin_symbol_groups": groups})
	}
	if d.EmojiCatalogEngine == nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	value, err := d.EmojiCatalogEngine.EmojiCatalog(query, resources)
	if err != nil {
		return Err("engine_error", map[string]string{"detail": err.Error()})
	}
	return OK(value)
}
