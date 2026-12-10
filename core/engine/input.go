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
	return input.NewRegistryWithFactories(func(hostJSON []byte) (input.Session, error) {
		session, err := engine.NewInputSession(hostJSON)
		if err != nil {
			return nil, err
		}
		return wrapInputSession(session, hostJSON, nil), nil
	}, engine.newInputWithTables)
}

// NewInputRegistryWithTables 创建使用当前引擎和 G5 表快照的共享输入会话注册表。
func (engine *Engine) NewInputRegistryWithTables() *input.Registry {
	return input.NewRegistryWithTables(engine.newInputWithTables)
}

func (engine *Engine) newInputWithTables(hostJSON, tablesJSON []byte) (input.Session, error) {
	tablesJSON = input.PrepareQuickPhraseTables(tablesJSON)
	session, err := engine.NewInputSessionWithTables(hostJSON, tablesJSON)
	if err != nil {
		return nil, err
	}
	return wrapInputSession(session, hostJSON, tablesJSON), nil
}

// 包装层接管基础输入方法，在线与重排仍由同一个引擎会话处理。
type inputSessionCapabilities struct {
	input.Session
	input.OnlineSession
	input.SettledSession
	input.GlideSession
}

type inputEngineSession interface {
	input.Session
	input.OnlineSession
	input.SettledSession
	input.GlideSession
}

func wrapInputSession(native inputEngineSession, hostJSON, tablesJSON []byte) input.Session {
	var session input.Session = native
	session = input.NewExpressionSessionWithHost(session, hostJSON)
	session = input.NewDateTimeSession(session)
	session = input.NewTableSession(session, hostJSON)
	session = input.NewCommandSessionWithHost(session, tablesJSONOrHost(hostJSON, tablesJSON), hostJSON)
	session = input.NewMentionSession(session, hostJSON, tablesJSON)
	session = input.NewQuickPhraseSession(session)
	session = input.NewEmojiSessionWithHost(session, hostJSON)
	session = input.NewJapaneseSessionWithHost(session, hostJSON)
	session = input.NewSuperJianpinSession(session)
	session = input.NewNormalCandidateSession(session)
	session = input.NewJianpinSession(session, hostJSON)
	session = input.NewUnicodeSessionWithHost(session, hostJSON)
	session = input.NewEnglishSessionWithHost(session, hostJSON)
	session = input.NewURLSession(session)
	session = input.NewPunctuationSession(session, hostJSON)
	return &inputSessionCapabilities{
		Session: input.NewCandidateViewSession(session), OnlineSession: native, SettledSession: native, GlideSession: native,
	}
}

func tablesJSONOrHost(hostJSON, tablesJSON []byte) []byte {
	if tablesJSON != nil {
		return tablesJSON
	}
	return hostJSON
}

// FlushInputSessions 请求引擎处理当前线程和其他输入会话的待刷新状态。
func (engine *Engine) FlushInputSessions() error {
	return engine.library.FlushAll()
}
