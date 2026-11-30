package engine

import "encoding/json"

// EmojiCatalog 读取 Engine 资源目录中的本地表情、颜文字和符号目录。
func (engine *Engine) EmojiCatalog(query json.RawMessage, resources string) (json.RawMessage, error) {
	return engine.library.EmojiCatalog(query, []byte(resources))
}
