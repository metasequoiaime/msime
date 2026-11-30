package plugins

import (
	"fmt"
	"path/filepath"
	"strings"

	"msime/core/base/text"
)

func parseContent(kind Kind, table map[string]any) (map[string]any, []string, error) {
	switch kind {
	case Script:
		value, err := parseScript(table)
		return value, nil, err
	case Effect:
		value, err := parseEffect(table)
		return value, nil, err
	case PhraseTable:
		value, err := parsePhrases(table)
		return value, nil, err
	case Music:
		return parseMusic(table)
	case Sound:
		return parseSound(table)
	case Helpcode, Wordbook:
		value, err := parseDataManifest(table, kind)
		return value, nil, err
	case SymbolSet:
		value, err := parseSymbolSet(table)
		return value, nil, err
	case CommandTable:
		value, err := parseCommandTable(table)
		return value, nil, err
	default:
		return nil, nil, ErrNeedsNative
	}
}

func parseEffect(table map[string]any) (map[string]any, error) {
	effect, ok := table["effect"].(map[string]any)
	if !ok {
		return nil, invalid("特效包缺少 effect 表")
	}
	if err := onlyKeys(effect, []string{"style", "intensity", "colors", "duration_ms", "particles"}, "effect"); err != nil {
		return nil, err
	}
	style := stringValue(effect["style"])
	if style != "flash" && style != "sparks" && style != "power_mode" {
		return nil, invalid("effect.style 只能是 flash、sparks 或 power_mode")
	}
	result := map[string]any{"style": style, "intensity": int64(50), "particles": nil, "duration_ms": nil, "colors": []string{}}
	for _, field := range []struct {
		key      string
		min, max int64
	}{{"intensity", 0, 100}, {"particles", 0, 64}, {"duration_ms", 60, 1500}} {
		if raw, exists := effect[field.key]; exists {
			value, ok := raw.(int64)
			if !ok || value < field.min || value > field.max {
				return nil, invalid(fmt.Sprintf("effect.%s 必须是 %d 到 %d 之间的整数", field.key, field.min, field.max))
			}
			result[field.key] = value
		}
	}
	if raw, exists := effect["colors"]; exists {
		items, ok := raw.([]any)
		if !ok {
			return nil, invalid("effect.colors 必须是数组")
		}
		if len(items) < 1 || len(items) > 4 {
			return nil, invalid("effect.colors 必须有 1 到 4 个颜色")
		}
		colors := make([]string, 0, len(items))
		for _, raw := range items {
			color, ok := raw.(string)
			valid := ok && len(color) == 7 && color[0] == '#'
			if valid {
				for _, c := range color[1:] {
					valid = valid && (c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F')
				}
			}
			if !valid {
				return nil, invalid("effect.colors 里的颜色必须写成 #RRGGBB")
			}
			colors = append(colors, color)
		}
		result["colors"] = colors
	}
	return result, nil
}

// TOML 的行数组既可能来自 [[phrases]]，也可能来自内联表数组。
func tableRows(raw any) ([]map[string]any, bool) {
	if rows, ok := raw.([]map[string]any); ok {
		return rows, true
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, false
	}
	rows := make([]map[string]any, len(items))
	for i, item := range items {
		rows[i], ok = item.(map[string]any)
		if !ok {
			return nil, false
		}
	}
	return rows, true
}

func parsePhrases(table map[string]any) (map[string]any, error) {
	raw, exists := table["phrases"]
	if !exists {
		return nil, invalid("短语表缺少 phrases")
	}
	count := -1
	switch items := raw.(type) {
	case []any:
		count = len(items)
	case []map[string]any:
		count = len(items)
	}
	if count == 0 || count > 2000 {
		return nil, invalid("短语表的条数不在允许范围内")
	}
	rows, ok := tableRows(raw)
	if !ok {
		if _, array := raw.([]any); array {
			return nil, invalid("每条短语都必须是一个表")
		}
		return nil, invalid("短语表缺少 phrases")
	}
	if len(rows) < 1 || len(rows) > 2000 {
		return nil, invalid("短语表的条数不在允许范围内")
	}
	phrases := make([]map[string]string, 0, len(rows))
	seen := make(map[[2]string]bool)
	for _, row := range rows {
		if err := onlyKeys(row, []string{"key", "text"}, "a phrase"); err != nil {
			return nil, err
		}
		key, ok := row["key"].(string)
		if !ok {
			return nil, invalid("每条短语都需要 key")
		}
		value, ok := row["text"].(string)
		if !ok {
			return nil, invalid("每条短语都需要 text")
		}
		valid := len(key) > 0 && len(key) <= 32
		for _, c := range key {
			valid = valid && c >= 'a' && c <= 'z'
		}
		if !valid {
			return nil, invalid(fmt.Sprintf("短语编码 %s 必须是 1 到 32 个小写字母", key))
		}
		if strings.TrimSpace(value) == "" || !text.IsBoundedUTF16(value, 199) {
			return nil, invalid(fmt.Sprintf("短语 %s 的文本为空或太长", key))
		}
		if text.HasDisallowedControlWithAllowed(value, nil) {
			return nil, invalid(fmt.Sprintf("短语 %s 的文本含有换行、制表符等控制字符", key))
		}
		pair := [2]string{key, value}
		if seen[pair] {
			return nil, invalid(fmt.Sprintf("短语 %s 的「%s」重复了", key, value))
		}
		seen[pair] = true
		phrases = append(phrases, map[string]string{"key": key, "text": value})
	}
	return map[string]any{"phrases": phrases}, nil
}

func audioFile(raw any, sound bool) (string, error) {
	name, ok := raw.(string)
	if !ok {
		return "", invalid("音频文件名必须是字符串")
	}
	ext := strings.ToLower(filepath.Ext(name))
	if !validFileName(name) || ext != ".wav" && (sound || ext != ".ogg") {
		if sound {
			return "", invalid(fmt.Sprintf("%s 不是 .wav 文件名，音效包只接受 WAV 音频", name))
		}
		return "", invalid(fmt.Sprintf("%s 不是 .wav 或 .ogg 文件名", name))
	}
	return name, nil
}

func parseMusic(table map[string]any) (map[string]any, []string, error) {
	music, ok := table["music"].(map[string]any)
	if !ok {
		return nil, nil, invalid("音乐包缺少 music 表")
	}
	if err := onlyKeys(music, []string{"tracks"}, "music"); err != nil {
		return nil, nil, err
	}
	items, ok := music["tracks"].([]any)
	if !ok {
		return nil, nil, invalid("music 缺少 tracks")
	}
	if len(items) < 1 || len(items) > 8 {
		return nil, nil, invalid("曲目数量不在允许范围内")
	}
	tracks := make([]string, 0, len(items))
	seen := make(map[string]bool)
	for _, item := range items {
		name, err := audioFile(item, false)
		if err != nil {
			return nil, nil, err
		}
		if seen[name] {
			return nil, nil, invalid(fmt.Sprintf("%s 重复了", name))
		}
		seen[name] = true
		tracks = append(tracks, name)
	}
	return map[string]any{"tracks": tracks}, tracks, nil
}

func parseSound(table map[string]any) (map[string]any, []string, error) {
	mode := "keys"
	if value, exists := table["mode"]; exists {
		mode = stringValue(value)
		if mode != "keys" && mode != "sequence" {
			return nil, nil, invalid("mode 只能是 keys 或 sequence")
		}
	}
	keys := []string{"default", "space", "enter", "backspace", "commit", "achievement"}
	sounds := make(map[string]any, len(keys))
	for _, key := range keys {
		sounds[key] = nil
	}
	files := []string{}
	if raw, exists := table["sounds"]; exists {
		values, ok := raw.(map[string]any)
		if !ok {
			return nil, nil, invalid("sounds 必须是一个表")
		}
		if err := onlyKeys(values, keys, "sounds"); err != nil {
			return nil, nil, err
		}
		for _, key := range keys {
			if raw, exists := values[key]; exists {
				name, err := audioFile(raw, true)
				if err != nil {
					return nil, nil, err
				}
				sounds[key] = name
				files = append(files, name)
			}
		}
	}
	var sequence any
	if raw, exists := table["sequence"]; exists {
		values, ok := raw.(map[string]any)
		if !ok {
			return nil, nil, invalid("sequence 必须是一个表")
		}
		if err := onlyKeys(values, []string{"sample", "semitones", "advance"}, "sequence"); err != nil {
			return nil, nil, err
		}
		raw, exists := values["sample"]
		if !exists {
			return nil, nil, invalid("sequence 缺少 sample")
		}
		name, err := audioFile(raw, true)
		if err != nil {
			return nil, nil, err
		}
		items, ok := values["semitones"].([]any)
		if !ok {
			return nil, nil, invalid("sequence 缺少 semitones")
		}
		if len(items) < 1 || len(items) > 128 {
			return nil, nil, invalid("旋律的音符数量不在允许范围内")
		}
		notes := make([]int64, len(items))
		for i, item := range items {
			note, ok := item.(int64)
			if !ok || note < -24 || note > 24 {
				return nil, nil, invalid("semitones 必须是 -24 到 24 之间的整数")
			}
			notes[i] = note
		}
		advance := "key"
		if raw, exists := values["advance"]; exists {
			advance = stringValue(raw)
			if advance != "key" && advance != "commit" {
				return nil, nil, invalid("advance 只能是 key 或 commit")
			}
		}
		sequence = map[string]any{"sample": name, "semitones": notes, "advance": advance}
		files = append(files, name)
	}
	if mode == "keys" && sounds["default"] == nil {
		return nil, nil, invalid("keys 模式需要 sounds.default")
	}
	if mode == "keys" && sequence != nil {
		return nil, nil, invalid("只有 sequence 模式才能有 sequence")
	}
	if mode == "sequence" && sequence == nil {
		return nil, nil, invalid("sequence 模式需要 sequence 表")
	}
	return map[string]any{"mode": mode, "sounds": sounds, "sequence": sequence}, files, nil
}
