//go:build !android

// Command msime-core 在当前用户的本机端点提供独立 Go 服务，不启动 Rust dispatcher。
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"syscall"

	"msime/core/engine"
	"msime/core/input"
	inputdispatch "msime/core/input/dispatch"
	"msime/core/ipc"
	"msime/core/netx"
	"msime/core/svc"
	"msime/core/wire"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.LookupEnv, os.Stderr))
}

func run(ctx context.Context, args []string, lookup func(string) (string, bool), stderr io.Writer) int {
	getenv := func(key string) string { value, _ := lookup(key); return value }
	flags := flag.NewFlagSet("msime-core", flag.ContinueOnError)
	flags.SetOutput(stderr)
	socket := flags.String("socket", getenv("MSIME_CORE_SOCKET"), "absolute local socket path")
	options := flags.String("host-options", getenv("MSIME_CLIENT_HOST_OPTIONS"), "absolute host options path")
	image := flags.String("engine", getenv("MSIME_ENGINE_LIB"), "absolute Engine library path")
	edition := flags.String("edition", "", "packaged edition id")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 0 || *socket == "" {
		fmt.Fprintln(stderr, "msime-core: --socket must name a local endpoint")
		return 2
	}
	present := map[string]bool{}
	flags.Visit(func(value *flag.Flag) { present[value.Name] = true })
	deps := &svc.Deps{Getenv: getenv}
	var inputRegistry *input.Registry
	_, engineSet := lookup("MSIME_ENGINE_LIB")
	if engineSet || present["engine"] {
		selected, err := engine.Open(*image)
		if err != nil {
			fmt.Fprintln(stderr, "msime-core: engine:", err)
			return 1
		}
		installEngine(deps, selected)
		inputRegistry = selected.NewInputRegistry()
	}
	listener, err := ipc.ListenUnix(*socket)
	if err != nil {
		fmt.Fprintln(stderr, "msime-core: endpoint:", err)
		return 1
	}
	defer listener.Close()
	platform := runtime.GOOS
	if platform == "darwin" {
		platform = "macos"
	}
	request := map[string]any{"platform": platform}
	_, optionsSet := lookup("MSIME_CLIENT_HOST_OPTIONS")
	if optionsSet || present["host-options"] {
		request["host_options_path"] = *options
	}
	if present["edition"] {
		request["edition"] = *edition
	}
	raw, _ := json.Marshal(request)
	initialized, parseErr := wire.ParseEnvelope(svc.Init(raw))
	if parseErr != nil || !initialized.OK {
		fmt.Fprintln(stderr, "msime-core: invalid host configuration")
		return 1
	}
	deps.Network = netx.NewService(netx.Options{})
	core, err := svc.NewStandalone(deps)
	if err != nil {
		_ = deps.Network.Close()
		fmt.Fprintln(stderr, "msime-core: services:", err)
		return 1
	}
	defer core.Close()
	registerURLMethods(core)
	registerCommandMethods(core)
	registerUnicodeMethods(core)
	if inputRegistry != nil {
		inputdispatch.Register(core, inputRegistry)
	}
	registerSymbolMethods(core)
	registerQuickPhraseMethods(core)
	registerQuickPhraseTableMethods(core)
	registerDateTimeMethods(core)
	registerExpressionMethods(core)
	registerUnitsMethods(core)
	registerChaiziMethods(core)
	if err := ipc.Serve(ctx, listener, core); err != nil {
		fmt.Fprintln(stderr, "msime-core: server:", err)
		return 1
	}
	return 0
}
