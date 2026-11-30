package plugins

import (
	"errors"
	"io/fs"
	"os"
	"sort"
	"strings"

	"msime/core/base/pathtrust"
	"msime/core/base/storage"
	"msime/core/base/text"
)

type CatalogIssue struct {
	Kind   Kind   `json:"kind"`
	Folder string `json:"folder"`
	Reason string `json:"reason"`
}

type Catalog struct {
	Packages []map[string]any `json:"packages"`
	Issues   []CatalogIssue   `json:"issues"`
}

// Scan 读取用户和内置插件目录；没有脚本校验器的调用方明确保留原生边界。
func Scan(root, sounds, official string, scripts bool) (*Catalog, error) {
	return (Reader{}).Scan(root, sounds, official, scripts)
}

func (reader Reader) Scan(root, sounds, official string, scripts bool) (*Catalog, error) {
	catalog := &Catalog{Packages: make([]map[string]any, 0), Issues: make([]CatalogIssue, 0)}
	add := func(parent *storage.Directory, raw string, kind Kind, builtin, officialOnly bool) error {
		folder := text.LossyUTF8(raw)
		info, err := parent.StatEntry(raw)
		var pack *Package
		switch {
		case err == nil && officialOnly && !IsOfficial(kind, folder):
			err = invalid("不是随输入法分发的插件")
		case err == nil && info.Type&fs.ModeSymlink == 0 && info.Type.IsDir():
			pack, err = reader.loadCatalogPackage(parent, kind, folder, builtin)
		default:
			err = invalid("不是插件文件夹")
		}
		if errors.Is(err, ErrNeedsNative) {
			return err
		}
		if err != nil {
			var failure *Error
			if errors.As(err, &failure) {
				if failure.Code == "engine_error" {
					return err
				}
				catalog.Issues = append(catalog.Issues, CatalogIssue{Kind: kind, Folder: folder, Reason: failure.Detail})
			} else {
				return err
			}
		} else {
			catalog.Packages = append(catalog.Packages, pack.Summary)
		}
		return nil
	}
	list := func(parent *storage.Directory, kind Kind, builtin, officialOnly, soundsLayout bool) error {
		names, _ := parent.ReadNames()
		for _, raw := range names {
			if strings.HasPrefix(raw, ".") {
				continue
			}
			entryKind := kind
			if soundsLayout {
				entryKind = Sound
				if IsBuiltin(Music, text.LossyUTF8(raw)) {
					entryKind = Music
				}
			}
			if err := add(parent, raw, entryKind, builtin, officialOnly); err != nil {
				return err
			}
		}
		return nil
	}
	if sounds != "" && storage.RejectSymlink(sounds) == nil {
		if parent, err := storage.OpenPrivateDirectory(sounds); err == nil {
			err = list(parent, Sound, true, false, true)
			parent.Close()
			if err != nil {
				return nil, err
			}
		}
	}
	kinds := Kind("").SerdeVariants()
	if official != "" && storage.RejectSymlink(official) == nil {
		for _, name := range kinds {
			if name == string(Script) && !scripts {
				continue
			}
			path := pathtrust.Join(official, name)
			if storage.RejectSymlink(path) != nil {
				continue
			}
			if directory, err := storage.OpenPrivateDirectory(path); err == nil {
				err = list(directory, Kind(name), true, true, false)
				directory.Close()
				if err != nil {
					return nil, err
				}
			}
		}
	}
	// Rust 在根目录被拒绝时直接返回内置扫描结果，不进入后面的排序。
	if storage.RejectSymlink(root) != nil {
		return catalog, nil
	}
	// 类型名称固定，父目录只需搜索权限，不要求能枚举插件根目录。
	for _, name := range kinds {
		if name == string(Script) && !scripts {
			continue
		}
		path := pathtrust.Join(root, name)
		info, err := os.Lstat(path)
		if err != nil {
			continue
		}
		if info.Mode()&fs.ModeSymlink != 0 || !info.IsDir() {
			catalog.Issues = append(catalog.Issues, CatalogIssue{Kind: Kind(name), Reason: "插件类别目录不是文件夹"})
			continue
		}
		if directory, err := storage.OpenPrivateDirectory(path); err == nil {
			err = list(directory, Kind(name), false, false, false)
			directory.Close()
			if err != nil {
				return nil, err
			}
		}
	}
	rank := make(map[string]int, len(kinds))
	for i, kind := range kinds {
		rank[kind] = i
	}
	sort.SliceStable(catalog.Packages, func(i, j int) bool {
		a, b := catalog.Packages[i], catalog.Packages[j]
		if a["kind"] != b["kind"] {
			return rank[a["kind"].(string)] < rank[b["kind"].(string)]
		}
		if a["builtin"] != b["builtin"] {
			return a["builtin"].(bool)
		}
		if a["name"] != b["name"] {
			return a["name"].(string) < b["name"].(string)
		}
		return a["id"].(string) < b["id"].(string)
	})
	sort.SliceStable(catalog.Issues, func(i, j int) bool {
		a, b := catalog.Issues[i], catalog.Issues[j]
		if a.Kind != b.Kind {
			return rank[string(a.Kind)] < rank[string(b.Kind)]
		}
		return a.Folder < b.Folder
	})
	return catalog, nil
}

func loadCatalogPackage(parent *storage.Directory, kind Kind, id string, builtin bool) (*Package, error) {
	return (Reader{}).loadCatalogPackage(parent, kind, id, builtin)
}

func (reader Reader) loadCatalogPackage(parent *storage.Directory, kind Kind, id string, builtin bool) (*Package, error) {
	if !text.SafeID(id) {
		return nil, invalid("插件 id 无效")
	}
	if !builtin && IsBuiltin(kind, id) {
		return nil, invalid("这个 id 属于内置插件")
	}
	directory, err := parent.OpenDirectory(id)
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return nil, invalid("插件文件夹无法读取")
		}
		return nil, invalid("插件文件夹不存在")
	}
	defer directory.Close()
	pack, err := readInstalledManifest(directory)
	if err != nil {
		return nil, err
	}
	// 目录摘要先解析词表，编辑器的 Unread 路径则先检查目录身份。
	if err := reader.readInstalledData(directory, pack); err != nil {
		return nil, err
	}
	if pack.ID != id {
		return nil, invalid("plugin.toml 里的 id 与文件夹名不一致")
	}
	if pack.Kind != kind {
		return nil, invalid("plugin.toml 里的 kind 与所在目录不一致")
	}
	pack.Summary["builtin"] = builtin
	return pack, nil
}
