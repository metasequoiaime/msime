// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"encoding/json"
	"runtime"
)

type scriptValidationFunctions struct {
	validate func(*byte, uintptr, *byte, uintptr, **byte) int32
}

var scriptValidationGroup = registerGroup(&group{
	name: "script_validation", minor: 15,
	table: func() (any, []groupSymbol) {
		table := new(scriptValidationFunctions)
		return table, []groupSymbol{{"msime_engine_script_validate", &table.validate}}
	},
})

// ScriptDeclaration 是模块校验所需的已解析声明；MemoryPages 为零时仍按零校验，调用方须提供实际声明值。
type ScriptDeclaration struct {
	Permissions []string `json:"permissions"`
	Hooks       []string `json:"hooks"`
	MemoryPages uint32   `json:"memory_pages"`
}

// ScriptValidationIssue 的 Reason 是封闭诊断码；Detail 供插件作者展示，可能含模块字符串，不应写入日志。
type ScriptValidationIssue struct {
	Reason string `json:"reason"`
	Detail string `json:"detail"`
}

// ValidateScriptModule 只校验 Wasm，不建立会话或执行代码；通过返回 nil issue。旧 ABI 或未编入桌面解释器时返回 StatusUnsupported，不把错误当作通过。
func (l *Library) ValidateScriptModule(module []byte, declaration ScriptDeclaration) (*ScriptValidationIssue, error) {
	table, err := groupTable[*scriptValidationFunctions](l, scriptValidationGroup, "msime_engine_script_validate")
	if err != nil {
		return nil, err
	}
	if declaration.Permissions == nil {
		declaration.Permissions = []string{}
	}
	if declaration.Hooks == nil {
		declaration.Hooks = []string{}
	}
	document, err := json.Marshal(declaration)
	if err != nil {
		return nil, err
	}
	var out *byte
	err = l.call("msime_engine_script_validate", func() int32 {
		return table.validate(bytesData(module), uintptr(len(module)), bytesData(document), uintptr(len(document)), &out)
	})
	runtime.KeepAlive(module)
	runtime.KeepAlive(document)
	if err != nil {
		return nil, err
	}
	var issue *ScriptValidationIssue
	if err := json.Unmarshal([]byte(l.takeString(out)), &issue); err != nil {
		return nil, err
	}
	return issue, nil
}
