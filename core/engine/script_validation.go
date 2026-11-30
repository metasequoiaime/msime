package engine

import (
	"errors"
	msimeengine "msime/engine-go"
)

// ValidateScriptModule 调用进程唯一 Engine 的纯模块校验；空字符串表示通过，模块问题返回原始作者详情，ABI 错误单独返回。
func (engine *Engine) ValidateScriptModule(module []byte, permissions, hooks []string, memoryPages uint32) (string, error) {
	issue, err := engine.library.ValidateScriptModule(module, msimeengine.ScriptDeclaration{
		Permissions: permissions, Hooks: hooks, MemoryPages: memoryPages,
	})
	if err != nil || issue == nil {
		return "", err
	}
	return issue.Detail, nil
}

// ScriptImportWithoutPage 保留旧 Rust 构建的开发版例外，不从 Go 的优化参数推测另一份库的构建条件。
func (engine *Engine) ScriptImportWithoutPage() (allow bool, known bool, err error) {
	info, err := engine.library.BuildInfo()
	if errors.Is(err, msimeengine.StatusUnsupported) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	return info.DebugAssertions, true, nil
}
