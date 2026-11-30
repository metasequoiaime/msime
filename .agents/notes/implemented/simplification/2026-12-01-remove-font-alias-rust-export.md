# Agent Note: 收窄字体族解析的 Rust 导出

Status: implemented

## Problem

字体族解析没有原生 C 调用方。设置页通过 dispatcher 的 `resolve_font_families` 方法使用它，Rust 仍把同一实现声明为 Host API C 导出，并保留一份直接 ABI 测试，扩大的 C ABI 面没有对应宿主需求。

## Decision

把 `resolve_font_families` 改为 `crates/host-api` 内部的 crate 函数，dispatcher 直接调用它。删除 C 头文件声明和直接 ABI 测试，保留字体系统解析实现、设置页方法和字体族行为测试。重新生成 Host API 导出清单。

## Alternatives considered

- 删除整个 `system_fonts` 模块。系统字体目录仍由 Windows 设置和共享设置页读取，删除会破坏字体列表能力，因此不采用。
- 删除 dispatcher 方法并让设置页直接保留用户填写的字体名。会让桌面预览失去现有的字体族归一化行为，因此不采用。

## Consequences

Host API 的 C 导出和头文件少一个，dispatcher 仍提供相同的 `resolve_font_families` 方法和响应。原生宿主不再能通过 C ABI 直接调用该内部方法，当前没有生产调用方的行为不受影响。
