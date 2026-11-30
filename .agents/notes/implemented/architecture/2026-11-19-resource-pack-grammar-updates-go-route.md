# Agent Note: 语法模型更新检查入口迁到 Go

Status: implemented

## Problem

`resource_pack_check_grammar_updates` 从在线目录读取三个语法模型的当前版本，并按设置中的 stable、beta 或 nightly 通道与本地 `msime-model.json` 摘要比较。在线目录属于运行时输入，必须限制大小、固定上游 Release 来源、校验模型格式和身份；读取失败时不能用编译期锁文件冒充“有更新”。

## Decision

Go 在 macOS、Linux、Windows 和 Android 默认接管该入口。`core/svc` 使用现有 `core/netx` 连接池，以固定的 `raw.githubusercontent.com` 目录地址、HTTPS、15 秒建连、30 秒总时限和最多 5 次重定向读取不超过 1 MiB 的响应；`core/resources` 严格解析目录，接受的模型只能对应三个语法资源包，通道、`gram-v1` 格式、40 位源码提交、64 位摘要、文件名、长度和两个上游 Release 前缀都逐项校验。每个模型按请求通道取最高可用版本，比较本地清单首个 artifact 的摘要并返回包名、源码提交和大小。没有 Go 网络依赖时保留 Rust 逐方法回退，`MSIME_CORE_ROUTE=resource_pack_check_grammar_updates=rust` 仍可紧急切回。

## Alternatives considered

把在线检查复用安装入口的编译期锁文件回退会把旧锁误报成可用更新，尤其是已安装版本比锁文件更新时；因此主动检查坚持要求在线目录成功。把动态语法模型并入普通 `ResourcePackSet` 会让收编、删除和校验入口误把动态快照当固定锁格式，故只在语法目录校验中复用三个语法集合。

## Consequences

设置宿主可在 Go 路由中直接得到与 Rust 相同的更新候选；输入宿主仍不会调用此入口。网络、目录或状态清单异常只影响这次检查，不修改资源包目录。目录来源校验与资源包锁的语法包标记必须在新增模型或改变上游地址时同步更新。

## Verification

- `go generate ./core/router`
- `go test ./core/resources ./core/svc ./core/router`
- `go test -race ./core/resources ./core/svc ./core/router`
- `go vet ./core/resources ./core/svc ./core/router`
- Windows `CGO_ENABLED=0` 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`
