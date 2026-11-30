package svc

import (
	"encoding/json"
	"sort"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/providers/voice"
	"msime/core/wire"
)

const (
	voiceHotwordsRequestLimit = 1 << 20
	voiceHotwordsDefaultLimit = 200
	voiceHotwordsMaxLimit     = 1_000
	voiceHotwordsPageSize     = 1_000
	voiceHotwordsMaxRows      = 5_000
)

func init() { addArea("voice_hotwords", voiceHotwordsRegister) }

type voiceHotwordsRequest struct {
	Options json.RawMessage `json:"options"`
	Limit   *int            `json:"limit"`
}

type voiceHotwordPaths struct {
	Resources    string
	UserData     string
	Cache        string
	Dictionaries string
}

func voiceHotwordsRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "voice_hotwords",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte {
		return voiceHotwords(r, d)
	})
}

func voiceHotwords(r *Request, d *Deps) []byte {
	if d.VoiceHotwordsEngine == nil {
		return Err("engine_unavailable", nil)
	}
	if len(r.Params) == 0 || len(r.Params) > voiceHotwordsRequestLimit {
		return Err("invalid voice request buffer", nil)
	}
	var request voiceHotwordsRequest
	if err := sjson.Unmarshal(r.Params, &request); err != nil || len(request.Options) == 0 {
		return Err("invalid voice request", nil)
	}
	limit := voiceHotwordsDefaultLimit
	if request.Limit != nil {
		if *request.Limit < 0 {
			return Err("invalid voice request", nil)
		}
		limit = *request.Limit
	}
	if limit > voiceHotwordsMaxLimit {
		limit = voiceHotwordsMaxLimit
	}
	var options map[string]any
	if err := sjson.Unmarshal(request.Options, &options); err != nil || options == nil {
		return Err("invalid dictionary options", nil)
	}
	paths, ok := voiceHotwordPathsFromOptions(options)
	if !ok {
		return Err("invalid dictionary options", nil)
	}
	rows := make([]VoiceDictionaryEntry, 0, voiceHotwordsMaxRows)
	for offset := uint32(0); len(rows) < voiceHotwordsMaxRows; {
		page, more, err := d.VoiceHotwordsEngine.UserDictionaryList(paths.Resources, paths.UserData, paths.Cache, paths.Dictionaries, offset, voiceHotwordsPageSize)
		if err != nil {
			return Err("dictionary maintenance busy", nil)
		}
		rows = append(rows, page...)
		offset += uint32(len(page))
		if len(page) == 0 || !more {
			break
		}
	}
	if len(rows) > voiceHotwordsMaxRows {
		rows = rows[:voiceHotwordsMaxRows]
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Weight > rows[j].Weight })
	entries := make([]voice.Hotword, 0, len(rows))
	for _, row := range rows {
		if row.Kind == "pinyin" {
			entries = append(entries, voice.Hotword{Text: row.Value, Pinyin: row.Key})
		}
	}
	return OK(map[string]any{"hotwords": voice.VoiceHotwordsFromEntries(entries, limit)})
}

func voiceHotwordPathsFromOptions(options map[string]any) (voiceHotwordPaths, bool) {
	if version, ok := options["api_version"].(uint64); !ok || version != 1 {
		return voiceHotwordPaths{}, false
	}
	paths := voiceHotwordPaths{}
	for key, target := range map[string]*string{
		"resources": &paths.Resources, "user_data": &paths.UserData,
		"cache": &paths.Cache, "dictionaries": &paths.Dictionaries,
	} {
		value, ok := options[key].(string)
		if !ok || !pathtrust.IsAbs(value) || len(value) > 16*1024 {
			return voiceHotwordPaths{}, false
		}
		*target = value
	}
	return paths, true
}
