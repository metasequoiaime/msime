# Agent Note: 命名词库集合变更迁到 Go

Status: implemented

## Problem

Go 已能读取和写入集合文件，也能刷新部分待发送队列，但启用集合的新增、删除、切换和删除集合仍依赖 Rust 的条件分支。相同集合状态因此存在两套变更实现，待发送操作和用户原有词的保护规则也无法在 Go 路径中完整验证。

## Decision

集合的 `delete`、`set_enabled`、`add_words` 和 `remove_words` 统一通过 `core/dictionary/collections/mutate.go` 处理。Go 在同一把 `index.json.lock` 下读取完整索引、集合文件、`outbox.json` 和 `preexisting.json`，按已启用集合之间的词条归属排队加入或删除操作，再提交文件并调用现有 `Flush`。启用集合的词条写入会进入个人词库队列，停用、删除集合或移除词条时会抵消尚未发送的相反操作，并保留 `preexisting.json` 对用户原有词的保护。不同集合持有同一词时，只有最后一个已启用集合移除它才排队删除。

词条身份仍由 `kind`、编码长度、编码和词组成。新增词条必须匹配集合类别，移除请求只要求词条自身有效，类别不同的有效词不会匹配集合内词。个人词库队列正忙或失败时，集合文件和 outbox 保持已提交状态，返回当前视图让后续刷新重试。输入 Engine 的维护租约和输入行为仍由宿主负责。

## Alternatives considered

- 继续把启用集合的变更交给 Rust：可以少写一份队列状态机，但 Go 的集合读写边界会长期保留隐式回退，启用、停用和删除的文件行为无法由同一个实现维护，因此没有采用。
- 只把集合文件写入迁到 Go、不处理 outbox：代码更短，但会把集合元数据与个人词库状态拆成两个未同步的提交，重新启用或删除时会产生重复加入和错误删除，因此没有采用。
- 在 Go 中复制输入 Engine 的维护和应用流程：可以完全移除 Rust，但需要跨进程租约、应用回执和失败重试的另一套实现，超出本切片边界，因此没有采用。

## Consequences

集合四类变更和集合完整刷新现在共享 Go 的文件校验、outbox 合并和个人词库队列状态机，启用集合也不再因词条存在而隐式回退 Rust。集合文件损坏、个人队列繁忙和已有词回执仍按原错误与重试边界处理。显式整方法 Rust 回退仍可由路由层选择，默认路径不再使用这四类操作的 `collections_requires_sync` 分支。

## Verification

- `GOTOOLCHAIN=go1.27.4 go test -count=1 ./core/dictionary/collections ./core/dictionary/snapshot ./core/dictionary/personal` 通过。
- `GOTOOLCHAIN=go1.27.4 go test -race -count=1 ./core/dictionary/collections ./core/dictionary/snapshot ./core/dictionary/personal` 通过。
- `GOTOOLCHAIN=go1.27.4 go vet ./core/dictionary/collections ./core/dictionary/snapshot ./core/dictionary/personal` 通过。
- `pnpm run verify-notes` 与 `git diff --check` 在提交前运行。
- `core/svc` 的完整测试受本机 Homebrew Go 1.27.4 自带 `golang.org/x/text/unicode/norm` 生成表缺失影响，未将其记为通过。
