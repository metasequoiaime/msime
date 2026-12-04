# Agent Note: 词库更新回滚迁到 NSGo

Status: implemented

## Problem

词库更新的 `rollback` 只需要在本地状态根内取得 `update.lock`、校验上一代选择、交换 `active/previous`，并关闭自动更新。它没有网络或 Engine 依赖，却和联网检查一起留在 Rust，无法单独验证回滚的文件安全和原子发布。

## Decision

`core/resources/updates.go` 实现回滚的状态层，复用已经迁移的 `languagedicts` 选择校验、`storage` 私有文件操作和 `filelock` 独占锁。`core/svc/dictionary_updates_local.go` 负责 HostOptions、版本基线、错误码和 `rolled_back` 状态返回。写入顺序保持 Rust 的 `config.json`、`installed.json`、`status.json`，自动更新关闭，回滚后强制报告待重启。

## Alternatives considered

继续让整个 `updates` 请求交给 Rust 可以避免复制锁和选择文件逻辑，但会把无需联网的回滚与后台下载绑定在一起。直接交换 JSON 文档而不校验上一代选择代码量更少，却可能把损坏或过期代次发布为当前版本，因此复用已有完整选择校验。

## Consequences

回滚在 Go 中可独立测试，Rust 和 Go 通过同一状态文件和锁互斥。更新检查与自动任务仍在 Rust，回滚失败的网络无关错误继续映射为更新无效或存储错误，后续迁移联网动作时必须保留这组状态写入顺序。

