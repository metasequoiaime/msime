package plugins

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/BurntSushi/toml"
	"msime/core/base/text"
	"msime/core/vocabulary/bookdata"
)

const (
	ManifestName     = "plugin.toml"
	MaxManifestBytes = 256 * 1024
	MaxFiles         = 16
)

// Package 的文件快照只在整包校验成功后交给安装层。
type Package struct {
	Summary         map[string]any
	Files           map[string][]byte
	Kind            Kind
	ID              string
	WordbookEntries []bookdata.Entry
}

// CanReadKind 表示无需 Engine 就能完整读取的类型；脚本使用注入校验器的 Reader.CanReadKind。
func CanReadKind(kind Kind) bool {
	switch kind {
	case Effect, PhraseTable, Sound, Music, Helpcode, Wordbook, SymbolSet, CommandTable:
		return true
	}
	return false
}

func checkPackage(files map[string][]byte) (*Package, error) {
	return checkPackageWithReserved(files, false)
}

func checkPackageWithReserved(files map[string][]byte, allowReserved bool) (*Package, error) {
	return (Reader{}).checkPackage(files, allowReserved)
}

func (reader Reader) checkPackage(files map[string][]byte, allowReserved bool) (*Package, error) {
	sizes := make(map[string]int64, len(files))
	for name, data := range files {
		sizes[name] = int64(len(data))
	}
	pack, err := checkManifest(files[ManifestName], sizes, func(name string) ([]byte, error) { return files[name][:min(12, len(files[name]))], nil })
	if err != nil {
		return nil, err
	}
	pack.Files = files
	if err := reader.readPackageData(pack); err != nil {
		return nil, err
	}
	if !allowReserved && IsBuiltin(pack.Kind, pack.ID) {
		return nil, &Error{Code: "plugin_reserved"}
	}
	return pack, nil
}

// checkManifest 只验证清单和文件元数据；内容读取与目录身份检查由调用方安排。
func checkManifest(manifest []byte, files map[string]int64, audioHeader func(string) ([]byte, error)) (*Package, error) {
	if _, exists := files[ManifestName]; !exists {
		return nil, invalid("缺少 plugin.toml")
	}
	if len(manifest) > MaxManifestBytes {
		return nil, invalid("plugin.toml 无法读取或太大")
	}
	if !utf8.Valid(manifest) {
		return nil, invalid("plugin.toml 不是 UTF-8 编码")
	}
	var table map[string]any
	if _, err := toml.Decode(string(manifest), &table); err != nil {
		return nil, invalid("plugin.toml 不是有效的 TOML")
	}
	kind := Kind(stringValue(table["kind"]))
	version, ok := table["schema_version"].(int64)
	if !ok || (version != 1 && !(Script.Supported() && version == 2)) {
		return nil, invalid("不支持这个 schema_version")
	}
	if !kind.Supported() {
		return nil, invalid("kind 不是已知的插件类型")
	}
	if kind == Script {
		if version != 2 {
			return nil, invalid("不支持这个 schema_version，script 插件必须写 schema_version = 2")
		}
	}
	if kind != Script && version != 1 {
		return nil, invalid("不支持这个 schema_version")
	}
	summary := map[string]any{"kind": string(kind), "builtin": false}
	for _, field := range []struct {
		key   string
		limit int
	}{{"id", 64}, {"name", 80}, {"version", 32}, {"license", 64}} {
		value, err := requiredString(table, field.key, field.limit)
		if err != nil {
			return nil, err
		}
		if field.key == "id" && !text.SafeID(value) {
			return nil, invalid("插件 id 无效")
		}
		if field.key == "license" {
			for _, c := range value {
				if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune(".-+() ", c)) {
					return nil, invalid("license 必须是 SPDX 许可证表达式")
				}
			}
		}
		summary[field.key] = value
	}
	for _, field := range []struct {
		key   string
		limit int
	}{{"author", 120}, {"description", 500}} {
		summary[field.key] = nil
		if _, exists := table[field.key]; exists {
			value, err := requiredString(table, field.key, field.limit)
			if err != nil {
				return nil, err
			}
			summary[field.key] = value
		}
	}
	if kind == Script {
		if _, err := parseScriptPermissions(table); err != nil {
			return nil, err
		}
	} else {
		if permissions, exists := table["permissions"]; exists {
			array, ok := permissions.([]any)
			if !ok {
				return nil, invalid("permissions 必须是数组")
			}
			if len(array) != 0 {
				return nil, invalid("插件不能申请权限，permissions 必须为空")
			}
		}
	}

	allowed := []string{"schema_version", "kind", "id", "name", "version", "license", "author", "description", "permissions"}
	switch kind {
	case Script:
		allowed = append(allowed, "script")
	case Effect:
		allowed = append(allowed, "effect")
	case PhraseTable:
		allowed = append(allowed, "phrases")
	case Sound:
		allowed = append(allowed, "mode", "sounds", "sequence")
	case Music:
		allowed = append(allowed, "music")
	case Helpcode:
		allowed = append(allowed, "helpcode")
	case Wordbook:
		allowed = append(allowed, "wordbook")
	case SymbolSet:
		allowed = append(allowed, "groups")
	case CommandTable:
		allowed = append(allowed, "commands")
	}
	if err := onlyKeys(table, allowed, "plugin.toml"); err != nil {
		return nil, err
	}
	content, audio, err := parseContent(kind, table)
	if err != nil {
		return nil, err
	}
	for key, value := range content {
		summary[key] = value
	}
	if err := checkFiles(files, audio, kind, packageDataFiles(kind, content), audioHeader); err != nil {
		return nil, err
	}
	if kind == Script {
		var total int64
		if names, ok := content["data"].([]string); ok {
			for _, name := range names {
				total += files[name]
			}
		}
		if total > MaxScriptDataTotal {
			return nil, invalid("script.data 的文件加起来太大")
		}
		if total > 0 {
			summary["data_bytes"] = uint64(total)
		}
	}
	id := summary["id"].(string)
	return &Package{Summary: summary, Kind: kind, ID: id}, nil
}

func stringValue(raw any) string { value, _ := raw.(string); return value }
func requiredString(table map[string]any, key string, limit int) (string, error) {
	value, ok := table[key].(string)
	if !ok {
		return "", invalid(fmt.Sprintf("%s 必须是字符串", key))
	}
	if strings.TrimSpace(value) == "" || !text.IsBoundedText(value, limit) {
		return "", invalid(fmt.Sprintf("%s 的长度或字符不符合要求", key))
	}
	return value, nil
}
func onlyKeys(table map[string]any, allowed []string, label string) error {
	keys := make([]string, 0, len(table))
	for key := range table {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		found := false
		for _, candidate := range allowed {
			found = found || key == candidate
		}
		if !found {
			return invalid(fmt.Sprintf("%s 里有未知的键 %s", label, key))
		}
	}
	return nil
}

func checkFiles(files map[string]int64, audio []string, kind Kind, data []dataFile, audioHeader func(string) ([]byte, error)) error {
	used := make(map[string]bool)
	for _, name := range audio {
		used[name] = true
	}
	if len(used) > 8 {
		return invalid("音频文件太多")
	}
	limit, totalLimit := int64(maxSourceFileBytes), int64(64*1024*1024)
	if kind == Sound {
		limit, totalLimit = 512*1024, 4*1024*1024
	}
	names := make([]string, 0, len(used))
	for name := range used {
		names = append(names, name)
	}
	sort.Strings(names)
	total := int64(0)
	for _, name := range names {
		size, exists := files[name]
		if !exists {
			return invalid(fmt.Sprintf("缺少音频文件 %s", name))
		}
		if size == 0 || size > limit {
			return invalid(fmt.Sprintf("%s 为空或太大", name))
		}
		total += size
		ext := strings.ToLower(filepath.Ext(name))
		header, err := audioHeader(name)
		if err != nil || len(header) < 12 || !(ext == ".wav" && string(header[:4]) == "RIFF" && string(header[8:12]) == "WAVE" || ext == ".ogg" && string(header[:4]) == "OggS") {
			return invalid(fmt.Sprintf("%s 不是 WAV 或 Ogg 音频", name))
		}
	}
	if total > totalLimit {
		return invalid("音频文件加起来太大")
	}
	for _, file := range data {
		if used[file.name] || file.name == ManifestName {
			return invalid(fmt.Sprintf("%s 不能同时用作别的文件", file.name))
		}
		if strings.ToLower(filepath.Ext(file.name)) != "."+file.extension {
			return invalid(fmt.Sprintf("%s 的扩展名必须是 .%s", file.name, file.extension))
		}
		contents, exists := files[file.name]
		if !exists {
			return invalid(fmt.Sprintf("缺少数据文件 %s", file.name))
		}
		if contents == 0 || contents > int64(file.maximum) {
			return invalid(fmt.Sprintf("%s 为空或太大", file.name))
		}
		used[file.name] = true
	}
	names = names[:0]
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if name == "plugin.toml" || used[name] {
			continue
		}
		ext := strings.ToLower(filepath.Ext(name))
		if ext != ".txt" && ext != ".md" {
			return invalid(fmt.Sprintf("%s 没有在 plugin.toml 里用到", name))
		}
		if files[name] > 64*1024 {
			return invalid(fmt.Sprintf("%s 太大", name))
		}
	}
	return nil
}
