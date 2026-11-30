// Package symbols 读取插件目录中的符号集分组。
package symbols

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
	"msime/core/base/boundedio"
	"msime/core/base/pathtrust"
	"msime/core/base/storage"
	"msime/core/base/text"
)

const (
	manifestName      = "plugin.toml"
	manifestLimit     = 256 * 1024
	maxFiles          = 16
	maxGroups         = 32
	maxGroupItems     = 512
	maxItems          = 2048
	maxTitleBytes     = 48
	maxKeywordsBytes  = 256
	maxItemUTF16Units = 64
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
	if !text.SafeID(id) || storage.RejectSymlink(filepath.Join(parent, id)) != nil {
		return nil, "", false
	}
	directory := filepath.Join(parent, id)
	info, err := os.Lstat(directory)
	if err != nil || !info.IsDir() {
		return nil, "", false
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, "", false
	}
	files := make(map[string]os.DirEntry, len(entries))
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		if len(files) >= maxFiles || !validFileName(entry.Name()) {
			return nil, "", false
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || entry.Type()&os.ModeSymlink != 0 {
			return nil, "", false
		}
		files[entry.Name()] = entry
	}
	manifest, ok := files[manifestName]
	if !ok {
		return nil, "", false
	}
	manifestInfo, err := manifest.Info()
	if err != nil || manifestInfo.Size() > manifestLimit {
		return nil, "", false
	}
	file, err := storage.OpenPrivateFileIn(filepath.Join(directory, manifestName))
	if err != nil {
		return nil, "", false
	}
	data, err := boundedio.ReadBoundedFile(file, manifestLimit, func() error { return errors.New("plugin manifest too large") })
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		return nil, "", false
	}
	var table map[string]any
	if _, err := toml.Decode(string(data), &table); err != nil {
		return nil, "", false
	}
	if !validCommonManifest(table, id) {
		return nil, "", false
	}
	groups, ok := parseGroups(table)
	if !ok {
		return nil, "", false
	}
	result := make([]Group, len(groups))
	for i, group := range groups {
		result[i] = Group{Pack: id, PackName: table["name"].(string), Tab: group.tab, Title: group.title, Keywords: group.keywords, Items: group.items}
	}
	return result, table["name"].(string), true
}

type symbolGroup struct {
	tab      string
	title    string
	keywords string
	items    []string
}

func parseGroups(table map[string]any) ([]symbolGroup, bool) {
	if !onlyKeys(table, map[string]bool{"schema_version": true, "kind": true, "id": true, "name": true, "version": true, "license": true, "author": true, "description": true, "permissions": true, "groups": true}) {
		return nil, false
	}
	entries, ok := table["groups"].([]map[string]any)
	if !ok || len(entries) == 0 || len(entries) > maxGroups {
		return nil, false
	}
	groups := make([]symbolGroup, 0, len(entries))
	titles := make(map[string]struct{}, len(entries))
	total := 0
	for _, entry := range entries {
		if !onlyKeys(entry, map[string]bool{"tab": true, "title": true, "keywords": true, "items": true}) {
			return nil, false
		}
		tab, ok := entry["tab"].(string)
		if !ok || (tab != "symbols" && tab != "kaomoji") {
			return nil, false
		}
		title, ok := entry["title"].(string)
		if !ok || strings.TrimSpace(title) == "" || !text.IsBoundedText(title, maxTitleBytes) {
			return nil, false
		}
		titleKey := tab + "\x00" + title
		if _, exists := titles[titleKey]; exists {
			return nil, false
		}
		titles[titleKey] = struct{}{}
		keywords := ""
		if value, exists := entry["keywords"]; exists {
			keywords, ok = value.(string)
			if !ok || strings.TrimSpace(keywords) == "" || !text.IsBoundedText(keywords, maxKeywordsBytes) {
				return nil, false
			}
		}
		values, ok := entry["items"].([]any)
		if !ok || len(values) == 0 || len(values) > maxGroupItems {
			return nil, false
		}
		total += len(values)
		if total > maxItems {
			return nil, false
		}
		items := make([]string, len(values))
		seen := make(map[string]struct{}, len(values))
		for i, raw := range values {
			item, ok := raw.(string)
			if !ok {
				return nil, false
			}
			if strings.TrimSpace(item) == "" || !text.IsBoundedUTF16(item, maxItemUTF16Units) || text.HasDisallowedControlWithAllowed(item, nil) {
				return nil, false
			}
			if _, exists := seen[item]; exists {
				return nil, false
			}
			seen[item] = struct{}{}
			items[i] = item
		}
		groups = append(groups, symbolGroup{tab: tab, title: title, keywords: keywords, items: items})
	}
	return groups, true
}

func validCommonManifest(table map[string]any, id string) bool {
	if schema, ok := table["schema_version"].(int64); !ok || schema != 1 {
		return false
	}
	if kind, ok := table["kind"].(string); !ok || kind != "symbol_set" {
		return false
	}
	if manifestID, ok := table["id"].(string); !ok || manifestID != id || !text.SafeID(manifestID) {
		return false
	}
	for key, limit := range map[string]int{"name": 80, "version": 32, "license": 64} {
		value, ok := table[key].(string)
		if !ok || strings.TrimSpace(value) == "" || !text.IsBoundedText(value, limit) {
			return false
		}
	}
	license := table["license"].(string)
	for _, c := range license {
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || strings.ContainsRune(".-+() ", c)) {
			return false
		}
	}
	for _, key := range []string{"author", "description"} {
		if value, exists := table[key]; exists {
			limit := 120
			if key == "description" {
				limit = 500
			}
			textValue, ok := value.(string)
			if !ok || strings.TrimSpace(textValue) == "" || !text.IsBoundedText(textValue, limit) {
				return false
			}
		}
	}
	if permissions, exists := table["permissions"]; exists {
		values, ok := permissions.([]any)
		if !ok || len(values) != 0 {
			return false
		}
	}
	return true
}

func onlyKeys(table map[string]any, allowed map[string]bool) bool {
	for key := range table {
		if !allowed[key] {
			return false
		}
	}
	return true
}

func validFileName(name string) bool {
	if name == "" || len(name) > 64 || !(text.IsASCIIAlphabetic(name[:1]) || text.IsASCIIDigits(name[:1])) || strings.ContainsAny(name, `/\\`) || !text.IsASCIIIdentifierWithDots(name) {
		return false
	}
	stem := strings.ToLower(strings.SplitN(name, ".", 2)[0])
	return stem != "con" && stem != "prn" && stem != "aux" && stem != "nul" && !(len(stem) == 4 && (strings.HasPrefix(stem, "com") || strings.HasPrefix(stem, "lpt")) && stem[3] >= '0' && stem[3] <= '9')
}
