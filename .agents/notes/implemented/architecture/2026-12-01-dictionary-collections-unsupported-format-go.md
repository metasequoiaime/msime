# Agent Note: 命名词库未知文本格式不再回退 Rust

Status: implemented

## Problem

命名词库的已知文本格式已经全部由 Go 处理，但未知格式仍通过 `ErrNeedsRust` 回退 Rust。这个回退不再提供已支持的能力，只会让错误请求重新进入旧业务 owner。

## Decision

Go 对未知文本格式统一返回 `unsupported_format`，删除集合导入路径中的 `ErrNeedsRust` 和 `collections_requires_sync` 错误。SCEL、Gboard、标准、Windows、Rime 与 Hans 仍按各自现有边界处理，集合外的社区安装和同步不受影响。

## Alternatives considered

- **继续回退 Rust。** 会让同一集合导入入口保留两套格式判定，隐藏 Go 迁移是否完整，因此没有采用。
- **把未知格式当作 standard 尝试解析。** 会接受 Rust 会拒绝的请求并改变来源格式，无法保持错误契约，因此没有采用。

## Consequences

未知格式在 Go 入口得到稳定错误，命名词库导入不再因为格式名称重新进入 Rust。未来新增格式必须显式加入 Go 分派并同步来源格式校验。
