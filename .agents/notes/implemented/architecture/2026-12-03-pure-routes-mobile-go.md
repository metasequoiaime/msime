# Agent Note: 移动端纯逻辑入口切到 Go

Status: implemented

## Problem

纯参数校验入口已经由 Go 实现，但 iOS 和 HarmonyOS 仍把 `host_capabilities`、`parse_surface_route`、`read_aloud_text`、翻译端点和语音参数校验交给 Rust。它们不读文件、不联网，也不调用平台 API，保留移动端 Rust owner 没有必要。

## Decision

这 8 个纯逻辑方法的默认 Go 路由扩展到 iOS 和 HarmonyOS，显式 `MSIME_CORE_ROUTE=<method>=rust` 回退保持不变。Host API 注册本身是全平台的，Go handler 只复用共享解析与校验代码，不增加移动平台实现。

## Alternatives considered

- **继续让移动端使用 Rust。** 会让相同请求在六个平台保留两套 owner，增加参数校验漂移，因此没有采用。
- **只扩展 `parse_surface_route`。** 其他 7 个方法同样无平台依赖，只切一个会保留不一致的移动边界，因此没有采用。
- **在 iOS/HarmonyOS 宿主中复制校验逻辑。** 这会把共享纯逻辑拆到原生宿主，扩大维护面，因此没有采用。

## Consequences

六个平台的纯逻辑入口默认统一由 Go 处理，仍可按方法显式回退 Rust。当前完成了路由表和主机端回归校验，未运行 iOS 真机、HarmonyOS 真机或移动原生宿主验收。
