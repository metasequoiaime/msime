# Agent Note: 将同步初始状态接入本地改词路由

Status: implemented

## Problem

已有批准设备身份但没有 `dictionary-sync-state` 时，本地改词路由仍无法进入 Go capture/apply。

## Decision

本地 `local_change` 读取并验证已有密钥串，派生 `DataKey` 和设备编号，生成初始状态后再执行原有 Go 本地运行并原子写回。没有批准身份时保留原回退路径。

## Alternatives considered

- **在没有批准密钥时生成新身份。** 设备登记仍属于密钥环操作，不能由本地改词路径隐式完成，因此没有采用。

## Consequences

已有设备首次发生本地改词时即可进入 Go 状态机，不再要求先由 Rust 创建状态文件。
