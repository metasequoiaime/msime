// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"encoding/json"
	"errors"
	"runtime"
	"sync/atomic"
	"time"
	"unsafe"
)

type inputFunctions struct {
	new             func(*byte, uintptr, *uintptr) int32
	free            func(uintptr) int32
	flushAll        func() int32
	reload          func(uintptr, *byte, uintptr) int32
	key             func(uintptr, *cKeyEvent, *cInputResult) int32
	command         func(uintptr, uint32, *cInputResult) int32
	selectCandidate func(uintptr, uint64, uint32, uint32, int32, *cInputResult) int32
	selectEdge      func(uintptr, uint64, uint32, uint32, *cInputResult) int32
	view            func(uintptr, *cInputView) int32
	candidate       func(uintptr, uint64, uint32, *cInputCandidate) int32
	viewJSON        func(uintptr, **byte) int32
	candidatesJSON  func(uintptr, uint32, uint32, **byte) int32
	setMode         func(uintptr, uint32, int64, *int64) int32
	focus           func(uintptr, *cField, *cInputResult) int32
	resetCache      func(uintptr) int32
	takeEvents      func(uintptr, **byte) int32
	typingEffect    func(uintptr, uint32, *uint32) int32
	setKeyGeometry  func(uintptr, *byte, uintptr) int32
	gridKey         func(uintptr, uint32, uint32, *cInputResult) int32
	nineKey         func(uintptr, uint32, uint64, uint32, *byte, uintptr, *cInputResult) int32
	balancePaired   func(uintptr, *byte, uintptr, *cInputResult) int32
}

var inputGroup = registerGroup(&group{name: "input", minor: 2, table: func() (any, []groupSymbol) {
	table := new(inputFunctions)
	return table, []groupSymbol{
		{"msime_engine_input_new", &table.new},
		{"msime_engine_input_free", &table.free},
		{"msime_engine_flush_all", &table.flushAll},
		{"msime_engine_input_reload", &table.reload},
		{"msime_engine_input_key", &table.key},
		{"msime_engine_input_command", &table.command},
		{"msime_engine_input_select", &table.selectCandidate},
		{"msime_engine_input_select_edge", &table.selectEdge},
		{"msime_engine_input_view", &table.view},
		{"msime_engine_input_candidate", &table.candidate},
		{"msime_engine_input_view_json", &table.viewJSON},
		{"msime_engine_input_candidates_json", &table.candidatesJSON},
		{"msime_engine_input_set_mode", &table.setMode},
		{"msime_engine_input_focus", &table.focus},
		{"msime_engine_input_reset_cache", &table.resetCache},
		{"msime_engine_input_take_events", &table.takeEvents},
		{"msime_engine_input_typing_effect", &table.typingEffect},
		{"msime_engine_input_set_key_geometry", &table.setKeyGeometry},
		{"msime_engine_input_grid_key", &table.gridKey},
		{"msime_engine_input_nine_key", &table.nineKey},
		{"msime_engine_input_balance_paired", &table.balancePaired},
	}
}})

// InputSession 持有 ABI 1.2 输入句柄及其专用 OS 线程，可从多个 goroutine 串行调用；不得复制，也必须显式 Close。每次返回前都已拷贝借出字符串，不使用 finalizer 代替 owner 上的释放。
type InputSession struct {
	lib       *Library
	functions *inputFunctions
	worker    *worker
	// handle 只在 worker 上读写；callbackDepth 供 G5 在调用 Go 回调前后增减，回调期间拒绝所有同步会话入口，防止重入排队死锁。
	handle         uintptr
	callbackDepth  atomic.Int32
	scripts        *scriptBinding
	typingEffect   typingEffectSettings
	typingCombo    typingEffectCombo
	nativeTyping   bool
	lifecycleFlags uint32
	traits         FieldTraits
}

// NewInputSession 将版本化 host_json 原文交给引擎，在专用线程创建句柄；偏好、edition、surface、路径和严格 JSON 校验沿用 runtime，不由 Go 另设默认值。
func (l *Library) NewInputSession(hostJSON []byte) (*InputSession, error) {
	table, err := groupTable[*inputFunctions](l, inputGroup, "msime_engine_input_new")
	if err != nil {
		return nil, err
	}
	s := &InputSession{lib: l, functions: table, worker: newWorker()}
	payload := string(hostJSON)
	var callErr error
	err = s.worker.do(func() {
		callErr = l.call("msime_engine_input_new", func() int32 { return table.new(stringData(payload), uintptr(len(payload)), &s.handle) })
	})
	runtime.KeepAlive(payload)
	if err == nil {
		err = callErr
	}
	if err != nil {
		_ = s.worker.close(nil)
		return nil, err
	}
	if settings, _, ok := decodeTypingEffect(hostJSON); ok {
		s.typingEffect = settings
	} else {
		s.nativeTyping = true
	}
	return s, nil
}

func (s *InputSession) callbackError(function string) error {
	if s.callbackDepth.Load() != 0 {
		return &Error{Function: function, Status: StatusBusy, Message: "input session is running a Go callback"}
	}
	return nil
}

// do 必须先核对回调标记，再等待 worker 锁；C 错误和 TLS 文本在同一个 owner 调用里读取。
func (s *InputSession) do(function string, body func(uintptr) int32) error {
	if err := s.callbackError(function); err != nil {
		return err
	}
	var callErr error
	err := s.worker.do(func() { callErr = s.lib.call(function, func() int32 { return body(s.handle) }) })
	if err != nil {
		return err
	}
	return callErr
}

func (s *InputSession) result(function string, body func(uintptr, *cInputResult) int32) (InputResult, error) {
	var value InputResult
	err := s.do(function, func(handle uintptr) int32 {
		result := cInputResult{structSize: uint32(unsafe.Sizeof(cInputResult{}))}
		status := body(handle, &result)
		if status == int32(StatusOK) {
			s.applyGoCommitFeedback(&result)
			value = result.goValue()
		}
		return status
	})
	return value, err
}

func (s *InputSession) applyGoCommitFeedback(result *cInputResult) {
	flags := InputFlags(result.status)
	if s.nativeTyping || s.lifecycleFlags&LifecycleFeedback == 0 || flags&InputHasCommit == 0 || result.commitSource == CommitSourceFocusLoss || s.traits&TraitSecure != 0 || s.lifecycleFlags&LifecycleHostHoldsPieces != 0 {
		return
	}
	if s.traits&TraitFullscreen == 0 {
		result.soundCue = SoundCueCommit
	} else {
		result.soundCue = SoundCueNone
	}
	event := TypingEventCommit
	if s.traits&TraitFullscreen != 0 {
		event |= TypingEventQuiet
	}
	result.typingEffect = advanceTypingEffect(s.typingEffect, &s.typingCombo, event, time.Now())
}

// Close 在 owner 上释放句柄，成功才停止 worker；失败保留句柄和线程以便重试。成功后的重复关闭是空操作，回调期间返回 StatusBusy。
func (s *InputSession) Close() error {
	return s.closeWith("msime_engine_input_free", s.functions.free)
}

func (s *InputSession) closeWith(function string, free func(uintptr) int32) error {
	if err := s.callbackError(function); err != nil {
		return err
	}
	err := s.worker.closeIf(func() error {
		if err := s.lib.call(function, func() int32 { return free(s.handle) }); err != nil {
			return err
		}
		s.handle = 0
		unregisterScriptStorage(s.scripts)
		s.scripts = nil
		return nil
	})
	if errors.Is(err, ErrClosed) {
		return nil
	}
	return err
}

// Reload 更新偏好信封；nil 发送 NULL+0，按创建时的 preferences.dir 重读。非 nil 空切片仍是空文档，由引擎校验拒绝。
func (s *InputSession) Reload(document []byte) error {
	payload := string(document)
	err := s.do("msime_engine_input_reload", func(handle uintptr) int32 {
		pointer := stringData(payload)
		if document != nil && len(payload) == 0 {
			pointer = new(byte)
		}
		return s.functions.reload(handle, pointer, uintptr(len(payload)))
	})
	runtime.KeepAlive(payload)
	return err
}

// Key 派发一次按键，CapsLock 在该次按键处理之前生效。
func (s *InputSession) Key(event KeyEvent) (InputResult, error) {
	key := event.c()
	return s.result("msime_engine_input_key", func(h uintptr, r *cInputResult) int32 {
		status := s.functions.key(h, &key, r)
		if status == int32(StatusOK) && event.Kind == InputKeyPress && !s.nativeTyping {
			r.typingEffect = advanceFeedbackKey(s.typingEffect, &s.typingCombo, s.lifecycleFlags, s.traits, event.Press)
			r.soundCue = feedbackKeySoundCue(s.lifecycleFlags, s.traits, event.Press)
		}
		return status
	})
}

func (s *InputSession) Command(command InputCommand) (InputResult, error) {
	return s.result("msime_engine_input_command", func(h uintptr, r *cInputResult) int32 { return s.functions.command(h, uint32(command), r) })
}

// Select 的 index 是整代座位（InputCandidate.Seat），position 只在 InputSelectFixPosition 时读取，范围 1..5。
func (s *InputSession) Select(generation uint64, index uint32, op InputSelectOp, position int32) (InputResult, error) {
	return s.result("msime_engine_input_select", func(h uintptr, r *cInputResult) int32 {
		return s.functions.selectCandidate(h, generation, index, uint32(op), position, r)
	})
}

func (s *InputSession) SelectEdge(generation uint64, index uint32, edge Edge) (InputResult, error) {
	return s.result("msime_engine_input_select_edge", func(h uintptr, r *cInputResult) int32 {
		return s.functions.selectEdge(h, generation, index, uint32(edge), r)
	})
}

func (s *InputSession) View() (InputView, error) {
	var value InputView
	err := s.do("msime_engine_input_view", func(h uintptr) int32 {
		view := cInputView{structSize: uint32(unsafe.Sizeof(cInputView{}))}
		status := s.functions.view(h, &view)
		if status == int32(StatusOK) {
			value = view.goValue()
		}
		return status
	})
	return value, err
}

// Candidate 的 row 是当前页行号，与 Select 的整代座位不同。
func (s *InputSession) Candidate(generation uint64, row uint32) (InputCandidate, error) {
	var value InputCandidate
	err := s.do("msime_engine_input_candidate", func(h uintptr) int32 {
		candidate := cInputCandidate{structSize: uint32(unsafe.Sizeof(cInputCandidate{}))}
		status := s.functions.candidate(h, generation, row, &candidate)
		if status == int32(StatusOK) {
			value = candidate.goValue()
		}
		return status
	})
	return value, err
}

func (s *InputSession) ownedJSON(function string, body func(uintptr, **byte) int32) (json.RawMessage, error) {
	var value json.RawMessage
	err := s.do(function, func(h uintptr) int32 {
		var out *byte
		status := body(h, &out)
		if status == int32(StatusOK) {
			value = json.RawMessage(s.lib.takeString(out))
		}
		return status
	})
	return value, err
}

func (s *InputSession) ViewJSON() (json.RawMessage, error) {
	return s.ownedJSON("msime_engine_input_view_json", s.functions.viewJSON)
}

// CandidatesJSON 的 count=0 取全部；展开范围可能改变代次，之后选择前应重读视图。
func (s *InputSession) CandidatesJSON(start, count uint32) (json.RawMessage, error) {
	return s.ownedJSON("msime_engine_input_candidates_json", func(h uintptr, out **byte) int32 { return s.functions.candidatesJSON(h, start, count, out) })
}

// SetMode 返回引擎实际启用的数值或位，包含候选页数截断和生命周期位过滤。
func (s *InputSession) SetMode(mode InputMode, value int64) (int64, error) {
	var applied int64
	err := s.do("msime_engine_input_set_mode", func(h uintptr) int32 {
		status := s.functions.setMode(h, uint32(mode), value, &applied)
		if status == int32(StatusOK) && mode == InputModeLifecycle {
			s.lifecycleFlags = uint32(applied)
		}
		return status
	})
	return applied, err
}

func (s *InputSession) Focus(field Field) (InputResult, error) {
	f := field.c()
	return s.result("msime_engine_input_focus", func(h uintptr, r *cInputResult) int32 {
		status := s.functions.focus(h, &f, r)
		if status == int32(StatusOK) && field.Op == FocusTraits {
			s.traits = field.Traits
		}
		return status
	})
}

func (s *InputSession) ResetCache() error {
	return s.do("msime_engine_input_reset_cache", s.functions.resetCache)
}
func (s *InputSession) TakeEvents() (json.RawMessage, error) {
	return s.ownedJSON("msime_engine_input_take_events", s.functions.takeEvents)
}

func (s *InputSession) TypingEffect(event uint32) (uint32, error) {
	var answer uint32
	err := s.do("msime_engine_input_typing_effect", func(h uintptr) int32 {
		if s.nativeTyping {
			return s.functions.typingEffect(h, event, &answer)
		}
		answer = advanceTypingEffect(s.typingEffect, &s.typingCombo, event, time.Now())
		return int32(StatusOK)
	})
	return answer, err
}

// FlushAll 立即刷新调用线程的空闲句柄，其余线程和忙句柄在下一次 owner 入口处理刷新标记；不等待所有 InputSession 都进入 owner。
func (l *Library) FlushAll() error {
	table, err := groupTable[*inputFunctions](l, inputGroup, "msime_engine_flush_all")
	if err != nil {
		return err
	}
	return l.call("msime_engine_flush_all", table.flushAll)
}

// SetKeyGeometry 注册触点几何；nil/空文档清掉几何。
func (s *InputSession) SetKeyGeometry(document []byte) error {
	payload := string(document)
	err := s.do("msime_engine_input_set_key_geometry", func(h uintptr) int32 {
		return s.functions.setKeyGeometry(h, stringData(payload), uintptr(len(payload)))
	})
	runtime.KeepAlive(payload)
	return err
}

func (s *InputSession) GridKey(key rune, op GridKeyOp) (InputResult, error) {
	return s.result("msime_engine_input_grid_key", func(h uintptr, r *cInputResult) int32 { return s.functions.gridKey(h, uint32(key), uint32(op), r) })
}

// NineKey 选择当前代次的拼写；NineKeySetFilter 在 ABI 1.2 保留为 StatusUnsupported。
func (s *InputSession) NineKey(op NineKeyOp, generation uint64, index uint32, arg []byte) (InputResult, error) {
	payload := string(arg)
	value, err := s.result("msime_engine_input_nine_key", func(h uintptr, r *cInputResult) int32 {
		return s.functions.nineKey(h, uint32(op), generation, index, stringData(payload), uintptr(len(payload)), r)
	})
	runtime.KeepAlive(payload)
	return value, err
}

func (s *InputSession) BalancePaired(opening string) (InputResult, error) {
	value, err := s.result("msime_engine_input_balance_paired", func(h uintptr, r *cInputResult) int32 {
		return s.functions.balancePaired(h, stringData(opening), uintptr(len(opening)), r)
	})
	runtime.KeepAlive(opening)
	return value, err
}
