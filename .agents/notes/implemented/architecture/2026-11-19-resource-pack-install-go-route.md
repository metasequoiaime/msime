# Agent Note: 资源包本地导入入口迁到 Go

Status: implemented

## Problem

`resource_pack_install` 同时承载网络下载、离线导入、语法模型目录选择、归档解包和运行库安装。直接把整个入口复制到 Go 会把动态目录、归档成员和平台运行库规则混在普通 `ResourceSet` 校验里。

## Decision

Go 在 macOS、Linux、Windows 和 Android 默认接管入口中使用本地 `files` 的直接 `ResourceSet` 包。Go 按锁文件 artifact 的长度匹配用户文件，多个同长度候选再逐个核对 SHA-256；之后在 `.models.lock` 独占锁下把文件复制到安全 staging，写入 `msime-model.json`，把旧发布目录移到临时旧目录，再原子发布新目录，失败时恢复旧目录。导入阶段支持取消、进度、摘要失败和缺失文件错误。语法模型、归档包、运行库包以及不带本地文件的网络安装继续调用 Rust handler，保留原有下载、镜像、断点和动态格式行为；`MSIME_CORE_ROUTE=resource_pack_install=rust` 仍可整体回退。

## Alternatives considered

把网络下载和所有归档一次性搬到 Go 会重复 Rust 的断点续传、`.gram` 格式验证、归档成员白名单和平台运行库签名规则，扩大本切片的信任边界。先迁移固定锁格式的本地导入，能复用已验证的 `ResourceSet` 清单和安全发布流程，同时让动态包继续由原实现负责。

## Consequences

离线升级包可以在 Go 路由中完成完整性核验和原子发布，用户文件名不再作为身份依据；网络安装和动态资源行为保持 Rust owner。新增直接锁格式包时必须让 `ResourcePackSet` 与导入路由同步覆盖，新增归档或动态格式时继续明确保留 Rust fallback。

## Verification

- `go generate ./core/router`
- `go test ./core/resources ./core/svc ./core/router`
- `go test -race ./core/resources ./core/svc ./core/router`
- `go vet ./core/resources ./core/svc ./core/router`
- Windows `CGO_ENABLED=0` 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`
