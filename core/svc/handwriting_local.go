package svc

import (
	"encoding/json"
	"math"
	"path/filepath"
	"strings"

	"msime/core/wire"
)

const handwritingLocalRequestLimit = 262_144

func init() { addArea("handwriting_local", handwritingLocalRegister) }

type handwritingLocalQuery struct {
	Language string              `json:"language"`
	Strokes  []handwritingStroke `json:"strokes"`
}

type handwritingStroke struct {
	Points []handwritingPoint `json:"points"`
}

type handwritingPoint struct {
	X float32 `json:"x"`
	Y float32 `json:"y"`
}

func handwritingLocalRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "handwriting_local_request",
		Shape: wire.ShapeMulti,
		Args:  []wire.Arg{{Name: "query", Enc: wire.EncJSON}, {Name: "model_path", Enc: wire.EncText}},
	}, func(r *Request) []byte { return handwritingLocalRequest(r, d) })
}

func handwritingLocalRequest(r *Request, d *Deps) []byte {
	args, err := DecodeRow(wire.ShapeMulti, []RowArg{{Name: "query", Kind: KindJSON}, {Name: "model_path", Kind: KindText}}, r.Params)
	if err != nil {
		return InvalidParams(r.Method, err.Error())
	}
	queryBytes := args[0].([]byte)
	model := args[1].(string)
	if len(queryBytes) > handwritingLocalRequestLimit || len(model) == 0 || len(model) > 4096 || strings.ContainsRune(model, '\x00') || !filepath.IsAbs(model) {
		return Err("invalid_handwriting_model", nil)
	}
	var query handwritingLocalQuery
	if err := json.Unmarshal(queryBytes, &query); err != nil {
		return Err("invalid_handwriting_request", nil)
	}
	if len(query.Strokes) == 0 || len(query.Strokes) > 64 {
		return Err("invalid_stroke", nil)
	}
	strokes := make([][]HandwritingPoint, len(query.Strokes))
	for i, stroke := range query.Strokes {
		if len(stroke.Points) == 0 || len(stroke.Points) > 512 {
			return Err("invalid_stroke", nil)
		}
		strokes[i] = make([]HandwritingPoint, len(stroke.Points))
		for j, point := range stroke.Points {
			if !validHandwritingPoint(point) {
				return Err("invalid_stroke", nil)
			}
			strokes[i][j] = HandwritingPoint{X: point.X, Y: point.Y}
		}
	}
	if d.HandwritingEngine == nil {
		return Err("engine_unavailable", nil)
	}
	cells := handwritingCells(strokes)
	if len(cells) == 1 {
		candidates, err := d.HandwritingEngine.HandwritingLocal(model, cells[0])
		if err != nil {
			return Err("handwriting_unavailable", nil)
		}
		return OK(map[string]any{"candidates": candidates})
	}
	perCell := make([][]string, 0, len(cells))
	for _, cell := range cells {
		candidates, err := d.HandwritingEngine.HandwritingLocal(model, cell)
		if err != nil {
			return Err("handwriting_unavailable", nil)
		}
		perCell = append(perCell, candidates)
	}
	candidates := combineHandwritingCandidates(perCell)
	if len(candidates) == 0 {
		candidates, err = d.HandwritingEngine.HandwritingLocal(model, strokes)
		if err != nil {
			return Err("handwriting_unavailable", nil)
		}
	}
	return OK(map[string]any{"candidates": candidates})
}

func validHandwritingPoint(point handwritingPoint) bool {
	return !math.IsNaN(float64(point.X)) && !math.IsNaN(float64(point.Y)) &&
		!math.IsInf(float64(point.X), 0) && !math.IsInf(float64(point.Y), 0) &&
		point.X >= 0 && point.Y >= 0 && point.X <= 420 && point.Y <= 420
}

type handwritingBox struct {
	index                  int
	minX, minY, maxX, maxY float32
}
type handwritingSpan struct {
	index      int
	start, end float32
}

func handwritingCells(strokes [][]HandwritingPoint) [][][]HandwritingPoint {
	whole := func() [][][]HandwritingPoint {
		return [][][]HandwritingPoint{append([][]HandwritingPoint(nil), strokes...)}
	}
	boxes := make([]handwritingBox, 0, len(strokes))
	for index, stroke := range strokes {
		box := handwritingBox{index: index, minX: stroke[0].X, minY: stroke[0].Y, maxX: stroke[0].X, maxY: stroke[0].Y}
		for _, point := range stroke[1:] {
			box.minX = min32(box.minX, point.X)
			box.minY = min32(box.minY, point.Y)
			box.maxX = max32(box.maxX, point.X)
			box.maxY = max32(box.maxY, point.Y)
		}
		boxes = append(boxes, box)
	}
	if len(boxes) < 2 {
		return whole()
	}
	minX, minY, maxX, maxY := boxes[0].minX, boxes[0].minY, boxes[0].maxX, boxes[0].maxY
	for _, box := range boxes[1:] {
		minX = min32(minX, box.minX)
		minY = min32(minY, box.minY)
		maxX = max32(maxX, box.maxX)
		maxY = max32(maxY, box.maxY)
	}
	width, height := maxX-minX, maxY-minY
	horizontal := width >= 1.6*height
	if !horizontal && height < 1.6*width {
		return whole()
	}
	size := height
	if !horizontal && width > size {
		size = width
	}
	if size < 24 {
		size = 24
	}
	spans := make([]handwritingSpan, 0, len(boxes))
	for _, box := range boxes {
		if horizontal {
			spans = append(spans, handwritingSpan{box.index, box.minX, box.maxX})
		} else {
			spans = append(spans, handwritingSpan{box.index, box.minY, box.maxY})
		}
	}
	for i := 1; i < len(spans); i++ {
		for j := i; j > 0 && (spans[j].start < spans[j-1].start || (spans[j].start == spans[j-1].start && spans[j].index < spans[j-1].index)); j-- {
			spans[j], spans[j-1] = spans[j-1], spans[j]
		}
	}
	components := make([][]handwritingSpan, 0, len(spans))
	for _, span := range spans {
		if len(components) > 0 && span.start <= handwritingExtent(components[len(components)-1]).end+0.12*size {
			components[len(components)-1] = append(components[len(components)-1], span)
		} else {
			components = append(components, []handwritingSpan{span})
		}
	}
	cells := make([][]handwritingSpan, 0, len(components))
	for _, component := range components {
		if len(cells) > 0 {
			extent := handwritingExtent(cells[len(cells)-1])
			next := handwritingExtent(component)
			if max32(extent.end, next.end)-extent.start <= 1.15*size {
				cells[len(cells)-1] = append(cells[len(cells)-1], component...)
				continue
			}
		}
		cells = append(cells, component)
	}
	split := make([][]handwritingSpan, 0, len(cells))
	for _, cell := range cells {
		splitHandwritingCell(cell, size, &split)
	}
	if len(split) < 2 || len(split) > 8 {
		return whole()
	}
	result := make([][][]HandwritingPoint, 0, len(split))
	for _, cell := range split {
		indices := make([]int, 0, len(cell))
		for _, span := range cell {
			indices = append(indices, span.index)
		}
		sortInts(indices)
		grouped := make([][]HandwritingPoint, 0, len(indices))
		for _, index := range indices {
			grouped = append(grouped, strokes[index])
		}
		result = append(result, grouped)
	}
	return result
}

type handwritingExtentValue struct{ start, end float32 }

func handwritingExtent(spans []handwritingSpan) handwritingExtentValue {
	out := handwritingExtentValue{start: spans[0].start, end: spans[0].end}
	for _, span := range spans[1:] {
		out.start = min32(out.start, span.start)
		out.end = max32(out.end, span.end)
	}
	return out
}
func splitHandwritingCell(cell []handwritingSpan, size float32, out *[][]handwritingSpan) {
	extent := handwritingExtent(cell)
	if len(cell) < 2 || extent.end-extent.start <= 1.8*size {
		*out = append(*out, cell)
		return
	}
	reach, bestGap := cell[0].end, float32(-1e30)
	best := 1
	for i, span := range cell[1:] {
		gap := span.start - reach
		if gap > bestGap {
			best, bestGap = i+1, gap
		}
		reach = max32(reach, span.end)
	}
	split := append([]handwritingSpan(nil), cell[:best]...)
	right := append([]handwritingSpan(nil), cell[best:]...)
	splitHandwritingCell(split, size, out)
	splitHandwritingCell(right, size, out)
}
func combineHandwritingCandidates(cells []([]string)) []string {
	if len(cells) == 0 {
		return nil
	}
	if len(cells) == 1 {
		out := append([]string(nil), cells[0]...)
		if len(out) > 12 {
			out = out[:12]
		}
		return out
	}
	for _, cell := range cells {
		if len(cell) == 0 {
			return nil
		}
	}
	best := make([]string, len(cells))
	for i := range cells {
		best[i] = cells[i][0]
	}
	result := []string{joinStrings(best)}
	for rank := 1; rank < 13; rank++ {
		for i, cell := range cells {
			if rank >= len(cell) {
				continue
			}
			variant := append([]string(nil), best...)
			variant[i] = cell[rank]
			text := joinStrings(variant)
			duplicate := false
			for _, old := range result {
				if old == text {
					duplicate = true
					break
				}
			}
			if !duplicate {
				result = append(result, text)
				if len(result) == 12 {
					return result
				}
			}
		}
	}
	return result
}
func joinStrings(values []string) string {
	out := ""
	for _, value := range values {
		out += value
	}
	return out
}
func sortInts(values []int) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}
func min32(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}
func max32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}
