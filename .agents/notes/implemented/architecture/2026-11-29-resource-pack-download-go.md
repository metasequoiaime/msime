# Agent Note: 固定资源包下载与语法模型安装迁到 Go

Status: implemented

## Problem

Go 已经负责直接资源包的本地文件导入、摘要校验、原子发布、校验和删除，但 `resource_pack_install` 在没有用户选择文件时仍把整个请求交给 Rust。语法模型的锁已经是固定的单文件 `ResourceSet`，却因为资源清单最初把它单独列出，安装、收编、校验和删除也继续走 Rust。

## Decision

Go 通过现有 `netx.Service` 按请求中的镜像顺序尝试下载，最后回到 `ResourcePackSet` 中的锁定 HTTPS 地址，再把临时文件交给原有 `ImportResourcePack`。下载阶段逐块响应取消和进度，按锁定字节数限制正文，之后仍由同一套 SHA-256、文件名、权限、锁和临时目录发布流程完成安装。HTTP 重定向保持关闭，资源地址来自编译期锁文件，宿主网络策略仍由 `netx.Service` 持有。

语法模型的固定锁加入 `ResourcePackSet`，因此 `grammar-model-wanxiang`、`grammar-model-baguwen` 和 `grammar-model-baguwen-compact` 的安装、收编、校验和删除复用 Go 资源包实现。动态目录、归档锁和嵌套锁格式仍保留原有 Rust 路径。

## Alternatives considered

- **继续让没有本地文件的请求走 Rust。** 这样可以避免下载器改动，但直接资源包仍有两套安装编排，Go 无法持有完整的资源包生命周期，因此没有采用。
- **在服务层复制一套发布和摘要校验。** 下载和发布会产生第二套临时目录、权限和回滚规则，容易与已有 Go 导入器分叉，因此只把网络正文转换成现有文件导入输入。
- **把所有动态语法目录都纳入 Go。** 动态目录仍受在线目录、渠道和来源校验约束，当前切片没有迁移这些网络协议和归档格式，因此保留 Rust。

## Consequences

直接锁定的资源包在 Go 核心中完成下载与发布，下载失败或摘要不符不会替换旧代，也不会留下临时资源目录。语法模型不再因历史清单分组而跨回 Rust。Rust 仍负责动态语法目录、归档资源和未表达为直接 `ResourceSet` 的运行库格式。

## Verification

- `GOTOOLCHAIN=go1.27.4 go test ./core/resources ./core/svc`
- `GOTOOLCHAIN=go1.27.4 gofmt -w` 覆盖本切片 Go 文件，`git diff --check` 通过
- 资源层合成下载测试验证只访问锁定 URL、文件经过摘要校验后原子发布
- 服务层测试验证语法模型的安装、收编、校验和删除不再调用 Rust
- 未运行真实网络下载、平台安装包和设备验收。工作区磁盘剩余空间不足仓库规定的新构建门槛，因此没有启动 Rust 或平台完整构建
