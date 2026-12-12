# Agent Note: Android 客户端标识移除 JNI Rust 回退

Status: implemented

## Problem

Go 已实现 `client_agent` 的请求校验和 User-Agent 拼装，Android `AccountStore.clientAgent` 却在 Go Core 连接失败或返回非信封时调用 `NativeClient.clientAgent`。该路径还把错误的 `application` 变量传给了 Core 调用，主线 Android Java 编译因此失败，且会话注册仍可能绕过 Go。

## Decision

Android 带 `Context` 的 `clientAgent` 只调用 Go Core，业务错误或非信封直接按没有可用标识处理，连接和协议异常返回 `null`，不再调用 JNI Rust。`AccountStore` 仍负责把成功的字符串传给会话注册；无 `Context` 的测试入口不新增兼容回退。

## Alternatives considered

保留 JNI 回退可以掩盖 Core 接线错误并维持旧宿主行为，但会让同一套 User-Agent 清洗规则由两种实现决定。只修正 `application` 变量而继续回退虽然能让编译通过，却不能完成 `client_agent` 的 Go owner 收口。

## Consequences

Android 会话注册的客户端标识只有 Go Core 一个业务 owner；Core 暂时不可用时沿用原有空标识和默认 `MSIME/Android` 发送行为，下一次注册可重试。该切片不改变账号会话存储、网络请求或匿名身份。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线其他 Java 错误阻断，未据此宣称设备验收完成。
