# 原生 Unix CoreClient

`UnixCoreClient` 是 macOS／Linux C++ 宿主到独立 Go Core 的通道，不链接 Rust，不持有业务规则。帧、版本和权限与 [`core/ipc`](../../cmd/msime-core/README.md) 相同：u32 LE 长度、最多 1 MiB UTF-8 JSON、ABI 3／dispatch 1、当前 uid 的 0700 目录和 0600 socket，RPC 前核对内核 peer uid。路径逐级禁止用户链接，只识别 macOS 自带的 `/var`、`/tmp`、`/etc` 根目录别名。

```cpp
msime::core_ipc::Error error;
auto client = msime::core_ipc::UnixCoreClient::connect(socket_path, error);
if (!client) return 1;
auto response = client->call("load_preferences", preferences_directory);
if (!response || !response.value.at("ok").get<bool>()) return 1;
```

`Result` 为真表示收到传输层应答，业务是否成功由信封的 `ok` 决定。`call_raw` 保留 JSON 参数原字节，供已有原生请求入口使用，避免重写重复字段或精确整数。请求 id 在串行发送区分配，线上严格递增，读取线程按 id 分发乱序应答；最多 64 个待答调用和 64 条推送。推送由 `take_event` 取走，不在读线程执行宿主回调。未知／重复控制字段、未发出的 id、坏版本或帧、推送溢出都会拒绝或关闭连接。

调用期限包括等待发送和应答，须大于零且不超过 24 小时；握手和实际写入各自最多 5 秒。可传入生命周期覆盖整个调用的 `std::atomic<bool>` 取消标记。等待应答时超时或取消只撤掉本次等待，迟到应答丢弃；写入过程中失败或取消会关闭连接，避免留下半帧。不承诺事务回滚。

`close` 可与调用并发：先 shutdown 唤醒 I/O，等读取线程与写入退出，再关闭 fd。对象必须比所有使用它的调用线程活得更久。宿主负责重连、重新订阅和按需启动服务；本类不猜测可执行文件路径，也不替宿主启动后台进程。

Linux `msime-linux-dictionary` 在非空 `MSIME_CORE_SOCKET` 下直接调用远端 `dictionary`，保留原 64 KiB stdin 上限和成功／失败退出码。远端拒绝或连接失败时不回放 Rust 事务。默认部署仍走旧入口，现有程序也仍带旧 Host API 链接，待 daemon 部署和完整宿主迁移后一起删除；这里只对已支持的动作提供实际接线，未迁移的动作仍返回不可用。

## 验证

```sh
python3 scripts/test-native-core-ipc.py
MSIME_NATIVE_CORE_SANITIZERS=address,undefined python3 scripts/test-native-core-ipc.py
MSIME_NATIVE_CORE_SANITIZERS=thread python3 scripts/test-native-core-ipc.py
MSIME_NATIVE_CORE_OPTIMIZATION=2 python3 scripts/test-native-core-ipc.py
MSIME_NATIVE_CORE_PROBE="$PWD/target/native-core-ipc-probe" \
  MSIME_NATIVE_CORE_BENCH=1 go test ./core/ipc -run TestNativeUnixClientMeasures4KiBRoundTrip -count=3 -v
```

检查脚本在编译器、Go、JSON 头或 SDK 缺失时明确跳过，具备工具时实际编译并运行 C++ 与 Go 服务。此脚本由现有 contracts 发现机制纳入本地 quick 和 Core CI。真实 Linux 词库程序另用 `MSIME_NATIVE_DICTIONARY` 和需要时的 `MSIME_NATIVE_HOST_LIBRARY_DIR` 传入；`MSIME_ENGINE_LIB` 指向已有 Engine 库后运行 `TestNativeUnixClientDictionaryUsesStandaloneEngine`。内核外 uid 用例须在 Linux root 测试容器内运行；普通用户明确跳过，不能用普通用户的绿灯替代此验证。

检查程序默认 `-O0`，显式 `MSIME_NATIVE_CORE_OPTIMIZATION=2` 时为 `-O2`，不改变断言或请求。延迟结果同时报告是否启用优化；未优化构建与发布构建的测量分别记录，不能挑选一次较好的数字替代其余结果。

决策和剩余范围见[原生 CoreClient 实施笔记](../../.agents/notes/implemented/architecture/2026-11-22-native-unix-core-client.md)。
