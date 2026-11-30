package plugins

// LoadAuthored 将四类已安装数据包转换为编辑器模型，不暴露不完整的文件快照。
func LoadAuthored(root, kind, id string) (map[string]any, error) {
	k := Kind(kind)
	switch k {
	case PhraseTable, CommandTable, SymbolSet, Wordbook:
	default:
		return nil, invalid("这种插件不能在设置页编辑")
	}
	if IsBuiltin(k, id) {
		return nil, invalid("随输入法分发的插件不能编辑")
	}
	pack, err := readInstalledForEditor(root, k, id)
	if err != nil {
		return nil, err
	}
	result := map[string]any{"kind": kind, "id": id}
	for _, key := range []string{"name", "version", "license", "author", "description"} {
		result[key] = pack.Summary[key]
	}
	switch k {
	case PhraseTable:
		result["phrases"] = pack.Summary["phrases"]
	case CommandTable:
		result["commands"] = pack.Summary["commands"]
	case SymbolSet:
		groups := make([]map[string]any, 0)
		for _, group := range pack.Summary["groups"].([]SymbolGroup) {
			var keywords any
			if group.Keywords != "" {
				keywords = group.Keywords
			}
			groups = append(groups, map[string]any{"tab": group.Tab, "title": group.Title, "keywords": keywords, "items": group.Items})
		}
		result["groups"] = groups
	case Wordbook:
		words := make([]map[string]any, 0, len(pack.WordbookEntries))
		for _, entry := range pack.WordbookEntries {
			var phonetic any
			if entry.Phonetic != "" {
				phonetic = entry.Phonetic
			}
			words = append(words, map[string]any{"word": entry.Word, "phonetic": phonetic, "gloss": entry.Meaning})
		}
		result["words"] = words
	}
	return result, nil
}
