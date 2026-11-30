package svc

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"

	"msime/core/base/sjson"
	"msime/core/plugins"
	"msime/core/router"
	"msime/core/wire"
)

// 原生边界只在私有临时目录导入已经下载的归档，不调用社区服务或修改用户授权。
func communityValidateNativePluginArchive(ctx context.Context, rust router.Caller, archive []byte, download *plugins.CommunityDownload, reader plugins.Reader) (*plugins.Package, error) {
	unavailable := func() (*plugins.Package, error) { return nil, &plugins.Error{Code: wire.CodeHostUnavailable} }
	if rust == nil {
		return unavailable()
	}
	state, err := os.MkdirTemp("", "nsgo-plugin-check-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(state)
	source := filepath.Join(state, "pack.zip")
	if err := os.WriteFile(source, archive, 0600); err != nil {
		return nil, err
	}
	request, err := sjson.Marshal(map[string]any{"state_root": state, "script_page": true, "action": map[string]string{"operation": "import", "source": source}})
	if err != nil {
		return unavailable()
	}
	response, err := rust.Call(context.WithoutCancel(ctx), "plugins", request)
	if err != nil {
		return unavailable()
	}
	var answer struct {
		OK     bool            `json:"ok"`
		Value  json.RawMessage `json:"value"`
		Error  string          `json:"error"`
		Detail string          `json:"detail"`
	}
	if json.Unmarshal(response, &answer) != nil {
		return unavailable()
	}
	if !answer.OK {
		switch answer.Error {
		case "plugin_invalid", "plugin_archive", "plugin_reserved", "plugin_storage", "plugin_unsupported_source", "storage":
			return nil, &plugins.Error{Code: answer.Error, Detail: answer.Detail}
		default:
			return unavailable()
		}
	}
	var metadata struct {
		Kind    plugins.Kind `json:"kind"`
		ID      string       `json:"id"`
		Version string       `json:"version"`
	}
	if json.Unmarshal(answer.Value, &metadata) != nil {
		return unavailable()
	}
	if metadata.Kind != download.Kind || metadata.ID != download.PluginID || metadata.Version != download.Version {
		return nil, &plugins.Error{Code: "plugin_community_mismatch"}
	}
	if !reader.CanReadKind(metadata.Kind) || !metadata.Kind.ValidExternalID(metadata.ID) {
		return unavailable()
	}
	return reader.ReadDirectory(filepath.Join(state, "plugins", string(metadata.Kind), metadata.ID))
}
