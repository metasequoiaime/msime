//go:build (darwin && !ios) || (linux && !android) || windows

package rust

import (
	"encoding/json"
	"errors"
)

type hostSnapshotRecord struct {
	Type    string          `json:"type"`
	Deleted *bool           `json:"deleted"`
	Data    json.RawMessage `json:"data"`
}

type hostSnapshotData struct {
	Kind         string `json:"kind"`
	Code         string `json:"code"`
	Word         string `json:"word"`
	Weight       int64  `json:"weight"`
	UserInserted *bool  `json:"user_inserted"`
	Context      string `json:"context"`
	Position     int64  `json:"position"`
	Count        int64  `json:"count"`
}

// convertSnapshotRecord converts a host-api snapshot record to the compact
// Engine ABI record. Header, footer and validation-only entries return nil so
// the Engine stream only sees dictionary state rows.
func convertSnapshotRecord(line []byte) ([]byte, error) {
	var envelope hostSnapshotRecord
	if err := json.Unmarshal(line, &envelope); err != nil {
		return nil, err
	}
	switch envelope.Type {
	case "header", "footer", "entry":
		return nil, nil
	case "overlay":
		var data hostSnapshotData
		if err := json.Unmarshal(envelope.Data, &data); err != nil || data.Kind == "" {
			return nil, errors.New("invalid snapshot entry")
		}
		deleted := envelope.Type == "overlay" && envelope.Deleted != nil && *envelope.Deleted
		if envelope.Type == "overlay" && envelope.Deleted == nil {
			return nil, errors.New("snapshot overlay deletion is missing")
		}
		if !snapshotEngineDictionaryKinds[data.Kind] {
			if !snapshotForeignDictionaryKind(data.Kind) {
				return nil, errors.New("invalid snapshot dictionary kind")
			}
			return nil, nil
		}
		userInserted := true
		if data.UserInserted != nil {
			userInserted = *data.UserInserted
		}
		display := ""
		if data.Kind == "english" && !deleted {
			display = data.Word
		}
		return json.Marshal(struct {
			Type         string `json:"type"`
			Kind         string `json:"kind"`
			Key          string `json:"key"`
			Value        string `json:"value"`
			Weight       int64  `json:"weight"`
			Display      string `json:"display"`
			Deleted      bool   `json:"deleted"`
			UserInserted bool   `json:"user_inserted"`
		}{"entry", data.Kind, data.Code, data.Word, data.Weight, display, deleted, userInserted})
	case "position":
		var data hostSnapshotData
		if err := json.Unmarshal(envelope.Data, &data); err != nil {
			return nil, err
		}
		return json.Marshal(struct {
			Type     string `json:"type"`
			Context  string `json:"context"`
			Key      string `json:"key"`
			Value    string `json:"value"`
			Position int64  `json:"position"`
		}{"position", data.Context, data.Code, data.Word, data.Position})
	case "selection":
		var data hostSnapshotData
		if err := json.Unmarshal(envelope.Data, &data); err != nil {
			return nil, err
		}
		return json.Marshal(struct {
			Type    string `json:"type"`
			Context string `json:"context"`
			Key     string `json:"key"`
			Value   string `json:"value"`
			Count   int64  `json:"count"`
		}{"selection", data.Context, data.Code, data.Word, data.Count})
	default:
		return nil, errors.New("unknown snapshot record type")
	}
}

var snapshotEngineDictionaryKinds = map[string]bool{
	"pinyin":  true,
	"wubi":    true,
	"wubi98":  true,
	"wubixsj": true,
	"quick":   true,
	"english": true,
}

func snapshotForeignDictionaryKind(kind string) bool {
	if len(kind) == 0 || len(kind) > 32 {
		return false
	}
	for _, character := range []byte(kind) {
		if (character < 'a' || character > 'z') &&
			(character < '0' || character > '9') && character != '_' {
			return false
		}
	}
	return true
}
