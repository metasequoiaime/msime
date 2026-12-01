# Agent Note: 为 Go 词库同步网络轮次加锁

Status: implemented

## Problem

Go 网络路由读写状态和抢 WebDAV 序号时没有复用 Rust 的 `dictionary-sync.lock`，设置应用和输入法进程可能同时覆盖本地状态。

## Decision

网络轮次使用私有目录和 `dictionary-sync.lock`，通过 `filelock.TryExclusiveWithGrace` 取得互斥锁，抢不到时返回同步暂不可用，并在锁内重新读取状态。

## Alternatives considered

- **只依赖 WebDAV 序号竞争。** 不能防止两个进程分别从旧状态写回本地文件，因此没有采用。

## Consequences

Go 网络 run 与同一锁命名约定的其他实现具备本地互斥，状态写回和远端发布在同一轮内串行。
