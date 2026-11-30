package vocabulary

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"msime/core/base/pathtrust"
	"msime/core/base/storage"
	"msime/core/plugins"
)

const (
	pluginWordbookPrefix      = plugins.WordbookPrefix
	pluginWordbookMaxPluginID = plugins.MaxWordbookIDChars
)

// LoadPluginWordbook 按插件目录契约读取一本单词本。插件不存在或任何校验失败时返回 false。
func LoadPluginWordbook(root, book string) (Wordbook, bool) {
	id, ok := strings.CutPrefix(book, pluginWordbookPrefix)
	if !ok || !IDIsWellFormed(id) || utf8.RuneCountInString(id) > pluginWordbookMaxPluginID || !pathtrust.IsAbs(root) || len(root) > 16*1024 {
		return Wordbook{}, false
	}
	if storage.RejectSymlink(root) != nil {
		return Wordbook{}, false
	}
	packageDirectory := filepath.Join(root, "wordbook", id)
	if storage.RejectSymlink(filepath.Dir(packageDirectory)) != nil || storage.RejectSymlink(packageDirectory) != nil {
		return Wordbook{}, false
	}
	info, err := os.Lstat(packageDirectory)
	if err != nil || !info.IsDir() {
		return Wordbook{}, false
	}
	return loadPluginWordbookDirectory(packageDirectory, id)
}

// ListPluginWordbooks 列出能载入的插件词书，顺序与 Rust 的名字、id 排序一致。
func ListPluginWordbooks(root string) []Summary {
	if !pathtrust.IsAbs(root) || storage.RejectSymlink(root) != nil {
		return nil
	}
	directory := filepath.Join(root, "wordbook")
	if storage.RejectSymlink(directory) != nil {
		return nil
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil
	}
	books := make([]Summary, 0, len(entries))
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") || !entry.IsDir() {
			continue
		}
		book, ok := LoadPluginWordbook(root, bookID(entry.Name()))
		if !ok {
			continue
		}
		books = append(books, Summary{ID: book.ID, Name: book.Name, Total: uint(len(book.Entries)), Pack: true})
	}
	sort.Slice(books, func(i, j int) bool {
		if books[i].Name == books[j].Name {
			return books[i].ID < books[j].ID
		}
		return books[i].Name < books[j].Name
	})
	return books
}

func loadPluginWordbookDirectory(directory, folder string) (Wordbook, bool) {
	pack, err := plugins.ReadDirectory(directory)
	if err != nil || pack.Kind != plugins.Wordbook || pack.ID != folder {
		return Wordbook{}, false
	}
	return Wordbook{ID: bookID(folder), Name: pack.Summary["name"].(string), Entries: pack.WordbookEntries}, true
}

func bookID(id string) string { return pluginWordbookPrefix + id }
