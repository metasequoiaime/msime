# Agent Note: 词库写入与导入重置由 Go 编排

Status: implemented

## Problem

列表、导出和计数已由 Go 持有，`dictionary` 的编辑、导入和重置仍调用 Rust Host API。旧个人编辑 ABI 按代次文件推断版本、缺少内置词条编辑与批量事务，也不能让 Go 在重置前后持有同一维护租约。导入的拼音算法使用工作代次，不能拿只读随包预览代替。

## Decision

ABI 1.21 追加三个导出：`msime_engine_dictionary_entry` 提供校验、完整拼音切分与工作代次读音；`msime_engine_dictionary_writer_open` 取得独占维护窗口和已解析路径；`msime_engine_dictionary_writer_apply` 在同一窗口内执行个人编辑、内置权重、最多 128 项的批量事务和 Engine 重置，`msime_engine_dictionary_writer_close` 释放窗口。Rust 只调用既有 Engine 原语，不编排业务、不直接改词库、不新增 Host API 回退；窗口存活期间共享会话与另一维护请求被拒绝，重复关闭安全，关闭后调用返回明确错误。

Go 在 `core/dictionary/mutate` 持有 HostOptions、校验顺序、版本限制、来源判断、请求回执、分块事务和失败后的逐行重试。`edit` 保持个人与内置条目的只读规则，内置条目只允许调整权重且必须保持身份；`import` 解析 `standard` 与 `rime` 两种格式，汉字段落按工作代次做整词拼音，按 128 条分块提交，整块失败时在仍存活的维护窗口内逐条重试并保留行号。`reset` 先清理待合并学习文件，再重置 Engine，最后把启用的命名词库重新入队；集合不可用时报告 `collections_error`，不伪装成功。

导入解析按真实 Rust 规则修正既有 Go 解析器的差异：大写折叠只处理 ASCII，不把其他 Unicode 字符小写；Rime 百分比先做有限性与范围检查再四舍五入；拼音的空格只在 Rime 格式接受；粤拼只接受 1 到 6 声且必须有字母；语言标签的后续字段单独校验。稳定错误码与封闭消息保持原样，不回显路径或原请求。

`Deps.DictionaryMutationEngine` 由 daemon、过渡 bridge 与 NSGo 传输分别注入同一份进程唯一 Engine。`dictionaryReadCall` 之后的 `dictionaryMutationCall` 只处理 `edit`、`import`、`reset`，其他动作继续走原边界；没有注入 Engine 时明确返回 `engine_unavailable`，不再把未迁移的写请求重放给 Rust。

## 既有笔记审计

- [读取编排](2026-11-22-dictionary-read-go-orchestration.md)：部分重叠，读取、来源选择和只读租约仍归那一篇；本篇接管写入维护窗口与副作用，双方互链。
- [全量设计](../../proposed/architecture/2026-11-15-nsgo-go-core.md)：部分重叠，本篇推进词库冷路径，不替代快照、同步、默认部署或设备验收。
- [汉字导入预览](2026-11-20-engine-dictionary-hans-go-route.md)：部分重叠，预览继续只读随包资源；实际导入使用工作代次读音。

## Alternatives considered

- 复用旧逐条编辑最省接口，但它自己取锁，不能在一个 Go 维护窗口中嵌套调用，也会丢 edition、内置来源和分块事务语义，因此追加会话。
- 将完整导入和重置流程封进 Rust 能复用 Host API，但会把应迁到 Go 的解析、报告和集合业务继续留在 Rust，因此只保留 Engine 原语。
- 让 Go 直接操作词库数据库不需要新 ABI，但绕过日志、回执、缓存和维护租约，不采用。
- 在旧 ABI 上追加操作可以少维护一个句柄，但旧编辑按代次文件推断版本，无法表达同一维护窗口内的批量事务与逐行重试；新会话把能力探测和拒绝边界一起显式化。

## Testing

- Rust：在 Mac Studio 上以 `CARGO_PROFILE_DEV_DEBUG=1 cargo build -p msime-engine-capi -p msime-host-api` 构建通过。macOS 的 dev 配置默认剥离调试信息，直接 `cargo build` 产出的 dylib 以 `mis-aligned LINKEDIT string pool` 被 `dlopen` 拒绝；这是既有平台限制，不是本次改动。
- `cargo test -p msime-engine-capi --lib` 48 项通过，`cargo clippy -p msime-engine-capi --all-targets -- -D warnings`、`cargo fmt --all -- --check` 通过。
- 本机 `cbindgen --config cbindgen.toml --crate msime-engine-capi` 生成的完整头与提交的 `include/msime_engine.h` 逐字节一致；远端 `bash crates/engine-capi/tests/c-example.sh --update-header` 通过动态库、静态库和系统 SQLite 静态库三种示例，并完成 C11／C++17 头文件检查。
- Go：`go test ./core/...` 全部通过；`go test -race ./core/dictionary/mutate ./core/dictionary/import ./core/svc ./core/engine ./core/router`、`go vet ./core/...`、`git diff --check` 通过；`apps/settings-nsgo/internal/rust` 通过。
- 真实库对照：`MSIME_ENGINE_LIB=target/debug/libmsime_engine_capi.dylib MSIME_DICTIONARY_RUST_LIBRARY=target/debug/libmsime_host_api.dylib go test -tags "engine bridge" ./core/svc -run '^TestDictionaryMutationsMatchRustHostAPIAndState$'` 在 macOS 上通过（6.989s）。覆盖个人新增与重复、内置权重增删与身份拒绝、七类词条、各 edition、非法 code／权重／控制字符、部分导入、英文连字符、Rime 百分比与 NaN／Inf、汉字段落、非法请求 id 的优先级、重置，并逐字节对照 Rust Host API 的完整信封，同时比较数据库行、JSON 内容和待合并文件。
- Go 绑定在 `crates/engine-capi/go` 以 `-tags msime_engine_lib` 通过 writer 生命周期、共享租约互斥、重复关闭和关闭后拒绝。
- 未运行：本机磁盘约 48 GiB，低于仓库规定的 50 GiB 新构建门槛，`scripts/verify-local.sh --quick` 没有执行；Rust 构建与 C 示例在 Studio 上完成。冻结 ABI 1.20 的旧库拒绝、静态 archive 绑定、Android／Windows 真机运行与整套安装验收均未验证，不能据此声称跨平台完成。

## Consequences

写入后的数据库状态、日志回执和文件副作用由实测对照覆盖，读取测试不能替代。仓库外的调用方需要按 ABI 1.21 探测能力；旧库会明确拒绝写入会话。出厂默认值、缺字段读取规则、数据库格式和同步协议不变。原生 IME 的完整 Core 接线、Windows named pipe、移动端通道和设备验收仍是后续工作。
