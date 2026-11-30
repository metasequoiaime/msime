# Agent Note: 本地语音模型网络下载迁到 Go

Status: implemented

## Problem

[本地语音模型离线导入入口迁到 Go](2026-11-20-voice-local-model-import-go-route.md) 已让 Go 负责文件选择导入、归档安全检查和原子发布，但没有 `files` 的安装请求仍把下载和安装整体交给 Rust。这样 Go 的本地模型目录、取消任务和安装目录锁无法覆盖线上模型路径。

## Decision

Go 从编译期固定的本地模型清单读取归档和附加文件 URL，通过 `netx.Service` 下载，限制 HTTPS、关闭重定向并响应任务取消。请求中的 `mirror` 先按共享偏好规则校验，再按 Rust 相同的 URL 前缀规则使用。下载内容写入私有临时目录，按清单大小限制正文，随后复用 `ImportLocalModel` 的摘要检查、bzip2 tar 路径约束、必要文件检查、`.models.lock` 和原子发布。内嵌资源文件不发起网络请求，仍由原有清单摘要校验。

网络服务缺失时保留 Rust 回退，动态镜像、断点续传和用户镜像配置仍属于后续独立切片。

## Alternatives considered

- **继续把网络安装留在 Rust。** 可以避免重复下载器，但 Go 的取消任务与安装目录仍有两个 owner，固定模型下载无法完成迁移，因此没有继续保留。
- **复制 Rust 的镜像和断点续传实现。** 这会把代理、Range、镜像回退与临时文件协议一起复制，超出本切片且容易产生字节差异，因此先使用编译期锁定 URL 的直接下载路径。
- **下载后直接写入模型目录。** 网络中断或校验失败会留下部分模型，复用离线导入器的临时目录和原子发布可以保持已安装模型一致。

## Consequences

固定清单模型的网络安装现在由 Go 持有下载、取消和发布流程，下载校验失败不会替换现有模型。已有 Go 任务时取消不会再次转发 Rust，缺少 Go 网络服务且没有 Go 任务时才保留兼容回退。镜像和断点续传行为未改变。

## Verification

- `GOTOOLCHAIN=go1.27.4 go test ./core/providers/voice ./core/svc`
- 合成归档测试验证 Go 只请求清单 URL，下载后复用现有解包和发布逻辑
- `gofmt` 与 `git diff --check` 通过
- 未运行真实公网下载、真实模型安装、平台设置应用或设备验收
