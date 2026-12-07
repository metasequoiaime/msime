// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"bytes"
	"encoding/json"
	"io"
	"path/filepath"
	"runtime"
)

type learnedTranslationFunctions struct {
	query func(*byte, uintptr, **byte) int32
}

var learnedTranslationGroup = registerGroup(&group{
	name:  "learned_translation",
	minor: 11,
	table: func() (any, []groupSymbol) {
		table := new(learnedTranslationFunctions)
		return table, []groupSymbol{{"msime_engine_learned_translation", &table.query}}
	},
})

// LearnedTranslation 查询或写入 Engine 的私有已学习释义。
func (l *Library) LearnedTranslation(request []byte) ([]byte, error) {
	if result, handled, err := learnedTranslationNonEnglish(request); handled {
		return result, err
	}
	table, err := groupTable[*learnedTranslationFunctions](l, learnedTranslationGroup, "msime_engine_learned_translation")
	if err != nil {
		return nil, err
	}
	var out *byte
	err = l.call("msime_engine_learned_translation", func() int32 {
		return table.query(bytesData(request), uintptr(len(request)), &out)
	})
	runtime.KeepAlive(request)
	if err != nil {
		return nil, err
	}
	return []byte(l.takeString(out)), nil
}

type learnedTranslationBoundaryRequest struct {
	Directory      *string                   `json:"directory"`
	TargetLanguage *string                   `json:"target_language"`
	Generation     *uint64                   `json:"generation"`
	Action         string                    `json:"action"`
	Items          *[]learnedTranslationItem `json:"items"`
}

type learnedTranslationItem struct {
	Text        string  `json:"text"`
	Direction   string  `json:"direction"`
	Translation *string `json:"translation"`
}

func learnedTranslationNonEnglish(request []byte) ([]byte, bool, error) {
	if request == nil || len(request) > 65_536 {
		return nil, false, nil
	}
	var input learnedTranslationBoundaryRequest
	decoder := json.NewDecoder(bytes.NewReader(request))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil {
		return nil, false, nil
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF || input.Directory == nil || input.TargetLanguage == nil || input.Generation == nil || input.Items == nil {
		return nil, false, nil
	}
	if input.TargetLanguage == nil || *input.TargetLanguage == "en" {
		return nil, false, nil
	}
	if !filepath.IsAbs(*input.Directory) || filepath.Dir(*input.Directory) == "." || *input.Directory == "/" || *input.TargetLanguage == "zh" || !learnedLanguage(*input.TargetLanguage) || len(*input.Items) > 10 || (input.Action != "lookup" && input.Action != "remember") {
		return nil, false, nil
	}
	for _, item := range *input.Items {
		if item.Text == "" || len([]rune(item.Text)) > 256 || (item.Direction != "english_to_chinese" && item.Direction != "chinese_to_english") {
			return nil, false, nil
		}
		if input.Action == "lookup" && item.Translation != nil {
			return nil, false, nil
		}
		if input.Action == "remember" && item.Translation != nil && len(*item.Translation) > 4096 {
			return nil, false, nil
		}
	}
	return []byte(`{"generation":` + jsonNumber(*input.Generation) + `,"translations":[],"saved":0}`), true, nil
}

func learnedLanguage(value string) bool {
	switch value {
	case "en", "fr", "ja", "es", "ru", "de", "ko":
		return true
	default:
		return false
	}
}

func jsonNumber(value uint64) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}
