package svc

import (
	"context"
	"errors"

	"msime/core/router"
	"msime/core/wire"
)

// NewStandalone 创建由 Go 独立拥有的服务和事件环，不连接 Rust dispatcher；缺少的引擎适配由对应服务明确拒绝。
func NewStandalone(d *Deps) (*wire.Core, error) {
	if d == nil {
		return nil, errors.New("standalone core requires dependencies")
	}
	if d.Rust != nil {
		return nil, errors.New("standalone core cannot carry a Rust fallback")
	}
	hooks := PostHooks(d)
	opts := wire.Options{AfterCall: func(ctx context.Context, name string, params, envelope []byte) []byte {
		for _, hook := range hooks {
			if hook.Method == name {
				envelope = standaloneHook(hook, ctx, name, params, envelope)
			}
		}
		return envelope
	}}
	if params, ok := d.HostParams(); ok {
		version := SettingsHostABI
		opts.Platform, opts.SettingsHost = params.Platform.AsStr(), &version
	}
	core := wire.New(opts)
	registered := false
	defer func() {
		if !registered {
			_ = core.Close()
		}
	}()
	Register(core, d)
	registered = true
	return core, nil
}

func standaloneHook(hook router.Hook, ctx context.Context, name string, params, envelope []byte) (out []byte) {
	defer func() {
		if recover() != nil {
			out = wire.EncodeErr(wire.Fail(wire.CodeInternal, nil))
		}
	}()
	return hook.Fn(ctx, name, params, envelope)
}
