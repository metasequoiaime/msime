# Agent Note: 个人词库队列与集合完整刷新迁到 Go

Status: implemented

## Problem

`dictionary_collections.queue_words` 已经把备份恢复的个人词条写入兼容的 `outbox.json`，但随后的 `flush` 仍把这些只涉及 `PersonalDictionary/sync.json` 的操作交给 Rust。这样 Go 只能写入待发送状态，不能完成这一类状态机的发送闭环。

## Decision

Go 新增个人词库状态存储，按 Rust `PersonalDictionaryStore` 的 `sync.json`、`sync.lock`、活动请求上限、身份冲突和批量请求 ID 规则读取并追加待处理请求。集合刷新在持有 `index.json.lock` 时检查完整集合目录，选择可发送批次、调用个人队列入队、处理已有词回执、删除已发送 outbox 项并返回 `sent`。集合词条的文件变更和删除操作由 Go 维护，Engine 本身的维护租约与输入行为仍属于宿主边界。

个人状态读取保留 Rust 已有字段和旧文件可读性，词条校验覆盖已存行允许的传输编码，包括带数字的旧 `quickPhrase` 编码；回执确认按 Rust 的有序列表删除规则写回。Go 发送失败时不修改 outbox，由原 Rust 路径继续处理。

## Alternatives considered

- **让 Go 直接改集合词条并同时应用 Engine。** 这需要把输入 Engine 的维护租约和应用回执复制到集合包，超出个人词库队列接口，因此没有采用。
- **只实现 `sync.json` 读取，不接管 `flush`。** 这样不会改变风险，但 `queue_words` 之后仍必须经过 Rust，迁移没有形成可验证的发送闭环，因此没有采用。
- **把集合文件变更继续留在 Rust。** 这样会让已经具备个人队列和回执处理能力的 Go 刷新仍依赖 Rust，且同一份集合状态由两种实现写入，容易产生边界漂移，因此没有采用。

## Consequences

备份恢复的无归属个人词条和集合词条在 Go 路由中可以完成一批批入队，发送成功后 outbox 与个人队列状态保持一致。活动队列已满、请求冲突、个人状态损坏或目录不可用时保留待发送状态，下一次刷新可以继续处理。Go 只维护文件和个人词库队列，不代替输入 Engine 的维护租约与输入行为。

## Verification

- `go test ./core/dictionary/personal` 通过，覆盖缺省状态、批量入队、容量、身份冲突、旧 quickPhrase 编码和回执确认。
- `go test ./core/dictionary/collections` 通过，覆盖无归属词条发送、outbox 清理和已有集合文件校验。
- Go 服务定向测试未能运行，本机 Homebrew Go 1.27.4 的 vendored `golang.org/x/text/unicode/norm` 缺少生成文件，完整 `core/svc` 编译在该环境错误。
- `verify-notes`、`git diff --check` 和提交前路由生成检查待本轮提交前运行。


## 本轮追加：集合完整刷新迁到 Go

- `dictionary_collections.flush` 现在读取并校验完整集合索引、集合词条、`outbox.json` 和 `preexisting.json`，集合加入与删除都按个人词库队列的容量和请求状态送入 Go。
- `already_present` 回执会写入 `preexisting.json`，确认成功后从个人词库状态移除；集合删除遇到受保护身份会丢弃待删除操作。待处理请求跳过，失败的删除请求可以重试，个人队列正忙、容量不足或请求冲突时保留 outbox 等待下次刷新。
- 服务入口不再因为集合词条把 `flush` 交给 Rust，只有仍未迁移的其它集合操作继续保留 Rust 边界。

本轮验证：

- `GOTOOLCHAIN=go1.27.4 go test ./core/dictionary/personal ./core/dictionary/collections` 通过。
- `GOTOOLCHAIN=go1.27.4 go test -race ./core/dictionary/personal ./core/dictionary/collections` 通过。
- `GOTOOLCHAIN=go1.27.4 go vet ./core/dictionary/personal ./core/dictionary/collections` 通过。
- `pnpm run verify-notes` 通过。
- `git diff --check` 通过。
- `go test ./core/svc` 仍受本机 Homebrew Go 1.27.4 自带 `golang.org/x/text/unicode/norm` 缺少生成文件阻断，未将服务包测试写成通过。

截图：无。
