# Agent Note: MCP 配置安装迁到 Go

Status: implemented

## Problem

`mcp_install` 需要把 `msime-mcp` 条目写入 Claude Desktop 或 Cursor 配置，同时保留其它内容、权限和现有文件属性，并在配置冲突时拒绝覆盖。该写入入口仍由 Rust host-api 处理。

## Decision

Go 复用 `core/mcp` 的条目比较和权限规范化，迁移 `mcp_install` 的请求校验、客户端路径选择、配置对象读取、条目新增/更新/替换、冲突错误和临时文件同步替换。配置不存在时创建，空文件视为空对象，现有配置必须是 JSON 对象。写入前解析符号链接目标并保留原文件权限，写入临时文件、同步后重命名到目标。`mcp_install` 在 macOS、Linux、Windows、Android 默认走 Go，`MSIME_CORE_ROUTE=mcp_install=rust` 逐方法回退保留。

## Alternatives considered

只迁状态查询可以避免配置写入风险，但 MCP 页面仍会把用户的连接操作交给 Rust，无法完成这组入口的 Go 迁移。直接使用 `os.WriteFile` 覆盖配置更短，却会丢失其它助手配置、破坏权限并在进程中断时留下半份 JSON，因此采用临时文件同步和重命名。

## Consequences

MCP 状态和安装两个入口现在共享 Go 条目规则，配置写入不会经过 Rust host-api。目录替换发生在检查与重命名之间时仍由文件系统保证单次替换，后续如需支持更多助手只需扩展客户端路径表和请求枚举。

## Verification

- `go test ./core/...`
- `go test -race ./core/mcp ./core/svc ./core/router`
- `go vet ./core/mcp/... ./core/svc/... ./core/router/...`
- Windows/Android `core/svc` 交叉测试编译
- `go generate ./core/router`
- `pnpm run verify-notes`
- `git diff --check`
