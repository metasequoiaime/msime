# Agent Note: 社区皮肤安装迁到 Go

Status: implemented

## Problem

`community_skin_install` 需要把下载的皮肤同时应用为可撤销试用并写入命名皮肤库。Rust 入口把这两个有依赖的写操作串在一起，导入失败时还必须撤销试用。Go 已经拥有命名皮肤库和试用恢复实现，但缺少稳定社区 ID 导入与开始试用的组合入口。

## Decision

`community_skin_install` 在 macOS、Linux、Windows、Android 默认由 Go 处理。Go 先校验绝对状态目录、非空 UUID、皮肤名称和设计，写入 `KeyboardSkinTrial.json` 并以偏好 revision 应用自定义主题，再用稳定社区 ID 导入命名皮肤库。重复 ID 只刷新设计并保留本地名称，重复名称按 Rust 规则生成带序号的名称。命名库写入失败时调用同一试用恢复路径并返回原有社区错误码。

该切片复用 Go 的 `PreferencesStore`、私有目录、独占锁和 JSON 编解码，继续使用固定的试用记录、锁文件和命名皮肤库文件。Rust 只保留显式路由回退。

## Alternatives considered

继续由 Rust 负责整个组合操作可以避免复制试用开始逻辑，但会让已经迁移的 Go 皮肤库入口继续依赖 Rust，并阻断社区皮肤状态路径的 Go 化。拆成两个公开请求会把失败回滚责任交给每个平台宿主，容易留下不可恢复的试用记录，因此采用一个 Go 事务式组合入口。

## Consequences

社区皮肤安装的请求边界、试用记录和命名库写入现在由 Go 统一处理，重复下载和导入失败保持 Rust 的行为。开始试用与命名库导入之间仍是两个文件事务，进程崩溃时既有试用恢复机制负责收敛。该切片没有改变 UI，也没有进行真机验收。

## Verification

新增稳定 ID、试用记录和命名库响应测试。通过 `go test ./core/skin/library ./core/svc ./core/router`、`go vet`、`go generate ./core/router`、`pnpm run verify-notes` 和 `git diff --check` 后提交。
