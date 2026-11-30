// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"runtime"
	"unsafe"
)

type SettledStatus uint32

const (
	SettledDone SettledStatus = iota
	SettledPending
	SettledContinue
)

type cSettledResult struct {
	structSize, status   uint32
	token                uint64
	moved, current       uint32
	viewChanged, padding uint32
}

type SettledResult struct {
	Status                      SettledStatus
	Token                       uint64
	Moved, Current, ViewChanged bool
}

type rerankFunctions struct {
	mount   func(*byte, uintptr) int32
	unmount func() int32
	start   func(uintptr, *cSettledResult) int32
	poll    func(uintptr, uint64, int32, *cSettledResult) int32
	rerank  func(uintptr, *cSettledResult) int32
}

var rerankGroup = registerGroup(&group{name: "rerank", minor: 2, table: func() (any, []groupSymbol) {
	table := new(rerankFunctions)
	return table, []groupSymbol{
		{"msime_engine_rerank_mount", &table.mount},
		{"msime_engine_rerank_unmount", &table.unmount},
		{"msime_engine_input_settled_start", &table.start},
		{"msime_engine_input_settled_poll", &table.poll},
		{"msime_engine_input_settled_rerank", &table.rerank},
	}
}})

// MountRerank 登记后续会话的模型位置，不覆盖显式路径或接受调用方内存预算。
func (l *Library) MountRerank(document []byte) error {
	table, err := groupTable[*rerankFunctions](l, rerankGroup, "msime_engine_rerank_mount")
	if err != nil {
		return err
	}
	payload := string(document)
	err = l.call("msime_engine_rerank_mount", func() int32 { return table.mount(stringData(payload), uintptr(len(payload))) })
	runtime.KeepAlive(payload)
	return err
}

// UnmountRerank 释放缺省位置与进程缓存；现存会话持有的模型仍有效。
func (l *Library) UnmountRerank() error {
	table, err := groupTable[*rerankFunctions](l, rerankGroup, "msime_engine_rerank_unmount")
	if err != nil {
		return err
	}
	return l.call("msime_engine_rerank_unmount", table.unmount)
}

func (s *InputSession) settledResult(function string, call func(uintptr, *cSettledResult) int32) (SettledResult, error) {
	var answer SettledResult
	err := s.do(function, func(handle uintptr) int32 {
		result := cSettledResult{structSize: uint32(unsafe.Sizeof(cSettledResult{}))}
		status := call(handle, &result)
		if status == int32(StatusOK) {
			answer = SettledResult{Status: SettledStatus(result.status), Token: result.token, Moved: result.moved != 0, Current: result.current != 0, ViewChanged: result.viewChanged != 0}
		}
		return status
	})
	return answer, err
}

func (s *InputSession) StartSettled() (SettledResult, error) {
	table, err := groupTable[*rerankFunctions](s.lib, rerankGroup, "msime_engine_input_settled_start")
	if err != nil {
		return SettledResult{}, err
	}
	return s.settledResult("msime_engine_input_settled_start", table.start)
}

// PollSettled 只收取本会话的 token；accept=false 归还模型且不改候选。
func (s *InputSession) PollSettled(token uint64, accept bool) (SettledResult, error) {
	table, err := groupTable[*rerankFunctions](s.lib, rerankGroup, "msime_engine_input_settled_poll")
	if err != nil {
		return SettledResult{}, err
	}
	var accepted int32
	if accept {
		accepted = 1
	}
	return s.settledResult("msime_engine_input_settled_poll", func(handle uintptr, result *cSettledResult) int32 { return table.poll(handle, token, accepted, result) })
}

func (s *InputSession) RerankSettled() (SettledResult, error) {
	table, err := groupTable[*rerankFunctions](s.lib, rerankGroup, "msime_engine_input_settled_rerank")
	if err != nil {
		return SettledResult{}, err
	}
	return s.settledResult("msime_engine_input_settled_rerank", table.rerank)
}
