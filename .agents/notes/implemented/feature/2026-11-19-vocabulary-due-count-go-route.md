# Agent Note: 待复习计数入口迁到 Go

Status: implemented

## Problem

`vocabulary_due_count` 仍由 Rust 处理，但词书读侧和私有存储基础已经有 Go 实现。这个入口只需要读取进度文档、选中的一本内置或导入词书并复用队列计数规则，适合先接入 Go。

## Decision

macOS、Linux、Windows 和 Android 的 `vocabulary_due_count` 默认进入 Go。Go 复刻进度文档的 4 MiB 上限、私有目录、`vocabulary-progress.lock` 独占锁、缺失文件返回 0、日历日期校验、卡片到期判断、新卡每日额度和会话上限。内置词书只读取选中的 `resources/wordbooks/<id>.json`，导入词书复用现有 `WordbookLibrary`。

没有 `plugins` 时，Go 处理直接 `resources`，也处理能解析出绝对资源根的 `host_options`，包括准备布局中经过资源更新记录校验的随包资源目录。两者同时提供、HostOptions 无法解析或资源根不满足限制时仍交给 Rust。插件词书读侧的后续迁移见[插件词书读侧迁到 Go](2026-11-19-vocabulary-plugin-wordbook-go.md)，安装、删除和摘要列表仍由 Rust 持有。`MSIME_CORE_ROUTE=vocabulary_due_count=rust` 仍可逐方法回退。

## Alternatives considered

直接把所有请求都改成 Go 会在插件词书或无法解析的 HostOptions 上丢掉 Rust 已支持的行为，因此只扩大到能复刻资源根规则的 HostOptions 文档。继续让所有 HostOptions 请求留在 Rust 可以避免重复资源更新记录校验，但会让仅有 HostOptions 的桌面宿主无法验证 Go 的同一套进度读取和计数逻辑。

## Consequences

桌面和 Android 的直接资源路径、可解析的 HostOptions 资源根以及插件词书已经由 Go 计算，无法解析的 HostOptions 仍保留 Rust owner，形成明确的阶段性边界。Go 侧目前不写复习进度，复习页面的 `vocabulary_review` 仍由 Rust 处理。未重编完整 APK，也未在真机菜单上验收待复习条目。

## Verification

`go test ./core/vocabulary ./core/svc ./core/router`、`go test -race ./core/svc ./core/router`、`go vet ./core/vocabulary ./core/svc ./core/router`、Android 和 Windows `go test -c`、`pnpm run verify-notes`、`git diff --check` 通过。测试覆盖缺失进度、导入词书、内置词书、插件词书、到期卡和新卡额度、HostOptions 资源根解析，以及逐方法 Rust 回退和无法解析路径交接。
