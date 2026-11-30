# Agent Note: 本地语音模型离线导入入口迁到 Go

Status: implemented

## Problem

Go 已经拥有本地语音模型清单、状态查询和删除逻辑，但 `voice_local_model_install` 与 `voice_local_model_cancel` 仍全部经过 Rust。设置页从文件选择器导入模型时，Go 路由无法复用自己的目录 owner，取消也无法停止 Go 侧的导入任务。

## Decision

macOS、Linux、Windows 和 Android 的 `voice_local_model_install` 在请求带 `files` 时由 Go 处理。Go 按锁定清单的文件大小和 SHA-256 匹配用户选择的文件，校验压缩包摘要，使用安全的 bzip2 tar 解包规则，只提取清单需要的成员，拒绝越界路径、链接、设备节点和过量展开，并在 `.models.lock` 下暂存后原子发布。内嵌的 BPE 词表按清单摘要写入模型目录，`msime-model.json` 使用原始清单成员。没有 `files` 的网络下载继续转发 Rust。取消入口登记 Go 任务并同时转发 Rust，因此网络下载和本地导入都能响应同一请求。

## Alternatives considered

- 先把取消入口单独切到 Go。这样文件导入仍由 Rust 负责，Go 任务没有实际 owner，无法减少本地导入路径的 Rust 依赖。
- 把网络下载和镜像、断点续传一起搬到 Go。下载器的代理、Range、镜像回退和断点文件协议仍由 Rust 持有，本切片先收窄到不联网导入，避免复制两套网络安装器。
- 直接解包到目标目录。取消或校验失败会留下看似已安装的半成品，模型识别器可能读取到不完整文件，因此沿用资源包的暂存、清单最后写入和原子发布边界。

## Consequences

- 用户自行下载的本地语音模型文件可以在 Go 路由中完成匹配、校验、解包、发布和取消。
- 网络模型下载此前仍由 Rust 完整负责，后续已由[本地语音模型网络下载迁到 Go](2026-11-29-voice-local-model-download-go.md)接管固定清单 URL；镜像、断点续传和用户镜像规则仍不在本切片内。
- Go 端新增一份内嵌 BPE 词表副本，与锁定清单摘要一起验证，供无 Rust 资源链接的 Go 包使用。

## Verification

- `go test ./core/providers/voice ./core/svc ./core/router`
- `go test -race ./core/providers/voice ./core/svc ./core/router`
- `go vet ./core/providers/voice ./core/svc ./core/router`
- Windows 无 cgo 路由测试编译
- `pnpm run verify-notes`
