//go:build linux && android

package ipc

import (
	"context"
	"net"
	"unicode/utf8"
)

const androidSocketNameLimit = 106

// ListenUnix 在 Android 的 abstract namespace 中监听当前进程的本地端点。
// abstract socket 没有文件节点，因此权限由 SO_PEERCRED 的 UID 校验承担。
func ListenUnix(name string) (*Listener, error) {
	address, err := androidSocketAddress(name)
	if err != nil {
		return nil, err
	}
	base, err := net.ListenUnix("unix", address)
	if err != nil {
		return nil, err
	}
	return &Listener{
		base:      base,
		authorize: authenticatePeer,
		cleanup:   func() error { return nil },
	}, nil
}

// DialUnix 在 Android abstract namespace 中连接，并在握手前核对服务端 UID。
func DialUnix(ctx context.Context, name string) (*Client, error) {
	address, err := androidSocketAddress(name)
	if err != nil {
		return nil, err
	}
	connection, err := (&net.Dialer{}).DialContext(ctx, "unix", address.Name)
	if err != nil {
		return nil, err
	}
	if err := authenticatePeer(connection); err != nil {
		_ = connection.Close()
		return nil, err
	}
	return connect(ctx, connection)
}

func androidSocketAddress(name string) (*net.UnixAddr, error) {
	if name == "" || !utf8.ValidString(name) || len([]byte(name)) > androidSocketNameLimit {
		return nil, ErrProtocol
	}
	for _, value := range name {
		if value == 0 || value == '/' {
			return nil, ErrProtocol
		}
	}
	return &net.UnixAddr{Name: "@" + name, Net: "unix"}, nil
}
