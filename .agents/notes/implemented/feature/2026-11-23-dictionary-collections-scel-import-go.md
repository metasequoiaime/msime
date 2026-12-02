# Agent Note: 细胞词库导入交给 Go 并对齐 `dictionary_collections` 的导入分派

Status: implemented

## Problem

`dictionary_collections` 的纯文本导入已经在 Go 里跑了几个切片，但同一个 `import` 动作的另一半——搜狗细胞词库（`format: "scel"` + `bytes_base64`）——仍整条回退 Rust，`hans` 之外的文本导入也因此只在「Go 支持的格式」上被验证过。同时 Go 侧的入口校验比 Rust 的 `HostOptions` 契约宽松：选项只用 `dictionaryCollectionsOptions` 读一个子集、`id`/`text` 用 `string` 无法区分「缺席」与「空串」、请求上限是 2 MiB（Rust 是 17 MiB），内建词库的保留 id 报 `collections_invalid`（Rust 报 `builtin_locked`）。新录的 P2 差分还抓出三处 Go 与 Rust 的实际行为差：`import` 之后 Go 总会写一份空 `preexisting.json`、个人词库请求缺 `previous` 键且多写空 `alreadyPresent`、新建集合的导入不按「已在其他启用集合里」跳过排队，排队请求 id 也用带连字符的 UUID 而不是 Rust 的 32 位简单形式。

## Decision

`core/dictionary/collections/import.go` 的重写把文本导入拆成共享的 `importText`（带 `flip`、`storageFormat`、`parseFormat`）并新增 `ImportSCEL` 与 `ImportHans`。`Import` 与 `ImportSCEL` 的 `id` 参数改成 `*string`，把 Rust `Option` 的「没给」与「给了空串」分开。`ImportHans` 接收 Engine 已生成的 pinyin 词条，保留 `hans` 来源并复用同一套集合状态、去重、容量和 outbox 事务。顺序照 Rust `import_text`：先格式、再 id/名称、再取锁读状态并核对 kind/上限/not-found，最后才检查文本（BOM、空、超长、控制字符 → `importx.ForText` → 解析）。

`core/svc/dictionary_collections.go` 的 `import` 分支改成照 Rust `DictionaryCollectionsAction::Import` 的匹配臂分派：`scel` 带 `bytes_base64`（含空串）且文本缺席或为空 → 解 base64 后导入；`scel` 其余 → `collections_invalid`；`hans` 在注入 `DictionaryHansEngine` 且 Engine 返回每个输入行的词条时由 Go 导入，缺少 Engine、转换失败或条数不符时保留 Rust 回退；非 `scel` 带字节 → `unsupported_format`；非 `scel` 带文本 → 文本导入（空串也送回）→ `import_empty`；两者都缺 → `collections_invalid`。选项改用 `serde.Parse` 读完整的 `dictionaryHostOptions`，解析失败整份交回 Rust；`api_version != 1` → `unsupported host API version`；`Preferences.Validate()` 失败或不在版本表里的 `edition` → `collections_invalid`；共享目录缺失或相对 → `personal dictionary shared directory unavailable`。请求上限改为 `17 << 20`，与 Rust `DICTIONARY_COLLECTIONS_REQUEST_LIMIT` 一致。

`parseCollectionID` 对 `"builtin"` 与 `"builtin:*"` 返回新的 `ErrBuiltinLocked = "builtin_locked"`，导入路径与 `Rename`/`Delete` 等动作统一走它。SCEL 解码错误按 `scel_error` 映射：`Unsupported` → `unsupported_format`、`TooLarge` → `collections_too_large`、`Empty` → `import_empty`、`Malformed` → `import_malformed`，其余 → `collections_invalid`；SCEL 只接受 `pinyin`，来源存 `format: "scel"`，转出的文本按 `Standard` 解析且不换列。

差分暴露的三处行为差一并修正：

- `writeMutation` 与 `Flush` 按 Rust 的 `preexisting_dirty` 语义只在这次真的增加或移掉身份时才写 `preexisting.json`，空表不再留下 Rust 没有的文件。
- 个人词库 `Request` 的 `previous`、`replacement` 去掉 `omitzero`（Rust 是没有 skip 的 `Option`，缺席写 `null`）；`State.AlreadyPresent` 改成 `omitempty`（Rust 是 `skip_serializing_if = "Vec::is_empty"`）。
- 新建集合的导入按 Rust `append` 检查其他已启用集合，已有同一词时只入集合、不排队；排队请求 id 改用 `simpleUUID()`，与 Rust `Uuid::new_v4().simple()` 的 32 位形式一致。

共享测试夹具放进新包 `core/dictionary/scel/sceltest`（`Build`/`Base64`/`Empty`），collections 单测、svc 单测与 P2 语料都用同一份合成 SCEL 字节，不入库真实样本。

## Alternatives considered

- 只在 `core/svc` 加一个 `scel` 分支、把解码后的文本交给现有 `Import`：代码最少，但 `Import` 的存储格式只能从 `format` 推成 `standard`，会把来源记成 `standard` 而不是 `scel`，`third_party_matches` 的第三方识别就失效了；因此新增 `ImportSCEL` 与显式的 `storageFormat`。
- 把 `hans` 先转成普通文本再调用 `Import`：会把来源格式记成 `standard`，并重新引入列顺序解析，因此新增 `ImportHans`，只复用写入事务。
- 继续用 `dictionaryCollectionsOptions` 读选项并自己补校验：Rust 的 `HostOptions` 是 `deny_unknown_fields` 加多个必填字段，手写子集会在「多一个成员」「缺一个必填」「偏好不合法」上给出和 Rust 不同的错误，而这些正是宿主最容易传错的形状；差分语料因此必须用真实解析结果，解析不了就整份交回 Rust。
- 保持「总是写 `preexisting.json`」并在差分层里豁免这个文件：会让 Go 的文件树永远比 Rust 多一个文件，也会掩盖真正该写它的场景（收到「本来就存在」回执、停用集合导致身份被剪掉），因此改行为而不是改断言。
- 把 SCEL 字节在 svc 层解码成文本再调 `Import(directory, id, name, kind, "standard", text)`：省一个入口，但列序翻转与来源格式都会错，且无法把 `scel_error` 一一映射回集合错误码。

## Testing

- `go test -count=1 ./core/...` 全部通过；`go test -race -count=1 ./core/dictionary/collections ./core/dictionary/personal ./core/svc ./core/dictionary/scel/...` 通过。
- `go vet ./core/...` 通过；`gofmt -l` 对本次改到的文件无输出（`core/router/phase2_windows_settings_route_test.go` 的格式漂移自 HEAD 起就存在，与本切片无关）；`git diff --check`、`pnpm run verify-notes` 通过。
- 多平台构建：`GOOS=linux/windows/darwin GOARCH=amd64/arm64 CGO_ENABLED=0 go build ./core/...` 通过；`GOOS=android GOARCH=arm64` 因 purego 要求 cgo 失败（`undefined: cgo.Dlopen`），已知边界，未记为通过。
- 单测：`core/dictionary/collections/import_scel_test.go` 覆盖 SCEL 新建集合的来源与词条、`id` 为空/内建前缀先于文本报错、名称无效时不建集合目录；`core/svc/dictionary_collections_test.go` 另覆盖注入 `DictionaryHansEngine` 后的 Go 导入和缺少 Engine 时的 Rust 回退；SCEL 拒绝形状和 17 MiB 请求上限继续覆盖。
- 真实差分：新增 `core/internal/difftest/p2corpus/family_dictionary_collections.go`，方法 `dictionary_collections`，darwin 录制 7 个会话（文本各格式与换列、拒绝形状、导入已有集合、SCEL 成功、SCEL 拒绝形状、停用目标集合、名称/id 先于目录）：`go run ./core/internal/difftest/p2corpus -goos darwin -family dictionary_collections`。新增 `TestRustVsGoDictionaryCollections` 用 `target/debug/msime-host-bridge`（`--features dispatch-test`）回放，7 个会话 57 步、66 个文件和目录逐字一致。
- 未运行：Linux 与 Windows 的 P2 录制（本机没有这两个平台），切路由时按同一命令录两遍一致才写盘；本机磁盘约 31 GiB 低于 50 GiB 门槛，`scripts/verify-local.sh --quick` 未执行；Rust 侧没有改动，未重编 Rust 或跑 C 入口对照；原生 macOS 安装、真机设置页导入与移动端设备验收都没有执行。

## Consequences

`dictionary_collections` 的 SCEL、在 Engine 成功返回完整词条时的 hans 导入、文本导入、内建 id、选项契约和 outbox 到个人队列的 `flush` 现在由 Go 直接处理。Rust 仍承接缺少 Engine、部分 hans 结果和转换失败，以及 `synchronize`。社区词库安装后来由[社区词库集合安装迁到 Go](../architecture/2026-12-03-dictionary-collections-community-go.md)接管。代价是 Go 侧多维护一份 SCEL 错误映射、结构化 hans 转换入口与导入分派表，并且这些分派必须与 Rust 那一侧保持同步，直到 Rust 边界删除。差分还带出两处共享代码的行为修正（个人词库序列化与 `preexisting.json` 写条件），这两处在任何走 Go 个人词库队列的宿主上都会生效。

## 既有笔记审计

- [命名词库只读加载迁到 Go](../feature/2026-11-20-dictionary-collections-load-go-route.md)：同一方法的前序切片，那篇把 SCEL 留给了 Rust，本篇翻转了那一条并已在那篇加互链；其余边界（`load`、`create`、文本导入）继续适用。
- [个人词条待发送入队迁到 Go](../feature/2026-11-22-dictionary-collections-queue-go.md)：`queue_words` 与本篇的导入都写同一份 outbox；本篇不扩大 `flush` 的 Engine 范围。
- [命名词库集合变更迁到 Go](../feature/2026-11-22-dictionary-collections-mutations-go.md)：本篇的导入沿用它的 `writeMutation`/`Flush` 边界，并修正了 `preexisting.json` 的写条件。
- [细胞词库文本转换入口迁到 Go](../architecture/2026-11-20-dictionary-scel-go-route.md)：`dictionary_scel_text` 的解析器就是本篇复用的 `core/dictionary/scel`；本篇只接上集合导入这一端。
- [词库快照与输入习惯的四项文件操作交给 Go](../architecture/2026-11-23-dictionary-snapshot-go-route.md)：同一迁移路线的前一切片，共享 P2 差分范式与 `dictionaryHostOptions`。
- [NSGo Go 核心](../../proposed/architecture/2026-11-15-nsgo-go-core.md)：整体计划；本篇落地其中 `dictionary_collections` 的导入部分。
