# Agent Note: 命名词库只读加载迁到 Go

Status: implemented

## Problem

`dictionary_collections` 同时包含集合编辑、个人词库队列、Engine 同步和社区安装。完整迁移会复制写入状态机和跨进程队列，但 `load` 只需要在集合目录锁内读取并校验已有文件，适合作为独立的 Go 存储边界。

## Decision

`dictionary_collections` 在 macOS、Linux、Windows、Android 默认由 Go 处理 `operation: "load"`、`create`、`rename`、纯文本导入、空集合的 `set_enabled`、禁用集合的 `add_words/remove_words`、不影响个人词库的 `delete` 和只读的 `third_party_matches`。Go 复用 `storage` 和 `filelock` 打开 `<preferences_directory>/DictionaryCollections`，读取并校验 `index.json`、集合文件、`outbox.json` 和 `preexisting.json`，创建启用的空用户集合、修改集合名称、切换不会触发队列的启用标记、修改禁用集合词条、删除没有待发送操作且不会影响 Engine 的集合，返回与 Rust 相同的集合摘要、格式列表、待发送计数和第三方命中下标。启用集合的 Engine 同步、`hans` 与 SCEL 导入、社区安装和同步继续回退 Rust。

校验保留版本、数量、UUID、来源、集合词条归属、重复身份、待发送操作和文件大小边界，读取期间持有 `index.json.lock`。第三方核对按 Rust 规则折叠五笔种类、移除拼音分隔符和空白，并返回输入下标。Go 不读取 Engine 或个人词库 SQLite。

## Alternatives considered

把所有集合操作切到 Go 会把个人词库队列、Engine 维护租约和同步失败重试一起复制，超出纯文件读取边界。只在 Go 中读取 `index.json` 可以减少代码，但会把损坏的集合文件和 outbox 当成有效状态，破坏 Rust 的 corruption 保护。因此采用完整状态校验、空集合创建并保留复杂操作回退。

## Consequences

空集合创建、集合重命名、标准、Windows 与 Rime 文本导入、集合启用切换、词条编辑、安全删除、已存在集合的只读加载和第三方词库发布前核对不再依赖 Rust，移动端也可以使用同一份文件读取实现。集合词条的个人词库队列刷新仍由共享的 Go 队列实现，Engine 本身的维护与输入行为不在本迁移范围内。当前没有进行 UI 或真机验收。

## Verification

新增空目录、有效集合、outbox 计数和第三方命中测试、Go 服务入口测试与 Router 回退测试。通过相关 Go 普通/race/vet、全量 `go test ./...`、`go generate ./core/router`、`pnpm run verify-notes` 和 `git diff --check`。


## 本轮追加：纯文本集合导入迁到 Go

- Go 现在处理 `standard`、`txt`、`windows` 和 `rime` 导入，复用 `core/dictionary/import` 的逐行解析规则，保留失败行、重复项、列序交换和集合容量截断报告。
- 新集合和已有集合都在 `index.json.lock` 内更新集合文件与 outbox，启用集合的新增词条会进入现有个人词库队列，再由 `flush` 继续发送。
- `hans` 需要 Engine 提供汉字读音，SCEL 需要二进制解码，社区安装需要资源校验，这些操作继续走 Rust。**SCEL 导入后来在 [细胞词库导入交给 Go](2026-11-23-dictionary-collections-scel-import-go.md) 切成 Go，本篇其余边界仍适用。**

本轮验证：

- `GOTOOLCHAIN=go1.27.4 go test ./core/dictionary/collections ./core/dictionary/personal` 通过。
- `GOTOOLCHAIN=go1.27.4 go test -race ./core/dictionary/collections ./core/dictionary/personal` 通过。
- `GOTOOLCHAIN=go1.27.4 go vet ./core/dictionary/collections ./core/dictionary/personal` 通过。
- `pnpm run verify-notes` 与 `git diff --check` 通过。
- `go test ./core/svc` 仍受本机 Homebrew Go 1.27.4 自带 `golang.org/x/text/unicode/norm` 缺少生成文件阻断，未将服务包测试写成通过。

截图：无。
