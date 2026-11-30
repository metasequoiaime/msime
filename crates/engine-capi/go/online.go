// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"encoding/json"
	"runtime"
)

type OnlineKind uint32

const (
	OnlineCloud OnlineKind = iota
	OnlineAI
	OnlineTranslation
	OnlineGloss
	OnlineVoice
)

type onlineFunctions struct {
	pending       func(uintptr, uint32, **byte) int32
	apply         func(uintptr, uint64, uint32, *byte, uintptr, *cInputResult) int32
	clear         func(uintptr, uint32, *cInputResult) int32
	setCredential func(uintptr, *byte, uintptr) int32
}

var onlineGroup = registerGroup(&group{name: "online", minor: 2, table: func() (any, []groupSymbol) {
	table := new(onlineFunctions)
	return table, []groupSymbol{
		{"msime_engine_input_pending_query", &table.pending},
		{"msime_engine_input_apply_online", &table.apply},
		{"msime_engine_input_clear_online", &table.clear},
		{"msime_engine_input_set_ai_credential", &table.setCredential},
	}
}})

// PendingQuery 在 owner 上复制查询；JSON null 表示没有待发请求。查询不携带凭据，Voice 则开始一轮并交回独立 token。
func (s *InputSession) PendingQuery(kind OnlineKind) (json.RawMessage, error) {
	table, err := groupTable[*onlineFunctions](s.lib, onlineGroup, "msime_engine_input_pending_query")
	if err != nil {
		return nil, err
	}
	return s.ownedJSON("msime_engine_input_pending_query", func(handle uintptr, out **byte) int32 {
		return table.pending(handle, uint32(kind), out)
	})
}

// ApplyOnline 的 generation 来自对应 PendingQuery，不能用 View.Generation 代替；回包 JSON 的解析、配置摘要及过期校验由引擎负责。
func (s *InputSession) ApplyOnline(generation uint64, kind OnlineKind, document []byte) (InputResult, error) {
	table, err := groupTable[*onlineFunctions](s.lib, onlineGroup, "msime_engine_input_apply_online")
	if err != nil {
		return InputResult{}, err
	}
	payload := string(document)
	result, err := s.result("msime_engine_input_apply_online", func(handle uintptr, result *cInputResult) int32 {
		return table.apply(handle, generation, uint32(kind), stringData(payload), uintptr(len(payload)), result)
	})
	runtime.KeepAlive(payload)
	return result, err
}

func (s *InputSession) ClearOnline(kind OnlineKind) (InputResult, error) {
	table, err := groupTable[*onlineFunctions](s.lib, onlineGroup, "msime_engine_input_clear_online")
	if err != nil {
		return InputResult{}, err
	}
	return s.result("msime_engine_input_clear_online", func(handle uintptr, result *cInputResult) int32 {
		return table.clear(handle, uint32(kind), result)
	})
}

// SetAICredential 只更新会话内存，绑定当前请求的 endpoint；空文本清除，不写偏好或查询 JSON。
func (s *InputSession) SetAICredential(token []byte) error {
	table, err := groupTable[*onlineFunctions](s.lib, onlineGroup, "msime_engine_input_set_ai_credential")
	if err != nil {
		return err
	}
	payload := string(token)
	err = s.do("msime_engine_input_set_ai_credential", func(handle uintptr) int32 {
		return table.setCredential(handle, stringData(payload), uintptr(len(payload)))
	})
	runtime.KeepAlive(payload)
	return err
}
