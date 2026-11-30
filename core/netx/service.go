// Package netx 为一个 core 持有网络策略，不使用跨 core 的全局状态。
package netx

import (
	"sync"

	"msime/core/prefs"
)

// Snapshot 是一次请求领取的不可变策略副本。Generation 只在原始字段变化时推进，不能以规范化后的代理地址代替原始字段比较。
type Snapshot struct {
	Network    prefs.NetworkPreferences
	Generation uint64
}

// Service 属于一个明确的 core；零值使用出厂 system 策略。不能复制已经使用的 Service。
type Service struct {
	mu      sync.RWMutex
	current Snapshot
	options Options
	closed  bool
	clients map[*Client]struct{}
}

// Install 发布偏好读取或成功写入的原始快照。调用方可能持有 preferences.lock，因此这里只更新内存，不解析系统代理、不读文件、不创建连接，也不回调偏好库。
func (s *Service) Install(network prefs.NetworkPreferences) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.current.Network == network {
		return
	}
	s.current = Snapshot{Network: network, Generation: s.current.Generation + 1}
}

// Close 先停止领取客户端，再取消本实例的请求；不影响其他 core 的连接池。
func (s *Service) Close() error {
	s.mu.Lock()
	s.closed = true
	clients := make([]*Client, 0, len(s.clients))
	for client := range s.clients {
		clients = append(clients, client)
	}
	s.mu.Unlock()
	for _, client := range clients {
		_ = client.Close()
	}
	return nil
}

// Snapshot 领取同一代次的完整策略；后续安装不会改变已经返回的副本。
func (s *Service) Snapshot() Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.current
}
