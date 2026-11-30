package engine

import "encoding/json"

// EnglishCompletions 执行 Engine 的英文补全与纠错查询。
func (engine *Engine) EnglishCompletions(request json.RawMessage, resources string) (json.RawMessage, error) {
	return engine.library.EnglishCompletions(request, resources)
}
