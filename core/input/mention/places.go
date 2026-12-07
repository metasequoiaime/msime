// SPDX-License-Identifier: GPL-3.0-only

package mention

import (
	_ "embed"
	"sort"
	"strings"
	"sync"
)

// places.tsv 与 Engine 的内置地名表保持同一提交生成，避免 @ 模式在 Go 和 Rust 路径上出现不同的地名顺序。
//
//go:embed places.tsv
var placesTable string

type place struct {
	name   string
	key    string
	parent string
}

type placeCatalog struct {
	places    []place
	spellings [][2]string
	index     []int
	parents   map[string]string
}

var placesOnce sync.Once
var placesValue placeCatalog

func loadPlaces() *placeCatalog {
	placesOnce.Do(func() {
		var catalog placeCatalog
		catalog.parents = make(map[string]string)
		for _, line := range strings.Split(strings.TrimSuffix(placesTable, "\n"), "\n") {
			fields := strings.Split(line, "\t")
			if len(fields) != 3 || fields[0] == "" || fields[1] == "" {
				continue
			}
			entry := place{name: fields[0], key: fields[1], parent: fields[2]}
			catalog.places = append(catalog.places, entry)
			catalog.spellings = append(catalog.spellings, [2]string{strings.ReplaceAll(entry.key, "'", ""), initials(entry.key)})
			catalog.parents[entry.name] = entry.parent
		}
		catalog.index = make([]int, 0, len(catalog.places)*2)
		for row := range catalog.places {
			catalog.index = append(catalog.index, row*2, row*2+1)
		}
		sort.SliceStable(catalog.index, func(left, right int) bool {
			leftIndex, rightIndex := catalog.index[left], catalog.index[right]
			leftRow, rightRow := leftIndex/2, rightIndex/2
			leftSpelling, rightSpelling := catalog.spellings[leftRow][leftIndex%2], catalog.spellings[rightRow][rightIndex%2]
			if leftSpelling != rightSpelling {
				return leftSpelling < rightSpelling
			}
			return leftIndex < rightIndex
		})
		placesValue = catalog
	})
	return &placesValue
}

func initials(key string) string {
	parts := strings.Split(key, "'")
	var result strings.Builder
	for _, part := range parts {
		if part != "" {
			result.WriteByte(part[0])
		}
	}
	return result.String()
}

func (c *placeCatalog) matchingRows(code string) []int {
	start := sort.Search(len(c.index), func(position int) bool {
		row := c.index[position] / 2
		spelling := c.spellings[row][c.index[position]%2]
		return spelling >= code
	})
	matched := make([]int, 0, ResultLimit*2)
	seen := make(map[int]struct{}, ResultLimit*2)
	for _, index := range c.index[start:] {
		row := index / 2
		spelling := c.spellings[row][index%2]
		if !strings.HasPrefix(spelling, code) {
			break
		}
		if _, ok := seen[row]; !ok {
			seen[row] = struct{}{}
			matched = append(matched, row)
		}
	}
	sort.Ints(matched)
	return matched
}

func (c *placeCatalog) query(code string, existing map[string]struct{}, limit int) []Result {
	if code == "" || limit <= 0 {
		return nil
	}
	exact := make([]Result, 0, limit)
	prefix := make([]Result, 0, limit)
	seen := make(map[string]struct{}, limit)
	for _, row := range c.matchingRows(code) {
		entry := c.places[row]
		if _, ok := existing[entry.name]; ok {
			continue
		}
		if _, ok := seen[entry.name]; ok {
			continue
		}
		isExact := c.spellings[row][0] == code || c.spellings[row][1] == code
		result := Result{Text: entry.name, Code: entry.key, Source: SourceGenerated, Annotation: entry.parent}
		if isExact && len(exact) < limit {
			exact = append(exact, result)
			seen[entry.name] = struct{}{}
			continue
		}
		if !isExact && len(prefix) < limit {
			prefix = append(prefix, result)
			seen[entry.name] = struct{}{}
		}
	}
	if len(exact) >= limit {
		return exact
	}
	return append(exact, prefix[:min(len(prefix), limit-len(exact))]...)
}
