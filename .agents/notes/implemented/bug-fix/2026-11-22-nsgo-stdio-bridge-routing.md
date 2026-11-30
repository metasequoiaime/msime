# Agent Note: NSGo 设置直接连接外部 stdio bridge

Status: implemented

## Problem

配置 `MSIME_HOST_BRIDGE` 后，设置应用在外部 bridge 前再套一层进程内 Go 路由。外部进程拥有自己的宿主参数，应用这一层没有执行宿主初始化。桌面调用 `settings.host_paths` 被这一层截断，连不上已正常工作的 bridge。保存偏好也可能落到应用这一层，绕过外部进程的状态与钩子。

## Decision

明确指定的 stdio bridge 是完整的调用端点。设置应用直接通过它的 `dispatch.describe` 获取方法和身份，调用、偏好保存及事件都进同一个端点。原生平台传输仍由进程内 Go 路由管理；设置库的宿主初始化和钩子仍在这个入口处理。

## Alternatives considered

把外部进程的启动参数再复制一份到设置应用可以补齐本机 `host_paths`，但会重复一套偏好写入、发布钩子和事件归属。逐方法回退还要随每次迁移更新列表，仍可能覆盖外部 Go bridge 已拥有的方法。显式的进程边界使调用与事件共享同一个拥有者。

## Consequences

开发与自动化可连接 Rust bridge、Go bridge 或兼容的测试 bridge。设置应用的外部连接用例保留原路由、重试、导航和手机偏好保存断言，且无需给测试设置路由回退变量。
