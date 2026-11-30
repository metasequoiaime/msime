package plugins

import (
	"errors"
	"slices"

	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/storage"
)

// PublishScriptHealth 只接受 Engine 的封闭停用记录，按原格式原子替换已有用户目录中的诊断文件，不创建目录或更改授权。
func PublishScriptHealth(userData string, records []byte) error {
	if !pathtrust.IsAbs(userData) {
		return errors.New("script health directory must be absolute")
	}
	var entries []struct {
		_        serde.Serde `serde:"ScriptHealth,deny_unknown_fields"`
		ID       string      `serde:"id"`
		Hash     string      `serde:"hash"`
		Disabled string      `serde:"disabled"`
	}
	if serde.Parse(records, &entries) != nil {
		return errors.New("invalid script health records")
	}
	plugins := make([]map[string]string, 0, len(entries))
	for _, entry := range entries {
		if !slices.Contains([]string{"invalid", "init", "failed", "slow"}, entry.Disabled) {
			return errors.New("invalid script health category")
		}
		plugins = append(plugins, map[string]string{"id": entry.ID, "hash": entry.Hash, "disabled": entry.Disabled})
	}
	slices.SortStableFunc(plugins, func(a, b map[string]string) int {
		if a["id"] < b["id"] {
			return -1
		}
		if a["id"] > b["id"] {
			return 1
		}
		if a["hash"] < b["hash"] {
			return -1
		}
		if a["hash"] > b["hash"] {
			return 1
		}
		return 0
	})
	raw, err := sjson.MarshalPretty(map[string]any{"format_version": 1, "plugins": plugins})
	if err != nil {
		return err
	}
	return storage.ReplacePrivateFile(pathtrust.Join(userData, ScriptHealthFile), raw)
}
