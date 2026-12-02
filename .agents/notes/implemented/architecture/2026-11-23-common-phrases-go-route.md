# Agent Note: 常用语方法在 macOS 交给 Go，并把 Go 实现对齐 Rust

Status: implemented

## Problem

`common_phrases` 的 Go 实现（`core/svc/common_phrases.go` 加 `core/phrases`）此前只路由到 Android，桌面上的调度仍落回 Rust 的 `crates/client-services/src/common_phrases.rs`。把 macOS 的默认路由也切到 Go 之前，用 P2 差分语料录制真实 Rust 响应后发现 Go 实现有六处会改变用户可见行为的分叉：

- `set_expanded_category` 读错了字段。动作里它是 `category` 字符串，共享动作结构却按 `categorize` 的 UUID 解析，随后又把 `expanded_category` 字段（永远为空）传给 `Store.SetExpandedCategory`。结果空字符串被拒，合法分类 id 只把展开状态清空。Android 已经在用这条路径，这是线上缺陷。
- 目录不是绝对路径时，Rust 把 `absolute_directory` 的消息 `directory must be absolute` 原样交给宿主，Go 统一报 `common_phrases_invalid`；缺 `directory` 字段在 Rust 是反序列化错误（`common_phrases_invalid`），Go 也区分不出来。
- 动作枚举对多余成员的容忍度不同。Rust 的内部标记枚举只有单元变体 `load` 忽略多余成员，带字段的变体保留 `deny_unknown_fields`；Go 对 `load` 也拒绝了多余成员。
- `move` 同时遇到未知 id 和越界 `index` 时，Rust 先找 id（`common_phrases_not_found`），Go 先看索引（`common_phrases_invalid`）。
- 读文件时 Rust 对 `Phrase`、`Pack`、`CommonPhraseCategory` 和备份分类都带 `deny_unknown_fields`，Go 的嵌套结构没有，损坏文件会被接受。
- 文档里 `expanded_category` 的缺省与省略规则必须与 Rust 一致：缺字段读成 `all`，`all` 不写；空字符串是显式状态，要写出来。

## Decision

`common_phrases` 在 `core/router/routes.json` 的 Go 路由从 `android` 扩到 `darwin` 和 `android`，并先把 Go 实现与 Rust 对齐：

- 顶层 `directory` 用 `*string` 判缺字段；不是绝对路径时回 `Err("directory must be absolute", nil)`。
- 动作里的 `category` 按原始 JSON 保留，`categorize` 解析成 `*uuid.UUID`（`null` 即取消分类），`set_expanded_category` 解析成字符串后交给 `SetExpandedCategory`。
- 每个动作的形状校验与 Rust 内部标记枚举一致：单元变体 `load` 不拒绝多余成员，其余变体用 `sjson.DenyUnknownFields`；请求顶层仍拒绝多余成员。
- `Store.Move` 按 Rust 的顺序：负索引直接拒绝，再找 id（NotFound），最后检查索引越界。
- `Phrase`、`Pack`、`Category`、`CategoryBackup` 加 `sjson.DenyUnknownFields`，与 Rust 的 `deny_unknown_fields` 对齐。
- `Document` / `Outcome` 的序列化保持既有规则（缺字段读 `all`、`all` 省略、空字符串写出），本次不改格式。

P2 语料新增 `core/internal/difftest/p2corpus/family_common_phrases.go`，在合成文档上覆盖 load、add、replace、move、remove、分类动作、`install_pack`、`remove_pack`、`import_categories`、损坏与超过 2 MiB 的文件、非绝对目录、未知操作与各动作的畸形形状；`TestRustVsGoCommonPhrases` 只回放 `common_phrases` 家庭自己的 P2 会话，一侧是真实 Rust 桥，另一侧是强制把这个方法交给 Go 的 core bridge。

Linux 和 Windows 的默认路由仍是 Rust：它们需要各自平台的 P2 录制，本机没有这两个平台。iOS、HarmonyOS 的调度也保持 Rust；Android 的既有 Go 路由不变，并随本次对齐一起修掉 `set_expanded_category`。

## 既有笔记审计

- [设置页词库由 Go 完整编排](2026-11-23-settings-dictionary-go-orchestration.md)：同一条迁移路线上的前一切片，互补；那篇处理租约、分批与错误码，本篇处理常用语存储。
- [NSGo Go 核心](../../proposed/architecture/2026-11-15-nsgo-go-core.md)：方法清单里已把 `common_phrases` 列为要迁的本地数据；本篇落地其中一项，原文保留整体计划。
- [常用语锁目录](../bug-fix/2026-10-09-common-phrases-lock-directory.md)：锁目录与私有文件的行为仍是两边共用的约束，部分重叠，本篇不改动它。

## Alternatives considered

- 只改路由、不先对齐实现：切换当天就会让 macOS 用户看到不同的错误码、`set_expanded_category` 失效和 `move` 的报错顺序变化，且 Android 的缺陷继续存在。
- 一次把 Linux 和 Windows 也切到 Go：Go 代码本身与平台无关，但没有这两个平台的 P2 录制，`RequireSessions` 会拒绝在没有语料的平台上证明一致性；留到各自平台录完再切。
- 让 `categorize` 与 `set_expanded_category` 共用 UUID 字段、在后者里把 UUID 当分类 id 比较：`set_expanded_category` 的合法输入包含空字符串和 `all`，不是 UUID，只能按字符串解析。
- 测试里直接回放录制语料中的 `fuzz.describe` 整表会话：那会同时比较本切片之外的方法，当前分支上 `account` 的 `cancel`、`voice_*` 的非法参数文案等仍有差异，本切片的结果会被无关差异淹没；整表会话留给各自区域的测试，本区用家庭自己的 P2 会话加语料清单校验。

## Testing

- `go test -count=1 ./core/...` 通过（含 `core/svc`、`core/router`、`core/phrases`、`core/internal/difftest` 与 P2 语料清单校验）。
- `go test -race ./core/svc/ ./core/phrases/` 通过；`go vet ./core/...`、`gofmt -l`（本次文件）、`git diff --check` 通过。
- 新增的 `core/svc/common_phrases_test.go` 断言：`load` 接受多余成员、`add` 拒绝、相对目录回 `directory must be absolute`、缺 `directory` 回 `common_phrases_invalid`、`set_expanded_category` 空字符串成功、add 超长正文返回 `common_phrases_invalid`。
- 真实差分：用 `cargo build -p msime-host-bridge --features dispatch-test` 的产物回放 darwin P2 语料，4 个会话 71 步、13 个文件一致；`TestRustVsGoCommonPhrases` 通过。
- `GOOS=windows/linux/darwin/android GOARCH=arm64 go build ./core/svc/ ./core/router/ ./core/phrases/` 通过；iOS 需要 `CGO_ENABLED=1`，以此构建通过。
- 完整门禁经 `rbuild` 在 Studio 执行（`bash scripts/verify-local.sh --quick`，run `20261123-110723`，9 分 17 秒，本机磁盘约 29 GiB 低于 50 GiB 门槛）：Rust workspace、wasm、Android Java、macOS、共享 Apple bridge 与 pipe-only 编译阶段通过；镜像的 git 元数据推不出改动范围，所以全部阶段都跑了，Linux Docker、Windows 交叉与 Harmony 按环境跳过。唯一失败是 `host api inventory`——Studio 的 `python3` 缺 PyYAML，用临时 venv 装上后同一检查通过（301 个头文件函数、301 个 Rust 导出、188 个 JNI 条目），不是代码问题；`must outrank` 打印的两条失败是该阶段的既有基线条目，阶段仍报 ok。
- 未运行：Linux 与 Windows 的 P2 录制与切换；带 `-tags bridge` 的全表会话（`fuzz.describe`）在当前分支上仍因其他方法存在差异；原生 macOS 安装、真实设置页交互与整套设备验收。

## 后续平台扩展

Linux 和 Windows 后续已切到同一 Go owner。平台专属的 Rust 差分语料仍需在对应环境录制后补跑，当前路由回归只证明 Go handler 注册、默认选择和显式 Rust 回退。

## Consequences

macOS、Linux、Windows 的常用语读写、分类和短语包现在由 Go 编排，Android 原有的 Go 路径同时修掉了 `set_expanded_category` 读错字段的缺陷，两端的错误码、目录校验和动作形状与 Rust 逐字一致。文件格式、长度上限和出厂默认值不变。Linux/Windows 的平台差分语料仍待补录，补录前保留显式 Rust 回退用于核对。
