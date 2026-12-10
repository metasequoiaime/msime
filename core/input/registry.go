// SPDX-License-Identifier: GPL-3.0-only

// Package input 持有 Go core 的输入会话生命周期，并把按键操作交给 libmsime_engine。
package input

import (
	"encoding/json"
	"errors"
	"sync"

	"msime/core/base/sjson"
	"msime/core/input/smartpunct"
	msimeengine "msime/engine-go"
)

// SmartPunctuationSettings 是宿主当前偏好的智能标点开关和顿号键来源。
type SmartPunctuationSettings = smartpunct.Settings

type smartPunctuationArmRequest struct {
	sjson.DenyUnknownFields
	ASCII            uint8  `json:"ascii"`
	Commit           string `json:"commit"`
	TimestampMillis  uint64 `json:"timestamp_ms"`
	EditorGeneration uint64 `json:"editor_generation"`
	AutoClosedPair   bool   `json:"auto_closed_pair"`
}

type smartPunctuationRepeatSnapshot struct {
	ASCII            uint8  `json:"ascii"`
	Committed        string `json:"committed"`
	TimestampMillis  uint64 `json:"timestamp_ms"`
	EditorGeneration uint64 `json:"editor_generation"`
}

type smartPunctuationSpaceSnapshot struct {
	Chinese          string `json:"chinese"`
	ASCII            uint8  `json:"ascii"`
	EditorGeneration uint64 `json:"editor_generation"`
}

type smartPunctuationDecideRequest struct {
	sjson.DenyUnknownFields
	Character        uint8                           `json:"character"`
	Preceding        *string                         `json:"preceding"`
	TimestampMillis  uint64                          `json:"timestamp_ms"`
	EditorGeneration uint64                          `json:"editor_generation"`
	Repeat           *smartPunctuationRepeatSnapshot `json:"repeat"`
	Space            *smartPunctuationSpaceSnapshot  `json:"space"`
}

// ErrUnknownSession 表示调用引用了不存在的会话编号。
var ErrUnknownSession = errors.New("input: unknown session")

// ErrClosed 表示会话已经成功关闭。
var ErrClosed = errors.New("input: session is closed")

// Session 是 Go core 使用的输入会话边界。具体实现由 engine-go 绑定提供，数据库和组字算法仍在 libmsime_engine 内。
type Session interface {
	Close() error
	Reload([]byte) error
	SetTables([]byte) error
	Key(msimeengine.KeyEvent) (msimeengine.InputResult, error)
	Command(msimeengine.InputCommand) (msimeengine.InputResult, error)
	Select(uint64, uint32, msimeengine.InputSelectOp, int32) (msimeengine.InputResult, error)
	SelectEdge(uint64, uint32, msimeengine.Edge) (msimeengine.InputResult, error)
	View() (msimeengine.InputView, error)
	Candidate(uint64, uint32) (msimeengine.InputCandidate, error)
	ViewJSON() (json.RawMessage, error)
	CandidatesJSON(uint32, uint32) (json.RawMessage, error)
	SetMode(msimeengine.InputMode, int64) (int64, error)
	Focus(msimeengine.Field) (msimeengine.InputResult, error)
	ResetCache() error
	TakeEvents() (json.RawMessage, error)
	SetKeyGeometry([]byte) error
	GridKey(rune, msimeengine.GridKeyOp) (msimeengine.InputResult, error)
	NineKey(msimeengine.NineKeyOp, uint64, uint32, []byte) (msimeengine.InputResult, error)
	BalancePaired(string) (msimeengine.InputResult, error)
	TypingEffect(uint32) (uint32, error)
}

// OnlineSession 是输入会话的可选在线能力。基础 Session 保持稳定，未实现在线 ABI 的测试替身和旧 Engine 不需要伪造这些方法。
type OnlineSession interface {
	PendingQuery(msimeengine.OnlineKind) (json.RawMessage, error)
	ApplyOnline(uint64, msimeengine.OnlineKind, []byte) (msimeengine.InputResult, error)
	ClearOnline(msimeengine.OnlineKind) (msimeengine.InputResult, error)
	SetAICredential([]byte) error
}

// SettledSession 是输入会话的可选停顿重排能力。
type SettledSession interface {
	StartSettled() (msimeengine.SettledResult, error)
	PollSettled(uint64, bool) (msimeengine.SettledResult, error)
	RerankSettled() (msimeengine.SettledResult, error)
}

// GlideSession 是输入会话的可选滑行能力。
type GlideSession interface {
	Glide([]byte) (msimeengine.InputResult, error)
}

// Factory 创建一个输入会话。实现必须复制或消费 hostJSON 后再返回，因为 Registry 不会保留调用方切片。
type Factory func(hostJSON []byte) (Session, error)

// TablesFactory 创建带 G5 表快照的输入会话。实现必须复制或消费两个 JSON 缓冲，因为 Registry 不会保留调用方切片。
type TablesFactory func(hostJSON, tablesJSON []byte) (Session, error)

type entry struct {
	mu       sync.Mutex
	session  Session
	hostJSON []byte
	closed   bool
}

// Registry 为每个输入会话分配进程内编号，并串行化操作和 Close。
// Close 失败时会话仍保留，调用方可以修复存储或宿主状态后重试。
type Registry struct {
	mu       sync.RWMutex
	factory  Factory
	tables   TablesFactory
	nextID   uint64
	sessions map[uint64]*entry
}

// NewRegistry 返回一个空的输入会话注册表。
func NewRegistry(factory Factory) *Registry {
	return NewRegistryWithFactories(factory, nil)
}

// NewRegistryWithFactories 支持有表快照和无表快照的会话共用编号空间。
func NewRegistryWithFactories(factory Factory, tables TablesFactory) *Registry {
	return &Registry{factory: factory, tables: tables, sessions: make(map[uint64]*entry)}
}

// NewRegistryWithTables 返回使用 G5 表快照创建会话的注册表。
func NewRegistryWithTables(factory TablesFactory) *Registry {
	return NewRegistryWithFactories(nil, factory)
}

// Open 创建会话并返回注册表编号。编号从 1 开始，0 保留为无效值。
func (r *Registry) Open(hostJSON []byte) (uint64, error) {
	if r == nil || r.factory == nil {
		return 0, errors.New("input: no session factory")
	}
	return r.open(hostJSON, func() (Session, error) {
		return r.factory(append([]byte(nil), hostJSON...))
	})
}

// OpenWithTables 创建带 G5 表快照的会话并返回注册表编号。
func (r *Registry) OpenWithTables(hostJSON, tablesJSON []byte) (uint64, error) {
	if r == nil || r.tables == nil {
		return 0, errors.New("input: no tables session factory")
	}
	return r.open(hostJSON, func() (Session, error) {
		return r.tables(append([]byte(nil), hostJSON...), append([]byte(nil), tablesJSON...))
	})
}

func (r *Registry) open(hostJSON []byte, create func() (Session, error)) (uint64, error) {
	session, err := create()
	if err != nil {
		return 0, err
	}
	if session == nil {
		return 0, errors.New("input: session factory returned nil")
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.nextID == ^uint64(0) {
		return 0, errors.New("input: session id exhausted")
	}
	r.nextID++
	id := r.nextID
	r.sessions[id] = &entry{session: session, hostJSON: append([]byte(nil), hostJSON...)}
	return id, nil
}

// HostJSON 返回创建会话时的宿主文档副本，旁路请求只用它定位共享状态目录。
func (r *Registry) HostJSON(id uint64) ([]byte, error) {
	entry, err := r.lookup(id)
	if err != nil {
		return nil, err
	}
	entry.mu.Lock()
	defer entry.mu.Unlock()
	if entry.closed {
		return nil, ErrClosed
	}
	return append([]byte(nil), entry.hostJSON...), nil
}

// Do 在指定会话上执行一个操作。操作完成前 Close 会等待，Close 失败时会话仍可继续使用。
func (r *Registry) Do(id uint64, fn func(Session) error) error {
	if fn == nil {
		return errors.New("input: nil session operation")
	}
	entry, err := r.lookup(id)
	if err != nil {
		return err
	}
	entry.mu.Lock()
	defer entry.mu.Unlock()
	if entry.closed {
		return ErrClosed
	}
	return fn(entry.session)
}

// Reload 更新指定会话的偏好文档。
func (r *Registry) Reload(id uint64, document []byte) error {
	return r.Do(id, func(session Session) error { return session.Reload(document) })
}

// SetTables 更新会话的 G5 表快照。
func (r *Registry) SetTables(id uint64, document []byte) error {
	return r.Do(id, func(session Session) error { return session.SetTables(document) })
}

// Key 派发一次按键。
func (r *Registry) Key(id uint64, event msimeengine.KeyEvent) (msimeengine.InputResult, error) {
	var result msimeengine.InputResult
	err := r.Do(id, func(session Session) error {
		var err error
		result, err = session.Key(event)
		return err
	})
	return result, err
}

// Command 派发一个会话命令。
func (r *Registry) Command(id uint64, command msimeengine.InputCommand) (msimeengine.InputResult, error) {
	var result msimeengine.InputResult
	err := r.Do(id, func(session Session) error {
		var err error
		result, err = session.Command(command)
		return err
	})
	return result, err
}

// Select 选择、固定或移除候选。
func (r *Registry) Select(id, generation uint64, index uint32, op msimeengine.InputSelectOp, position int32) (msimeengine.InputResult, error) {
	var result msimeengine.InputResult
	err := r.Do(id, func(session Session) error {
		var err error
		result, err = session.Select(generation, index, op, position)
		return err
	})
	return result, err
}

// SelectEdge 选择候选的首字或尾字。
func (r *Registry) SelectEdge(id, generation uint64, index uint32, edge msimeengine.Edge) (msimeengine.InputResult, error) {
	var result msimeengine.InputResult
	err := r.Do(id, func(session Session) error {
		var err error
		result, err = session.SelectEdge(generation, index, edge)
		return err
	})
	return result, err
}

// Candidate 读取当前代次的一个候选。
func (r *Registry) Candidate(id, generation uint64, row uint32) (msimeengine.InputCandidate, error) {
	var candidate msimeengine.InputCandidate
	err := r.Do(id, func(session Session) error {
		var err error
		candidate, err = session.Candidate(generation, row)
		return err
	})
	return candidate, err
}

// CandidatesJSON 读取候选 JSON。
func (r *Registry) CandidatesJSON(id uint64, start, count uint32) (json.RawMessage, error) {
	var candidates json.RawMessage
	err := r.Do(id, func(session Session) error {
		var err error
		candidates, err = session.CandidatesJSON(start, count)
		return err
	})
	return candidates, err
}

// SetMode 设置会话临时模式并返回引擎实际应用的值。
func (r *Registry) SetMode(id uint64, mode msimeengine.InputMode, value int64) (int64, error) {
	var applied int64
	err := r.Do(id, func(session Session) error {
		var err error
		applied, err = session.SetMode(mode, value)
		return err
	})
	return applied, err
}

// Focus 更新焦点、激活状态或字段属性。
func (r *Registry) Focus(id uint64, field msimeengine.Field) (msimeengine.InputResult, error) {
	var result msimeengine.InputResult
	err := r.Do(id, func(session Session) error {
		var err error
		result, err = session.Focus(field)
		return err
	})
	return result, err
}

// ResetCache 清理指定会话的引擎缓存。
func (r *Registry) ResetCache(id uint64) error {
	return r.Do(id, func(session Session) error { return session.ResetCache() })
}

// TakeEvents 取出并清空会话事件。
func (r *Registry) TakeEvents(id uint64) (json.RawMessage, error) {
	var events json.RawMessage
	err := r.Do(id, func(session Session) error {
		var err error
		events, err = session.TakeEvents()
		return err
	})
	return events, err
}

// SetKeyGeometry 更新触点几何。
func (r *Registry) SetKeyGeometry(id uint64, document []byte) error {
	return r.Do(id, func(session Session) error { return session.SetKeyGeometry(document) })
}

// GridKey 派发格键或辅助码操作。
func (r *Registry) GridKey(id uint64, key rune, op msimeengine.GridKeyOp) (msimeengine.InputResult, error) {
	var result msimeengine.InputResult
	err := r.Do(id, func(session Session) error {
		var err error
		result, err = session.GridKey(key, op)
		return err
	})
	return result, err
}

// NineKey 派发九键操作。
func (r *Registry) NineKey(id uint64, op msimeengine.NineKeyOp, generation uint64, index uint32, argument []byte) (msimeengine.InputResult, error) {
	var result msimeengine.InputResult
	err := r.Do(id, func(session Session) error {
		var err error
		result, err = session.NineKey(op, generation, index, argument)
		return err
	})
	return result, err
}

// Glide 派发一笔滑行输入。旧 Engine 没有该可选能力时返回明确错误。
func (r *Registry) Glide(id uint64, request []byte) (msimeengine.InputResult, error) {
	var result msimeengine.InputResult
	err := r.Do(id, func(session Session) error {
		glide, ok := session.(GlideSession)
		if !ok {
			return errors.New("input: glide capability unavailable")
		}
		var err error
		result, err = glide.Glide(request)
		return err
	})
	return result, err
}

// BalancePaired 通知引擎宿主已经自动补齐成对标点。
func (r *Registry) BalancePaired(id uint64, opening string) (msimeengine.InputResult, error) {
	var result msimeengine.InputResult
	err := r.Do(id, func(session Session) error {
		var err error
		result, err = session.BalancePaired(opening)
		return err
	})
	return result, err
}

// TypingEffect 推进会话的打字特效状态。有效配置下由 Go owner 计算。
func (r *Registry) TypingEffect(id uint64, event uint32) (uint32, error) {
	var answer uint32
	err := r.Do(id, func(session Session) error {
		var err error
		answer, err = session.TypingEffect(event)
		return err
	})
	return answer, err
}

// SmartPunctuationArm 根据当前宿主偏好为下一次智能标点操作生成快照。
func (r *Registry) SmartPunctuationArm(id uint64, document []byte, settings SmartPunctuationSettings) (json.RawMessage, error) {
	var request smartPunctuationArmRequest
	if err := sjson.Unmarshal(document, &request); err != nil {
		return nil, err
	}
	entry, err := r.lookup(id)
	if err != nil {
		return nil, err
	}
	entry.mu.Lock()
	defer entry.mu.Unlock()
	if entry.closed {
		return nil, ErrClosed
	}
	view, err := entry.session.View()
	if err != nil {
		return nil, err
	}
	repeat, repeatOK := smartpunct.ArmRepeat(request.ASCII, request.Commit, request.TimestampMillis, request.EditorGeneration)
	if !settings.Enabled || !settings.RepeatEnabled || !smartPunctuationSchemeAllowsRepeat(view.Scheme) {
		repeatOK = false
	}
	space, spaceOK := smartpunct.ArmSpace(request.Commit, request.AutoClosedPair, request.EditorGeneration, request.ASCII, settings)
	response := map[string]any{"repeat": nil, "space": nil}
	if repeatOK {
		response["repeat"] = smartPunctuationRepeatSnapshot{
			ASCII: repeat.ASCII, Committed: string(repeat.Committed),
			TimestampMillis: repeat.TimestampMillis, EditorGeneration: repeat.EditorGeneration,
		}
	}
	if spaceOK {
		response["space"] = smartPunctuationSpaceSnapshot{
			Chinese: string(space.Chinese), ASCII: space.ASCII, EditorGeneration: space.EditorGeneration,
		}
	}
	return json.Marshal(response)
}

func smartPunctuationSchemeAllowsRepeat(scheme msimeengine.Scheme) bool {
	return scheme != msimeengine.SchemeKorean && scheme != msimeengine.SchemeZhuyin && scheme != msimeengine.SchemeVietnamese && scheme != msimeengine.SchemeTibetan
}

// SmartPunctuationDecide 在 Go Core 中执行智能标点快照的代次和文档上下文校验。
func (r *Registry) SmartPunctuationDecide(id uint64, document []byte, settings SmartPunctuationSettings) (json.RawMessage, error) {
	var request smartPunctuationDecideRequest
	if err := sjson.Unmarshal(document, &request); err != nil {
		return nil, err
	}
	entry, err := r.lookup(id)
	if err != nil {
		return nil, err
	}
	entry.mu.Lock()
	defer entry.mu.Unlock()
	if entry.closed {
		return nil, ErrClosed
	}
	view, err := entry.session.View()
	if err != nil {
		return nil, err
	}
	var preceding rune
	hasPreceding := request.Preceding != nil && *request.Preceding != ""
	if hasPreceding {
		runes := []rune(*request.Preceding)
		if len(runes) != 1 {
			return nil, errors.New("input: preceding must be one scalar")
		}
		preceding = runes[0]
	}
	var repeat *smartpunct.RepeatSnapshot
	if request.Repeat != nil {
		runes := []rune(request.Repeat.Committed)
		if len(runes) != 1 {
			return nil, errors.New("input: committed must be one scalar")
		}
		repeat = &smartpunct.RepeatSnapshot{ASCII: request.Repeat.ASCII, Committed: runes[0], TimestampMillis: request.Repeat.TimestampMillis, EditorGeneration: request.Repeat.EditorGeneration}
	}
	replace, replaceOK := smartpunct.ShouldReplaceRepeat(repeat, request.Character, preceding, hasPreceding, request.TimestampMillis, request.EditorGeneration, view.CandidateCount, view.Preedit != "" || view.EditingText != "" || view.Conversion != "", settings, view.Scheme != msimeengine.SchemeKorean && view.Scheme != msimeengine.SchemeZhuyin && view.Scheme != msimeengine.SchemeVietnamese && view.Scheme != msimeengine.SchemeTibetan)
	var space *smartpunct.SpaceSnapshot
	if request.Space != nil {
		runes := []rune(request.Space.Chinese)
		if len(runes) != 1 {
			return nil, errors.New("input: chinese must be one scalar")
		}
		space = &smartpunct.SpaceSnapshot{Chinese: runes[0], ASCII: request.Space.ASCII, EditorGeneration: request.Space.EditorGeneration}
	}
	spaceASCII, spaceOK := smartpunct.DecideSpace(space, request.Character, preceding, hasPreceding, view.Preedit != "" || view.EditingText != "" || view.Conversion != "", request.EditorGeneration)
	if !settings.Enabled || !settings.SpaceConvertEnabled {
		spaceOK = false
	}
	response := map[string]any{"replace_with": nil, "space_ascii": nil}
	if replaceOK {
		response["replace_with"] = string(replace)
	}
	if spaceOK {
		response["space_ascii"] = spaceASCII
	}
	return json.Marshal(response)
}

// PendingQuery 复制指定在线种类的待发请求。
func (r *Registry) PendingQuery(id uint64, kind msimeengine.OnlineKind) (json.RawMessage, error) {
	var query json.RawMessage
	err := r.Do(id, func(session Session) error {
		online, ok := session.(OnlineSession)
		if !ok {
			return errors.New("input: online capability is unavailable")
		}
		var err error
		query, err = online.PendingQuery(kind)
		return err
	})
	return query, err
}

// ApplyOnline 应用指定在线种类的回包。
func (r *Registry) ApplyOnline(id, generation uint64, kind msimeengine.OnlineKind, document []byte) (msimeengine.InputResult, error) {
	var result msimeengine.InputResult
	err := r.Do(id, func(session Session) error {
		online, ok := session.(OnlineSession)
		if !ok {
			return errors.New("input: online capability is unavailable")
		}
		var err error
		result, err = online.ApplyOnline(generation, kind, document)
		return err
	})
	return result, err
}

// ClearOnline 清理指定在线种类的会话状态。
func (r *Registry) ClearOnline(id uint64, kind msimeengine.OnlineKind) (msimeengine.InputResult, error) {
	var result msimeengine.InputResult
	err := r.Do(id, func(session Session) error {
		online, ok := session.(OnlineSession)
		if !ok {
			return errors.New("input: online capability is unavailable")
		}
		var err error
		result, err = online.ClearOnline(kind)
		return err
	})
	return result, err
}

// SetAICredential 更新会话内存中的 AI 凭据。
func (r *Registry) SetAICredential(id uint64, token []byte) error {
	return r.Do(id, func(session Session) error {
		online, ok := session.(OnlineSession)
		if !ok {
			return errors.New("input: online capability is unavailable")
		}
		return online.SetAICredential(token)
	})
}

// StartSettled 启动会话的停顿重排。
func (r *Registry) StartSettled(id uint64) (msimeengine.SettledResult, error) {
	var result msimeengine.SettledResult
	err := r.Do(id, func(session Session) error {
		settled, ok := session.(SettledSession)
		if !ok {
			return errors.New("input: settled capability is unavailable")
		}
		var err error
		result, err = settled.StartSettled()
		return err
	})
	return result, err
}

// PollSettled 轮询会话的停顿重排令牌。
func (r *Registry) PollSettled(id, token uint64, accept bool) (msimeengine.SettledResult, error) {
	var result msimeengine.SettledResult
	err := r.Do(id, func(session Session) error {
		settled, ok := session.(SettledSession)
		if !ok {
			return errors.New("input: settled capability is unavailable")
		}
		var err error
		result, err = settled.PollSettled(token, accept)
		return err
	})
	return result, err
}

// RerankSettled 在调用线程完成一片停顿重排。
func (r *Registry) RerankSettled(id uint64) (msimeengine.SettledResult, error) {
	var result msimeengine.SettledResult
	err := r.Do(id, func(session Session) error {
		settled, ok := session.(SettledSession)
		if !ok {
			return errors.New("input: settled capability is unavailable")
		}
		var err error
		result, err = settled.RerankSettled()
		return err
	})
	return result, err
}

// View 读取热路径视图。
func (r *Registry) View(id uint64) (msimeengine.InputView, error) {
	var view msimeengine.InputView
	err := r.Do(id, func(session Session) error {
		var err error
		view, err = session.View()
		return err
	})
	return view, err
}

// ViewJSON 读取完整视图 JSON。
func (r *Registry) ViewJSON(id uint64) (json.RawMessage, error) {
	var view json.RawMessage
	err := r.Do(id, func(session Session) error {
		var err error
		view, err = session.ViewJSON()
		return err
	})
	return view, err
}

// Close 关闭指定会话。底层写回失败时不删除编号，后续调用可以重试。
func (r *Registry) Close(id uint64) error {
	entry, err := r.lookup(id)
	if err != nil {
		return err
	}
	entry.mu.Lock()
	defer entry.mu.Unlock()
	if entry.closed {
		return ErrClosed
	}
	if err := entry.session.Close(); err != nil {
		return err
	}
	entry.closed = true
	r.mu.Lock()
	delete(r.sessions, id)
	r.mu.Unlock()
	return nil
}

// Len 返回仍登记在注册表中的会话数量。
func (r *Registry) Len() int {
	if r == nil {
		return 0
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.sessions)
}

// CloseAll 尝试关闭当前登记的所有会话。失败的会话保留在注册表中，并返回合并错误。
func (r *Registry) CloseAll() error {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	ids := make([]uint64, 0, len(r.sessions))
	for id := range r.sessions {
		ids = append(ids, id)
	}
	r.mu.RUnlock()
	var failures []error
	for _, id := range ids {
		if err := r.Close(id); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func (r *Registry) lookup(id uint64) (*entry, error) {
	if r == nil || id == 0 {
		return nil, ErrUnknownSession
	}
	r.mu.RLock()
	entry := r.sessions[id]
	r.mu.RUnlock()
	if entry == nil {
		return nil, ErrUnknownSession
	}
	return entry, nil
}
