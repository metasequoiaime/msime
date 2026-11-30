# Agent Note: MCP 状态查询迁到 Go

Status: implemented

## Problem

`mcp_status` 只读取设置应用旁的 `msime-mcp`、运行选项文档和 Claude Desktop/Cursor 配置，返回当前连接状态、权限参数和可复制配置，却仍由 Rust host-api 处理。

## Decision

Go 迁移状态路径，并把配置安装写入放在后续独立切片中实现。状态处理复刻绝对运行选项路径校验、edition 服务器名、平台配置路径、4 MiB JSON 上限、`mcpServers.<name>` 条目识别、两个权限参数的固定顺序、符号链接同一程序判断和 Nix store 旧命令标记。`mcp_status` 在 macOS、Linux、Windows、Android 默认走 Go，`mcp_install` 随后也迁到 Go并保留逐方法 Rust 回退。

## Alternatives considered

同时迁移 `mcp_install` 能一次切换完整 MCP 页面，但写入路径包含打开父目录、防止目录替换、保留文件权限、原子替换和冲突确认，读状态与写配置的风险边界不同。先迁只读状态可以让页面先使用 Go 查询，避免在未完成写入验证时改变用户配置文件。

## Consequences

MCP 状态读取和安装不再跨 Rust host-api。安装切片复用本笔记记录的条目比较和权限规范化规则，并补齐了跨平台原子写入验证。

## Verification

- `go test ./core/...`
- `go test -race ./core/mcp ./core/svc ./core/router`
- `go vet ./core/mcp/... ./core/svc/... ./core/router/...`
- Windows/Android `core/svc` 交叉测试编译
- `go generate ./core/router`
- `pnpm run verify-notes`
- `git diff --check`
