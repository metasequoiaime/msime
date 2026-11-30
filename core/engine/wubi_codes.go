package engine

import (
	"encoding/json"

	"msime/engine-go"
)

// WubiCodes 查询 Engine 当前代次使用的五笔码表。
func (engine *Engine) WubiCodes(resources, userData, cache, dictionaries, text string) (json.RawMessage, error) {
	return engine.library.WubiCodes(msimeengine.Paths{
		Resources:    resources,
		UserData:     userData,
		Cache:        cache,
		Dictionaries: dictionaries,
	}, text)
}
