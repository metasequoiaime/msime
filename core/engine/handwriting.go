package engine

import "msime/core/handwriting"

// HandwritingPoint 是 420×420 画布上的一个笔画点。
type HandwritingPoint struct {
	X float32 `json:"x"`
	Y float32 `json:"y"`
}

// HandwritingLocal 对一个分格后的笔画单元执行 Engine 识别。
func (engine *Engine) HandwritingLocal(model string, strokes [][]HandwritingPoint) ([]string, error) {
	_ = engine
	converted := make([][]handwriting.Point, len(strokes))
	for i, stroke := range strokes {
		converted[i] = make([]handwriting.Point, len(stroke))
		for j, point := range stroke {
			converted[i][j] = handwriting.Point{X: point.X, Y: point.Y}
		}
	}
	return handwriting.Recognize(model, converted, 420, 420)
}
