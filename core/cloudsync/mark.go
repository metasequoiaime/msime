package cloudsync

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/dictionary/snapshot"
)

const (
	directoryName = "cloud-sync"
	stateLimit    = 256 * 1024
)

var (
	ErrInvalid   = errors.New("cloud_sync_invalid")
	ErrStorage   = errors.New("cloud_sync_storage")
	ErrSignedOut = errors.New("cloud_sync_signed_out")
)

// Status 对齐当前登录账号后返回云同步状态。
func Status(stateDirectory string, accountID *string, now time.Time) (map[string]any, error) {
	if !pathtrust.IsAbs(stateDirectory) {
		return nil, ErrInvalid
	}
	directory := filepath.Join(stateDirectory, directoryName)
	ok, err := storage.CreateDirectoryAndCheck(directory)
	if err != nil || !ok {
		return nil, ErrStorage
	}
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return nil, ErrStorage
	}
	defer private.Close()
	lockFile, err := private.OpenLockFile("state.lock")
	if err != nil {
		return nil, ErrStorage
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return nil, ErrStorage
	}
	defer lock.Release()
	state, err := readState(private)
	if err != nil {
		return nil, err
	}
	user := ""
	if accountID != nil {
		user = *accountID
	}
	if current, _ := state["account_id"].(string); current != user {
		state = resetState(state, user)
		if err := writeState(private, state); err != nil {
			return nil, err
		}
	}
	return statusValue(state, uint64(maxInt64(now.UnixMilli(), 0))), nil
}

// SetEnabled 更新云同步开关，并在打开时标记四个分类待上传。
func SetEnabled(stateDirectory string, accountID *string, enabled bool, now time.Time) (map[string]any, error) {
	if !pathtrust.IsAbs(stateDirectory) {
		return nil, ErrInvalid
	}
	user := ""
	if accountID != nil {
		user = *accountID
	}
	if enabled && user == "" {
		return nil, ErrSignedOut
	}
	directory := filepath.Join(stateDirectory, directoryName)
	ok, err := storage.CreateDirectoryAndCheck(directory)
	if err != nil || !ok {
		return nil, ErrStorage
	}
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return nil, ErrStorage
	}
	defer private.Close()
	lockFile, err := private.OpenLockFile("state.lock")
	if err != nil {
		return nil, ErrStorage
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return nil, ErrStorage
	}
	defer lock.Release()
	state, err := readState(private)
	if err != nil {
		return nil, err
	}
	if current, _ := state["account_id"].(string); current != user {
		state = resetState(state, user)
	}
	state["enabled"] = enabled
	state["import_closed"] = true
	state["disabled_on_cloud_cleared"] = false
	if enabled {
		sections, _ := state["sections"].(map[string]any)
		if sections == nil {
			sections = map[string]any{}
			state["sections"] = sections
		}
		for _, name := range []string{"settings", "skins", "phrases", "dictionary"} {
			section, _ := sections[name].(map[string]any)
			if section == nil {
				section = map[string]any{}
				sections[name] = section
			}
			section["generation"] = numberValue(section["generation"]) + 1
		}
	}
	state["state_version"] = numberValue(state["state_version"]) + 1
	if err := writeState(private, state); err != nil {
		return nil, err
	}
	return statusValue(state, uint64(maxInt64(now.UnixMilli(), 0))), nil
}

// DisableKeepingLocal 在「云端被清空」提示中关闭同步并保留本机数据。
func DisableKeepingLocal(stateDirectory, accountID string, now time.Time) (map[string]any, error) {
	if !pathtrust.IsAbs(stateDirectory) || accountID == "" {
		return nil, ErrInvalid
	}
	directory := filepath.Join(stateDirectory, directoryName)
	ok, err := storage.CreateDirectoryAndCheck(directory)
	if err != nil || !ok {
		return nil, ErrStorage
	}
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return nil, ErrStorage
	}
	defer private.Close()
	lockFile, err := private.OpenLockFile("state.lock")
	if err != nil {
		return nil, ErrStorage
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return nil, ErrStorage
	}
	defer lock.Release()
	state, err := readState(private)
	if err != nil {
		return nil, err
	}
	if current, _ := state["account_id"].(string); current != accountID {
		state = resetState(state, accountID)
	}
	if !boolValue(state["enabled"]) {
		return skippedDisable("disabled", state, now), nil
	}
	cleared := false
	sections, _ := state["sections"].(map[string]any)
	for _, name := range []string{"settings", "skins", "phrases", "dictionary"} {
		section, _ := sections[name].(map[string]any)
		if boolValue(section["cleared"]) {
			cleared = true
			break
		}
	}
	if !cleared {
		return skippedDisable("not_cloud_cleared", state, now), nil
	}
	state["enabled"] = false
	state["import_closed"] = true
	state["disabled_on_cloud_cleared"] = true
	state["pending_choice"] = nil
	if dictionary, _ := sections["dictionary"].(map[string]any); dictionary != nil {
		dictionary["choice"] = nil
	}
	state["state_version"] = numberValue(state["state_version"]) + 1
	if err := writeState(private, state); err != nil {
		return nil, err
	}
	return statusValue(state, uint64(maxInt64(now.UnixMilli(), 0))), nil
}

func skippedDisable(reason string, state map[string]any, now time.Time) map[string]any {
	return map[string]any{"outcome": "skipped", "reason": reason, "status": statusValue(state, uint64(maxInt64(now.UnixMilli(), 0)))}
}

// SignOut 清空同步进度，并尝试取消旧账号排队中的词库快照。
func SignOut(stateDirectory, snapshotDirectory string, now time.Time) (map[string]any, error) {
	if !pathtrust.IsAbs(stateDirectory) {
		return nil, ErrInvalid
	}
	if snapshotDirectory != "" && (len(snapshotDirectory) > 16*1024 || !pathtrust.IsAbs(snapshotDirectory)) {
		return nil, ErrInvalid
	}
	directory := filepath.Join(stateDirectory, directoryName)
	ok, err := storage.CreateDirectoryAndCheck(directory)
	if err != nil || !ok {
		return nil, ErrStorage
	}
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return nil, ErrStorage
	}
	var previous string
	var state map[string]any
	func() {
		defer private.Close()
		lockFile, lockErr := private.OpenLockFile("state.lock")
		if lockErr != nil {
			err = ErrStorage
			return
		}
		lock, lockErr := filelock.Exclusive(lockFile)
		if lockErr != nil {
			err = ErrStorage
			return
		}
		defer lock.Release()
		state, err = readState(private)
		if err != nil {
			return
		}
		previous, _ = state["account_id"].(string)
		state = resetState(state, "")
		err = writeState(private, state)
	}()
	if err != nil {
		return nil, err
	}
	cancelled := previous == "" || snapshotDirectory == ""
	if !cancelled {
		_, cancelErr := snapshot.Cancel(snapshotDirectory, previous)
		cancelled = cancelErr == nil
	}
	state["enabled"] = false
	value := statusValue(state, uint64(maxInt64(now.UnixMilli(), 0)))
	value["snapshots_cancelled"] = cancelled
	return value, nil
}

func resetState(state map[string]any, accountID string) map[string]any {
	return map[string]any{
		"version":            2,
		"enabled":            false,
		"account_id":         accountID,
		"binding_generation": numberValue(state["binding_generation"]) + 1,
		"state_version":      numberValue(state["state_version"]) + 1,
		"sections":           map[string]any{},
		"import_closed":      boolValue(state["import_closed"]),
	}
}

func writeState(directory *storage.Directory, state map[string]any) error {
	data, err := sjson.Marshal(state)
	if err != nil || len(data) > stateLimit {
		return ErrStorage
	}
	if err := directory.WriteFile("state.json", data); err != nil {
		return ErrStorage
	}
	return nil
}

func maxInt64(value, minimum int64) int64 {
	if value < minimum {
		return minimum
	}
	return value
}

// MarkDirty 标记一类有本地改动，不读取账号、不联网，只持有状态文件锁。
func MarkDirty(stateDirectory, section string) (bool, error) {
	if !pathtrust.IsAbs(stateDirectory) || !validSection(section) {
		return false, ErrInvalid
	}
	directory := filepath.Join(stateDirectory, directoryName)
	ok, err := storage.CreateDirectoryAndCheck(directory)
	if err != nil || !ok {
		return false, ErrStorage
	}
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return false, ErrStorage
	}
	defer private.Close()
	lockFile, err := private.OpenLockFile("state.lock")
	if err != nil {
		return false, ErrStorage
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return false, ErrStorage
	}
	defer lock.Release()
	state, err := readState(private)
	if err != nil {
		return false, err
	}
	enabled, _ := state["enabled"].(bool)
	if !enabled {
		return false, nil
	}
	sections, ok := state["sections"].(map[string]any)
	if !ok {
		sections = map[string]any{}
		state["sections"] = sections
	}
	sectionValue, ok := sections[section].(map[string]any)
	if !ok {
		sectionValue = map[string]any{}
		sections[section] = sectionValue
	}
	generation := uint64(0)
	switch number := sectionValue["generation"].(type) {
	case uint64:
		generation = number
	case int64:
		if number >= 0 {
			generation = uint64(number)
		}
	case float64:
		if number >= 0 {
			generation = uint64(number)
		}
	case json.Number:
		if parsed, parseErr := number.Int64(); parseErr == nil && parsed >= 0 {
			generation = uint64(parsed)
		}
	}
	sectionValue["generation"] = generation + 1
	data, err := sjson.Marshal(state)
	if err != nil || len(data) > stateLimit {
		return false, ErrStorage
	}
	if err := private.WriteFile("state.json", data); err != nil {
		return false, ErrStorage
	}
	return true, nil
}

// ResetDictionary 清除待激活的词库快照记录，并按云同步开关标记词库改动。
func ResetDictionary(stateDirectory string) (bool, error) {
	if !pathtrust.IsAbs(stateDirectory) {
		return false, ErrInvalid
	}
	directory := filepath.Join(stateDirectory, directoryName)
	ok, err := storage.CreateDirectoryAndCheck(directory)
	if err != nil || !ok {
		return false, ErrStorage
	}
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return false, ErrStorage
	}
	defer private.Close()
	lockFile, err := private.OpenLockFile("state.lock")
	if err != nil {
		return false, ErrStorage
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return false, ErrStorage
	}
	defer lock.Release()
	state, err := readState(private)
	if err != nil {
		return false, err
	}
	sections, ok := state["sections"].(map[string]any)
	if !ok {
		sections = map[string]any{}
		state["sections"] = sections
	}
	dictionary, ok := sections["dictionary"].(map[string]any)
	if !ok {
		dictionary = map[string]any{}
		sections["dictionary"] = dictionary
	}
	changed := false
	if _, present := dictionary["activation"]; present {
		delete(dictionary, "activation")
		changed = true
	}
	enabled, _ := state["enabled"].(bool)
	marked := false
	if enabled {
		generation := numberValue(dictionary["generation"])
		dictionary["generation"] = generation + 1
		changed = true
		marked = true
	}
	if !changed {
		return false, nil
	}
	data, err := sjson.Marshal(state)
	if err != nil || len(data) > stateLimit {
		return false, ErrStorage
	}
	if err := private.WriteFile("state.json", data); err != nil {
		return false, ErrStorage
	}
	return marked, nil
}

// ResetDictionaryWithSnapshot 先取消当前账号排队中的云端词库快照，再清除待激活记录并标记词库改动。
// 快照队列目录由调用方传入时必须通过与 Rust 入口相同的绝对路径和大小校验。
func ResetDictionaryWithSnapshot(stateDirectory, snapshotDirectory string) (bool, error) {
	if len(snapshotDirectory) > 16*1024 || !pathtrust.IsAbs(snapshotDirectory) {
		return false, ErrInvalid
	}
	accountID, err := stateAccountID(stateDirectory)
	if err != nil {
		return false, err
	}
	if accountID != "" {
		if _, err := snapshot.Cancel(snapshotDirectory, accountID); err != nil {
			return false, ErrStorage
		}
	}
	return ResetDictionary(stateDirectory)
}

// Peek 返回云同步状态的展示视图，不创建状态目录，也不对账号做对账。
func Peek(stateDirectory string) (map[string]any, error) {
	if !pathtrust.IsAbs(stateDirectory) {
		return nil, ErrInvalid
	}
	now := uint64(time.Now().UnixMilli())
	directory := filepath.Join(stateDirectory, directoryName)
	if _, err := os.Stat(directory); errors.Is(err, os.ErrNotExist) {
		return statusValue(defaultState(), now), nil
	} else if err != nil {
		return nil, ErrStorage
	}
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return nil, ErrStorage
	}
	defer private.Close()
	lockFile, err := private.OpenLockFile("state.lock")
	if err != nil {
		return nil, ErrStorage
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return nil, ErrStorage
	}
	defer lock.Release()
	state, err := readState(private)
	if err != nil {
		return nil, err
	}
	return statusValue(state, now), nil
}

func statusValue(state map[string]any, now uint64) map[string]any {
	enabled, _ := state["enabled"].(bool)
	sectionsRaw, _ := state["sections"].(map[string]any)
	sections := map[string]any{}
	for _, name := range []string{"settings", "skins", "phrases", "dictionary"} {
		section, _ := sectionsRaw[name].(map[string]any)
		generation := numberValue(section["generation"])
		clean := numberValue(section["clean"])
		view := map[string]any{
			"cursor":  section["cursor"],
			"dirty":   generation != clean,
			"cleared": boolValue(section["cleared"]),
		}
		if outcome, ok := section["last_outcome"]; ok {
			view["last_outcome"] = outcome
		}
		sections[name] = view
	}
	accountID, _ := state["account_id"].(string)
	notices, _ := state["notices"].(map[string]any)
	lastSynced := state["last_synced_ms"]
	unheld := 0
	if phrases, _ := sectionsRaw["phrases"].(map[string]any); phrases != nil {
		if values, ok := phrases["unheld"].([]any); ok {
			unheld = len(values)
		}
	}
	cloudCleared := false
	for _, name := range []string{"settings", "skins", "phrases", "dictionary"} {
		if section, _ := sectionsRaw[name].(map[string]any); boolValue(section["cleared"]) {
			cloudCleared = true
		}
	}
	failure := state["failure"]
	disabledOnCleared := boolValue(state["disabled_on_cloud_cleared"])
	statusLine := StatusLine(enabled, disabledOnCleared, failure, cloudCleared, boolValue(notices["skins_trimmed"]), unheld, lastSynced, now)
	running := false
	if run, ok := state["run"].(map[string]any); ok {
		started := numberValue(run["started_ms"])
		running = started <= now && now-started < 180*1000
	}
	view := map[string]any{
		"enabled": enabled, "disabled_on_cloud_cleared": disabledOnCleared,
		"sections": sections, "last_attempt_ms": state["last_attempt_ms"], "last_synced_ms": lastSynced,
		"pending_choice": state["pending_choice"], "running": running,
		"failure": failure, "skins_trimmed": boolValue(notices["skins_trimmed"]), "unheld_phrases": unheld,
		"status_line": statusLine,
	}
	if accountID != "" {
		view["account_id"] = accountID
	}
	if notBefore := numberValue(state["not_before_ms"]); notBefore > now && notBefore-now <= 24*60*60*1000 {
		view["not_before_ms"] = notBefore
	}
	return view
}

func relativeAgo(now, then uint64) string {
	minutes := (now - then) / 60_000
	if now < then || minutes < 1 {
		return "刚刚"
	}
	if minutes < 60 {
		return fmt.Sprintf("%d 分钟前", minutes)
	}
	hours := minutes / 60
	if hours < 24 {
		return fmt.Sprintf("%d 小时前", hours)
	}
	return fmt.Sprintf("%d 天前", hours/24)
}

// StatusLine 按云同步策略的固定优先级生成状态行。
func StatusLine(enabled, disabledOnCleared bool, failure any, cloudCleared, skinsTrimmed bool, unheld int, lastSynced any, now uint64) string {
	if !enabled {
		if disabledOnCleared {
			return "云端数据已被清空，已关闭同步，本机数据没有改动"
		}
		return "云同步已关闭"
	}
	if failureMap, ok := failure.(map[string]any); ok {
		if message, ok := failureMap["message"].(string); ok && message != "" {
			return message
		}
	}
	if cloudCleared {
		return "云端数据已被清空，请选择合并、使用云端或关闭同步"
	}
	if skinsTrimmed {
		return "自定义皮肤太多，只同步了最近的设计"
	}
	if unheld > 0 {
		return "云端有 " + fmt.Sprint(unheld) + " 条常用语超出本机上限，未下载但已保留"
	}
	if lastSynced == nil {
		return "云同步已开启 · 尚未同步"
	}
	return "已同步 · 最近 " + relativeAgo(now, numberValue(lastSynced))
}

func boolValue(value any) bool { parsed, ok := value.(bool); return ok && parsed }

func numberValue(value any) uint64 {
	switch number := value.(type) {
	case uint64:
		return number
	case int64:
		if number >= 0 {
			return uint64(number)
		}
	case float64:
		if number >= 0 {
			return uint64(number)
		}
	case json.Number:
		if parsed, err := number.Int64(); err == nil && parsed >= 0 {
			return uint64(parsed)
		}
	}
	return 0
}

func readState(directory *storage.Directory) (map[string]any, error) {
	file, err := directory.OpenFile("state.json")
	if errors.Is(err, os.ErrNotExist) {
		return defaultState(), nil
	}
	if err != nil {
		return nil, ErrStorage
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.Size() > stateLimit {
		return defaultState(), nil
	}
	data, err := io.ReadAll(io.LimitReader(file, stateLimit+1))
	if err != nil || len(data) > stateLimit {
		return defaultState(), nil
	}
	var state map[string]any
	if sjson.Unmarshal(data, &state) != nil || state == nil {
		return defaultState(), nil
	}
	versionOK := false
	switch version := state["version"].(type) {
	case uint64:
		versionOK = version == 2
	case int64:
		versionOK = version == 2
	case float64:
		versionOK = version == 2
	case json.Number:
		versionOK = version == "2"
	}
	if !versionOK {
		return defaultState(), nil
	}
	return state, nil
}

func stateAccountID(stateDirectory string) (string, error) {
	if !pathtrust.IsAbs(stateDirectory) {
		return "", ErrInvalid
	}
	directory := filepath.Join(stateDirectory, directoryName)
	if _, err := os.Stat(directory); errors.Is(err, os.ErrNotExist) {
		return "", nil
	} else if err != nil {
		return "", ErrStorage
	}
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return "", ErrStorage
	}
	defer private.Close()
	lockFile, err := private.OpenLockFile("state.lock")
	if err != nil {
		return "", ErrStorage
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return "", ErrStorage
	}
	defer lock.Release()
	state, err := readState(private)
	if err != nil {
		return "", err
	}
	accountID, _ := state["account_id"].(string)
	return accountID, nil
}

func defaultState() map[string]any {
	return map[string]any{
		"version":  2,
		"enabled":  false,
		"sections": map[string]any{},
	}
}

func validSection(section string) bool {
	switch section {
	case "settings", "skins", "phrases", "dictionary":
		return true
	default:
		return false
	}
}
