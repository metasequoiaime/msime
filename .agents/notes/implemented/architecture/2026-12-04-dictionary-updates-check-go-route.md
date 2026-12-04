# Agent Note: 词库更新检查与自动任务迁到 NSGo

Status: implemented

## Problem

词库更新的 `check` 与 `automatic` 负责读取 GitHub Release、核对清单和资产摘要、安装不可变资源代次，并持有跨进程更新锁。前面的切片已经迁移本地状态、配置和回滚，但检查仍完全经过 Rust，导致更新功能的主要业务路径没有进入 NSGo。

## Decision

`core/resources/dictionary_check.go` 持有检查编排。它通过注入的 `DictionaryUpdateFetch` 读取 Release API、manifest 和词库资产，固定接受官方 GitHub Release URL，逐个尝试项目 CDN 与原地址并核对长度和 SHA-256。manifest 通过格式、版本、日文模型 magic、许可和文件摘要校验后，Go 生成并校验新的资源选择，写入 `generations`、`installed.json` 和 `status.json`。

`core/svc/dictionary_updates_local.go` 使用现有 `netx.Service` 注入 HTTP 客户端。`automatic` 仍先执行每日节流和未来时间戳恢复，未到期时只读返回状态。到期的自动检查和手动 `check` 使用同一 Go 资源流程，缺少网络服务时直接返回 Go 的网络错误。

## Alternatives considered

只把 Release API 读取迁到 Go、继续让 Rust 安装代次，改动较小，但会留下跨语言状态写入和锁顺序，无法保证检查失败时旧选择保持不变。复用资源包下载器也能减少代码，但词库更新需要官方 API 摘要、manifest 兼容性和不可变代次选择的专用校验，因此建立独立的注入式下载边界。

## Consequences

词库更新检查、自动触发、清单校验和代次发布现在可以在 Go 测试中用合成 Release 完整验证，网络依赖由 `netx` 统一管理。资产暂存文件按摘要命名并支持 HTTP Range 续传，完整下载后删除；成功检查会按活动、回退、最近加载和代次清单保留仍被引用的目录，再尝试回收无引用代次。下载中断取消的 UI 细节仍需后续增强。

