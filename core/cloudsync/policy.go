package cloudsync

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"uuid"

	"msime/core/account"
	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/text"
	"msime/core/prefs"
)

const MaxPersonalImportWeight int64 = 100_000_000
const MaxConflictRetries uint32 = 2

const (
	ThrottleMillis         uint64 = 5 * 60 * 1000
	DirtyDebounceMillis    uint64 = 30 * 1000
	MaxBackoffMillis       uint64 = 24 * 60 * 60 * 1000
	StallBaseMillis        uint64 = ThrottleMillis
	MaxStallMillis         uint64 = 6 * 60 * 60 * 1000
	LeaseMillis            uint64 = 180 * 1000
	SkinDocumentLimitBytes        = 900 * 1024
	SkinFieldLimitBytes           = 786_432
	SkinLibraryKey                = "platform.android.custom_keyboard_skins"
)

type GateSection struct{ Dirty bool }

type GateState struct {
	AccountID    string
	Enabled      bool
	BackoffUntil *uint64
	LastAttempt  *uint64
	LeaseStarted *uint64
	CloudCleared bool
	Sections     map[string]GateSection
}

type SkipReason string

const (
	SkipSignedOut       SkipReason = "signed_out"
	SkipDisabled        SkipReason = "disabled"
	SkipBackoff         SkipReason = "backoff"
	SkipThrottled       SkipReason = "throttled"
	SkipBusy            SkipReason = "busy"
	SkipNotCloudCleared SkipReason = "not_cloud_cleared"
)

// Gate 判断一轮同步是否可以开始。
func Gate(state GateState, now uint64, trigger string, chosen bool, sections []string) (bool, SkipReason) {
	if state.AccountID == "" {
		return false, SkipSignedOut
	}
	if !state.Enabled {
		return false, SkipDisabled
	}
	if state.BackoffUntil != nil && *state.BackoffUntil > now {
		return false, SkipBackoff
	}
	forced := trigger != "active" || chosen
	anyDirty := false
	for _, section := range sections {
		if state.Sections[section].Dirty {
			anyDirty = true
			break
		}
	}
	if !forced && !Due(now, state.LastAttempt, anyDirty) {
		return false, SkipThrottled
	}
	if state.LeaseStarted != nil && *state.LeaseStarted <= now && now-*state.LeaseStarted < LeaseMillis {
		return false, SkipBusy
	}
	return true, ""
}

// DisableGate 判断能否在云端被清空的提示中关闭同步并保留本机。
func DisableGate(state GateState) (bool, SkipReason) {
	if state.AccountID == "" {
		return false, SkipSignedOut
	}
	if !state.Enabled {
		return false, SkipDisabled
	}
	if !state.CloudCleared {
		return false, SkipNotCloudCleared
	}
	return true, ""
}

var localOnlyFragments = [...]string{
	"incognito",
	"developer_options",
	"diagnostic_log",
	"contribute_audio",
	"english_online_candidates",
	"update_channel",
}

type Mode string

const (
	ModeNone     Mode = "none"
	ModeUpload   Mode = "upload"
	ModeDownload Mode = "download"
	ModeMerge    Mode = "merge"
)

type Choice string

const (
	ChoiceMerge    Choice = "merge"
	ChoiceUseCloud Choice = "use_cloud"
)

type Section string

const (
	SectionSettings   Section = "settings"
	SectionSkins      Section = "skins"
	SectionPhrases    Section = "phrases"
	SectionDictionary Section = "dictionary"
)

type SnapshotActivation string

const (
	SnapshotIdle    SnapshotActivation = "idle"
	SnapshotWaiting SnapshotActivation = "waiting"
	SnapshotLost    SnapshotActivation = "lost"
)

type SectionInput struct {
	Section     Section
	Cursor      *int64
	Dirty       bool
	BasePresent bool
	Cleared     bool
	Choice      *Choice
}

type CloudProbe struct {
	Revision      int64
	HasData       bool
	ResetAndEmpty bool
}

type LocalProbe struct {
	HasData       bool
	ContentDirty  bool
	UploadBlocked bool
	Activation    SnapshotActivation
}

type ChoiceReason string

const (
	ChoiceFirstRun     ChoiceReason = "first_run"
	ChoiceCloudCleared ChoiceReason = "cloud_cleared"
)

type SectionDecision struct {
	Mode           Mode
	AwaitingChoice bool
	ChoiceReason   *ChoiceReason
}

type CommitDecision struct {
	ClearDirty      bool
	MarkDirty       bool
	ResetCleared    bool
	ClearActivation bool
}

// CommitDecisionFor 计算分类完成后应如何推进状态标记。
func CommitDecisionFor(section Section, mode Mode, awaitingChoice bool, activation SnapshotActivation) CommitDecision {
	dictionary := section == SectionDictionary
	return CommitDecision{
		ClearDirty:      !(dictionary && (mode == ModeDownload || mode == ModeMerge)),
		MarkDirty:       dictionary && mode == ModeMerge,
		ResetCleared:    awaitingChoice,
		ClearActivation: dictionary && mode != ModeDownload && activation != SnapshotWaiting,
	}
}

// ConflictRetry 报告 PUT 遇到 CAS 冲突后是否还能重新拉取并按合并重试。
func ConflictRetry(retries uint32, status *uint16, code *string) bool {
	return retries < MaxConflictRetries && IsConflict(status, code)
}

// DecideSection 在云端和本机探针都读完后决定这一类的模式。
func DecideSection(input SectionInput, cloud CloudProbe, local LocalProbe) (SectionDecision, bool) {
	changed := CloudChanged(input.Cursor, cloud.Revision)
	clearedNow := false
	if input.Section == SectionDictionary {
		clearedNow = input.Cursor != nil && changed && cloud.ResetAndEmpty
	} else {
		clearedNow = CloudCleared(input.BasePresent, input.Cursor, cloud.Revision, !cloud.HasData)
	}
	awaiting := input.Cleared || clearedNow
	if input.Cursor != nil && !awaiting {
		if input.Section == SectionDictionary && local.Activation == SnapshotLost {
			if local.HasData {
				return SectionDecision{Mode: ModeMerge}, true
			}
			return SectionDecision{Mode: ModeDownload}, true
		}
		return SectionDecision{Mode: Incremental(changed, input.Dirty || local.ContentDirty)}, true
	}
	reason := ChoiceFirstRun
	if awaiting {
		reason = ChoiceCloudCleared
	}
	if !cloud.HasData && !awaiting {
		if local.HasData {
			return SectionDecision{Mode: ModeUpload}, true
		}
		return SectionDecision{Mode: ModeNone}, true
	}
	if input.Choice == nil {
		return SectionDecision{ChoiceReason: &reason}, false
	}
	choice := *input.Choice
	if choice == ChoiceUseCloud && UseCloudProtected(cloud.Revision, cloud.HasData, local.HasData) {
		choice = ChoiceMerge
	}
	var mode Mode
	if input.Section == SectionDictionary {
		mode, _ = DictionaryFirstRun(true, local.HasData, &choice)
	} else {
		mode, _ = FirstRun(true, &choice)
	}
	return SectionDecision{Mode: mode, AwaitingChoice: awaiting}, true
}

func ValidTrigger(value string) bool {
	switch value {
	case "active", "enable", "choice", "manual":
		return true
	default:
		return false
	}
}

func ValidChoice(value string) bool {
	switch value {
	case string(ChoiceMerge), string(ChoiceUseCloud), "disable":
		return true
	default:
		return false
	}
}

func FirstRun(cloudHasData bool, choice *Choice) (Mode, bool) {
	if !cloudHasData {
		return ModeUpload, true
	}
	if choice == nil {
		return ModeNone, false
	}
	if *choice == ChoiceMerge {
		return ModeMerge, true
	}
	return ModeDownload, true
}

func Incremental(cloudChanged, localDirty bool) Mode {
	switch {
	case cloudChanged && localDirty:
		return ModeMerge
	case cloudChanged:
		return ModeDownload
	case localDirty:
		return ModeUpload
	default:
		return ModeNone
	}
}

func CloudChanged(cursor *int64, revision int64) bool {
	return cursor == nil || *cursor != revision
}

func Due(nowMillis uint64, lastAttempt *uint64, anyDirty bool) bool {
	if lastAttempt == nil || *lastAttempt > nowMillis {
		return true
	}
	elapsed := nowMillis - *lastAttempt
	return elapsed >= ThrottleMillis || anyDirty && elapsed >= DirtyDebounceMillis
}

func StallDuration(rounds uint32) time.Duration {
	if rounds == 0 {
		rounds = 1
	}
	shift := rounds - 1
	if shift > 16 {
		shift = 16
	}
	millis := StallBaseMillis << shift
	if millis > MaxStallMillis {
		millis = MaxStallMillis
	}
	return time.Duration(millis) * time.Millisecond
}

func PromptDue(nowMillis uint64, promptedAt *uint64, force bool) bool {
	if promptedAt == nil || force || *promptedAt > nowMillis {
		return true
	}
	return nowMillis-*promptedAt >= ThrottleMillis
}

func UseCloudProtected(cloudRevision int64, cloudHasData, localHasData bool) bool {
	return (cloudRevision == 0 || !cloudHasData) && localHasData
}

func CloudCleared(basePresent bool, cursor *int64, revision int64, cloudEmpty bool) bool {
	return basePresent && cursor != nil && *cursor != revision && cloudEmpty
}

func DictionaryFirstRun(cloudHasData, localHasWords bool, choice *Choice) (Mode, bool) {
	mode, ok := FirstRun(cloudHasData, choice)
	if !ok {
		return ModeNone, false
	}
	if mode == ModeMerge && !localHasWords {
		return ModeDownload, true
	}
	return mode, true
}

func UploadBlocked(pendingQueueCount int, snapshotPending bool) bool {
	return pendingQueueCount > 0 || snapshotPending
}

// IsLocalOnly 报告设置键是否只对当前设备有意义。
func IsLocalOnly(key string) bool {
	for _, fragment := range localOnlyFragments {
		if strings.Contains(key, fragment) {
			return true
		}
	}
	return false
}

// FilterLocalOnly 原地移除不应上传的设备本地设置。
func FilterLocalOnly(settings map[string]prefs.AccountPreferenceValue) {
	for key := range settings {
		if IsLocalOnly(key) {
			delete(settings, key)
		}
	}
}

// FilterWithinSchema 原地只保留服务端字段表中的设置键。
func FilterWithinSchema(settings map[string]prefs.AccountPreferenceValue, schema account.PreferenceSchema) {
	for key := range settings {
		if _, ok := schema.Fields[key]; !ok {
			delete(settings, key)
		}
	}
}

// SettingsTypeMismatch 报告字段表中的设置值是否类型不匹配。服务端的
// number 字段允许本地整数值。
func SettingsTypeMismatch(settings map[string]prefs.AccountPreferenceValue, schema account.PreferenceSchema) bool {
	for key, value := range settings {
		field, ok := schema.Fields[key]
		if !ok {
			continue
		}
		if field.ValueType != value.Kind().String() && !(field.ValueType == "number" && value.Kind() == prefs.AccountPreferenceInteger) {
			return true
		}
	}
	return false
}

func PreferenceValueDigest(value prefs.AccountPreferenceValue) string {
	data, err := sjson.Marshal(value)
	if err != nil {
		return ""
	}
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

func PreferenceDigests(settings map[string]prefs.AccountPreferenceValue) map[string]string {
	digests := make(map[string]string, len(settings))
	for key, value := range settings {
		digests[key] = PreferenceValueDigest(value)
	}
	return digests
}

func MergeSettings(cloud, local map[string]prefs.AccountPreferenceValue, base map[string]string) map[string]prefs.AccountPreferenceValue {
	merged := make(map[string]prefs.AccountPreferenceValue, len(cloud)+len(local))
	for key, value := range cloud {
		merged[key] = value
	}
	for key, value := range local {
		digest := PreferenceValueDigest(value)
		if base == nil || base[key] != digest {
			merged[key] = value
		}
	}
	return merged
}

type LocalPhrase struct {
	ID   string
	Text string
}

func TextDigest(value string) string {
	digest := sha256.Sum256([]byte(value))
	return hex.EncodeToString(digest[:])
}

func TextDigests(values []string) map[string]struct{} {
	digests := make(map[string]struct{}, len(values))
	for _, value := range values {
		digests[TextDigest(value)] = struct{}{}
	}
	return digests
}

func PhrasesContentDirty(local []LocalPhrase, cloud []account.Phrase, base map[string]struct{}, unheld map[string]struct{}) bool {
	if base == nil {
		return false
	}
	side := phraseSide(local, cloud, unheld)
	if len(side) != len(base) {
		return true
	}
	for value := range side {
		if _, ok := base[TextDigest(value)]; !ok {
			return true
		}
	}
	return false
}

func MergePhrases(local []LocalPhrase, cloud []account.Phrase, base, unheld map[string]struct{}) []account.Phrase {
	cloudByText := make(map[string]account.Phrase, len(cloud))
	for _, phrase := range cloud {
		if _, exists := cloudByText[phrase.Text]; !exists {
			cloudByText[phrase.Text] = phrase
		}
	}
	inBase := func(value string) bool {
		if base == nil {
			return false
		}
		_, ok := base[TextDigest(value)]
		return ok
	}
	side := phraseSide(local, cloud, unheld)
	seen := make(map[string]struct{})
	merged := make([]account.Phrase, 0, len(local)+len(cloud))
	for _, phrase := range local {
		if _, exists := seen[phrase.Text]; exists {
			continue
		}
		seen[phrase.Text] = struct{}{}
		if cloudPhrase, exists := cloudByText[phrase.Text]; exists {
			merged = append(merged, cloudPhrase)
		} else if !inBase(phrase.Text) {
			merged = append(merged, account.Phrase{ID: phrase.ID, Text: phrase.Text})
		}
	}
	for _, phrase := range cloud {
		if _, exists := seen[phrase.Text]; exists {
			continue
		}
		seen[phrase.Text] = struct{}{}
		if _, present := side[phrase.Text]; present || !inBase(phrase.Text) {
			merged = append(merged, phrase)
		}
	}
	return merged
}

type PhraseLocalPlan struct {
	Add    []string
	Remove []string
}

type PhraseProblem string

const (
	PhraseOverLimit PhraseProblem = "phrases_over_limit"
	PhraseTooLarge  PhraseProblem = "phrases_too_large"
)

func (problem PhraseProblem) Error() string { return string(problem) }

const phraseIDAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"

// GeneratedPhraseID 生成服务端接受的 16 位常用语 ID。
func GeneratedPhraseID() string {
	value := uuid.NewV4()
	var id [16]byte
	for index := range id {
		id[index] = phraseIDAlphabet[int(value[index]&63)]
	}
	return string(id[:])
}

// RepairPhrases 清理合并后的常用语，使其重新符合服务端约束。
func RepairPhrases(phrases []account.Phrase, revision int64, newID func() string) ([]account.Phrase, error) {
	if newID == nil {
		newID = GeneratedPhraseID
	}
	texts := make(map[string]struct{}, len(phrases))
	ids := make(map[string]struct{}, len(phrases))
	repaired := make([]account.Phrase, 0, len(phrases))
	for _, phrase := range phrases {
		if phrase.Text == "" || strings.ContainsRune(phrase.Text, 0) || !text.IsBoundedUTF16(phrase.Text, 2000) {
			continue
		}
		if _, exists := texts[phrase.Text]; exists {
			continue
		}
		texts[phrase.Text] = struct{}{}
		if strings.ContainsFunc(phrase.Group, unicode.IsControl) || !text.IsBoundedUTF16(phrase.Group, 32) {
			phrase.Group = ""
		}
		for !account.ValidPhraseID(phrase.ID) {
			phrase.ID = newID()
		}
		for {
			if _, exists := ids[phrase.ID]; !exists {
				break
			}
			phrase.ID = newID()
		}
		ids[phrase.ID] = struct{}{}
		phrase.Position = int64(len(repaired))
		repaired = append(repaired, phrase)
	}
	if len(repaired) > 500 {
		return nil, PhraseOverLimit
	}
	if !account.ValidPhrases(repaired) {
		return nil, PhraseOverLimit
	}
	body, err := sjson.Marshal(account.Phrases{Revision: revision, Phrases: repaired})
	if err != nil || len(body) > 256*1024 {
		return nil, PhraseTooLarge
	}
	return repaired, nil
}

func PhraseLocalPlanFor(local []LocalPhrase, target []account.Phrase) PhraseLocalPlan {
	wanted := make(map[string]struct{}, len(target))
	for _, phrase := range target {
		wanted[phrase.Text] = struct{}{}
	}
	present := make(map[string]struct{}, len(local))
	for _, phrase := range local {
		present[phrase.Text] = struct{}{}
	}
	added := make(map[string]struct{})
	plan := PhraseLocalPlan{}
	for _, phrase := range target {
		if _, ok := present[phrase.Text]; ok {
			continue
		}
		if _, ok := added[phrase.Text]; ok {
			continue
		}
		added[phrase.Text] = struct{}{}
		plan.Add = append(plan.Add, phrase.Text)
	}
	for _, phrase := range local {
		if _, ok := wanted[phrase.Text]; !ok {
			plan.Remove = append(plan.Remove, phrase.ID)
		}
	}
	return plan
}

func PhraseTextValid(value string) bool {
	return value != "" && text.IsBoundedUTF16(value, 2000)
}

// DictionaryWord 是云端快照中个人词条的最小形状。
type DictionaryWord struct {
	Kind   string
	Key    string
	Value  string
	Weight int64
}

// PersonalImportWeight 将云端词条权重收敛到新词导入允许的范围。
func PersonalImportWeight(weight int64) int64 {
	if weight < 1 {
		return 1
	}
	if weight > MaxPersonalImportWeight {
		return MaxPersonalImportWeight
	}
	return weight
}

// PersonalWordIdentity 生成个人词库使用的长度前缀身份，权重不参与身份。
func PersonalWordIdentity(kind, key, value string) string {
	return fmt.Sprintf("%s:%d:%s%s", kind, len(key), key, value)
}

// PersonalKind 将快照词种归一化为本地个人词库接受的名称。
func PersonalKind(kind string) (string, bool) {
	switch kind {
	case "pinyin", "wubi", "wubi98", "english":
		return kind, true
	case "quick", "quick_phrase", "quickPhrase":
		return "quickPhrase", true
	case "wubixsj":
		return "", false
	default:
		return "", false
	}
}

// BatchWords 丢弃不支持、空键值和重复词条，并按批大小切分剩余词条。
// 批大小为零时按一处理。
func BatchWords(words []DictionaryWord, size int) [][]DictionaryWord {
	if size < 1 {
		size = 1
	}
	seen := make(map[string]struct{}, len(words))
	result := make([][]DictionaryWord, 0, (len(words)+size-1)/size)
	current := make([]DictionaryWord, 0, min(size, len(words)))
	for _, word := range words {
		kind, ok := PersonalKind(word.Kind)
		if !ok || word.Key == "" || word.Value == "" {
			continue
		}
		identity := kind + "\x00" + word.Key + "\x00" + word.Value
		if _, exists := seen[identity]; exists {
			continue
		}
		seen[identity] = struct{}{}
		word.Kind = kind
		current = append(current, word)
		if len(current) == size {
			result = append(result, current)
			current = make([]DictionaryWord, 0, size)
		}
	}
	if len(current) > 0 {
		result = append(result, current)
	}
	return result
}

const (
	networkMessage             = "网络不可用，稍后自动重试"
	signedOutMessage           = "登录已失效，请重新登录后再同步"
	busyMessage                = "云端暂时繁忙，稍后自动重试"
	phrasesOverLimitMessage    = "常用语超出云端限制（最多 500 条，每条最多 2000 字），常用语没有同步"
	phrasesTooLargeMessage     = "常用语超出云端 256 KiB 的大小限制，常用语没有同步"
	schemaTypeMismatchMessage  = "有设置项的类型与云端字段表不符，设置没有同步"
	settingsTooLargeMessage    = "设置超出云端的大小限制，设置没有同步"
	settingsStorageMessage     = "设置同步失败，稍后自动重试"
	phrasesStorageMessage      = "常用语同步失败，稍后自动重试"
	dictionaryStorageMessage   = "词库同步失败，稍后自动重试"
	dictionaryMergePendingMsg  = "云端的词还在排队导入本机，用过键盘以后会接着同步"
	dictionaryMergeRejectedMsg = "云端词库里有本机导入不了的词，为了不从云端删掉它们，词库暂停同步"
	dictionaryMergeBlockedMsg  = "个人词库里有没保存成功的修改，处理以后词库才会接着同步"
	defaultLocalFailureMessage = "同步失败，稍后自动重试"
)

// IsConflict 判断服务端是否报告了同步 CAS 冲突。
func IsConflict(status *uint16, code *string) bool {
	return status != nil && *status == 409 && code != nil && *code == "revision_conflict"
}

// FailureMessage 将账号请求失败转换成云同步状态行文案。返回 nil 表示这一轮
// 因账号代次变化而作废，不应写入同步状态。
func FailureMessage(failure account.Failure) *string {
	code := ""
	if failure.ServerCode != nil {
		code = *failure.ServerCode
	}
	if failure.Status == nil {
		if failure.Err == account.Cancelled {
			return nil
		}
		if failure.Err == account.Unauthorized {
			return stringPointer(signedOutMessage)
		}
		return stringPointer(networkMessage)
	}
	status := *failure.Status
	if status == 401 {
		return stringPointer(signedOutMessage)
	}
	if status == 503 && (code == "provider_disabled" || code == "service_disabled") {
		return stringPointer("云同步暂时不可用")
	}
	switch code {
	case "invalid_dictionary_snapshot", "invalid_dictionary_entry":
		return stringPointer("词库里有云端暂不支持的词条，词库没有同步（" + code + "）")
	case "dictionary_limit":
		return stringPointer("云端词库最多保存 10 万条，词库没有同步")
	case "snapshot_too_large":
		return stringPointer("词库太大，无法同步到云端")
	case "invalid_preference_field", "invalid_preferences":
		return stringPointer("有设置项云端不认识，设置没有同步（" + code + "）")
	case "invalid_phrases":
		return stringPointer(phrasesOverLimitMessage)
	case "account_banned":
		return stringPointer("账号已被停用，无法同步")
	case "rate_limit_exceeded":
		return stringPointer("同步太频繁，稍后自动重试")
	case "snapshot_restore_busy", "engine_unavailable", "auth_unavailable", "dictionary_timeout":
		return stringPointer(busyMessage)
	}
	if status == 429 || status >= 500 {
		return stringPointer(fmt.Sprintf("%s（HTTP %d）", busyMessage, status))
	}
	if code != "" {
		return stringPointer(fmt.Sprintf("同步失败（HTTP %d %s）", status, code))
	}
	return stringPointer(fmt.Sprintf("同步失败（HTTP %d）", status))
}

// LocalMessage 将本机云同步失败原因转换为用户文案。
func LocalMessage(reason string) string {
	switch reason {
	case "phrases_over_limit":
		return phrasesOverLimitMessage
	case "phrases_too_large":
		return phrasesTooLargeMessage
	case "schema_type_mismatch":
		return schemaTypeMismatchMessage
	case "settings_too_large":
		return settingsTooLargeMessage
	case "invalid_response":
		return busyMessage
	case "settings_storage":
		return settingsStorageMessage
	case "phrases_storage":
		return phrasesStorageMessage
	case "dictionary_storage":
		return dictionaryStorageMessage
	case "dictionary_merge_pending":
		return dictionaryMergePendingMsg
	case "dictionary_merge_rejected":
		return dictionaryMergeRejectedMsg
	case "dictionary_merge_blocked":
		return dictionaryMergeBlockedMsg
	default:
		return defaultLocalFailureMessage
	}
}

func stringPointer(value string) *string { return &value }

func phraseSide(local []LocalPhrase, cloud []account.Phrase, unheld map[string]struct{}) map[string]struct{} {
	side := make(map[string]struct{}, len(local)+len(unheld))
	for _, phrase := range local {
		side[phrase.Text] = struct{}{}
	}
	for _, phrase := range cloud {
		if _, ok := unheld[TextDigest(phrase.Text)]; ok {
			side[phrase.Text] = struct{}{}
		}
	}
	return side
}

// SkinBudget 返回皮肤库在偏好文档中可以占用的字节数。文档中的键和值
// 还需要为 JSON 的键名、引号和冒号预留固定开销。
func SkinBudget(otherDocumentBytes int) int {
	overhead := len(SkinLibraryKey) + 8
	budget := SkinDocumentLimitBytes - otherDocumentBytes - overhead
	if budget < 0 {
		budget = 0
	}
	if budget > SkinFieldLimitBytes {
		budget = SkinFieldLimitBytes
	}
	return budget
}

func skinLibraryItems(library string) ([]any, bool) {
	value, err := serde.ParseValue([]byte(library))
	if err != nil {
		return nil, false
	}
	items, ok := value.([]any)
	return items, ok
}

// SkinLibraryReadable 报告皮肤库是否为 JSON 数组。
func SkinLibraryReadable(library string) bool {
	_, ok := skinLibraryItems(library)
	return ok
}

func skinUpdatedAt(item any) uint64 {
	object, ok := item.(map[string]any)
	if !ok {
		return 0
	}
	value, ok := object["updated_at"]
	if !ok {
		return 0
	}
	switch value := value.(type) {
	case uint64:
		return value
	case uint32:
		return uint64(value)
	case uint:
		return uint64(value)
	case uint16:
		return uint64(value)
	case uint8:
		return uint64(value)
	default:
		return 0
	}
}

// TrimSkinLibrary 按更新时间从新到旧保留能放入预算的设计。返回裁剪后的
// JSON、原始数量和保留数量；输入不是 JSON 数组时返回 false。
func TrimSkinLibrary(library string, budget int) (trimmed string, total, kept int, ok bool) {
	items, ok := skinLibraryItems(library)
	if !ok {
		return "", 0, 0, false
	}
	total = len(items)
	slices.SortStableFunc(items, func(left, right any) int {
		leftAt, rightAt := skinUpdatedAt(left), skinUpdatedAt(right)
		switch {
		case leftAt > rightAt:
			return -1
		case leftAt < rightAt:
			return 1
		default:
			return 0
		}
	})
	selected := make([]any, 0, len(items))
	used := 2
	for _, item := range items {
		encoded, err := sjson.Marshal(item)
		if err != nil {
			return "", 0, 0, false
		}
		size := len(encoded)
		if len(selected) > 0 {
			size++
		}
		if used+size > budget {
			break
		}
		used += size
		selected = append(selected, item)
	}
	encoded, err := sjson.Marshal(selected)
	if err != nil {
		return "", 0, 0, false
	}
	return string(encoded), total, len(selected), true
}

func skinID(item any) (string, bool) {
	object, ok := item.(map[string]any)
	if !ok {
		return "", false
	}
	id, ok := object["id"].(string)
	return id, ok
}

// MergeSkinLibraries 按字符串 id 合并两份皮肤库。同一 id 的更新时间较晚
// 者胜出，时间相同时保留本机项。输出顺序为本机项在前，云端独有项追加。
// 任一输入不是 JSON 数组时返回 false。
func MergeSkinLibraries(local, cloud string) (string, bool) {
	localItems, ok := skinLibraryItems(local)
	if !ok {
		return "", false
	}
	cloudItems, ok := skinLibraryItems(cloud)
	if !ok {
		return "", false
	}
	merged := make([]any, 0, len(localItems)+len(cloudItems))
	indices := make(map[string]int, len(localItems))
	for _, item := range localItems {
		id, ok := skinID(item)
		if !ok {
			continue
		}
		if _, exists := indices[id]; exists {
			continue
		}
		indices[id] = len(merged)
		merged = append(merged, item)
	}
	for _, item := range cloudItems {
		id, ok := skinID(item)
		if !ok {
			continue
		}
		position, exists := indices[id]
		if !exists {
			indices[id] = len(merged)
			merged = append(merged, item)
			continue
		}
		if skinUpdatedAt(item) > skinUpdatedAt(merged[position]) {
			merged[position] = item
		}
	}
	encoded, err := sjson.Marshal(merged)
	if err != nil {
		return "", false
	}
	return string(encoded), true
}
