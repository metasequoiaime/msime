# Agent Note: iOS 个人词典导入入口迁到 Go

Status: implemented

## Problem

桌面已经通过 Go 的词典导入处理器调用 Engine 校验，iOS 个人词典桥仍经 Rust dispatcher 调用 `dictionary_import_entries`。移动端因此保留了重复的 Rust 路由边界。

## Decision

iOS 将 `dictionary_import_entries` 默认切换到 Go，路由范围扩展为 `darwin`、`linux`、`windows`、`ios`。Go 继续通过注入的词典校验和 Engine 适配器处理导入，Android 保持 Rust 路由。保留 `MSIME_CORE_ROUTE=dictionary_import_entries=rust` 的逐方法回退。

## Alternatives considered

- 继续让 iOS 使用 Rust。这样改动最小，但 iOS 无法复用已有 Go 导入边界。
- 同时把 Android 切到 Go。Android 的词典设置和资源生命周期不同，留给单独切片验证。
- 在 Go 之外复制 Rust 导入解析和校验规则。这样会让导入结果与共享 Engine 规则分叉。

## Consequences

- iOS 复用 Go 的请求边界、大小限制、导入解析和 Engine 校验，异常时仍可按方法回退 Rust。
- 本切片不改变词典落盘、同步协议、Android 路由或 iOS Swift 调用方式。
- 本机未完成 iOS 宿主真机或模拟器验收。Go 的 iOS 标记定向路由测试作为本地覆盖，宿主验收需在具备对应环境时补跑。

## 宿主 Engine 接线

iOS 的 Go 路由通过 `DictionaryImportEntriesEngine` 保留完整导入预览请求，直接调用 `msime_client_dictionary_import_entries`。这样导入格式解析、规范化和资源读取仍由 Rust Engine 负责，Go 不在移动宿主复制资源路径或导入规则。桌面继续使用已有的 Go 解析与校验适配器。

## Verification

- `go generate ./core/router`
- `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router -count=1`
- `GOTOOLCHAIN=go1.27.4 go test -race ./core/svc ./core/router -count=1`
- `GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router`
- `GODEBUG=asyncpreemptoff=1 GOTOOLCHAIN=go1.27.4 go test -tags=ios ./core/router -run '^TestIOSDictionaryImportRouteUsesGoAndCanRollBack$' -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
