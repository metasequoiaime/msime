package plugins

import (
	"fmt"
	"strings"
)

// RenderAuthored 只生成文件，内容规则随后交给与导入相同的校验器。
func RenderAuthored(pack *AuthoredPack, id string) (map[string][]byte, error) {
	var manifest strings.Builder
	manifest.WriteString("schema_version = 1\n")
	field := func(key, value string) {
		manifest.WriteString(key + " = " + quoteAuthoredTOML(value) + "\n")
	}
	optional := func(key string, value *string) {
		if value != nil && strings.TrimSpace(*value) != "" {
			field(key, *value)
		}
	}
	field("kind", string(pack.Kind))
	field("id", id)
	field("name", pack.Name)
	field("version", pack.Version)
	field("license", pack.License)
	optional("author", pack.Author)
	optional("description", pack.Description)
	if pack.Phrases != nil {
		if len(*pack.Phrases) == 0 {
			manifest.WriteString("phrases = []\n")
		}
		for _, row := range *pack.Phrases {
			manifest.WriteString("\n[[phrases]]\n")
			field("key", row.Key)
			field("text", row.Text)
		}
	}
	if pack.Commands != nil {
		if len(*pack.Commands) == 0 {
			manifest.WriteString("commands = []\n")
		}
		for _, row := range *pack.Commands {
			manifest.WriteString("\n[[commands]]\n")
			field("trigger", row.Trigger)
			field("title", row.Title)
			field("template", row.Template)
		}
	}
	if pack.Groups != nil {
		if len(*pack.Groups) == 0 {
			manifest.WriteString("groups = []\n")
		}
		for _, group := range *pack.Groups {
			manifest.WriteString("\n[[groups]]\n")
			field("tab", group.Tab)
			field("title", group.Title)
			optional("keywords", group.Keywords)
			manifest.WriteString("items = [")
			for i, item := range group.Items {
				if i > 0 {
					manifest.WriteString(", ")
				}
				manifest.WriteString(quoteAuthoredTOML(item))
			}
			manifest.WriteString("]\n")
		}
	}
	if pack.Words != nil {
		manifest.WriteString("\n[wordbook]\nfile = \"words.tsv\"\n")
	}
	if manifest.Len() > MaxManifestBytes {
		return nil, invalid("内容太多，生成的 plugin.toml 超过 256 KiB，请减少条目或缩短文字")
	}
	files := map[string][]byte{ManifestName: []byte(manifest.String())}
	if pack.Words != nil {
		data, err := renderAuthoredWords(*pack.Words)
		if err != nil {
			return nil, err
		}
		files["words.tsv"] = data
	}
	return files, nil
}

// CheckAuthoredFiles 与导入共用清单和数据校验，说明文件也参与最终数量与大小检查。
func CheckAuthoredFiles(files map[string][]byte) (*Package, error) {
	if len(files) > MaxFiles {
		return nil, invalid("文件太多")
	}
	return checkPackage(files)
}

func renderAuthoredWords(words []AuthoredWord) ([]byte, error) {
	if len(words) == 0 {
		return []byte("# empty\n"), nil
	}
	var output strings.Builder
	for i, word := range words {
		phonetic := ""
		if word.Phonetic != nil {
			phonetic = *word.Phonetic
		}
		for _, column := range []string{word.Word, phonetic, word.Gloss} {
			if strings.ContainsAny(column, "\t\n\r") {
				return nil, invalid(fmt.Sprintf("第 %d 个单词含有制表符或换行", i+1))
			}
		}
		if strings.HasPrefix(word.Word, "#") {
			return nil, invalid(fmt.Sprintf("第 %d 个单词「%s」不能以 # 开头", i+1, word.Word))
		}
		output.WriteString(word.Word)
		output.WriteByte('\t')
		if phonetic != "" {
			output.WriteString(phonetic)
			output.WriteByte('\t')
		}
		output.WriteString(word.Gloss)
		output.WriteByte('\n')
	}
	return []byte(output.String()), nil
}
