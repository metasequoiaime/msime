// SPDX-License-Identifier: GPL-3.0-only

package engine

import "msime/core/input"
import msimeengine "msime/engine-go"

// InputSession 是绑定引擎输入句柄的 Go 会话。会话内部用专用 OS 线程满足引擎的线程亲和契约。
type InputSession = msimeengine.InputSession

// NewInputSession 在引擎内创建一个输入会话。hostJSON 原样交给 engine-runtime 校验和解析。
func (engine *Engine) NewInputSession(hostJSON []byte) (*InputSession, error) {
	return engine.library.NewInputSession(hostJSON)
}

// NewInputSessionWithTables 创建会话并在运行时初始化前安装表快照。
func (engine *Engine) NewInputSessionWithTables(hostJSON, tablesJSON []byte) (*InputSession, error) {
	return engine.library.NewInputSessionWithTables(hostJSON, tablesJSON)
}

// NewInputRegistry 创建使用当前引擎的共享输入会话注册表。注册表负责编号、串行调用和关闭失败重试。
func (engine *Engine) NewInputRegistry() *input.Registry {
	return input.NewRegistry(func(hostJSON []byte) (input.Session, error) {
		session, err := engine.NewInputSession(hostJSON)
		if err != nil {
			return nil, err
		}
		return input.NewPunctuationSession(input.NewURLSession(input.NewEnglishSession(input.NewUnicodeSession(input.NewQuickPhraseSession(input.NewMentionSession(input.NewCommandSession(input.NewTableSession(input.NewDateTimeSession(input.NewExpressionSession(session)), hostJSON), hostJSON), hostJSON, nil))))), hostJSON), nil
	})
}

// NewInputRegistryWithTables 创建使用当前引擎和 G5 表快照的共享输入会话注册表。
func (engine *Engine) NewInputRegistryWithTables() *input.Registry {
	return input.NewRegistryWithTables(func(hostJSON, tablesJSON []byte) (input.Session, error) {
		tablesJSON = input.PrepareQuickPhraseTables(tablesJSON)
		session, err := engine.NewInputSessionWithTables(hostJSON, tablesJSON)
		if err != nil {
			return nil, err
		}
		return input.NewPunctuationSession(input.NewURLSession(input.NewEnglishSession(input.NewUnicodeSession(input.NewQuickPhraseSession(input.NewMentionSession(input.NewCommandSession(input.NewTableSession(input.NewDateTimeSession(input.NewExpressionSession(session)), hostJSON), tablesJSON), hostJSON, tablesJSON))))), hostJSON), nil
	})
}

// FlushInputSessions 请求引擎处理当前线程和其他输入会话的待刷新状态。
func (engine *Engine) FlushInputSessions() error {
	return engine.library.FlushAll()
}
