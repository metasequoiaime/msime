// Package handwriting implements the offline Zinnia-compatible recognizer used by the desktop host.
package handwriting

import (
	"container/list"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"sort"
	"sync"
	"unicode/utf8"
)

type Point struct{ X, Y float32 }

const (
	maxCanvas       = 10000.0
	maxStrokes      = 64
	maxStrokePoints = 512
	inkCanvas       = 1000
	inkBox          = 800.0
	inkCentre       = 500.0
)

var (
	errModel       = errors.New("Cannot open handwriting model")
	errCanvas      = errors.New("Invalid handwriting canvas")
	errStroke      = errors.New("Invalid handwriting stroke")
	errPoint       = errors.New("Invalid handwriting point")
	errRecognition = errors.New("Handwriting recognition failed")
)

type feature struct {
	index int32
	value float32
}
type node struct{ x, y float32 }
type inkPoint struct{ x, y int }
type inkStroke []inkPoint
type class struct {
	label   string
	bias    float32
	weights []feature
}
type model struct{ classes []class }

type cachedModel struct {
	path  string
	model model
}

var modelCache = struct {
	sync.Mutex
	items *list.List
}{items: list.New()}

const modelCacheCapacity = 8

// Recognize runs the same validation, normalization, feature extraction and top-12 ordering as the Rust engine.
func Recognize(modelPath string, strokes [][]Point, width, height float32) ([]string, error) {
	last := -1
	for i, stroke := range strokes {
		if len(stroke) > 0 {
			last = i
		}
	}
	if last < 0 || modelPath == "" {
		return nil, nil
	}
	m, err := loadModel(modelPath)
	if err != nil {
		return nil, errModel
	}
	ink, err := normalize(strokes[:last+1], width, height)
	if err != nil {
		return nil, err
	}
	if len(m.classes) == 0 {
		return nil, errRecognition
	}
	features := extractFeatures(ink)
	scores := make([]scored, len(m.classes))
	for i, c := range m.classes {
		scores[i] = scored{i, float64(float32(float64(c.bias) + dot(c.weights, features)))}
	}
	sort.SliceStable(scores, func(i, j int) bool {
		if scores[i].score == scores[j].score {
			return scores[i].index > scores[j].index
		}
		return scores[i].score > scores[j].score
	})
	if len(scores) > 12 {
		scores = scores[:12]
	}
	labels := make([]string, 0, len(scores))
	for _, s := range scores {
		labels = append(labels, m.classes[s.index].label)
	}
	return orderCandidates(labels), nil
}

func loadModel(path string) (model, error) {
	modelCache.Lock()
	for element := modelCache.items.Front(); element != nil; element = element.Next() {
		cached := element.Value.(*cachedModel)
		if cached.path == path {
			modelCache.items.MoveToFront(element)
			value := cached.model
			modelCache.Unlock()
			return value, nil
		}
	}
	modelCache.Unlock()

	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSymlink != 0 {
		return model{}, errModel
	}
	file, err := os.Open(path)
	if err != nil {
		return model{}, errModel
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		return model{}, errModel
	}
	parsed, err := parseModel(data)
	if err != nil {
		return model{}, errModel
	}

	modelCache.Lock()
	for element := modelCache.items.Front(); element != nil; element = element.Next() {
		cached := element.Value.(*cachedModel)
		if cached.path == path {
			modelCache.items.MoveToFront(element)
			value := cached.model
			modelCache.Unlock()
			return value, nil
		}
	}
	modelCache.items.PushFront(&cachedModel{path: path, model: parsed})
	for modelCache.items.Len() > modelCacheCapacity {
		modelCache.items.Remove(modelCache.items.Back())
	}
	modelCache.Unlock()
	return parsed, nil
}

type scored struct {
	index int
	score float64
}

func normalize(strokes [][]Point, width, height float32) ([]inkStroke, error) {
	if !finite(width) || !finite(height) || width <= 0 || height <= 0 || width > maxCanvas || height > maxCanvas || len(strokes) > maxStrokes {
		return nil, errCanvas
	}
	if len(strokes) == 0 {
		return nil, nil
	}
	minX, minY, maxX, maxY := width, height, float32(0), float32(0)
	for _, stroke := range strokes {
		if len(stroke) == 0 || len(stroke) > maxStrokePoints {
			return nil, errStroke
		}
		for _, p := range stroke {
			if !finite(p.X) || !finite(p.Y) || p.X < 0 || p.X > width || p.Y < 0 || p.Y > height {
				return nil, errPoint
			}
			minX = min(minX, p.X)
			minY = min(minY, p.Y)
			maxX = max(maxX, p.X)
			maxY = max(maxY, p.Y)
		}
	}
	span := maxf(maxX-minX, maxY-minY)
	if span < 1 {
		span = 1
	}
	scale := float32(inkBox) / span
	cx, cy := (minX+maxX)/2, (minY+maxY)/2
	out := make([]inkStroke, len(strokes))
	for i, stroke := range strokes {
		out[i] = make(inkStroke, len(stroke))
		for j, p := range stroke {
			x := float32Product(p.X-cx, scale)
			y := float32Product(p.Y-cy, scale)
			out[i][j] = inkPoint{int(float32Sum(inkCentre, x)), int(float32Sum(inkCentre, y))}
		}
	}
	return out, nil
}

//go:noinline
func float32Product(left, right float32) float32 { return left * right }

//go:noinline
func float32Sum(left, right float32) float32 { return left + right }

func finite(v float32) bool { return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) }
func min(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}
func max(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}
func maxf(a, b float32) float32 { return max(a, b) }

func extractFeatures(strokes []inkStroke) []feature {
	nodes := make([][]node, len(strokes))
	for i, s := range strokes {
		nodes[i] = make([]node, len(s))
		for j, p := range s {
			nodes[i][j] = node{float32(float64(p.x) / inkCanvas), float32(float64(p.y) / inkCanvas)}
		}
	}
	f := []feature{{0, 1}}
	var prev *node
	for sid, s := range nodes {
		var pairs [51][2]int
		var present [51]bool
		collectPairs(s, 0, len(s)-1, 0, &pairs, &present)
		for id, p := range pairs {
			if present[id] {
				basic(&f, int32(sid*1000+20*id), s[p[0]], s[p[1]])
			}
		}
		if prev != nil {
			basic(&f, int32(100000+sid*1000), *prev, s[0])
		}
		q := s[len(s)-1]
		prev = &q
	}
	count := float32(len(nodes))
	f = append(f, feature{2000000, count}, feature{2000000 + int32(len(nodes)), 10})
	sort.SliceStable(f, func(i, j int) bool { return f[i].index < f[j].index })
	return f
}
func collectPairs(s []node, first, last, id int, pairs *[51][2]int, present *[51]bool) {
	if id > 50 {
		return
	}
	pairs[id] = [2]int{first, last}
	present[id] = true
	d, b := minDistance(s, first, last)
	if d > 0.001 {
		collectPairs(s, first, b, id*2+1, pairs, present)
		collectPairs(s, b, last, id*2+2, pairs, present)
	}
}
func minDistance(s []node, first, last int) (float32, int) {
	if first == last {
		return 0, first
	}
	f, l := s[first], s[last]
	a, b := l.x-f.x, l.y-f.y
	c := float32(float64(l.y*f.x) - float64(l.x*f.y))
	mx := -float32(1)
	best := first
	for i := first; i < last; i++ {
		d := float32(math.Abs(float64(a*s[i].y - b*s[i].x + c)))
		if d > mx {
			mx = d
			best = i
		}
	}
	return mx * mx / (a*a + b*b), best
}
func basic(f *[]feature, off int32, a, b node) {
	center := func(v float32) float64 { return float64(v) - .5 }
	add := func(i int32, v float32) { *f = append(*f, feature{off + i, v}) }
	add(1, 10*dist(a, b))
	add(2, float32(math.Atan2(float64(b.y-a.y), float64(b.x-a.x))))
	add(3, float32(10*center(a.x)))
	add(4, float32(10*center(a.y)))
	add(5, float32(10*center(b.x)))
	add(6, float32(10*center(b.y)))
	add(7, float32(math.Atan2(center(a.y), center(a.x))))
	add(8, float32(math.Atan2(center(b.y), center(b.x))))
	add(9, 10*distCentre(a))
	add(10, 10*distCentre(b))
	add(11, 5*(b.x-a.x))
	add(12, 5*(b.y-a.y))
}
func dist(a, b node) float32 {
	x, y := a.x-b.x, a.y-b.y
	return float32(math.Sqrt(float64(x*x + y*y)))
}
func distCentre(a node) float32 {
	x, y := float32(float64(a.x)-.5), float32(float64(a.y)-.5)
	return float32(math.Sqrt(float64(x*x + y*y)))
}
func dot(weights, features []feature) float64 {
	i, j := 0, 0
	var sum float64
	for i < len(weights) && j < len(features) {
		if weights[i].index == features[j].index {
			sum += float64(weights[i].value * features[j].value)
			i++
			j++
		} else if weights[i].index < features[j].index {
			i++
		} else {
			j++
		}
	}
	return sum
}

func parseModel(data []byte) (model, error) {
	if len(data) < 12 {
		return model{}, errModel
	}
	if binary.LittleEndian.Uint32(data[:4])^0x0EF71821 != uint32(len(data)) {
		return model{}, errModel
	}
	if binary.LittleEndian.Uint32(data[4:]) != 1 {
		return model{}, errModel
	}
	off := 8
	count := int(binary.LittleEndian.Uint32(data[8:]))
	if count < 0 || count > len(data)/(16+4+8) {
		return model{}, errModel
	}
	off = 12
	out := model{classes: make([]class, 0, count)}
	for n := 0; n < count; n++ {
		if off+20 > len(data) {
			return model{}, errModel
		}
		raw := data[off : off+16]
		off += 16
		end := 0
		for end < len(raw) && raw[end] != 0 {
			end++
		}
		label := string(raw[:end])
		if !utf8.ValidString(label) {
			return model{}, errModel
		}
		bias := math.Float32frombits(binary.LittleEndian.Uint32(data[off:]))
		off += 4
		weights := []feature{}
		for {
			if off+8 > len(data) {
				return model{}, errModel
			}
			idx := int32(binary.LittleEndian.Uint32(data[off:]))
			val := math.Float32frombits(binary.LittleEndian.Uint32(data[off+4:]))
			off += 8
			if idx < 0 {
				break
			}
			weights = append(weights, feature{idx, val})
		}
		out.classes = append(out.classes, class{label, bias, weights})
	}
	if off != len(data) {
		return model{}, errModel
	}
	return out, nil
}

func orderCandidates(in []string) []string {
	out := make([]string, 0, 12)
	seen := map[string]bool{}
	appendGroup := func(cjk bool) {
		for _, s := range in {
			if s == "" || len(s) > 4096 || seen[s] {
				continue
			}
			is := false
			for _, r := range s {
				if (r >= 0x3400 && r <= 0x4dbf) || (r >= 0x4e00 && r <= 0x9fff) || (r >= 0xf900 && r <= 0xfaff) {
					is = true
					break
				}
			}
			if is == cjk {
				seen[s] = true
				out = append(out, s)
				if len(out) == 12 {
					return
				}
			}
		}
	}
	appendGroup(true)
	appendGroup(false)
	return out
}
