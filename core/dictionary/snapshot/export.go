package snapshot

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"msime/core/base/pathtrust"
	"msime/core/base/storage"
	"msime/core/dictionary/query"
)

const snapshotRevision int64 = 1

type snapshotExportEntry struct {
	Kind, Key, Value string
	Weight           int64
}

type snapshotStateRecord struct {
	Type         string `json:"type"`
	Kind         string `json:"kind,omitempty"`
	Key          string `json:"key,omitempty"`
	Value        string `json:"value,omitempty"`
	Weight       int64  `json:"weight,omitempty"`
	Deleted      bool   `json:"deleted,omitempty"`
	UserInserted bool   `json:"user_inserted,omitempty"`
	Context      string `json:"context,omitempty"`
	Position     int64  `json:"position,omitempty"`
	Count        int64  `json:"count,omitempty"`
}

// ExportLocalSnapshot 由 Go 编排本地快照，读取页和学习状态均来自 Engine 原语。
func ExportLocalSnapshot(destination string, includeLearning bool, reader query.Engine, paths query.Paths, state func(func([]byte) bool) error) (map[string]any, error) {
	if !pathtrust.IsAbs(destination) || filepath.Base(destination) == "." {
		return nil, errors.New("invalid snapshot destination")
	}
	if reader == nil {
		return nil, errors.New("engine_unavailable")
	}
	r, err := reader.OpenDictionaryReader(paths)
	if err != nil {
		return nil, errors.New("dictionary access unavailable")
	}
	defer r.Close()
	updatedAt := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	rows := make([]snapshotExportEntry, 0, 1024)
	seen := make(map[string]struct{})
	skipped := 0
	for offset := uint64(0); ; {
		page, err := r.Read(query.ReadRequest{Operation: "export_all", IncludeLearned: includeLearning, Offset: offset, Limit: 1000})
		if err != nil {
			return nil, errors.New("dictionary read rejected")
		}
		for _, entry := range page.Entries {
			if entry.Kind == "wubixsj" && !includeLearning {
				continue
			}
			kind := snapshotKind(entry.Kind)
			if kind == "" || !snapshotSafe(entry.Key) || !snapshotSafe(entry.Value) {
				skipped++
				continue
			}
			if len(entry.Key) == 0 || len(entry.Key) > 512 || len(entry.Value) == 0 || len(entry.Value) > 2048 {
				continue
			}
			id := kind + "\x00" + entry.Key + "\x00" + entry.Value
			if _, exists := seen[id]; exists {
				continue
			}
			seen[id] = struct{}{}
			rows = append(rows, snapshotExportEntry{Kind: kind, Key: entry.Key, Value: entry.Value, Weight: clamp(entry.Weight, 1, 100_000_000)})
		}
		offset += uint64(len(page.Entries))
		if !page.HasMore || len(page.Entries) == 0 || len(rows) >= MaxEntries {
			break
		}
	}
	if len(rows) > MaxEntries {
		rows = rows[:MaxEntries]
	}
	body := make([]byte, 0, 64*1024)
	appendLine := func(value any) error {
		line, err := json.Marshal(value)
		if err != nil {
			return err
		}
		body = append(body, line...)
		body = append(body, '\n')
		return nil
	}
	if err := appendLine(struct {
		Type     string `json:"type"`
		Format   string `json:"format"`
		Version  int    `json:"version"`
		Revision int64  `json:"revision"`
	}{"header", "msime-dictionary-snapshot", 1, snapshotRevision}); err != nil {
		return nil, errors.New("snapshot file unavailable")
	}
	for _, row := range rows {
		if err := appendLine(map[string]any{"type": "entry", "data": snapshotEntryData(row, updatedAt, false, false)}); err != nil {
			return nil, errors.New("snapshot file unavailable")
		}
	}
	for _, row := range rows {
		if err := appendLine(map[string]any{"type": "overlay", "deleted": false, "data": snapshotEntryData(row, updatedAt, true, true)}); err != nil {
			return nil, errors.New("snapshot file unavailable")
		}
	}
	learning := 0
	learningSkipped := 0
	learningError := ""
	if includeLearning && state != nil {
		budget := MaxRecords - 1 - len(rows)*2
		if budget < 0 {
			budget = 0
		}
		written := 0
		err := state(func(raw []byte) bool {
			if written >= budget {
				learningSkipped++
				return true
			}
			var record snapshotStateRecord
			if json.Unmarshal(raw, &record) != nil {
				learningSkipped++
				return true
			}
			line, ok := snapshotLearningLine(record, updatedAt)
			if !ok {
				learningSkipped++
				return true
			}
			body = append(body, line...)
			body = append(body, '\n')
			written++
			learning++
			return true
		})
		if err != nil {
			learningError = "dictionary read rejected"
		}
	}
	digest := sha256.Sum256(body)
	footer := fmt.Sprintf(`{"type":"footer","records":%d,"sha256":"%s"}`+"\n", 1+len(rows)*2+learning, hex.EncodeToString(digest[:]))
	body = append(body, footer...)
	metadata, err := InspectReader(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if err := storage.ReplacePrivateFile(destination, body); err != nil {
		return nil, errors.New("snapshot file unavailable")
	}
	result := map[string]any{"path": destination, "cloudRevision": metadata.CloudRevision, "sha256": metadata.SHA256, "fileSha256": metadata.FileSHA256, "bytes": metadata.Bytes, "records": metadata.Records, "entries": metadata.Entries, "overlays": metadata.Overlays, "positions": metadata.Positions, "selections": metadata.Selections, "engineRecords": metadata.EngineRecords, "skipped": skipped, "learning": learning, "learning_skipped": learningSkipped}
	if learningError != "" {
		result["learning_error"] = learningError
	}
	return result, nil
}

func snapshotKind(kind string) string {
	if kind == "quick_phrase" {
		return "quick"
	}
	switch kind {
	case "pinyin", "wubi", "wubi98", "wubixsj", "english", "quick", "cantonese":
		return kind
	}
	return ""
}
func snapshotSafe(value string) bool {
	for _, b := range []byte(value) {
		if b == 0 || b == '\t' || b == '\n' || b == '\r' {
			return false
		}
	}
	return true
}
func clamp(value, min, max int64) int64 {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}
func snapshotID(kind, key, value string) string {
	sum := sha256.Sum256([]byte(kind + "\t" + key + "\t" + value))
	return hex.EncodeToString(sum[:16])
}
func snapshotEntryData(row snapshotExportEntry, updated string, inserted, includeInserted bool) map[string]any {
	data := map[string]any{"id": snapshotID(row.Kind, row.Key, row.Value), "kind": row.Kind, "code": row.Key, "word": row.Value, "weight": row.Weight, "revision": snapshotRevision, "updated_at": updated}
	if includeInserted {
		data["user_inserted"] = inserted
	}
	return data
}
func snapshotLearningLine(record snapshotStateRecord, updated string) ([]byte, bool) {
	switch record.Type {
	case "entry":
		kind := snapshotKind(record.Kind)
		if kind == "" || !snapshotSafe(record.Key) || !snapshotSafe(record.Value) || len(record.Key) > 512 || len(record.Value) > 2048 {
			return nil, false
		}
		record.Kind = kind
		record.Weight = clamp(record.Weight, 0, 100_000_000)
		record.UserInserted = record.UserInserted
		line, err := json.Marshal(map[string]any{"type": "overlay", "deleted": record.Deleted, "data": snapshotEntryData(snapshotExportEntry{Kind: kind, Key: record.Key, Value: record.Value, Weight: record.Weight}, updated, record.UserInserted, true)})
		return line, err == nil
	case "position":
		if !snapshotSafe(record.Context) || !snapshotSafe(record.Key) || !snapshotSafe(record.Value) || record.Position < 1 || record.Position > 5 {
			return nil, false
		}
		line, err := json.Marshal(map[string]any{"type": "position", "data": map[string]any{"context": record.Context, "code": record.Key, "word": record.Value, "position": record.Position}})
		return line, err == nil
	case "selection":
		if !snapshotSafe(record.Context) || !snapshotSafe(record.Key) || !snapshotSafe(record.Value) || strings.HasPrefix(record.Context, "cantonese:") {
			return nil, false
		}
		line, err := json.Marshal(map[string]any{"type": "selection", "data": map[string]any{"context": record.Context, "code": record.Key, "word": record.Value, "count": clamp(record.Count, 0, 10)}})
		return line, err == nil
	}
	return nil, false
}
