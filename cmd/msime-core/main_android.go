//go:build android

// Android :core 的无引擎 Go service 入口。Engine 由后续 cgo :core 绑定服务注入，
// 这里先保证 core/svc 可以独立编译并通过本机 IPC 提供纯 Go 路由。
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"msime/core/androidservice"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(runAndroid(ctx, os.Args[1:], os.LookupEnv, os.Stderr))
}

func runAndroid(ctx context.Context, args []string, lookup func(string) (string, bool), stderr io.Writer) int {
	getenv := func(key string) string { value, _ := lookup(key); return value }
	flags := flag.NewFlagSet("msime-core", flag.ContinueOnError)
	flags.SetOutput(stderr)
	socket := flags.String("socket", getenv("MSIME_CORE_SOCKET"), "abstract local socket name")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 0 || *socket == "" {
		fmt.Fprintln(stderr, "msime-core: --socket must name a local endpoint")
		return 2
	}
	service, err := androidservice.Start(ctx, *socket, getenv)
	if err != nil {
		fmt.Fprintln(stderr, "msime-core: service:", err)
		return 1
	}
	defer service.Close()
	if err := service.Wait(); err != nil {
		fmt.Fprintln(stderr, "msime-core: server:", err)
		return 1
	}
	return 0
}
