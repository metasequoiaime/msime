package engine

import "encoding/json"

// Pronunciation 执行 Engine 的离线读音查询。
func (engine *Engine) Pronunciation(request json.RawMessage, resources string) (json.RawMessage, error) {
	return engine.library.Pronunciation(request, resources)
}
