package engine

import "encoding/json"

// GlossBreakdown 执行 Engine 的离线中文候选逐词英文释义。
func (engine *Engine) GlossBreakdown(request json.RawMessage, resources string) (json.RawMessage, error) {
	return engine.library.GlossBreakdown(request, resources)
}
