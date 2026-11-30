# Agent Note: Go 继承候选皮肤的出厂外观

Status: implemented

## Problem

Go 基础扫描读取 Windows 基底的版式，却缺少 Rust 对该基底应用的明暗配色和圆角。随着候选窗图片迁到 Go，先前由 Rust 返回缺省外观的图片包也会遇到这项差异。

## Decision

Go 在读取皮肤覆盖值后，用内嵌的 `factory-looks.json` 填充六种 Windows 外观及画布的候选与工具栏配色。数据对应当前 Rust 的 `WINDOWS_LOOKS`、`LOOK_DETAILS` 和 `CANVAS_LOOK`。go build 直接内嵌这份数据。配色填充复用宿主归一化规则，无法解析的颜色与缺失值一样继承，合法的颜色、开关和显式零圆角保持原值。候选圆角先于厂商版式解析应用。Fluent 沿用系统颜色，画布保留宿主候选圆角。有九宫格的包保留贴图配色到 `panelCandidate`，同时给普通候选窗发布不透明画布配色。通用配色继承包的强调色和菜单，其余槽位使用出厂可读配色。

[Windows 清单兼容](../feature/2026-10-19-windows-skin-schema-parity.md)记录出厂来源和九宫格贴图的双套配色规则。

## Alternatives considered

调用 Rust 读取这些基底可以避免过渡期维护两份外观数据。这样会阻止包含这些基底的普通和图片皮肤脱离 Rust。版式 JSON 描述的是尺寸和开关，无法从中恢复配色。

## Consequences

Go 返回的候选皮肤摘要包含出厂外观要求的默认颜色和圆角。当前测试覆盖各基底、Fluent、两种明暗模式、部分菜单覆盖和显式零圆角。带九宫格的包会发布两套独立的配色，主题解析根据宿主是否绘制面板选择使用哪套。
