# Agent Note: 本地语音模型删除入口迁到 Go

Status: implemented

## Problem

`voice_local_model_remove` 删除用户选择的本地语音模型目录。Rust 入口只接受编译期清单中的模型 id，校验模型根目录，和安装过程共用 `.models.lock`，先整体改名到隐藏旧目录再递归删除。

## Decision

Go 在 macOS、Linux、Windows 和 Android 默认接管 `voice_local_model_remove`，保留 `MSIME_CORE_ROUTE=voice_local_model_remove=rust` 逐方法回退。Go 复用 `core/base/storage` 的目录绑定、符号链接安全删除和改名，以及 `core/base/filelock` 的跨进程独占锁。模型下载、导入、取消和流式进度仍由 Rust 处理。

## Alternatives considered

继续让 Rust 处理删除会使已经迁入 Go 的本地模型目录查询仍有一个独立的写入口。迁移安装和导入需要复刻下载、归档、校验和取消协议，超出本次删除切片，因此没有扩大范围。

## Consequences

删除入口和目录查询共享 Go 模型清单与路径边界。安装留下的 `.staging-<id>-*` 和 `.old-<id>-*` 残留会在删除时按目录绑定方式清理。Windows 的中断文件收编记录会先恢复来源文件，再删除暂存目录。新增模型清单时必须同步 Go 嵌入清单和 Rust 回退测试。

## Verification

- `go generate ./core/router`
- `go test ./core/providers/voice ./core/svc ./core/router`
- `go test -race ./core/providers/voice ./core/svc ./core/router`
- `go vet ./core/providers/voice ./core/svc ./core/router`
- `GOOS=windows GOARCH=amd64 go test -c ./core/router`
- `GOOS=android GOARCH=arm64`, `GOOS=darwin GOARCH=arm64` 和 `GOOS=windows GOARCH=amd64` 的 `CGO_ENABLED=0 go test -c ./core/router`
- Studio Docker 中的 `go test`、`go test -race` 和 `go vet`，使用 Go 1.27.4 Linux arm64 容器
- `git diff --check`
