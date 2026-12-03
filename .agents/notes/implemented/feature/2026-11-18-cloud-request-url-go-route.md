# Agent Note: 云候选请求地址生成迁到 Go

Status: implemented

## Problem

`cloud_request_url` 为输入法宿主生成云候选请求地址。旧查询需要 Google 拼音或日语地址，自定义英文查询需要读取已经验证的 GET 请求描述符。这个入口不执行网络请求，但仍由 Rust dispatcher 处理。

## Decision

六个平台默认由 Go 处理 `cloud_request_url`。Go 保留查询资格、方案、Google URL 编码、自定义 GET 描述符、HTTPS/本机 HTTP 地址、请求头、超时、响应上限、缓存键和响应路径的校验。iOS 与 HarmonyOS 通过现有移动端桥调用同一个 Go handler，逐方法 Rust 回退继续有效。

## Alternatives considered

只生成 Google 地址而拒绝自定义描述符会让英文云候选在桌面迁移后失效，因此同时实现两种查询路径。只切换路由并调用 Rust 不会减少云候选地址业务对 Rust dispatcher 的依赖，因此不采用。

## Consequences

云候选地址生成进入 Go，宿主仍负责网络请求，Go 不接触凭据或响应内容。自定义 POST 描述符仍不会被该入口转换为 GET 地址，保持原有 `cloud query is not eligible` 行为。

## Verification

svc 测试覆盖 Google 拼音/日语地址、方案资格和 URL 编码，router 测试覆盖六个平台默认 Go 与逐方法 Rust 回退，iOS 与 HarmonyOS 另有构建标签回归。提交前运行 Go race、vet、Windows 交叉编译、路由生成、`git diff --check` 和 `pnpm run verify-notes`。
