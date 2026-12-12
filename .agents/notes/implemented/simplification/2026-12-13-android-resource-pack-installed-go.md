# Agent Note: Android 资源包状态入口改走 Go Core

Status: implemented

## Problem

Android 主进程的 `ResourcePacks.installed(Context, id)` 已有 Go Core 的 `resource_packs` 列表入口，却把调用转给按文件路径工作的兼容方法，最终仍调用 JNI Rust。启动收编流程因此保留了不必要的 Rust 状态读取边界。

## Decision

`installed(Context, id)` 通过 `pack(Context, id)` 读取 Go Core 返回的资源包列表。按文件路径的 `installed(File, id)` 和 `directory(File, id)` 保留给输入法进程按本地只读目录加载运行库的兼容边界，不把文件系统读取迁移到设置进程之外。

## Alternatives considered

删除全部无上下文入口会扩大到输入法进程的动态库加载和设备验收，当前切片没有必要。保留 `installed(Context)` 的 JNI 路径会让同一主进程既使用 Go Core 列表又使用 Rust 状态，继续维护两个资源包状态来源，因此不采用。

## Consequences

Android 主进程的资源包收编、恢复和状态判断统一使用 Go Core。Core 不可用时沿用 `pack(Context)` 的不可用处理并按未安装处理。输入法进程的文件路径兼容入口保持不变。

## Verification

通过 Go Core 相关 Go 单测、`go vet`、无 SQLite 合同检查、笔记校验和 `git diff --check`。Android 全量编译、模拟器和真机验收未运行，本机缺少 `ANDROID_SDK_ROOT`。
