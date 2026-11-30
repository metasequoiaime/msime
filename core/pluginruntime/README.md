# 插件运行时的 Go 适配

`Storage` 把 `core/plugins` 的持久文件事务接到 `msime/engine-go.InputSession.SetScripts`，不依赖 Rust dispatcher。包解析和授权管理仍在 `core/plugins`，Wasm 校验、执行和脏缓冲属于 Engine。

```go
store, err := pluginruntime.NewStorage(pluginRoot)
if err != nil {
    return err
}
return session.SetScripts(resolvedPacksJSON, store)
```

`pluginRoot` 必须是绝对路径。设置脚本时读取当前存储与代次；flush、替换绑定和关闭会话时，写回在共用 `packs.lock` 内核对能力及代次。拒绝使 Engine 丢弃旧缓冲，I/O 故障使其保留脏缓冲，下次安全点重试。调用方仍须按 Engine 的契约显式完成会话关闭，不能忽略失败后丢掉会话。调用 `SetScripts`、`Flush` 或 `Close` 前须释放插件根写锁，回调会自行取得该锁。

`NewLoader(pluginRoot, officialPacks)` 只校验绝对路径并构造存储适配，`Bind(session)` 在安全点读取 Go 的授权、包和设置，并通过 ABI 1.17 的 `SetScriptPlan` 装载。先选择前八个启用授权，缺包及内容变化保留等待位置；只把哈希匹配的同一份模块与有序数据送给 Engine。指令、扩展参数和设置值保持声明顺序，Wasm 校验与执行仍归 Engine。`Bind` 串行读取和提交，Loader 不得复制，同一会话通过同一个 Loader 重载。

调用方在聚焦前或显式重载安全点调用 `Bind`；收到设置变更先记为待重载，保留下一次聚焦才更新实例的规则。不要在逐键路径读取包或持有插件根锁调用 Engine。等待项只能复用同哈希的已批准缓存；补回原包可正常重新编译。授权代次严格增长才恢复熔断，失败替换不推进已观察的代次。

现有原生宿主仍使用 Rust `ClientServicesStore`。Go 的快照与会话装载已实现，停用记录接口与 Go 写盘已实现；平台 Core 通道、重载通知、各安全点的实际接线及宿主切换尚未完成。

普通文件行为测试：

```sh
go test -race ./core/plugins ./core/svc -run 'ScriptStorage|Plugins|CommunityScript'
```

真实 Engine 回调测试需要带 `scripts` 的库：

```sh
MSIME_ENGINE_LIB=/absolute/path/to/libmsime_engine_capi.so \
  go test -tags bridge ./core/pluginruntime -run 'Test(Storage|Loader)RealEngine' -count=1
```

原 Rust 存储对照用 `cargo test -p msime-client-services --test script_storage_oracle --no-run` 编译忽略的测试入口，将生成的测试可执行文件绝对路径作为 `MSIME_SCRIPT_STORAGE_ORACLE` 传给 `go test -tags bridge ./core/plugins -run TestScriptStorageMatchesRust -count=1`。Go 测试只生成合成请求和私有输出文件，不触及实际用户目录。

授权、存储代次、搜索权限及目录权限差异见[决策笔记](../../.agents/notes/implemented/architecture/2026-11-22-plugin-source-import-go.md)。

运行时快照对照复用同一 Rust oracle 可执行文件：`MSIME_SCRIPT_STORAGE_ORACLE=/absolute/path/to/script_storage_oracle go test -tags bridge ./core/plugins -run TestScriptRuntimeSnapshotsMatchRust -count=1`。对照包含等待项、官方包遮蔽、设置值、前八个位置、只读与搜索权限，不建立输入会话或编译模块。

`NewHealthPublisher(userData)` 不读写文件。实际运行脚本的聚焦安全点调用 `Adopt(session)`，只报告旧诊断文件是否存在；失焦或显式重载时调用 `Flush(session)`（未接管会补做接管）。没有变化不写，错误或 panic 保留重试；已接管的待发布变化在关闭进程开关后仍可写回。写入只包含四类停用，沿用原 `script-health.json` 的 pretty 字节与私有文件原子替换，不创建用户目录或修改授权。

关闭必须调用 `publisher.Close(session)`，而非先发布再直接 `session.Close()`：destroy 的组字结束钩子可能在关闭时才触发停用，必须在该事件和存储写回之后发布。失败保留 owner，继续用 `publisher.Close` 重试；不能用旧 Close 丢弃未发布状态。成功后重复关闭为空操作。Go 回调采用一个永久 trampoline 与短期整数上下文，避免把 Go 指针交给 C；回调内同步重入同会话返回 Busy。

新增 `ScriptHealth` 普通测试覆盖封闭字段、落盘字节与无效输入无副作用；`TestScriptHealthPublicationMatchesRustFileTransactions` 复用上述 oracle 比较实际 Rust 原子写入，`HealthPublisherRealEngine` 覆盖旧记录接管、实际初始化停用、I/O 失败重试与新授权代次恢复。静态与动态绑定均需 ABI 1.18，旧库明确返回 Unsupported。
