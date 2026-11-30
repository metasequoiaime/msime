# Agent Note: Linux 待处理更新查询切到 Go 路由

Status: implemented

## Problem

`update_pending` 在 Linux 关于页打开时读取后台更新留下的 `update-check.json`，按请求通道和当前版本判断是否仍有可显示的新版本。它只读本地状态文件，但仍由 Rust dispatcher 处理，Go 设置应用的其它桌面查询已经逐步迁移到 Go。

## Decision

Linux 默认由 Go 处理 `update_pending`，移动端、macOS 和 Windows 继续使用 Rust。Go 复用 `core/base/storage` 的私有文件打开、`core/base/boundedio` 的 16 KiB 上限、`core/base/sjson` 的 serde 兼容解析和 `core/prefs` 的更新通道枚举，复刻绝对目录校验、未知字段拒绝、坏记录按空记录处理、通道不匹配隐藏记录、点分版本比较和 `available` 响应结构。`MSIME_CORE_ROUTE=update_pending=rust` 仍可逐方法回退。

## Alternatives considered

继续让 Rust 处理可以避免新增 Go 的记录解析，但会让 Linux 设置应用在 Go core 已接管其它关于页逻辑后保留一个不必要的 Rust 查询入口，因此不采用。直接用 `os.ReadFile` 会绕过共享存储的符号链接和常规文件校验，也不符合 Go/Rust 共用状态目录的边界，因此不采用。

## Consequences

Linux 关于页可以从 Go core 读取 Rust 后台检查写出的记录，不联网、不写盘、不触碰用户输入。记录中的 `channel`、`build_run` 和安装包字段继续按原响应形状返回，版本号相同且当前构建没有可用运行 ID 时仍只按版本号判断，与本机构建的 Rust 行为一致。Go NSGo 构建目前没有像 Rust release workflow 那样注入 `MSIME_BUILD_RUN`，因此同版本构建号比较继续依赖当前构建运行 ID 为空的规则，发布构建注入仍需在后续 NSGo 打包接线中完成。

## Verification

svc 测试覆盖同通道新版本、通道切换、同版本、非法请求、未知字段、版本解析和超大记录；Linux router 测试覆盖默认 Go 路由和显式 Rust 回退。提交前运行 Go race、vet、Windows 交叉编译、路由生成、`git diff --check` 和 `pnpm run verify-notes`。
