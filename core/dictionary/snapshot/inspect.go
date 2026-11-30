// Package snapshot 校验云词库快照文件并返回不含正文的元数据。
package snapshot

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/base/text"
)

const (
	MaxBytes     uint64 = 512 * 1024 * 1024
	MaxLineBytes        = 65_536
	MaxRecords          = 500_000
	MaxEntries          = 100_000
)

type Metadata struct {
	CloudRevision int64  `json:"cloudRevision"`
	SHA256        string `json:"sha256"`
	FileSHA256    string `json:"fileSha256"`
	Bytes         uint64 `json:"bytes"`
	Records       int    `json:"records"`
	Entries       int    `json:"entries"`
	Overlays      int    `json:"overlays"`
	Positions     int    `json:"positions"`
	Selections    int    `json:"selections"`
	EngineRecords int    `json:"engineRecords"`
}

type identities struct {
	entries      map[string]int64
	entryIDs     map[string]struct{}
	overlays     map[string]overlay
	positions    map[string]struct{}
	positionSlot map[string]struct{}
	selections   map[string]struct{}
}

type overlay struct {
	deleted      bool
	userInserted bool
	weight       int64
}

// Inspect 校验一个绝对路径下的快照文件，并返回文件和正文摘要及各类记录计数。
func Inspect(path string) (Metadata, error) {
	if !pathtrust.IsAbs(path) {
		return Metadata{}, errors.New("invalid snapshot path")
	}
	if err := storage.RejectSymlink(path); err != nil {
		return Metadata{}, errors.New("snapshot file unavailable")
	}
	info, err := os.Lstat(path)
	if err != nil {
		return Metadata{}, errors.New("snapshot file unavailable")
	}
	if !info.Mode().IsRegular() || info.Size() == 0 || uint64(info.Size()) > MaxBytes {
		return Metadata{}, errors.New("invalid snapshot file")
	}
	file, err := storage.OpenPrivateFile(path)
	if err != nil {
		return Metadata{}, errors.New("snapshot file unavailable")
	}
	defer file.Close()
	return InspectReader(file)
}

// InspectReader 校验快照正文，可直接读取已打开的暂存文件。
func InspectReader(input io.Reader) (Metadata, error) {
	reader := bufio.NewReaderSize(input, MaxLineBytes+1)
	bodyHash := sha256.New()
	fileHash := sha256.New()
	var total uint64
	var revision *int64
	var checksum string
	var records int
	counts := [4]int{}
	category := 0
	ids := identities{
		entries: make(map[string]int64), entryIDs: make(map[string]struct{}),
		overlays: make(map[string]overlay), positions: make(map[string]struct{}),
		positionSlot: make(map[string]struct{}), selections: make(map[string]struct{}),
	}
	for {
		line, readErr := reader.ReadSlice('\n')
		if len(line) == 0 && errors.Is(readErr, io.EOF) {
			break
		}
		if len(line) > MaxLineBytes {
			return Metadata{}, errors.New("invalid snapshot document")
		}
		fileHash.Write(line)
		hasNewline := len(line) > 0 && line[len(line)-1] == '\n'
		if hasNewline {
			line = line[:len(line)-1]
			if len(line) > 0 && line[len(line)-1] == '\r' {
				return Metadata{}, errors.New("invalid snapshot document")
			}
		} else if len(line) == 0 {
			return Metadata{}, errors.New("invalid snapshot document")
		}
		if len(line) == 0 {
			return Metadata{}, errors.New("invalid snapshot document")
		}
		total += uint64(len(line))
		if hasNewline {
			total++
		}
		if total > MaxBytes {
			return Metadata{}, errors.New("invalid snapshot document")
		}
		var object map[string]any
		if err := sjson.Unmarshal(line, &object); err != nil {
			return Metadata{}, errors.New("invalid snapshot document")
		}
		kind, ok := object["type"].(string)
		if !ok {
			return Metadata{}, errors.New("invalid snapshot document")
		}
		switch kind {
		case "header":
			if records != 0 || revision != nil || !exactKeys(object, "type", "format", "version", "revision") || object["format"] != "msime-dictionary-snapshot" || intValue(object["version"]) != 1 {
				return Metadata{}, errors.New("invalid snapshot document")
			}
			value, ok := nonNegativeInt(object["revision"])
			if !ok {
				return Metadata{}, errors.New("invalid snapshot document")
			}
			revision = &value
			records = 1
			bodyHash.Write(line)
			bodyHash.Write([]byte{'\n'})
		case "entry", "overlay", "position", "selection":
			if revision == nil {
				return Metadata{}, errors.New("invalid snapshot document")
			}
			if checksum != "" {
				return Metadata{}, errors.New("invalid snapshot document")
			}
			next, ok := inspectRecord(kind, object, *revision, &ids)
			if !ok || next < category {
				return Metadata{}, errors.New("invalid snapshot document")
			}
			category = next
			counts[next-1]++
			records++
			if records > MaxRecords || counts[0] > MaxEntries {
				return Metadata{}, errors.New("invalid snapshot document")
			}
			bodyHash.Write(line)
			bodyHash.Write([]byte{'\n'})
		case "footer":
			if revision == nil || checksum != "" || !exactKeys(object, "type", "records", "sha256") {
				return Metadata{}, errors.New("invalid snapshot document")
			}
			expectedRecords, ok := nonNegativeInt(object["records"])
			expectedSHA, shaOK := object["sha256"].(string)
			if !ok || !shaOK || !isSHA256(expectedSHA) || expectedRecords != int64(records) {
				return Metadata{}, errors.New("invalid snapshot document")
			}
			actual := hex.EncodeToString(bodyHash.Sum(nil))
			if actual != expectedSHA {
				return Metadata{}, errors.New("invalid snapshot document")
			}
			checksum = expectedSHA
		default:
			return Metadata{}, errors.New("invalid snapshot document")
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return Metadata{}, errors.New("snapshot file unavailable")
		}
	}
	if revision == nil || checksum == "" {
		return Metadata{}, errors.New("invalid snapshot document")
	}
	for key, weight := range ids.entries {
		value, ok := ids.overlays[key]
		if !ok || value.deleted || !value.userInserted || value.weight != weight {
			return Metadata{}, errors.New("invalid snapshot document")
		}
	}
	for key, value := range ids.overlays {
		if !value.deleted && value.userInserted {
			weight, ok := ids.entries[key]
			if !ok || weight != value.weight {
				return Metadata{}, errors.New("invalid snapshot document")
			}
		}
	}
	return Metadata{
		CloudRevision: *revision, SHA256: checksum, FileSHA256: hex.EncodeToString(fileHash.Sum(nil)),
		Bytes: total, Records: records, Entries: counts[0], Overlays: counts[1], Positions: counts[2],
		Selections: counts[3], EngineRecords: counts[1] + counts[2] + counts[3],
	}, nil
}

func inspectRecord(kind string, object map[string]any, revision int64, ids *identities) (int, bool) {
	data, ok := object["data"].(map[string]any)
	if !ok {
		return 0, false
	}
	code, codeOK := requiredText(data, "code", 512)
	word, wordOK := requiredText(data, "word", 2048)
	if !codeOK || !wordOK {
		return 0, false
	}
	switch kind {
	case "entry", "overlay":
		if (kind == "entry" && !exactKeys(object, "type", "data")) || (kind == "overlay" && !exactKeys(object, "type", "data", "deleted")) {
			return 0, false
		}
		deleted := false
		if kind == "overlay" {
			var ok bool
			deleted, ok = object["deleted"].(bool)
			if !ok {
				return 0, false
			}
		}
		if !exactKeysOptional(data, []string{"id", "kind", "code", "word", "weight", "revision", "updated_at"}, "user_inserted") {
			return 0, false
		}
		userInserted := true
		if raw, exists := data["user_inserted"]; exists {
			var ok bool
			userInserted, ok = raw.(bool)
			if !ok || kind == "entry" && !userInserted {
				return 0, false
			}
		}
		dictionaryKind, ok := data["kind"].(string)
		if !ok || !validKind(dictionaryKind) {
			return 0, false
		}
		id, ok := data["id"].(string)
		if !ok {
			return 0, false
		}
		if kind == "entry" && (id == "" || len(id) > 128 || strings.ContainsAny(id, "\x00\t\n\r")) {
			return 0, false
		}
		weight, weightOK := intValueOK(data["weight"])
		recordRevision, revisionOK := intValueOK(data["revision"])
		updated, timestampOK := data["updated_at"].(string)
		if !weightOK || !revisionOK || !timestampOK || weight < 0 || weight > 100_000_000 || weight == 0 && !deleted || recordRevision < 1 || recordRevision > revision || !validTimestamp(updated) {
			return 0, false
		}
		identity := dictionaryKind + "\x00" + code + "\x00" + word
		if kind == "entry" {
			if _, exists := ids.entries[identity]; exists {
				return 0, false
			}
			if _, exists := ids.entryIDs[id]; exists {
				return 0, false
			}
			ids.entries[identity] = weight
			ids.entryIDs[id] = struct{}{}
			return 1, true
		}
		if _, exists := ids.overlays[identity]; exists {
			return 0, false
		}
		ids.overlays[identity] = overlay{deleted: deleted, userInserted: userInserted, weight: weight}
		return 2, true
	case "position", "selection":
		valueKey := "position"
		if kind == "selection" {
			valueKey = "count"
		}
		if !exactKeys(object, "type", "data") || !exactKeys(data, "context", "code", "word", valueKey) {
			return 0, false
		}
		context, contextOK := requiredText(data, "context", 512)
		if !contextOK || len(context)+len(code)+len(word) > 2048 {
			return 0, false
		}
		identity := context + "\x00" + code + "\x00" + word
		if kind == "position" {
			position, ok := intValueOK(data["position"])
			slot := context + "\x00" + strconv.FormatInt(position, 10)
			if !ok || position < 1 || position > 5 || hasKey(ids.positions, identity) || hasKey(ids.positionSlot, slot) {
				return 0, false
			}
			ids.positions[identity] = struct{}{}
			ids.positionSlot[slot] = struct{}{}
			return 3, true
		}
		count, ok := intValueOK(data["count"])
		if !ok || count < 0 || count > 10 || hasKey(ids.selections, identity) {
			return 0, false
		}
		ids.selections[identity] = struct{}{}
		return 4, true
	}
	return 0, false
}

func exactKeys(value map[string]any, keys ...string) bool {
	if len(value) != len(keys) {
		return false
	}
	for _, key := range keys {
		if _, ok := value[key]; !ok {
			return false
		}
	}
	return true
}

func exactKeysOptional(value map[string]any, required []string, optional ...string) bool {
	if len(value) < len(required) || len(value) > len(required)+len(optional) {
		return false
	}
	for _, key := range required {
		if _, ok := value[key]; !ok {
			return false
		}
	}
	for key := range value {
		found := false
		for _, candidate := range required {
			found = found || key == candidate
		}
		for _, candidate := range optional {
			found = found || key == candidate
		}
		if !found {
			return false
		}
	}
	return true
}

func requiredText(value map[string]any, key string, maximum int) (string, bool) {
	textValue, ok := value[key].(string)
	return textValue, ok && textValue != "" && len(textValue) <= maximum && !strings.ContainsAny(textValue, "\x00\t\n\r")
}

func intValue(value any) int64 {
	v, _ := intValueOK(value)
	return v
}

func intValueOK(value any) (int64, bool) {
	switch number := value.(type) {
	case int64:
		return number, true
	case uint64:
		if number <= uint64(^uint64(0)>>1) {
			return int64(number), true
		}
	}
	return 0, false
}

func nonNegativeInt(value any) (int64, bool) {
	number, ok := intValueOK(value)
	return number, ok && number >= 0
}

func validKind(value string) bool {
	if value == "pinyin" || value == "wubi" || value == "wubi98" || value == "wubixsj" || value == "quick" || value == "english" {
		return true
	}
	if len(value) < 1 || len(value) > 32 {
		return false
	}
	for _, b := range []byte(value) {
		if !((b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '_') {
			return false
		}
	}
	return true
}

func isSHA256(value string) bool { return len(value) == 64 && text.IsLowerHex(value, 64) }

func hasKey(values map[string]struct{}, key string) bool { _, ok := values[key]; return ok }

func validTimestamp(value string) bool {
	if len(value) < 20 || len(value) < 19 || value[4] != '-' || value[7] != '-' || value[10] != 'T' || value[13] != ':' || value[16] != ':' {
		return false
	}
	digit := func(start, end int) bool {
		for _, b := range []byte(value[start:end]) {
			if b < '0' || b > '9' {
				return false
			}
		}
		return true
	}
	if !digit(0, 4) || !digit(5, 7) || !digit(8, 10) || !digit(11, 13) || !digit(14, 16) || !digit(17, 19) {
		return false
	}
	parse := func(start, end int) int {
		n := 0
		for _, b := range []byte(value[start:end]) {
			n = n*10 + int(b-'0')
		}
		return n
	}
	year, month, day := parse(0, 4), parse(5, 7), parse(8, 10)
	leap := year%4 == 0 && (year%100 != 0 || year%400 == 0)
	days := [...]int{31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}
	if leap {
		days[1] = 29
	}
	if year == 0 || month < 1 || month > 12 || day < 1 || day > days[month-1] || parse(11, 13) >= 24 || parse(14, 16) >= 60 || parse(17, 19) >= 60 {
		return false
	}
	offset := 19
	if offset < len(value) && (value[offset] == '.' || value[offset] == ',') {
		offset++
		start := offset
		for offset < len(value) && value[offset] >= '0' && value[offset] <= '9' {
			offset++
		}
		if offset == start {
			return false
		}
	}
	zone := value[offset:]
	if zone == "Z" {
		return true
	}
	if len(zone) != 6 || (zone[0] != '+' && zone[0] != '-') || zone[3] != ':' || !digitIn(zone[1]) || !digitIn(zone[2]) || !digitIn(zone[4]) || !digitIn(zone[5]) {
		return false
	}
	return parseZone(zone[1:3]) < 24 && parseZone(zone[4:6]) < 60
}

func digitIn(value byte) bool    { return value >= '0' && value <= '9' }
func parseZone(value string) int { return int(value[0]-'0')*10 + int(value[1]-'0') }
