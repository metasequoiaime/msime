# msime/engine-go

水杉输入法 `msime-engine-capi` 的 Go 绑定，覆盖正式 ABI 1.2 的全部 82 个函数，包含原 ABI 1.1 的 38 项；契约见 `../README.md`，实际签名以 `../include/msime_engine.h` 为准。

## Variants

The binding has two variants with the same API, chosen by build constraints:

| Variant | Files | Selected when | Library |
|---|---|---|---|
| purego | `load_unix.go`, `load_windows.go` | `!(cgo && (msime_engine_static \|\| ios))` | Loaded at run time with [purego](https://github.com/ebitengine/purego) (`dlopen`, `LoadLibrary`) from the absolute path given to `Open`. Builds with `CGO_ENABLED=0` for darwin, linux and windows on amd64 and arm64, and is also what a cgo build on those targets gets. |
| static | `load_cgo.go` | `cgo && (msime_engine_static \|\| ios)` | Linked into the program with `-lmsime_engine`; `Open` loads nothing and its path names the image the functions live in (`os.Executable()`, or the c-shared library's own path). |

- Android `:core` (a c-shared library that links `libmsime_engine.so`) selects the static variant with `-tags msime_engine_static`, which its build passes itself.
- iOS needs no tag: every iOS build with cgo gets the static variant through the `ios` build tag, which Go sets for `GOOS=ios` and `nsgo build -embed -target ios` sets for its Mac Catalyst slices (`GOOS=darwin`). An iOS app cannot `dlopen` the engine, and `nsgo build` replaces the `-tags` of its `go build` with its own, so a tag set by the app would not reach the archive. `GOOS=ios` cannot build without cgo.
- With the tag, a `CGO_ENABLED=0` build gets the purego variant.

In the static variant the library's directory comes from `CGO_LDFLAGS=-L<dir>` when Go runs the final link (c-shared, an executable, `go test`). A c-archive leaves the `msime_engine_*` symbols undefined and the host's link resolves them from `libmsime_engine.a`.

### Function groups

The 38 functions of ABI 1.1 are bound by `Open` in `library.go`, and `load_cgo.go` lists them for the static variant. The functions a later ABI minor version adds come as groups (`groups.go`), and a group is added only with new files, never by editing `library.go` or `load_cgo.go`:

- `<group>.go` declares the group's function table (a struct of `func` fields), registers it with `registerGroup` (name, the ABI minor that introduced it, and a constructor that returns a fresh table with the C name of each field), and implements the group's methods, which get the table with `groupTable`.
- `load_cgo_<group>.go`, with the static variant's build constraint, has a cgo preamble that includes `msime_engine.h` and holds a table of the group's functions with a lookup function, named uniquely for the group, and calls `registerLinkedTable` from `init()`. `lookupSymbol` searches every registered table.

`Open` binds every registered group whose minor is not newer than the library's `msime_engine_abi_version` minor, once per `Library`; a missing function of such a group fails `Open` like a missing ABI 1.1 function. On an older library the group is not bound and its methods return an `*Error` with `StatusUnsupported`.

ABI 1.2 的 44 个新增函数已覆盖，连同 v1 共 82 个；`load_cgo_groups.go` 登记 G3–G7 的静态地址，两个新结构体同时由 Go 布局测试和正式头文件的 C `_Static_assert` 核对。

| 分组 | Go 入口 |
|---|---|
| G3 在线 | `InputSession.PendingQuery`、`ApplyOnline`、`ClearOnline`、`SetAICredential`；查询代次来自相应查询，不能用视图代次替代 |
| G4 重排 | `Library.MountRerank` / `UnmountRerank`，`InputSession.StartSettled` / `PollSettled` / `RerankSettled` |
| G5 表和脚本 | `NewInputSessionWithTables` 首帧保持代次 0，`SetTables` 做热替换，`EnableScripts` 切进程开关，`SetScripts` 绑定 `ScriptStorage`，`InputSession.Flush` 显式写回 |
| G6 事件 | `Library.OpenSpool` / `RecordSpool` / `FlushSpool`；段格式、上限与同意规则由 runtime 持有 |
| G7 辅助 | `Library.ReadPreferences` / `PatchPreferences` / `QuiesceState` / `TypingFields`；CAS 冲突为 `StatusStale` |

JSON 接口接受原文，形状与错误契约由正式 C ABI 校验；脚本包的 `module` 和 `data` 是 JSON 整数字节数组，不能直接用标准库把 `[]byte` 编成 Base64 字符串。需要执行脚本时用 `--features scripts` 构建引擎；无解释器的构建仍导出相同函数，脚本入口返回 `StatusUnsupported`。

### Session threads

From ABI 1.2 the library's input handles belong to the thread that created them, and a call from another thread returns `MSIME_ENGINE_WRONG_THREAD`. A group that owns such a handle runs it on a worker (`worker.go`): one goroutine per session that holds `runtime.LockOSThread` for its whole life, runs the calls submitted to it one at a time in order, and on close runs a final call (the free) on the same thread and exits, which ends the thread. Each open session therefore costs one OS thread. The ABI 1.1 `Session` keeps no thread-local state and does not use a worker.

G5 的脚本存储上下文和回调只在该 owner 线程执行。`input_scripts_set` 接收宿主已经解析的二进制包、声明、授权、设置与随包数据；库不读取授权文件，也不把回调交给后台编译或定时写盘线程。read 的 `FAILED` 按空存储处理；write 的 `REFUSED` 清掉插件缓冲，`FAILED` 保留脏缓冲供显式 owner flush、替换或 free 重试。异线程 `flush_all` 只登记统计刷新，下一键不会偷偷执行 C 存储写回。

只有 `input_scripts_set` 或 `input_free` 返回 `OK`，宿主才能销毁旧回调上下文。替换返回 `STORAGE` 时旧绑定仍唯一有效，新上下文尚未被接管；free 返回 `STORAGE` 时句柄进入 closing，destroy 生命周期及统计结算已经执行一次，普通入口返回 `STORAGE`，只接受显式 owner flush 或重试 free。Go 的关闭路径遇到错误须保留 worker、句柄及旧上下文，不能退出线程或假装关闭成功；成功后才结束 worker。回调内重入 free、set 或 flush 返回 `BUSY`。

`ScriptStorage.Read` / `Write` 在 owner 上同步执行；`Write` 收到独立字节副本，可以保留到返回之后。宿主实现负责在插件根锁内检查授权和 epoch。写回失败时先修复宿主存储，再调用 `InputSession.Flush` 或重试 `Close`；`Library.FlushAll` 不替其他线程执行存储回调。绑定只分配两个永久 purego trampoline，换包和会话用整数注册号区分，成功撤销后才移除注册。

## Build the library

From the repository root:

```sh
cargo build -p msime-engine-capi
```

This produces `target/debug/libmsime_engine_capi.dylib` (macOS), `libmsime_engine_capi.so` (Linux) or `msime_engine_capi.dll` (Windows). `cargo cinstall` (see `../README.md`, 构建) produces the same library as `libmsime_engine.1.dylib`, `libmsime_engine.so.1` or `msime_engine.dll`; the binding loads either.

On macOS with Xcode 27, dyld refuses a dylib whose debug information Cargo stripped (`mis-aligned LINKEDIT string pool`), and the workspace's dev profile (`debug = 0`) strips it by default. `cargo cinstall` passes `-Cstrip=none` for Apple targets; with plain Cargo build it as:

```sh
CARGO_PROFILE_DEV_STRIP=none cargo build -p msime-engine-capi
```

## Test

`engine_test.go` 的旧测试从绝对路径 `MSIME_ENGINE_LIB` 加载真实库，未设置时跳过。其余需要原生库的测试带 `msime_engine_lib` 标签，经 `testLibrary` 取库：动态变体缺少 `MSIME_ENGINE_LIB` 直接失败，静态变体使用已链接原生库的测试程序自身。完整带标签测试还要求 `MSIME_GOLDEN_STAGED`；先由 Rust 的 `stage_golden` 把 233 个宿主场景生成到空目录，再把该目录的绝对路径交给 Go。没有标签的 registry、worker 测试不需要库；旧夹具测试使用 `python3 ../tests/fixture/make_fixture.py`，因此 PATH 仍须包含 Python。

On macOS build the library unstripped first (see above), otherwise every test that loads it fails at `dlopen`:

```sh
cargo run -p msime-host-api --example stage_golden -- target/golden-staged
CARGO_PROFILE_DEV_STRIP=none cargo build -p msime-engine-capi --features scripts
cd crates/engine-capi/go
export MSIME_GOLDEN_STAGED=$PWD/../../../target/golden-staged
export MSIME_ENGINE_LIB=$PWD/../../../target/debug/libmsime_engine_capi.dylib
CGO_ENABLED=0 go test -tags msime_engine_lib ./...
CGO_ENABLED=1 go test -race -tags msime_engine_lib ./...
```

静态变体使用同一份已铺设的 golden 夹具，将 `libmsime_engine.a` 链进测试程序；`load_cgo_test.go` 把库路径指向程序自身。完整测试使用 `cargo build -p msime-engine-capi --release --lib --features scripts` 生成的 `libmsime_engine_capi.a`，将它按 `libmsime_engine.a` 放进独立的链接目录，供 `-lmsime_engine` 查找：

```sh
CGO_ENABLED=1 CGO_LDFLAGS=-L<dir> go test -tags 'msime_engine_static msime_engine_lib' ./...
CGO_ENABLED=1 CGO_LDFLAGS=-L<dir> go test -race -tags 'msime_engine_static msime_engine_lib' ./...
```

The layout tests (`layout_test.go`) run without the library: they check every size and offset of the Go mirrors against the header. With the library, a round trip through `msime_engine_state_get`, `msime_engine_candidate_get` and `msime_engine_key_char` checks the `struct_size` the library writes back.

`testdata/storage.wasm` 由同目录 `storage.wat` 经仓库锁定的 `wat` 编译得到，是带真实 `storage_read` / `storage_write` import 的输入钩子，测试走后台编译与真实 C ABI，不向内部缓存注入已编译模块。`script_storage_test.go` 检查 owner 回调、重入 BUSY、read 失败的空存储语义、REFUSED 丢弃脏缓冲、write 错误与 panic 后的重试，以及成功替换/关闭才撤销整数上下文。解释器关闭变体单独设置 `MSIME_EXPECT_SCRIPTS_OFF=1`，用 `-run '^TestScriptsFeatureOffKeepsTheFormalABI$'` 验证相同导出仍返回正式的 UNSUPPORTED；该变体不执行要求解释器的测试。

### 宿主 golden

`TestGoldenReplay` 对照原 `host-api/tests/golden/expected/` 的全部视图，220 个可达场景各在两份独立临时目录中执行一次，另 13 个延期 G2 场景与 P38 的清单一致。操作成功、拒绝及生命周期标量返回同样检查；会话释放后只记录 recorder 规定的空视图。仅按 recorder 规则替换根路径和数字 session 标识，保留 generation 与其它整数的完整精度。只运行这组测试可使用 `go test -tags msime_engine_lib -run '^TestGoldenReplay' ./...`。

Rust 负责执行夹具 SQL 和解析初始短语表，Go 只复制文件并调用正式 `InputSession` API。夹具使用原录制的 macOS full 打字配置，manifest 明确标记该前提，跨平台回放不改变当前平台的产品默认值。生成的目录可以跨机器搬运，文档和夹具文本中的 `$ROOT` 在回放时展开，数据库内容不由 Go 解析。Linux 加载 `.so`，macOS 加载 `.dylib`；两种 Go 绑定共用相同的回放。

## Use

```go
lib, err := msimeengine.Open("/abs/path/libmsime_engine.1.dylib")
if err != nil {
	return err
}
paths := msimeengine.Paths{Resources: "/abs/res", UserData: "/abs/user", Cache: "/abs/cache"}
paths.Dictionaries, err = lib.PrepareRuntime(paths, "dict-v2_1_2")
if err != nil {
	return err
}
session, err := lib.NewSession(msimeengine.Options{Paths: paths, Scheme: "quanpin"})
if err != nil {
	return err
}
for _, key := range []byte("nihao") {
	if _, err := session.KeyChar(key, 0); err != nil {
		return err
	}
}
state, err := session.State()
if err != nil {
	return err
}
page, err := session.Candidates(state.Revision, 0, 5)
if err != nil {
	return err
}
result, err := session.Select(state.Revision, 0)
if errors.Is(err, msimeengine.StatusStale) {
	// The candidates changed; read the state again.
}
fmt.Println(page[0].Word, result.Commit)
if err := session.Close(); err != nil {
	return err
}
return lib.FlushLearning(msimeengine.FlushStopThread)
```

## ABI 1.2：输入会话（G1 与 G2 子集）

`Library.NewInputSession(hostJSON []byte)` 原样传递版本化 `host_json`，返回拥有专用 OS 线程的 `InputSession`。文档的 `api_version`、`paths`、`preferences`、`surface`、`statistics` 和可选字段按 engine-runtime 的既有契约校验，不套用 v1 `Options`，也不由 Go 改出厂默认值。创建失败会停止新 worker；成功后必须显式 `Close()`，不得复制会话值或用 finalizer 代替释放。

每个会话的一次调用都完整运行在创建它的 worker 上，包括读取线程局部的错误文本和拷贝结果。多个 goroutine 可以共享同一个会话，调用串行执行；不同会话各用一条线程。`Close` 等待已提交调用，在 owner 上释放句柄，只有释放成功才关闭 worker。释放失败保留句柄和线程，允许按 C ABI 的状态规则重试；成功后重复 `Close` 是空操作，其余方法返回 `ErrClosed`。G5 调用 Go 回调时会维护会话的原子回调深度；回调期间所有同步会话入口和 `Close` 直接返回携带 `StatusBusy` 的 `*Error`，不向同一 worker 排队，也不根据 goroutine 或线程编号猜测重入。

G1 提供 `Reload`、`Key`、`Command`、`Select`、`SelectEdge`、`View`、`Candidate`、`CandidatesJSON`、`ViewJSON`、`SetMode`、`Focus`、`ResetCache`、`TakeEvents`、`TypingEffect`，另有进程级 `Library.FlushAll()`；G2 子集提供 `SetKeyGeometry`、`GridKey`、`NineKey` 和 `BalancePaired`。`Reload(nil)` 发送 NULL+0 并重读创建时的偏好目录，非 nil 空切片是待校验的空文档。`KeyEvent.CapsLock` 在该次按键处理前生效。`InputCommand` 的编号与 v1 `Command` 不同。`SetMode` 返回引擎实际启用的值，不丢弃 C 的 `applied` 输出。`NineKeySetFilter` 在 ABI 1.2 返回 `StatusUnsupported`。

`InputResult.Flags` 镜像 C 的 `status` 位，保留上屏来源、方案、本地模式、光标后文本、诊断和声音/特效事实；`InputView`、`InputCandidate` 与结果的全部字符串均在返回前复制，后续调用、刷新和关闭不会作废 Go 值。`Candidate(generation, row)` 使用页内行号，`Select(generation, index, op, position)` 的 index 则是候选的整代 `Seat`；`position` 只供 `InputSelectFixPosition` 使用。`ViewJSON` 使用旧宿主同一序列化器的完整视图；`CandidatesJSON` 的 count=0 取全量，展开范围可能改变代次，选择前应重读视图。

`FlushAll` 在调用线程立即刷新空闲句柄，其他线程及忙句柄只记待刷新标志，在它们下一次 owner 入口处理；返回并不代表所有 Go worker 都已处理该标志。跨线程绕过绑定调用真实 C 入口返回 `StatusWrongThread`，正常 Go 方法不会把句柄迁移到调用者线程。

Linux 的静态 G1 表同时链接系统 `libm`，满足 runtime 中 `rink-core`、`exmex` 的数学函数引用；调用方仍只需提供 `libmsime_engine.a` 的目录。

`input_layout_test.go` 检查五个 Go 镜像的全部字段偏移，static 变体还由 C 编译器对正式头中的相同类型逐字段断言。`input_test.go` 带 `msime_engine_lib` 标签，动态与静态变体均运行真实句柄、词库、上屏、代次、JSON、foreign-thread、flush、特效与 G2 测试；关闭存储失败的 Go 事务测试显式模拟一次 ABI 错误，真实 G5 存储失败需在脚本绑定接入后联测。

## ABI 1.2：双拼表与词库访问租约（G8 子集）

`Library.BuiltinShuangpinTable(name)` 接受 `xiaohe`、`ziranma`、`shoudao`、`microsoft`、`smart_abc` 和 `custom`，返回设置宿主同一份 JSON 值的 `json.RawMessage`，其中 `custom` 为 `null`。`Library.CheckShuangpinCustomProfile(profile)` 接受 `ShuangpinCustom`，可用时返回 `null`，否则返回包含 `kind` 和对应位置字段的第一个问题；零值的 nil map 按空表发送，不修改调用方对象。这两项同时支持动态加载 `libmsime_engine_capi`、双导出的 `libmsime_host_api` 和静态 cgo，不创建 worker；尚未实现的其它 G8 操作仍由 C ABI 返回 `MSIME_ENGINE_UNSUPPORTED`。

## ABI 1.4：词库状态修订号

`Library.DictionaryStateRevision(paths)` 调用 Engine 的只读词库状态扫描，返回与 Rust `dictionary_state_revision` 相同的 SHA-256 十六进制修订号。旧 ABI 1.3 库通过 `StatusUnsupported` 显式报告没有该函数。

## ABI 1.5：词库状态暂存

`Library.SnapshotStage` 通过 Go 回调把状态记录交给 Engine，在独占新目录中创建词库代次并返回四个根目录。回调返回 0 表示 EOF，负数表示流失败。

## ABI 1.22：学习记录计数

`Library.DictionaryLearningCount(paths)` 返回不含用户自建词条的学习记录条数和输入习惯条数。输入习惯日志不可读时第二个返回值为 `nil`；旧库通过 `StatusUnsupported` 明确报告缺少该函数。

## ABI 1.23：输入习惯导出

`Library.DictionaryLearningHabits(paths, stream)` 以 JSON 行回调交付 Engine 中可写入备份的输入习惯，返回日志中被跳过的行数。旧库通过 `StatusUnsupported` 明确报告缺少该函数。

## ABI 1.24：词库状态导出

`Library.DictionaryStateStream(paths, stream)` 以 JSON 行回调交付 Engine 的学习状态，供 Go 生成本地快照。旧库通过 `StatusUnsupported` 明确报告缺少该函数。

## ABI 1.25：词库状态合并

`Library.DictionaryStateMerge(paths, mainDictionary, maximumRecords, stream)` 在维护窗口内合并 Go 交付的快照学习记录，并返回 Engine 的合并统计。旧库通过 `StatusUnsupported` 明确报告缺少该函数。

## ABI 1.26：输入习惯合并

`Library.DictionaryHabitsMerge(paths, maximumRecords, stream)` 在维护窗口内合并 Go 交付的输入习惯记录，并返回写入、保留和修剪统计。旧库通过 `StatusUnsupported` 明确报告缺少该函数。

## ABI 1.6：表情目录

`Library.EmojiCatalog` 让 Engine 读取本地表情、颜文字和符号目录。请求和返回值沿用 `emoji_catalog_request` 的 JSON，插件符号组仍由宿主回退处理。

## ABI 1.7：英文补全

`Library.EnglishCompletions` 让 Engine 读取英文补全与纠错词库。请求和返回值沿用 `english_completions_request` 的 JSON。

## ABI 1.8：读音查询

`Library.Pronunciation` 让 Engine 读取英文和多语言读音表。请求和返回值沿用 `pronunciation_request` 的 JSON。ABI 1.27 的库由 Engine 返回读音片段，Go 完成释义行解析和结果编排，旧 ABI 仍回退到完整查询函数。

## ABI 1.9：单字手写识别

`Library.HandwritingLocal` 让 Engine 使用受信模型识别一个 420×420 画布上的笔画单元。多字手写的分格和候选组合由 Go 宿主完成。

## ABI 1.10：中文候选拆词

`Library.GlossBreakdown` 让 Engine 读取资源旁的中英文拆词表并生成候选的逐词英文释义。

ABI 1.27 的库由 Engine 只返回已去重片段的英文释义，Go 完成学习者短语、最长匹配和结果编排。旧库仍由 Go 绑定调用 ABI 1.10 的兼容入口。

## ABI 1.11：已学习释义

`Library.LearnedTranslation` 查询或写入 Engine 所有的私有已学习释义。

## ABI 1.12：汉字导入拼音预览

`Library.DictionaryHansEntries` 使用 Engine 的只读主词库把纯汉字文本转换为可导入的拼音词条。

ABI 1.27 的库由 Engine 返回拼音片段，Go 完成导入文本和条目 JSON 编排，旧 ABI 仍回退到完整函数。

`Library.CandidateGloss` 使用 ABI 1.28 的 Engine 候选释义窄接口。Engine 读取英文和非英文离线释义表，Go 绑定保留按 ABI 版本绑定的方式，旧库返回 `StatusUnsupported`。

`InputSession.Glide` 使用 ABI 1.29 的 Engine 滑行入口。旧库返回 `StatusUnsupported`，Android 传输层回退原生会话。

### ABI 1.13：五笔查码

`Library.WubiCodes` 使用 Engine 当前资源和代次中的五笔码表，返回 `settings_dictionary` 的 `wubi_codes` 结果 JSON。查询不取得词库维护租约。

### ABI 1.14：只读词库列表

`Library.DictionaryRequest` 接收 `DictionaryRequestPaths` 和 `{"operation":"list"}` 请求，返回 Engine 在启用方案和词库租约下读取的分页列表。当前请求不带 `kind`、`query` 和 `user_only` 时使用无筛选列表，支持 `kind` 的空查询分页。

双拼请求沿用旧设置宿主的接受范围，不套用偏好补丁的 1 MiB 上限。非法的大键仍返回原校验器的结构化问题；同一配置的 JSON 转义展开不改变结果。词库租约请求的独立 1 MiB 上限保持不变。

`Library.AcquireLease(paths, mode, timeout)` 只使用 `Paths.UserData` 和 `Paths.Dictionaries`，两个目录必须已存在且为绝对路径。`LeaseSession` 为共享租约，`LeaseSessionReadOnly` 只读打开已存在的锁文件，`LeaseMaintenance` 为独占租约；它们复用引擎的 `.msime-dictionary-access.lock`，也与 Rust 直接取的 `DictionaryAccess` 互斥。`timeout == 0` 只尝试一次，忙时返回 `StatusBusy`；正的小数毫秒向上取整，负数或超过 uint32 毫秒范围返回 `StatusInvalidArgument`。等待会占用当前 goroutine，设置应用必须从后台任务调用。

成功取得的 `Lease` 必须调用 `Release()`；锁文件会保留。租约是进程级对象，不具有输入句柄的线程亲和性，可由任意 goroutine 归还，重复 `Release` 是空操作，同一对象上的并发归还会串行。调用方不得复制持有租约的值，也不得在归还前遗失它；绑定不以 finalizer 代替显式释放。

### ABI 1.15：脚本模块独立校验

`Library.ValidateScriptModule(module, ScriptDeclaration{Permissions, Hooks, MemoryPages})` 只校验，不建立会话、实例化或执行脚本。通过返回 `nil` issue；不合规返回 `ScriptValidationIssue{Reason, Detail}`；ABI 或调用失败单独返回 `error`。`Reason` 是封闭诊断码，`Detail` 给作者展示、可能含模块字符串，不应记录日志。`MemoryPages` 必须提供实际声明值，零不会自动改成默认值；nil 能力与钩子列表编码为空数组。

旧于 1.15 的库照常打开，调用此方法返回 `StatusUnsupported`；未编入桌面解释器的 1.15 库同样返回该状态。动态与静态绑定注册相同的独立符号组，不因添加新接口提高旧方法的最低版本。

## Contracts

- One `Library` per process. The C library keeps process-wide caches and threads and must not be unloaded, so `Library` has no `Close`. `Open` fails when the library's ABI major version is not 1 or its minor version is older than 1.
- A `Session` serializes its calls with a mutex, so it can be shared between goroutines and `Close` never races a call; the C library would answer overlapping calls with `MSIME_ENGINE_BUSY`. Different sessions run in parallel.
- Strings the library lends (`Result`, `State`, `Candidate`) are copied into Go strings before the call returns; strings it allocates (paths, JSON) are copied and freed with `msime_engine_string_free`. Go strings in `msime_engine_paths` are pinned with `runtime.Pinner` for the duration of the call; nothing the library keeps points into Go memory.
- A failed call returns an `*Error` with the function name, the `Status` and the `msime_engine_last_error` text. `last_error` is thread-local, so the binding keeps the goroutine on one OS thread from the call until the text is read. `errors.Is(err, msimeengine.StatusBusy)` matches by status.
- JSON the README documents is typed (`Options`, `Entry`, `UserDictEdit`, `UserDictPage`); `NewSessionJSON` takes raw options for keys the binding does not type, and `StateJSON` returns `json.RawMessage` because its format is not part of the ABI.
- `SetLogCallback` registers one purego callback for the whole process (purego callbacks are never freed). The handler runs on any thread, including the library's own, possibly concurrently; it must be safe for concurrent use, return quickly, not panic, and not call into the library.

### ABI 1.16：构建信息

`Library.BuildInfo()` 返回 `BuildInfo{DebugAssertions,Scripts}`，反映已加载 Rust Engine 的编译条件，不反映运行时开关。它不建立会话、执行脚本或读写文件。旧于 1.16 的库照常打开，此方法返回 `StatusUnsupported`；动态与静态绑定使用同一独立符号组。无授权页导入可据此保留 Rust 的开发构建例外，不能从 Go 优化参数推测另一份库；模块校验成功而构建信息未知时，在落盘前回退，调用故障明确失败。

### ABI 1.17：等待脚本计划

`InputSession.SetScriptPlan(document, storage)` 在替换前要求 ABI 1.17，旧库明确返回 `StatusUnsupported`，仍可使用原来的 `SetScripts` 接口。文档沿用 `{packs:[...]}`，可带顶层 `grants_revision:{epoch,value}` 和各包 `pending:true`。等待包的 module/data 为空，保留位置和声明而不编译空模块；同哈希的已有缓存仍可运行，补回已批准字节后可正常重载。授权代次只在成功后生效，严格增长才恢复熔断。module/data 继续使用整数字节数组。

管理端必须先核对同一份清单、模块、有序数据的内容哈希；哈希不符时只送等待元数据，不能把新字节配上旧授权。调用方在聚焦前或显式重载安全点重新绑定，设置通知先记为待重载，保留下一次聚焦才更新实例的规则。回调的授权及 epoch 核对、失败重试和生命周期责任与原接口相同。

ABI 1.18 的 `InputSession.AdoptScriptHealth(existing)` 只报告旧健康文件是否存在，`PublishScriptHealth(write)` 在安全点同步交出封闭的停用记录数组，不输出次数、具体原因或文本。回调收到独立副本，错误与 panic 返回 `StatusStorage` 并保留重试；同会话重入返回 Busy。没有变化不回调，原生库关闭解释器时明确 Unsupported。

关闭改用 `CloseWithScriptHealth(write)`，在 destroy 和存储回写之后发布，防止漏掉 destroy 的组字结束钩子产生的停用。写失败后 worker 与已关闭句柄仍可重试此方法，不能继续输入或改用旧 Close 跳过诊断；成功后重复关闭为空操作。回调只在当前调用期间保留，不跨调用持有外国上下文。`core/pluginruntime.HealthPublisher` 持有文件探测、原格式组装及原子替换，并提供完整的 `Adopt`、`Flush` 和 `Close`。

ABI 1.19 的 `Library.DictionaryRead(DictionaryReadPaths, request)` 提供个人页、码表页、导出页和资源页原语，保留 `has_more` 与 `available`；能判定来源时提供 `user_inserted`，导出不伪造来源。业务筛选、来源标签和导出文本由 `core/dictionary/query` 负责；跨页读取由该业务持有同一共享租约。新函数组要求 minor 19，旧库返回 `StatusUnsupported`；原 `DictionaryRequest` 继续要求 minor 14，含义不变。动态与静态绑定都包含新增符号。

ABI 1.20 的 `Library.DictionaryExportRead(paths, includeLearned, offset, limit)` 提供全库导出页。新分组复用既有 C 符号和静态表，但独立要求 minor 20；旧库明确 Unsupported。是否纳入已学习多字拼音由参数传入，计数、筛选和全库扫描预算由 Go 持有，不在原语里统计。
