package svc

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"msime/core/base/storage"
	"msime/core/base/text"
	"msime/core/plugins"
	"msime/core/prefs"
	"uuid"
)

const (
	pluginsHelpcodeMaxBytes = plugins.MaxHelpcodeBytes
	pluginsHelpcodeMaxName  = 80
	pluginsHelpcodeMaxDesc  = 500
)

type helpcodeImportEntry = plugins.HelpcodeEntry

// pluginsImportHelpcodeTableGo 将移动端选中的文本码表直接装成一个数据包。
// 生成的目录只含 Go 已验证过的 manifest 和 table.txt，安装仍使用插件根目录的同一把锁。
func pluginsImportHelpcodeTableGo(stateRoot, fileName, table string) []byte {
	if strings.TrimSpace(fileName) == "" {
		fileName = "table.txt"
	}
	entries, err := parseHelpcodeTable(fileName, []byte(table))
	if err != nil {
		return Err("plugin_invalid", map[string]string{"detail": err.Error()})
	}
	stem := fileName
	if dot := strings.LastIndexByte(fileName, '.'); dot > 0 {
		stem = fileName[:dot]
	}
	name, _ := prefs.HelpcodeDisplayNames(table)
	name = boundedHelpcodeText(name, pluginsHelpcodeMaxName)
	if name == "" {
		name = boundedHelpcodeText(stem, pluginsHelpcodeMaxName)
	}
	if name == "" {
		name = "自定义辅助码"
	}
	id := importedHelpcodeID(stem)
	description := boundedHelpcodeText("从 "+fileName+" 导入", pluginsHelpcodeMaxDesc)
	manifest := strings.Join([]string{
		"schema_version = 1",
		"kind = \"helpcode\"",
		"id = " + strconv.Quote(id),
		"name = " + strconv.Quote(name),
		"version = \"1\"",
		"license = \"NOASSERTION\"",
		"description = " + strconv.Quote(description),
		"[helpcode]",
		"table = \"table.txt\"",
		"",
	}, "\n")

	root := filepath.Join(stateRoot, "plugins")
	if created, createErr := storage.CreateDirectoryAndCheck(root); createErr != nil || !created {
		return Err("plugin_storage", nil)
	}
	write, err := plugins.LockRootWrite(root)
	if err != nil {
		return Err("plugin_storage", nil)
	}
	defer write.Close()
	directory := write.Directory

	stagingName := ".staging-" + uuid.New().String()
	staging, err := storage.NewStagingDirectory(filepath.Join(root, stagingName))
	if err != nil {
		return Err("plugin_storage", nil)
	}
	defer staging.Close()
	if err := staging.Create(); err != nil {
		return Err("plugin_storage", nil)
	}
	stagingDirectory, err := staging.OpenDirectory()
	if err != nil {
		return Err("plugin_storage", nil)
	}
	if err := stagingDirectory.WriteFile("plugin.toml", []byte(manifest)); err == nil {
		err = stagingDirectory.WriteFile("table.txt", []byte(table))
	}
	stagingDirectory.Close()
	if err != nil {
		return Err("plugin_storage", nil)
	}
	if created, err := storage.CreateDirectoryAndCheck(filepath.Join(root, "helpcode")); err != nil || !created {
		return Err("plugin_storage", nil)
	}
	kindDirectory, err := directory.OpenDirectory("helpcode")
	if err != nil {
		return Err("plugin_storage", nil)
	}
	defer kindDirectory.Close()
	backup := ""
	if info, statErr := os.Lstat(filepath.Join(root, "helpcode", id)); statErr == nil {
		if info.IsDir() {
			backup = ".replaced-" + id + "-" + uuid.New().String()
			if err := storage.Rename(kindDirectory, id, kindDirectory, backup); err != nil {
				return Err("plugin_storage", nil)
			}
		} else if err := kindDirectory.RemoveFile(id); err != nil {
			return Err("plugin_storage", nil)
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return Err("plugin_storage", nil)
	}
	if err := storage.Rename(directory, stagingName, kindDirectory, id); err != nil {
		if backup != "" {
			_ = storage.Rename(kindDirectory, backup, kindDirectory, id)
		}
		return Err("plugin_storage", nil)
	}
	if backup != "" {
		if err := kindDirectory.RemoveTree(backup); err != nil {
			return Err("plugin_storage", nil)
		}
	}
	return OK(map[string]any{
		"id":          id,
		"name":        name,
		"version":     "1",
		"license":     "NOASSERTION",
		"author":      nil,
		"description": description,
		"builtin":     false,
		"kind":        "helpcode",
		"table":       "table.txt",
		"entries":     len(entries),
		"preview":     entriesPreview(entries),
	})
}

func parseHelpcodeTable(name string, data []byte) ([]helpcodeImportEntry, error) {
	return plugins.ParseHelpcodeTable(name, data)
}

func entriesPreview(entries []helpcodeImportEntry) []helpcodeImportEntry {
	if len(entries) > 8 {
		return entries[:8]
	}
	return entries
}

func importedHelpcodeID(stem string) string {
	lower := strings.ToLower(stem)
	readable := "custom-" + lower
	if text.SafeID(readable) {
		return readable
	}
	digest := sha256.Sum256([]byte(lower))
	return "custom-" + hex.EncodeToString(digest[:])[:12]
}

func boundedHelpcodeText(value string, maximum int) string {
	clean := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, value)
	clean = strings.TrimSpace(clean)
	if len(clean) > maximum {
		clean = clean[:maximum]
		for !utf8.ValidString(clean) {
			clean = clean[:len(clean)-1]
		}
		clean = strings.TrimSpace(clean)
	}
	return clean
}
