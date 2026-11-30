# Agent Note: 资源包收编入口迁到 Go

Status: implemented

## Problem

`resource_pack_adopt` 要把升级前随包解压在 source 目录的资源文件无复制地收编到资源包目录。文件必须按锁文件摘要校验，发布清单最后写入，失败时已移动文件要回到 source，资源包目录和跨进程写操作要受同一把 `.models.lock` 保护。

## Decision

Go 在 macOS、Linux、Windows、Android 默认接管直接 `ResourceSet` 锁格式的收编。实现复用 `core/base/storage` 的私有目录、staging 和目录绑定改名，复用 `core/base/filelock` 的 `.models.lock`，写入来源记录、逐文件 SHA-256 和 `msime-model.json` 后原子发布。归档、语法模型快照和运行库包仍由 Rust handler 处理，逐方法 Rust 回退保留。

## Alternatives considered

把归档成员、动态语法模型和平台运行库一起搬迁会复制 Rust 专属的归档解包、语法格式校验和签名运行库规则。先迁移直接锁格式可以复用同一套 ResourceSet 校验并保持未知格式的 owner 不变。

## Consequences

直接锁格式包的收编流程进入 Go。中断后 staging 来源记录的恢复和归档/语法模型专属收编仍由 Rust 安装器负责，扩展资源包锁格式时必须同步增加 Go 支持或保留明确的 Rust fallback。

## Verification

- `go generate ./core/router`
- `go test ./core/resources ./core/svc ./core/router`
- `go test -race ./core/resources ./core/svc ./core/router`
- `go vet ./core/resources ./core/svc ./core/router`
- Windows `CGO_ENABLED=0` 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`
