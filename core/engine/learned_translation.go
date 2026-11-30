package engine

import "encoding/json"

// LearnedTranslation 查询或写入 Engine 的私有已学习释义。
func (engine *Engine) LearnedTranslation(request json.RawMessage) (json.RawMessage, error) {
	return engine.library.LearnedTranslation(request)
}
