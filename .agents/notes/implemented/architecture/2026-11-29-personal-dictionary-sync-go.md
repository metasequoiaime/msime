# Agent Note: 个人词库同步批处理迁到 Go

Status: implemented

## Problem

`personal_dictionary_sync` 的 Go 路由此前只能转交 Rust。Go 已经拥有 `PersonalDictionaryStore`、个人词条 Engine 适配器和维护租约入口，继续把待处理队列留在 Rust 会让集合 outbox、个人队列和设置页使用不同的业务边界。

## Decision

Go 在已经注入 `PersonalDictionaryEngine` 与 `AcquireMaintenanceLease` 的宿主上处理完整个人词库同步。同步先取得 Engine 的独占维护租约，再在 `sync.lock` 内取出全部待处理请求，逐项调用同一 Engine 适配器，并把每项成功、已存在或失败结果写回队列；维护租约竞争时保留请求为 `pending`，不把它标成失败。批处理完成后在同一状态事务中刷新请求页，返回 `applied_count`、`pending_count`、`failed_count` 和快照错误。

集合请求使用 `collections-` 前缀识别已存在词条，已存在项进入 `alreadyPresent` 回执并保持集合停用时不删除用户原有词条。普通个人请求仍允许 Engine 按原有编辑语义处理同身份词条。页面刷新支持无筛选直读，也支持按词条种类、ASCII 编码前缀和非 ASCII 词条内容筛选，扫描上限为 20,000 条。

没有 Go Engine、维护租约入口或完整 HostOptions 的调用继续走 Rust。Android 专用的队列入口和显式 `MSIME_CORE_ROUTE=personal_dictionary_sync=rust` 继续可用。Go 的状态文件格式、锁文件名和错误字段沿用现有 `PersonalDictionaryStore` 契约。

## Alternatives considered

- **只迁空闲刷新页。** 实现简单，但待处理请求仍需要 Rust 维护另一个队列 owner，集合词条的已存在回执无法在 Go 业务里闭合，因此继续推进到持租约的完整同步。
- **给 `engine-capi` 新增事务式批量结果 ABI。** 能逐项返回 `Written` 和 `AlreadyPresent`，但现有 Go Engine 已有可复用的维护租约和单条编辑接口，新增 ABI 会扩大 libmsime_engine 的跨语言契约。当前先在同一租约内顺序应用并保留每项状态，后续若需要原子批量再单独立项。
- **直接读取 Engine SQLite 判断已存在词条。** 能减少 Engine 调用，但越过 Engine 唯一数据所有者边界，也会绕过词库锁和数据库格式兼容规则，因此不采用。

## Consequences

个人词库同步、命名词库集合 outbox 和 Go 状态文件现在可以在同一 Go 路由中继续演进。维护租约竞争不会丢失待处理请求，失败条目保留原有可重试状态。顺序调用单条 Engine 编辑没有 Rust 批量事务的单次提交效率，单条成功后进程中断时队列会保留已确认结果，下一轮从剩余请求继续。未注入 Go Engine 的旧宿主仍由 Rust 完成，不改变其运行条件。

## Verification

Go 单测覆盖空闲刷新、待处理请求应用、维护租约缺失时的 Rust 回退、失败状态保存、已存在集合请求回执和筛选页。`go test ./core/...`、`go test -race ./core/dictionary/personal ./core/svc`、`go vet ./core/dictionary/personal ./core/svc`、`pnpm run verify-notes` 和 `git diff --check` 通过。真实输入宿主、Android 设备和完整 Rust ABI 差分仍需在对应 PR 检查中验证。
