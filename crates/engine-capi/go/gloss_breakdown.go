// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"runtime"
)

type glossBreakdownFunctions struct {
	query func(*byte, uintptr, *byte, uintptr, **byte) int32
}

var glossBreakdownGroup = registerGroup(&group{
	name:  "gloss_breakdown",
	minor: 10,
	table: func() (any, []groupSymbol) {
		table := new(glossBreakdownFunctions)
		return table, []groupSymbol{{"msime_engine_gloss_breakdown", &table.query}}
	},
})

// GlossBreakdown 执行 Engine 的离线中文候选逐词英文释义。
func (l *Library) GlossBreakdown(request []byte, resources string) ([]byte, error) {
	if table, err := groupTable[*glossLookupFunctions](l, glossLookupGroup, "msime_engine_gloss_lookup"); err == nil {
		return l.glossBreakdownGo(request, resources, table)
	} else if !errors.Is(err, StatusUnsupported) {
		return nil, err
	}
	table, err := groupTable[*glossBreakdownFunctions](l, glossBreakdownGroup, "msime_engine_gloss_breakdown")
	if err != nil {
		return nil, err
	}
	resourcesBytes := []byte(resources)
	var out *byte
	err = l.call("msime_engine_gloss_breakdown", func() int32 {
		return table.query(bytesData(request), uintptr(len(request)), bytesData(resourcesBytes), uintptr(len(resourcesBytes)), &out)
	})
	runtime.KeepAlive(request)
	runtime.KeepAlive(resourcesBytes)
	if err != nil {
		return nil, err
	}
	return []byte(l.takeString(out)), nil
}

type glossLookupFunctions struct {
	lookup func(*byte, uintptr, *byte, uintptr, **byte) int32
}

var glossLookupGroup = registerGroup(&group{
	name:  "gloss_lookup",
	minor: 27,
	table: func() (any, []groupSymbol) {
		table := new(glossLookupFunctions)
		return table, []groupSymbol{{"msime_engine_gloss_lookup", &table.lookup}}
	},
})

type glossBreakdownRequest struct {
	Generation *uint64   `json:"generation"`
	Texts      *[]string `json:"texts"`
}

type glossLookupRequest struct {
	Pieces []string `json:"pieces"`
}

type glossLookupItem struct {
	Text  string `json:"text"`
	Gloss string `json:"gloss"`
}

type glossLookupResponse struct {
	Pieces []glossLookupItem `json:"pieces"`
}

type glossBreakdownItem struct {
	Text      string `json:"text"`
	Breakdown string `json:"breakdown"`
}

type glossBreakdownResponse struct {
	Generation uint64               `json:"generation"`
	Breakdowns []glossBreakdownItem `json:"breakdowns"`
}

func (l *Library) glossBreakdownGo(request []byte, resources string, table *glossLookupFunctions) ([]byte, error) {
	resourcesBytes := []byte(resources)
	if request == nil {
		return nil, &Error{Function: "msime_engine_gloss_breakdown", Status: StatusNull, Message: "request"}
	}
	if len(resourcesBytes) == 0 {
		return nil, &Error{Function: "msime_engine_gloss_breakdown", Status: StatusNull, Message: "resources"}
	}
	if len(request) > 65_536 || len(resourcesBytes) > 4_096 {
		return nil, &Error{Function: "msime_engine_gloss_breakdown", Status: StatusInvalidArgument, Message: "gloss breakdown buffer is too large"}
	}
	if !filepath.IsAbs(resources) {
		return nil, glossBreakdownInvalid()
	}
	var input glossBreakdownRequest
	decoder := json.NewDecoder(bytes.NewReader(request))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		return nil, &Error{Function: "msime_engine_gloss_breakdown", Status: StatusInvalidArgument, Message: err.Error()}
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, &Error{Function: "msime_engine_gloss_breakdown", Status: StatusInvalidArgument, Message: "invalid JSON"}
	}
	if input.Generation == nil || input.Texts == nil || len(*input.Texts) > 64 {
		return nil, glossBreakdownInvalid()
	}
	for _, text := range *input.Texts {
		if text == "" || len(text) > 4096 || hasControl(text) {
			return nil, glossBreakdownInvalid()
		}
	}
	texts := make([]string, 0, len(*input.Texts))
	for _, text := range *input.Texts {
		if eligibleGlossText(text) {
			texts = append(texts, text)
		}
	}
	pieces := glossPiecesToAsk(texts)
	lookup, err := json.Marshal(glossLookupRequest{Pieces: pieces})
	if err != nil {
		return nil, err
	}
	var output *byte
	err = l.call("msime_engine_gloss_lookup", func() int32 {
		return table.lookup(bytesData(lookup), uintptr(len(lookup)), bytesData(resourcesBytes), uintptr(len(resourcesBytes)), &output)
	})
	runtime.KeepAlive(lookup)
	runtime.KeepAlive(resourcesBytes)
	if err != nil {
		return nil, err
	}
	var response glossLookupResponse
	if err := json.Unmarshal([]byte(l.takeString(output)), &response); err != nil {
		return nil, err
	}
	known := make(map[string]string, len(response.Pieces))
	for _, item := range response.Pieces {
		known[item.Text] = item.Gloss
	}
	breakdowns := make([]glossBreakdownItem, 0, len(texts))
	for _, text := range texts {
		if breakdown := renderGloss(text, known); breakdown != "" {
			breakdowns = append(breakdowns, glossBreakdownItem{Text: text, Breakdown: breakdown})
		}
	}
	return json.Marshal(glossBreakdownResponse{Generation: *input.Generation, Breakdowns: breakdowns})
}

func glossBreakdownInvalid() error {
	return &Error{Function: "msime_engine_gloss_breakdown", Status: StatusInvalidArgument, Message: "breakdown entries exceed limits"}
}
