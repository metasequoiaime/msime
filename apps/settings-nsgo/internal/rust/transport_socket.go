package rust

import (
	"context"
	"errors"

	"github.com/nsgo-dev/nsgo/core"
	"msime/core/ipc"
	"msime/settings-nsgo/internal/hostenv"
)

// socket 模式直接使用远端 Core 的事件环和方法；不能再次包本地路由或加载一份宿主库。
func openCoreSocket(ctx context.Context, root *core.Scope, env hostenv.Env, graphID uint64) (*Client, error) {
	if env.Mobile {
		return nil, ipc.ErrUnsupported
	}
	if env.Bridge != "" {
		return nil, errors.New("core socket and stdio bridge cannot both be selected")
	}
	transport, err := ipc.DialUnix(ctx, env.CoreSocket)
	if err != nil {
		return nil, err
	}
	client, err := NewClient(ctx, transport, Options{Graph: root, GraphGoroutine: graphID, SessionStore: env.SessionStore})
	if err != nil {
		_ = transport.Close()
	}
	return client, err
}
