package engine

import (
	"encoding/json"
)

// HandwritingPoint 是 420×420 画布上的一个笔画点。
type HandwritingPoint struct {
	X float32 `json:"x"`
	Y float32 `json:"y"`
}

// HandwritingLocal 对一个分格后的笔画单元执行 Engine 识别。
func (engine *Engine) HandwritingLocal(model string, strokes [][]HandwritingPoint) ([]string, error) {
	request, err := json.Marshal(struct {
		Strokes [][]HandwritingPoint `json:"strokes"`
	}{strokes})
	if err != nil {
		return nil, err
	}
	value, err := engine.library.HandwritingLocal(request, model)
	if err != nil {
		return nil, err
	}
	var response struct {
		Candidates []string `json:"candidates"`
	}
	if err := json.Unmarshal(value, &response); err != nil {
		return nil, err
	}
	return response.Candidates, nil
}
