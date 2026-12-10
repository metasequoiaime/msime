// Package androidservice 持有 Android :core 进程里的 Go service。
package androidservice

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"sync"

	"msime/core/ipc"
	"msime/core/netx"
	"msime/core/svc"
	"msime/core/wire"
)

// Service 是一个进程范围内的 Go Core 及其 abstract 本地 socket。
type Service struct {
	cancel context.CancelFunc
	done   chan error
	core   *wire.Core

	waitOnce  sync.Once
	closeOnce sync.Once
	err       error
}

// Start 初始化 Android service，并开始接受 core-ipc/v1 连接。
func Start(parent context.Context, socket string, getenv func(string) string) (*Service, error) {
	return StartWithDeps(parent, socket, getenv, &svc.Deps{})
}

// StartWithDeps 初始化 Android service，并使用调用方提供的 Engine 与其他依赖。
// deps 的 Network、Getenv 和 Now 由 service 填充，其他字段保持调用方注入的值。
func StartWithDeps(parent context.Context, socket string, getenv func(string) string, deps *svc.Deps) (*Service, error) {
	return startWithDeps(parent, socket, getenv, deps, nil)
}

// StartWithDepsAndRegistration 初始化 service 后让调用方在同一个 wire Core 上注册宿主专用方法。
func StartWithDepsAndRegistration(parent context.Context, socket string, getenv func(string) string, deps *svc.Deps, register func(*wire.Core)) (*Service, error) {
	return startWithDeps(parent, socket, getenv, deps, register)
}

func startWithDeps(parent context.Context, socket string, getenv func(string) string, deps *svc.Deps, register func(*wire.Core)) (*Service, error) {
	if parent == nil {
		parent = context.Background()
	}
	if socket == "" {
		return nil, errors.New("android core: socket name is empty")
	}
	if getenv == nil {
		getenv = os.Getenv
	}
	if deps == nil {
		deps = &svc.Deps{}
	}
	listener, err := ipc.ListenUnix(socket)
	if err != nil {
		return nil, err
	}
	request, _ := json.Marshal(map[string]string{"platform": "android"})
	initialized, err := wire.ParseEnvelope(svc.Init(request))
	if err != nil || !initialized.OK {
		_ = listener.Close()
		if err != nil {
			return nil, err
		}
		return nil, errors.New("android core: invalid host configuration")
	}
	network := netx.NewService(netx.Options{})
	deps.Getenv = getenv
	deps.Network = network
	core, err := svc.NewStandalone(deps)
	if err != nil {
		_ = network.Close()
		_ = listener.Close()
		return nil, err
	}
	if register != nil {
		register(core)
	}
	ctx, cancel := context.WithCancel(parent)
	service := &Service{cancel: cancel, done: make(chan error, 1), core: core}
	go func() {
		service.done <- ipc.Serve(ctx, listener, core)
	}()
	return service, nil
}

// Wait 等待监听器停止，并返回监听器错误。
func (service *Service) Wait() error {
	service.waitOnce.Do(func() { service.err = <-service.done })
	return service.err
}

// Close 停止监听器并关闭 service 的 wire Core。
func (service *Service) Close() error {
	service.closeOnce.Do(func() {
		service.cancel()
		_ = service.Wait()
		_ = service.core.Close()
	})
	return service.err
}
