// SPDX-License-Identifier: MPL-2.0

package msimeengine

// SetScriptPlan 使用 ABI 1.17 的等待计划扩展；旧库在读取输入或替换绑定之前明确返回 Unsupported。
func (s *InputSession) SetScriptPlan(document []byte, storage ScriptStorage) error {
	if s.lib.abi&0xffff < 17 {
		return &Error{Function: "msime_engine_input_scripts_set", Status: StatusUnsupported, Message: "script plans with pending entries need ABI 1.17"}
	}
	return s.SetScripts(document, storage)
}
