package plugins

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"unicode/utf8"

	"msime/core/base/boundedio"
	"msime/core/base/pathtrust"
	"msime/core/base/storage"
	"msime/core/base/text"
)

// listInstalledFiles 先检查整个目录，不打开内容；说明文件只需检查类型、名称和大小。
func listInstalledFiles(directory *storage.Directory) (map[string]int64, error) {
	names, err := directory.ReadNames()
	if err != nil {
		return nil, invalid("插件文件夹无法读取")
	}
	files := make(map[string]int64)
	for _, name := range names {
		if !utf8.ValidString(name) {
			return nil, invalid("有文件名不是 UTF-8 编码")
		}
		if strings.HasPrefix(name, ".") {
			continue
		}
		if len(files) == MaxFiles {
			return nil, invalid("文件太多")
		}
		info, err := directory.StatEntry(name)
		if err != nil {
			return nil, invalid("插件文件夹无法读取")
		}
		switch {
		case info.Type&fs.ModeSymlink != 0:
			return nil, invalid(fmt.Sprintf("%s 是符号链接", name))
		case info.Type.IsDir():
			return nil, invalid(fmt.Sprintf("%s 是子文件夹", name))
		case !info.Type.IsRegular():
			return nil, invalid(fmt.Sprintf("%s 不是普通文件", name))
		}
		if !validFileName(name) {
			return nil, invalid(fmt.Sprintf("%s 不是有效的文件名", name))
		}
		files[name] = info.Size
	}
	return files, nil
}

func readInstalledFile(directory *storage.Directory, name string, maximum uint64) ([]byte, error) {
	file, err := directory.OpenFile(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return boundedio.ReadBounded(file, maximum)
}

func readInstalledForEditor(root string, kind Kind, id string) (*Package, error) {
	if !text.SafeID(id) {
		return nil, invalid("插件 id 无效")
	}
	parentPath := pathtrust.Join(root, string(kind))
	if err := storage.RejectSymlink(parentPath); err != nil {
		return nil, invalid("插件所在目录是符号链接")
	}
	parent, err := storage.OpenPrivateDirectory(parentPath)
	if err != nil {
		return nil, invalid("插件文件夹不存在")
	}
	defer parent.Close()
	return readInstalledUnread(parent, kind, id)
}

func readInstalledUnread(parent *storage.Directory, kind Kind, id string) (*Package, error) {
	info, err := parent.StatEntry(id)
	if err != nil {
		return nil, invalid("插件文件夹不存在")
	}
	if !info.Type.IsDir() {
		return nil, invalid("不是插件文件夹")
	}
	directory, err := parent.OpenDirectory(id)
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return nil, invalid("插件文件夹无法读取")
		}
		return nil, invalid("插件指向了所在目录之外")
	}
	defer directory.Close()
	pack, err := readInstalledManifest(directory)
	if err != nil {
		return nil, err
	}
	// 词表尚未解析时先核对目录身份，与 Rust 的 DataFiles::Unread 顺序一致。
	if pack.ID != id {
		return nil, invalid("plugin.toml 里的 id 与文件夹名不一致")
	}
	if pack.Kind != kind {
		return nil, invalid("plugin.toml 里的 kind 与所在目录不一致")
	}
	if kind == Wordbook {
		if err := readInstalledData(directory, pack); err != nil {
			return nil, err
		}
	}
	return pack, nil
}

func readInstalledManifest(directory *storage.Directory) (*Package, error) {
	files, err := listInstalledFiles(directory)
	if err != nil {
		return nil, err
	}
	if _, exists := files[ManifestName]; !exists {
		return nil, invalid("缺少 plugin.toml")
	}
	manifest, err := readInstalledFile(directory, ManifestName, MaxManifestBytes)
	if err != nil {
		return nil, invalid("plugin.toml 无法读取或太大")
	}
	pack, err := checkManifest(manifest, files, func(name string) ([]byte, error) {
		file, err := directory.OpenFile(name)
		if err != nil {
			return nil, err
		}
		defer file.Close()
		header := make([]byte, 12)
		_, err = io.ReadFull(file, header)
		return header, err
	})
	if err != nil {
		return nil, err
	}
	if pack.Kind == Script {
		pack.Files = map[string][]byte{ManifestName: manifest}
	}
	return pack, nil
}

func readInstalledData(directory *storage.Directory, pack *Package) error {
	return (Reader{}).readInstalledData(directory, pack)
}

func (reader Reader) readInstalledData(directory *storage.Directory, pack *Package) error {
	for i, dataFile := range packageDataFiles(pack.Kind, pack.Summary) {
		data, err := readInstalledFile(directory, dataFile.name, uint64(dataFile.maximum))
		if err != nil {
			return invalid(dataFile.name + " 无法读取或太大")
		}
		if pack.Kind == Script && i != 0 && len(data) == 0 {
			return invalid(dataFile.name + " 为空或太大")
		}
		if pack.Files == nil {
			pack.Files = make(map[string][]byte)
		}
		pack.Files[dataFile.name] = data
	}
	return reader.readPackageData(pack)
}
