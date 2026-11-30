package plugins

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"sort"
	"strings"

	"msime/core/base/pathtrust"
	"msime/core/base/storage"
	"msime/core/base/text"
	"msime/core/community/publication"
)

const MaxCommunityArchiveBytes = 8 * 1024 * 1024

type PackPreview struct {
	SuggestedName        string `json:"suggestedName"`
	SuggestedDescription string `json:"suggestedDescription"`
	Version              string `json:"version"`
	License              string `json:"license"`
	FileCount            int    `json:"fileCount"`
	Size                 int    `json:"size"`
}

type PackedPlugin struct {
	Preview  PackPreview
	Kind     Kind
	PluginID string
	Archive  []byte
	SHA256   string
}

// PackCommunity 只读取本地包，在发布之前验证全部内容和最终 ZIP。
func PackCommunity(root string, kind Kind, id string) (PackedPlugin, error) {
	return (Reader{}).PackCommunity(root, kind, id)
}

func (reader Reader) PackCommunity(root string, kind Kind, id string) (PackedPlugin, error) {
	if !kind.Supported() {
		return PackedPlugin{}, &Error{Code: "plugin_community_kind"}
	}
	if !reader.CanReadKind(kind) {
		return PackedPlugin{}, ErrNeedsNative
	}
	if IsBuiltin(kind, id) {
		return PackedPlugin{}, &Error{Code: "plugin_reserved"}
	}
	if !text.SafeID(id) {
		return PackedPlugin{}, invalid("插件 id 无效")
	}
	parent := pathtrust.Join(root, string(kind))
	if err := storage.RejectSymlink(parent); err != nil {
		return PackedPlugin{}, invalid("插件所在目录是符号链接")
	}
	path := pathtrust.Join(parent, id)
	info, err := os.Lstat(path)
	if err != nil {
		return PackedPlugin{}, invalid("插件文件夹不存在")
	}
	if !info.IsDir() {
		return PackedPlugin{}, invalid("不是插件文件夹")
	}
	pack, err := reader.ReadDirectory(path)
	if err != nil {
		var failure *Error
		if errors.As(err, &failure) || errors.Is(err, ErrNeedsNative) {
			return PackedPlugin{}, err
		}
		return PackedPlugin{}, ErrNeedsNative
	}
	if pack.ID != id {
		return PackedPlugin{}, invalid("plugin.toml 里的 id 与文件夹名不一致")
	}
	if pack.Kind != kind {
		return PackedPlugin{}, invalid("plugin.toml 里的 kind 与所在目录不一致")
	}
	names := make([]string, 0, len(pack.Files))
	seen := map[string]bool{}
	for name := range pack.Files {
		key := strings.ToLower(name)
		if seen[key] {
			return PackedPlugin{}, invalid("有文件名只差大小写")
		}
		seen[key] = true
		names = append(names, name)
	}
	sort.Strings(names)
	archive, err := writeCommunityArchive(names, pack.Files)
	if err != nil {
		return PackedPlugin{}, err
	}
	checked, err := reader.ReadArchiveBytes(archive)
	if err != nil {
		return PackedPlugin{}, err
	}
	version := pack.Summary["version"].(string)
	if checked.Kind != kind || checked.ID != id || checked.Summary["version"] != version {
		return PackedPlugin{}, &Error{Code: "plugin_community_mismatch"}
	}
	var descriptionValue *string
	if value, ok := pack.Summary["description"].(string); ok {
		descriptionValue = &value
	}
	name, description := publication.SuggestedFields(pack.Summary["name"].(string), descriptionValue, id)
	digest := sha256.Sum256(archive)
	return PackedPlugin{Kind: kind, PluginID: id, Archive: archive, SHA256: hex.EncodeToString(digest[:]), Preview: PackPreview{
		SuggestedName: name, SuggestedDescription: description, Version: version, License: pack.Summary["license"].(string), FileCount: len(names), Size: len(archive),
	}}, nil
}

type archiveBuffer struct{ data bytes.Buffer }

func (b *archiveBuffer) Write(data []byte) (int, error) {
	if len(data) > MaxCommunityArchiveBytes-b.data.Len() {
		return 0, &Error{Code: "plugin_community_too_large"}
	}
	return b.data.Write(data)
}

func writeCommunityArchive(names []string, files map[string][]byte) ([]byte, error) {
	var output archiveBuffer
	writer := zip.NewWriter(&output)
	for _, name := range names {
		header := &zip.FileHeader{Name: name, Method: zip.Deflate, ModifiedDate: 0x21}
		header.SetMode(0644)
		member, err := writer.CreateHeader(header)
		if err != nil {
			return nil, err
		}
		if _, err := member.Write(files[name]); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return output.data.Bytes(), nil
}
