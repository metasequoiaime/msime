# Agent Note: Android 账号页按本机会话显示登录状态

Status: implemented

## Problem

[#12093](https://github.com/metasequoiaime/msime/issues/12093) 报告打开 Android「我的」页时偶尔需要重新登录。这个页面原先靠 `BackendAccount.signedIn()` 判定状态。读取访问令牌会在临近过期时请求刷新，网络请求失败会折为空令牌，于是本机会话还在，「我的」页已经显示「未登录」。会话存储读取失败也会走同一个登录入口。

## Decision

「我的」页先调用 `DeviceDataApi.currentUserId()` 读取本机会话。读到账号时显示已登录，有资料后显示昵称。空账号显示未登录，读存储失败时明确显示账号状态暂不可用，同时保留登录入口，让损坏的本地会话可以通过重新登录替换。资料查询仍由现有账号 API 使用和刷新令牌。联网工作结束后再读一次本机状态，已有会话被服务端拒绝并清除或期间已换号时重新加载页面，丢弃旧账号的结果。

## Alternatives considered

- **让 `BackendAccount.signedIn()` 区分临时错误。** 所有调用方都能共用一个方法，但有些调用方确实需要可用的访问令牌。「我的」页首帧只需要知道会话是否存在，直接读取 `status` 可以省下等待网络的时间。
- **根据同步设置里保存的绑定账号判断登录。** 绑定还在时可以在断网下显示账号，但退出和换号期间，绑定与当前会话可能不同步。显示登录状态以会话存储为准。

## Consequences

临时联网失败时，页面仍允许打开个人资料，头像和昵称等联网信息可能稍后才显示。明确失效的会话仍由 Rust 按原规则清除，清除后页面提示登录。这个改动修复页面误报，本报告里是否还有服务端实际撤销会话的情形有待现场证据确认。

## Verification

`BackendAccountSessionDeviceSmoke` 的 `account-page` 专项在无网络且无现有会话的专用模拟器里打开原生「我的」页。`expired`、`signed-out`、`unreadable` 分别检查过期会话、空存储、坏会话文档，并核对页面读取后存储原样保存。
