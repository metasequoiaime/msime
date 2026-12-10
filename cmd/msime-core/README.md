# 独立 Go Core

`msime-core` 在 macOS／Linux 的显式 Unix socket 和 Android 的 abstract Unix socket 上提供 Go 共享业务。它直接注册 `core/svc`，不启动 Rust dispatcher。输入算法仍由可选的进程唯一 Rust Engine 库提供。未迁移的动作或未注入的 Engine 端口会返回不可用错误。

```sh
go build -o target/msime-core ./cmd/msime-core
target/msime-core --socket "$TMPDIR/msime-$UID/core.sock" \
  --host-options /absolute/path/host-options.json \
  --engine /absolute/path/libmsime_engine_capi.dylib
```

Linux 的 Engine 使用 `.so`。socket 路径必须绝对且短于系统 `sun_path` 限制；调用方选取可信的临时根，服务只创建缺失的最后一级目录。macOS 的 `$TMPDIR` 必须已设置，Linux 可显式选择 `/run/user/<uid>/msime/core.sock`。目录须为当前用户拥有的 0700，socket 为 0600；已有共享目录会报错，不修改其权限。每个目录只容纳一个实例，`core.lock` 保留到后续启动复用。

Android 使用 abstract socket 名称，例如 `msime-core-full`，不创建文件节点，也不接受路径分隔符。监听端和拨号端都通过 `SO_PEERCRED` 检查对端 UID，名称按 Linux `sun_path` 的 106 字节上限校验。Java `CoreClient` 使用同一名称连接，`:core` 的服务生命周期仍由 Android Service 管理。Android 的生产 c-shared 构建以 `msime_engine_static` 接入同目录的 `libmsime_engine.so`，`:core` 启动时把该库路径传入 Go service；不带这个构建标签时仍可生成无 Engine 的纯 Go service。

`--socket`、`--host-options`、`--engine` 分别可用 `MSIME_CORE_SOCKET`、`MSIME_CLIENT_HOST_OPTIONS`、`MSIME_ENGINE_LIB` 传入。参数优先于环境；显式空的 host-options／engine 报错，不猜默认值。不指定 Engine 也能运行纯 Go 业务，但相应引擎操作不可用。`--edition` 可选择已有发行版 id。宿主路径应由包装器或安装包给出，不从当前工作目录推断。

服务在前台运行，SIGINT／SIGTERM 取消连接中的直接调用，随后关闭共享业务。任务生命周期由 wire Core 拥有，客户端取消等待不代表事务回滚；客户端应按 `job.cancel`／`job.result` 协议管理异步任务。

NSGo 设置应用显式设置 `MSIME_CORE_SOCKET` 后直接连接服务，复用服务的方法和事件环，不再次创建本地 Go router，不加载 `MSIME_HOST_LIBRARY`。不能同时设置 `MSIME_HOST_BRIDGE`。服务和设置应用必须看到同一用户的私有端点。设置页仍用 wire 的 `events.poll`／`events.watch`；传输层额外提供的 push 不替代这些订阅。

## 协议与边界

每帧为 4 字节小端无符号长度及 UTF-8 JSON，JSON 最多 1 MiB。请求为 `{id,method,params}`，应答为 `{id,envelope}`，推送为 `{event,data}`。控制对象拒绝未知／重复字段。id 为非零 U53，按连接线上顺序严格递增；应答可乱序，取消后的迟到应答丢弃。首请求必须为 `dispatch.describe`，ABI 为 3、dispatch 为 1。客户端和服务端在 RPC 前分别用内核凭据检查真实 uid。

客户端最多 64 个待答请求和 64 条缓冲推送；服务端最多 32 个连接、每连接 16 个在途调用，普通请求和 `events.poll` 各有 32 个全局名额。请求限额返回 `core_busy`，推送或发送队列溢出会关闭连接。握手和写入有 5 秒超时。超大请求在发送前拒绝，超大应答返回 `core_response_too_large`。

此入口尚未包含 Windows named pipe、systemd/socket activation、空闲退出、超大内容按路径交付或原生 IME 全量接线。Android 的 Engine 已能由 cgo 绑定注入 `core/svc`，`:core` 同时注册 `input_session_*` 路由，Java 输入宿主已把生命周期、按键、候选、模式和停顿重排接到统一 transport，滑行、智能标点、候选释义与在线特殊请求仍在迁移中，设备验收尚未完成。不要据此移除旧平台宿主。决策与验证见[实施笔记](../../.agents/notes/implemented/architecture/2026-11-22-unix-core-ipc-go.md)。

## 验证

```sh
go test -race ./core/ipc ./core/wire ./core/svc ./core/input/dispatch ./core/engine ./cmd/msime-core ./apps/settings-nsgo/internal/rust
go test ./core/ipc -run '^$' -bench BenchmarkUnix4096RoundTrip -benchtime 2000x
go test ./core/ipc -run '^$' -fuzz FuzzReadFrame -fuzztime 10s
GOOS=android GOARCH=arm64 CGO_ENABLED=0 go test -c -o target/android-core-ipc/ipc.test ./core/ipc
GOOS=android GOARCH=arm64 CGO_ENABLED=1 CC=/path/to/aarch64-linux-android28-clang go build -buildmode=c-shared -o target/android-core-ipc/libmsime_core.so ./cmd/msime-core-android
MSIME_ENGINE_LIB=/absolute/path/libmsime_engine_capi.so go test ./cmd/msime-core -run TestDaemonUsesSelectedEngineLibrary -v
```

`TestUnixKernelRejectsForeignUIDInBothDirections` 需在 Linux root 测试容器中运行，普通用户会明确跳过。该用例在合成端点上临时放开文件权限，验证内核 uid 检查确实独立生效；不要对真实用户端点放开权限。
