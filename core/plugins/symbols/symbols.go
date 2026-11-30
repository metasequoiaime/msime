// Package symbols 读取插件目录中的符号集分组。
package symbols

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"msime/core/base/pathtrust"
	"msime/core/base/storage"
	"msime/core/base/text"
	"msime/core/plugins"
)

const (
	manifestName  = plugins.ManifestName
	manifestLimit = plugins.MaxManifestBytes
	maxFiles      = plugins.MaxFiles
)

// Group 是一个插件符号组，字段名与 host-api 的 JSON 契约一致。
type Group struct {
	Pack     string   `json:"pack"`
	PackName string   `json:"pack_name"`
	Tab      string   `json:"tab"`
	Title    string   `json:"title"`
	Keywords string   `json:"keywords"`
	Items    []string `json:"items"`
}

// List 返回插件根目录下全部可载入的符号组。无法载入的包被忽略。
func List(root string) []Group {
	if !pathtrust.IsAbs(root) || storage.RejectSymlink(root) != nil {
		return []Group{}
	}
	directory := filepath.Join(root, "symbol_set")
	if storage.RejectSymlink(directory) != nil {
		return []Group{}
	}
	info, err := os.Lstat(directory)
	if err != nil || !info.IsDir() {
		return []Group{}
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		return []Group{}
	}
	type packageGroups struct {
		id     string
		name   string
		groups []Group
	}
	packages := make([]packageGroups, 0, len(entries))
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") || !entry.IsDir() {
			continue
		}
		id := entry.Name()
		groups, name, ok := loadPackage(directory, id)
		if ok {
			packages = append(packages, packageGroups{id: id, name: name, groups: groups})
		}
	}
	sort.Slice(packages, func(i, j int) bool {
		if packages[i].name == packages[j].name {
			return packages[i].id < packages[j].id
		}
		return packages[i].name < packages[j].name
	})
	result := make([]Group, 0)
	for _, pack := range packages {
		result = append(result, pack.groups...)
	}
	return result
}

func loadPackage(parent, id string) ([]Group, string, bool) {
	if !text.SafeID(id) {
		return nil, "", false
	}
	pack, err := plugins.ReadDirectory(filepath.Join(parent, id))
	if err != nil || pack.Kind != plugins.SymbolSet || pack.ID != id {
		return nil, "", false
	}
	name := pack.Summary["name"].(string)
	groups := pack.Summary["groups"].([]plugins.SymbolGroup)
	result := make([]Group, len(groups))
	for i, group := range groups {
		result[i] = Group{Pack: id, PackName: name, Tab: group.Tab, Title: group.Title, Keywords: group.Keywords, Items: group.Items}
	}
	return result, name, true
}
