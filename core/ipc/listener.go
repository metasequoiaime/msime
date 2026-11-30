package ipc

import (
	"net"
	"sync"
)

// Listener 由本机端点构造器创建，Accept 在读取请求前校验对端身份；Serve 接管其关闭。
type Listener struct {
	base      net.Listener
	authorize func(net.Conn) error
	cleanup   func() error
	stopOnce  sync.Once
	closeOnce sync.Once
	closeErr  error
}

func (listener *Listener) Accept() (net.Conn, error) {
	for {
		conn, err := listener.base.Accept()
		if err != nil {
			return nil, err
		}
		if err = listener.authorize(conn); err == nil {
			return conn, nil
		}
		_ = conn.Close()
	}
}
func (listener *Listener) Addr() net.Addr { return listener.base.Addr() }
func (listener *Listener) stop()          { listener.stopOnce.Do(func() { _ = listener.base.Close() }) }
func (listener *Listener) Close() error {
	listener.closeOnce.Do(func() { listener.stop(); listener.closeErr = listener.cleanup() })
	return listener.closeErr
}
