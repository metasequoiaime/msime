// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"runtime"
	"strings"
)

type pronunciationFunctions struct {
	query func(*byte, uintptr, *byte, uintptr, **byte) int32
}

var pronunciationGroup = registerGroup(&group{
	name:  "pronunciation",
	minor: 8,
	table: func() (any, []groupSymbol) {
		table := new(pronunciationFunctions)
		return table, []groupSymbol{{"msime_engine_pronunciation", &table.query}}
	},
})

// Pronunciation 执行 Engine 的离线读音查询。
func (l *Library) Pronunciation(request []byte, resources string) ([]byte, error) {
	if table, err := groupTable[*pronunciationLookupFunctions](l, pronunciationLookupGroup, "msime_engine_pronunciation_lookup"); err == nil {
		return l.pronunciationGo(request, resources, table)
	} else if !errors.Is(err, StatusUnsupported) {
		return nil, err
	}
	table, err := groupTable[*pronunciationFunctions](l, pronunciationGroup, "msime_engine_pronunciation")
	if err != nil {
		return nil, err
	}
	resourcesBytes := []byte(resources)
	var out *byte
	err = l.call("msime_engine_pronunciation", func() int32 {
		return table.query(bytesData(request), uintptr(len(request)), bytesData(resourcesBytes), uintptr(len(resourcesBytes)), &out)
	})
	runtime.KeepAlive(request)
	runtime.KeepAlive(resourcesBytes)
	if err != nil {
		return nil, err
	}
	return []byte(l.takeString(out)), nil
}

type pronunciationLookupFunctions struct {
	lookup func(*byte, uintptr, *byte, uintptr, **byte) int32
}

var pronunciationLookupGroup = registerGroup(&group{
	name:  "pronunciation_lookup",
	minor: 27,
	table: func() (any, []groupSymbol) {
		table := new(pronunciationLookupFunctions)
		return table, []groupSymbol{{"msime_engine_pronunciation_lookup", &table.lookup}}
	},
})

type pronunciationRequest struct {
	Generation            *uint64              `json:"generation"`
	Items                 *[]pronunciationItem `json:"items"`
	SupplementaryResource *string              `json:"supplementary_resources,omitempty"`
}

type pronunciationItem struct {
	Text     string `json:"text"`
	Language string `json:"language"`
}

type pronunciationLookupRequest struct {
	Queries                []pronunciationLookupQuery `json:"queries"`
	SupplementaryResources *string                    `json:"supplementary_resources,omitempty"`
}

type pronunciationLookupQuery struct {
	Language string   `json:"language"`
	Terms    []string `json:"terms"`
}

type pronunciationLookupResponse struct {
	Queries []pronunciationLookupAnswer `json:"queries"`
}

type pronunciationLookupAnswer struct {
	Language string   `json:"language"`
	Readings []string `json:"readings"`
}

type pronunciationResponse struct {
	Generation     uint64                `json:"generation"`
	Pronunciations []pronunciationResult `json:"pronunciations"`
}

type pronunciationResult struct {
	Text          string `json:"text"`
	Language      string `json:"language"`
	Pronunciation string `json:"pronunciation"`
}

func (l *Library) pronunciationGo(request []byte, resources string, table *pronunciationLookupFunctions) ([]byte, error) {
	resourcesBytes := []byte(resources)
	if request == nil {
		return nil, &Error{Function: "msime_engine_pronunciation", Status: StatusNull, Message: "request"}
	}
	if len(resourcesBytes) == 0 {
		return nil, &Error{Function: "msime_engine_pronunciation", Status: StatusNull, Message: "resources"}
	}
	if len(request) > 262_144 || len(resourcesBytes) > 4_096 || !filepath.IsAbs(resources) {
		return nil, pronunciationInvalid()
	}
	var input pronunciationRequest
	decoder := json.NewDecoder(bytes.NewReader(request))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		return nil, &Error{Function: "msime_engine_pronunciation", Status: StatusInvalidArgument, Message: err.Error()}
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, &Error{Function: "msime_engine_pronunciation", Status: StatusInvalidArgument, Message: "invalid JSON"}
	}
	if input.Generation == nil || input.Items == nil || len(*input.Items) > 4096 {
		return nil, pronunciationInvalid()
	}
	if input.SupplementaryResource != nil && !filepath.IsAbs(*input.SupplementaryResource) {
		return nil, &Error{Function: "msime_engine_pronunciation", Status: StatusInvalidArgument, Message: "supplementary resources path must be absolute"}
	}
	for _, item := range *input.Items {
		if item.Text == "" || len(item.Text) > 4096 || hasPronunciationControl(item.Text) || !pronunciationLanguage(item.Language) {
			return nil, pronunciationInvalid()
		}
	}
	queries := make([]pronunciationLookupQuery, 0, len(pronunciationLanguages))
	for _, language := range pronunciationLanguages {
		terms := make([]string, 0)
		for _, item := range *input.Items {
			if item.Language != language {
				continue
			}
			term := pronunciationTerm(item.Text, language)
			if language == "en" {
				terms = append(terms, pronunciationEnglishWords(item.Text)...)
			} else if term != "" {
				terms = append(terms, term, strings.ToLower(term))
			}
		}
		terms = uniqueStrings(terms)
		queries = append(queries, pronunciationLookupQuery{Language: language, Terms: terms})
	}
	lookup, err := json.Marshal(pronunciationLookupRequest{Queries: queries, SupplementaryResources: input.SupplementaryResource})
	if err != nil {
		return nil, err
	}
	var output *byte
	err = l.call("msime_engine_pronunciation_lookup", func() int32 {
		return table.lookup(bytesData(lookup), uintptr(len(lookup)), bytesData(resourcesBytes), uintptr(len(resourcesBytes)), &output)
	})
	runtime.KeepAlive(lookup)
	runtime.KeepAlive(resourcesBytes)
	if err != nil {
		return nil, err
	}
	var lookupResponse pronunciationLookupResponse
	if err := json.Unmarshal([]byte(l.takeString(output)), &lookupResponse); err != nil {
		return nil, err
	}
	known := make(map[string]map[string]string, len(lookupResponse.Queries))
	for _, answer := range lookupResponse.Queries {
		index := languageIndex(answer.Language)
		if index < 0 || index >= len(queries) {
			continue
		}
		values := make(map[string]string, len(answer.Readings))
		for termIndex, term := range queries[index].Terms {
			if termIndex < len(answer.Readings) && answer.Readings[termIndex] != "" {
				values[term] = answer.Readings[termIndex]
			}
		}
		known[answer.Language] = values
	}
	results := make([]pronunciationResult, 0, len(*input.Items))
	for _, item := range *input.Items {
		reading := pronunciationItemReading(item, known[item.Language])
		if reading != "" {
			results = append(results, pronunciationResult{Text: item.Text, Language: item.Language, Pronunciation: reading})
		}
	}
	return json.Marshal(pronunciationResponse{Generation: *input.Generation, Pronunciations: results})
}

func pronunciationInvalid() error {
	return &Error{Function: "msime_engine_pronunciation", Status: StatusInvalidArgument, Message: "pronunciation entries exceed limits"}
}
