# Agent Note: 头像上传无网络边界迁到 Go

Status: implemented

## Problem

目录模式的 `upload_avatar` 已经由 Go 负责本地图片读取、账号认证和上传，但网络服务未注入时入口仍把请求交给 Rust。无网络环境下图片路径和文件格式校验因此没有统一由 Go 执行。

## Decision

目录会话、没有 `legacy_directory` 和 `session_store` 的 `upload_avatar` 先由 Go 校验动作并读取合成后的 PNG 或 JPEG，合法请求在网络服务缺失时返回 `account_unavailable`，不调用 Rust。非法路径或图片继续返回 Go 的既有错误。网络可用时的账号上传和资料刷新、旧目录与移动会话边界保持不变。

## Alternatives considered

继续让无网络头像上传回退 Rust可以保留旧宿主的内部网络实现，但会让本地文件安全校验分裂。无网络时只检查路径而跳过图片读取，会让坏文件绕过 Go 已有的大小和格式边界，因此没有采用。

## Consequences

桌面目录头像上传在无网络时得到稳定的 Go 错误，Rust 不再作为隐式网络后端。网络可用时的上传和资料读取行为不变，移动会话仍需 Rust。

## Verification

服务测试覆盖合法本地图片无网络时返回 `account_unavailable` 且 Rust caller 未被调用。现有头像上传和旧目录测试继续覆盖网络认证、图片字节和会话接管。
