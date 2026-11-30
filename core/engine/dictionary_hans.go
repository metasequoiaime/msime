package engine

import "encoding/json"

// DictionaryHansEntries 将纯汉字文本转换为可导入的拼音词条。
func (engine *Engine) DictionaryHansEntries(text json.RawMessage, resources string) (json.RawMessage, error) {
	return engine.library.DictionaryHansEntries(text, resources)
}
