package personal

import (
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"
	"unicode"

	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"uuid"
)

const (
	maxStateBytes     = 8 << 20
	maxRequests       = 160
	maxActiveRequests = 128
	maxPageEntries    = 100
	maxQueryBytes     = 256
	maxSourceBytes    = 512
	maxAlreadyPresent = 1024
)

var (
	ErrUnavailable    = errors.New("personal_dictionary_unavailable")
	ErrInvalidState   = errors.New("personal_dictionary_invalid_state")
	ErrBusy           = errors.New("personal_dictionary_busy")
	ErrTooMany        = errors.New("personal_dictionary_too_many_requests")
	ErrConflict       = errors.New("personal_dictionary_conflict")
	ErrInvalidRequest = errors.New("personal_dictionary_invalid_request")
)

// Word 是个人词库 sync.json 中的词条形状。
type Word struct {
	_      sjson.DenyUnknownFields
	Kind   string `json:"kind"`
	Key    string `json:"key"`
	Value  string `json:"value"`
	Weight int64  `json:"weight"`
}

// Identity 与 Rust PersonalWord::identity 保持一致。
func (w Word) Identity() string {
	return fmt.Sprintf("%s:%d:%s%s", w.Kind, len(w.Key), w.Key, w.Value)
}

type Request struct {
	_  sjson.DenyUnknownFields
	ID string `json:"id"`
	// Previous 与 Replacement 在 Rust 里是没有 skip 的 `Option`，缺席要写成 null，不能用 omitzero。
	Previous    *Word  `json:"previous"`
	Replacement *Word  `json:"replacement"`
	Status      string `json:"status"`
	Error       string `json:"error,omitzero"`
	CreatedAt   string `json:"createdAt,omitzero"`
}

type State struct {
	_                   sjson.DenyUnknownFields
	Version             uint32    `json:"version"`
	Requests            []Request `json:"requests"`
	Entries             []Word    `json:"entries"`
	HasMore             bool      `json:"hasMore"`
	SnapshotDate        string    `json:"snapshotDate,omitzero"`
	SnapshotError       string    `json:"snapshotError,omitzero"`
	PageOffset          uint32    `json:"pageOffset"`
	RequestedPageOffset uint32    `json:"requestedPageOffset"`
	RequestedKind       string    `json:"requestedKind,omitzero"`
	RequestedQuery      string    `json:"requestedQuery,omitzero"`
	PageKind            string    `json:"pageKind,omitzero"`
	PageQuery           string    `json:"pageQuery,omitzero"`
	SnapshotSource      string    `json:"snapshotSource,omitzero"`
	RefreshID           string    `json:"refreshId"`
	CompletedRefreshID  string    `json:"completedRefreshId,omitzero"`
	// AlreadyPresent 对应 Rust 的 `skip_serializing_if = "Vec::is_empty"`：空表不写，所以用 omitempty 而不是 omitzero。
	AlreadyPresent []string `json:"alreadyPresent,omitempty"`
}

func (s State) ActiveCount() int {
	active := 0
	for _, request := range s.Requests {
		if request.Status != "applied" {
			active++
		}
	}
	return active
}

// PendingCount 返回仍需 Engine 应用的请求数，失败请求保留给用户重试但不阻止只读刷新。
func (s State) PendingCount() int {
	pending := 0
	for _, request := range s.Requests {
		if request.Status == "pending" {
			pending++
		}
	}
	return pending
}

func (s State) PendingIdentities() (map[string]struct{}, map[string]struct{}) {
	pending := make(map[string]struct{})
	failed := make(map[string]struct{})
	for _, request := range s.Requests {
		target := pending
		if request.Status == "failed" {
			target = failed
		} else if request.Status != "pending" {
			continue
		}
		if request.Previous != nil {
			target[request.Previous.Identity()] = struct{}{}
		}
		if request.Replacement != nil {
			target[request.Replacement.Identity()] = struct{}{}
		}
	}
	return pending, failed
}

// Store 读写与 Rust PersonalDictionaryStore 相同的 PersonalDictionary/sync.json。
type Store struct {
	directory string
}

// RefreshPageReader 读取 Engine 当前确认的一页用户词条。它只用于没有待应用请求时刷新 sync.json。
type RefreshPageReader func(offset, limit uint32) ([]Word, bool, error)

type ApplyOutcome uint8

const (
	AppliedWritten ApplyOutcome = iota
	AppliedAlreadyPresent
)

type ApplyResult struct {
	Outcome ApplyOutcome
	Error   string
}

type ApplyBatch func([]Request) ([]ApplyResult, error)

func New(directory string) *Store { return &Store{directory: directory} }

// RequestPage 记录键盘下一次刷新个人词条页所需的游标和筛选条件，并返回更新后的共享状态。
func (s *Store) RequestPage(offset uint32, kind, query string) (State, error) {
	if offset > 1_000_000 || len(query) > maxQueryBytes || !pathtrust.IsAbs(s.directory) {
		return State{}, ErrInvalidRequest
	}
	var state State
	err := s.update(func(current *State) error {
		current.RequestedPageOffset = offset
		current.RequestedKind = kind
		current.RequestedQuery = query
		current.RefreshID = uuid.New().String()
		state = *current
		return nil
	})
	if err != nil {
		return State{}, err
	}
	return state, nil
}

func (s *Store) update(action func(*State) error) error {
	if action == nil || !pathtrust.IsAbs(s.directory) {
		return ErrInvalidRequest
	}
	if ok, err := storage.CreateDirectoryAndCheck(s.directory); err != nil || !ok {
		return ErrUnavailable
	}
	private, err := storage.OpenPrivateDirectory(s.directory)
	if err != nil {
		return ErrUnavailable
	}
	defer private.Close()
	lockFile, err := private.OpenLockFile("sync.lock")
	if err != nil {
		return ErrUnavailable
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return ErrBusy
	}
	defer lock.Release()
	state, err := readLocked(private)
	if err != nil {
		return err
	}
	before := state
	if err := action(&state); err != nil {
		return err
	}
	if !validState(state) {
		return ErrInvalidState
	}
	if reflect.DeepEqual(before, state) {
		return nil
	}
	return writeLocked(private, state)
}

func (s *Store) Read() (State, error) {
	if !pathtrust.IsAbs(s.directory) {
		return State{}, ErrInvalidRequest
	}
	if err := storage.RejectSymlink(s.directory); err != nil {
		return State{}, ErrUnavailable
	}
	info, err := os.Lstat(s.directory)
	if errors.Is(err, os.ErrNotExist) {
		return defaultState(), nil
	}
	if err != nil || !info.IsDir() {
		return State{}, ErrInvalidState
	}
	private, err := storage.OpenPrivateDirectory(s.directory)
	if err != nil {
		return State{}, ErrUnavailable
	}
	defer private.Close()
	lockFile, err := private.OpenLockFile("sync.lock")
	if err != nil {
		return State{}, ErrUnavailable
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return State{}, ErrBusy
	}
	defer lock.Release()
	return readLocked(private)
}

// RefreshPage 更新队列状态里缓存的用户词条页，不处理待应用请求。
// 调用方必须在有待应用请求时走完整同步入口，避免在没有维护租约的情况下改变 Engine。
func (s *Store) RefreshPage(readPage RefreshPageReader) (State, error) {
	if readPage == nil || !pathtrust.IsAbs(s.directory) {
		return State{}, ErrInvalidRequest
	}
	if ok, err := storage.CreateDirectoryAndCheck(s.directory); err != nil || !ok {
		return State{}, ErrUnavailable
	}
	private, err := storage.OpenPrivateDirectory(s.directory)
	if err != nil {
		return State{}, ErrUnavailable
	}
	defer private.Close()
	lockFile, err := private.OpenLockFile("sync.lock")
	if err != nil {
		return State{}, ErrUnavailable
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return State{}, ErrBusy
	}
	defer lock.Release()
	state, err := readLocked(private)
	if err != nil {
		return State{}, err
	}
	if state.PendingCount() > 0 || state.RequestedKind != "" || state.RequestedQuery != "" {
		return state, ErrBusy
	}
	before := state
	entries, more, err := readPage(state.RequestedPageOffset, maxPageEntries)
	if err != nil {
		return state, err
	}
	if len(entries) > maxPageEntries {
		return state, ErrInvalidState
	}
	state.Entries = entries
	state.HasMore = more
	state.PageOffset = state.RequestedPageOffset
	state.PageKind = ""
	state.PageQuery = ""
	state.SnapshotDate = "updated"
	state.SnapshotError = ""
	state.SnapshotSource = ""
	state.CompletedRefreshID = state.RefreshID
	if reflect.DeepEqual(before, state) {
		return state, nil
	}
	if err := writeLocked(private, state); err != nil {
		return State{}, err
	}
	return state, nil
}

// Synchronize 应用待处理请求并刷新缓存页。调用方在 apply 回调中持有 Engine 维护租约。
func (s *Store) Synchronize(apply ApplyBatch, readPage RefreshPageReader) (State, int, error) {
	if apply == nil || readPage == nil || !pathtrust.IsAbs(s.directory) {
		return State{}, 0, ErrInvalidRequest
	}
	if ok, err := storage.CreateDirectoryAndCheck(s.directory); err != nil || !ok {
		return State{}, 0, ErrUnavailable
	}
	private, err := storage.OpenPrivateDirectory(s.directory)
	if err != nil {
		return State{}, 0, ErrUnavailable
	}
	defer private.Close()
	lockFile, err := private.OpenLockFile("sync.lock")
	if err != nil {
		return State{}, 0, ErrUnavailable
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return State{}, 0, ErrBusy
	}
	defer lock.Release()
	state, err := readLocked(private)
	if err != nil {
		return State{}, 0, err
	}
	before := state
	pending := make([]int, 0, maxActiveRequests)
	for index, request := range state.Requests {
		if request.Status == "pending" {
			pending = append(pending, index)
		}
	}
	requests := make([]Request, len(pending))
	for index, requestIndex := range pending {
		requests[index] = state.Requests[requestIndex]
	}
	applied := 0
	if len(requests) > 0 {
		results, err := apply(requests)
		if err != nil {
			return State{}, 0, err
		}
		if len(results) != len(requests) {
			return State{}, 0, ErrInvalidState
		}
		for index, result := range results {
			request := &state.Requests[pending[index]]
			if result.Error != "" {
				request.Status = "failed"
				request.Error = result.Error
				continue
			}
			request.Status = "applied"
			request.Error = ""
			if result.Outcome == AppliedWritten {
				applied++
			}
			if result.Outcome == AppliedAlreadyPresent && request.Replacement != nil {
				identity := request.Replacement.Identity()
				if !containsString(state.AlreadyPresent, identity) {
					if len(state.AlreadyPresent) >= maxAlreadyPresent {
						state.AlreadyPresent = state.AlreadyPresent[1:]
					}
					state.AlreadyPresent = append(state.AlreadyPresent, identity)
				}
			}
		}
	}
	if state.PendingCount() == 0 {
		state.CompletedRefreshID = state.RefreshID
	}
	entries, more, err := readPage(state.RequestedPageOffset, maxPageEntries)
	if err != nil {
		state.SnapshotError = trimError(err.Error())
		state.SnapshotSource = ""
	} else if len(entries) > maxPageEntries {
		state.SnapshotError = "personal dictionary page is too large"
		state.SnapshotSource = ""
	} else {
		state.Entries = entries
		state.HasMore = more
		state.PageOffset = state.RequestedPageOffset
		state.PageKind = state.RequestedKind
		state.PageQuery = state.RequestedQuery
		state.SnapshotDate = "updated"
		state.SnapshotError = ""
		state.SnapshotSource = ""
	}
	if reflect.DeepEqual(before, state) {
		return state, applied, nil
	}
	if err := writeLocked(private, state); err != nil {
		return State{}, 0, err
	}
	return state, applied, nil
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func trimError(value string) string {
	if len(value) > 500 {
		return value[:500]
	}
	return value
}

// EnqueueImport 以 Rust 的批量导入规则追加最多 128 个词条，并在锁内重新检查容量和冲突。
func (s *Store) EnqueueImport(words []Word, idPrefix string) error {
	if !pathtrust.IsAbs(s.directory) || len(words) == 0 || len(words) > maxActiveRequests || !validIdentifier(idPrefix) {
		return ErrInvalidRequest
	}
	if ok, err := storage.CreateDirectoryAndCheck(s.directory); err != nil || !ok {
		return ErrUnavailable
	}
	private, err := storage.OpenPrivateDirectory(s.directory)
	if err != nil {
		return ErrUnavailable
	}
	defer private.Close()
	lockFile, err := private.OpenLockFile("sync.lock")
	if err != nil {
		return ErrUnavailable
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return ErrBusy
	}
	defer lock.Release()
	state, err := readLocked(private)
	if err != nil {
		return err
	}
	if state.ActiveCount()+len(words) > maxActiveRequests {
		return ErrTooMany
	}
	pending, failed := state.PendingIdentities()
	identities := make(map[string]struct{}, len(words))
	for _, word := range words {
		if !validWord(word) {
			return ErrInvalidRequest
		}
		identity := word.Identity()
		if _, duplicate := identities[identity]; duplicate {
			return ErrInvalidRequest
		}
		identities[identity] = struct{}{}
		if _, conflict := pending[identity]; conflict {
			return ErrConflict
		}
		if _, conflict := failed[identity]; conflict {
			return ErrConflict
		}
	}
	pruneAppliedHistory(&state)
	for index, word := range words {
		state.Requests = append(state.Requests, Request{
			ID: fmt.Sprintf("%s-%d", idPrefix, index), Replacement: &word, Status: "pending",
		})
	}
	state.RefreshID = uuid.New().String()
	return writeLocked(private, state)
}

// Enqueue 追加一个个人词库增删请求。previous 为空表示加入，replacement 为空表示删除。
func (s *Store) Enqueue(previous, replacement *Word, id string) error {
	if !pathtrust.IsAbs(s.directory) || !validIdentifier(id) || previous == nil && replacement == nil || previous != nil && !validWord(*previous) || replacement != nil && !validWord(*replacement) {
		return ErrInvalidRequest
	}
	if ok, err := storage.CreateDirectoryAndCheck(s.directory); err != nil || !ok {
		return ErrUnavailable
	}
	private, err := storage.OpenPrivateDirectory(s.directory)
	if err != nil {
		return ErrUnavailable
	}
	defer private.Close()
	lockFile, err := private.OpenLockFile("sync.lock")
	if err != nil {
		return ErrUnavailable
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return ErrBusy
	}
	defer lock.Release()
	state, err := readLocked(private)
	if err != nil {
		return err
	}
	if state.ActiveCount() >= maxActiveRequests {
		return ErrTooMany
	}
	pending, _ := state.PendingIdentities()
	if previous != nil {
		if _, conflict := pending[previous.Identity()]; conflict {
			return ErrConflict
		}
	}
	if replacement != nil {
		if _, conflict := pending[replacement.Identity()]; conflict {
			return ErrConflict
		}
	}
	pruneAppliedHistory(&state)
	state.Requests = append(state.Requests, Request{ID: id, Previous: previous, Replacement: replacement, Status: "pending"})
	state.RefreshID = uuid.New().String()
	return writeLocked(private, state)
}

// AcknowledgeAlreadyPresent 删除宿主已经记录到其他持久状态里的回执。
func (s *Store) AcknowledgeAlreadyPresent(identities map[string]struct{}) error {
	if len(identities) == 0 {
		return nil
	}
	if !pathtrust.IsAbs(s.directory) {
		return ErrInvalidRequest
	}
	if ok, err := storage.CreateDirectoryAndCheck(s.directory); err != nil || !ok {
		return ErrUnavailable
	}
	private, err := storage.OpenPrivateDirectory(s.directory)
	if err != nil {
		return ErrUnavailable
	}
	defer private.Close()
	lockFile, err := private.OpenLockFile("sync.lock")
	if err != nil {
		return ErrUnavailable
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return ErrBusy
	}
	defer lock.Release()
	state, err := readLocked(private)
	if err != nil {
		return err
	}
	kept := state.AlreadyPresent[:0]
	changed := false
	for _, identity := range state.AlreadyPresent {
		if _, acknowledged := identities[identity]; acknowledged {
			changed = true
			continue
		}
		kept = append(kept, identity)
	}
	if !changed {
		return nil
	}
	state.AlreadyPresent = kept
	return writeLocked(private, state)
}

// Retry 将指定的失败请求重新置为 pending。请求不存在或已经不是失败状态时保持原状态。
func (s *Store) Retry(id string) error {
	return s.update(func(state *State) error {
		index := -1
		for i, request := range state.Requests {
			if request.ID == id && request.Status == "failed" {
				index = i
				break
			}
		}
		if index < 0 {
			return nil
		}
		identities := make(map[string]struct{}, 2)
		if request := state.Requests[index]; request.Previous != nil {
			identities[request.Previous.Identity()] = struct{}{}
		}
		if request := state.Requests[index]; request.Replacement != nil {
			identities[request.Replacement.Identity()] = struct{}{}
		}
		pending, _ := state.PendingIdentities()
		for identity := range identities {
			if _, conflict := pending[identity]; conflict {
				return ErrConflict
			}
		}
		state.Requests[index].Status = "pending"
		state.Requests[index].Error = ""
		state.RefreshID = uuid.New().String()
		return nil
	})
}

// DismissFailure 删除指定的失败请求。请求不存在或已经不是失败状态时保持原状态。
func (s *Store) DismissFailure(id string) error {
	return s.update(func(state *State) error {
		filtered := state.Requests[:0]
		for _, request := range state.Requests {
			if request.ID == id && request.Status == "failed" {
				continue
			}
			filtered = append(filtered, request)
		}
		state.Requests = filtered
		return nil
	})
}

func defaultState() State {
	return State{Version: 1, Requests: []Request{}, Entries: []Word{}, RefreshID: uuid.New().String(), AlreadyPresent: []string{}}
}

func readLocked(directory *storage.Directory) (State, error) {
	file, err := directory.OpenFile("sync.json")
	if errors.Is(err, os.ErrNotExist) {
		return defaultState(), nil
	}
	if err != nil {
		return State{}, ErrInvalidState
	}
	defer file.Close()
	data, err := boundedRead(file, maxStateBytes)
	if err != nil {
		return State{}, ErrInvalidState
	}
	var state State
	if err := sjson.Unmarshal(data, &state); err != nil || !validState(state) {
		return State{}, ErrInvalidState
	}
	return state, nil
}

func writeLocked(directory *storage.Directory, state State) error {
	data, err := sjson.Marshal(state)
	if err != nil || len(data) > maxStateBytes {
		return ErrInvalidState
	}
	if err := directory.WriteFile("sync.json", data); err != nil {
		return ErrUnavailable
	}
	return nil
}

func boundedRead(file *os.File, maximum int) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(file, int64(maximum)+1))
	if err != nil || len(data) > maximum {
		return nil, errors.New("bounded personal dictionary state")
	}
	return data, nil
}

func validState(state State) bool {
	if state.Version != 1 || len(state.Requests) > maxRequests || len(state.Entries) > maxPageEntries || state.PageOffset > 1_000_000 || state.RequestedPageOffset > 1_000_000 || len(state.RequestedQuery) > maxQueryBytes || len(state.PageQuery) > maxQueryBytes || (state.SnapshotSource != "" && len(state.SnapshotSource) > maxSourceBytes) || state.RefreshID == "" || len(state.AlreadyPresent) > maxAlreadyPresent {
		return false
	}
	ids := make(map[string]struct{}, len(state.Requests))
	for _, request := range state.Requests {
		if request.ID == "" || !idsInsert(ids, request.ID) || (request.Previous == nil && request.Replacement == nil) || (request.Status != "pending" && request.Status != "applied" && request.Status != "failed") {
			return false
		}
		if request.Previous != nil && !validWord(*request.Previous) || request.Replacement != nil && !validWord(*request.Replacement) {
			return false
		}
	}
	for _, word := range state.Entries {
		if !validWord(word) {
			return false
		}
	}
	for _, identity := range state.AlreadyPresent {
		if identity == "" {
			return false
		}
	}
	return true
}

func idsInsert(ids map[string]struct{}, id string) bool {
	if _, exists := ids[id]; exists {
		return false
	}
	ids[id] = struct{}{}
	return true
}

func validWord(word Word) bool {
	if word.Value == "" || len(word.Value) > 1024 || word.Weight < 0 {
		return false
	}
	for _, char := range word.Value {
		if unicode.IsControl(char) && !(word.Kind == "quickPhrase" && (char == '\n' || char == '\t')) {
			return false
		}
	}
	if word.Key == "" {
		return false
	}
	switch word.Kind {
	case "pinyin":
		return len(word.Key) <= 512 && codeBytesOnly(word.Key, true)
	case "cantonese":
		return len(word.Key) <= 512 && cantoneseCode(word.Key)
	case "wubi", "wubi98", "wubixsj":
		return len(word.Key) <= 4 && lowercaseASCII(word.Key)
	case "quickPhrase":
		return len(word.Key) <= 32 && quickPhraseTransportCode(word.Key)
	case "english":
		if len(word.Key) > 64 {
			return false
		}
		for _, char := range word.Key {
			if (char < 'a' || char > 'z') && (char < 'A' || char > 'Z') && char != '-' && char != '\'' {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func codeBytesOnly(value string, allowSpace bool) bool {
	for _, char := range value {
		if char >= 'a' && char <= 'z' || char == '\'' || allowSpace && char == ' ' {
			continue
		}
		return false
	}
	return true
}

func cantoneseCode(value string) bool {
	hasLetter := false
	for _, char := range value {
		if char >= 'a' && char <= 'z' {
			hasLetter = true
			continue
		}
		if char >= '1' && char <= '6' || char == ' ' || char == '\'' {
			continue
		}
		return false
	}
	return hasLetter
}

func lowercaseASCII(value string) bool {
	for _, char := range value {
		if char < 'a' || char > 'z' {
			return false
		}
	}
	return true
}

func quickPhraseTransportCode(value string) bool {
	for _, char := range value {
		if char >= 'a' && char <= 'z' || char >= '0' && char <= '9' {
			continue
		}
		return false
	}
	return true
}

func validIdentifier(value string) bool {
	if value == "" || len(value) > 120 || strings.IndexFunc(value, func(r rune) bool {
		return !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-')
	}) >= 0 {
		return false
	}
	return true
}

func pruneAppliedHistory(state *State) {
	kept := make(map[string]struct{}, 32)
	for index := len(state.Requests) - 1; index >= 0 && len(kept) < 32; index-- {
		if state.Requests[index].Status == "applied" {
			kept[state.Requests[index].ID] = struct{}{}
		}
	}
	filtered := state.Requests[:0]
	for _, request := range state.Requests {
		if request.Status != "applied" {
			filtered = append(filtered, request)
			continue
		}
		if _, ok := kept[request.ID]; ok {
			filtered = append(filtered, request)
		}
	}
	state.Requests = filtered
}
