# Agent Note: 全拼关闭纠错时的 golden 口径

Status: implemented

## Problem

#12269 关闭全拼纠错开关后，自动纠错别名仍可能出现在公开候选中。引擎保留主切分缓存与投影契约，只在公开查询结果阶段屏蔽自动纠错候选。旧 golden 的 `qp_missing_final_g` 没有显式写入纠错开关，无法区分默认启用纠错的基准场景和 mask 关闭场景。

## Decision

`qp_missing_final_g` 场景显式设置 `autocorrect_types: 3`，继续覆盖默认两类纠错开启时的主切分和标记行为。`bridge_correction_matrix_mask_0` 明确覆盖 `autocorrect_types: 0`，其中 `sahnghao` 的自动纠错候选为空。该差异是关闭纠错后的预期行为，不修改缓存、投影或测试前置条件。

## Consequences

纠错开启的缺尾字母场景继续保留原有候选，纠错掩码为零的场景不再展示自动纠错候选。golden 文件分别固定两种开关状态，避免默认值变化再次模糊测试含义。

## Verification

CI 负责运行全量引擎单测和 golden。提交前只执行 JSON 解析、格式检查和 `git diff --check`，本机磁盘空间不足以启动完整 Rust 构建。

## Alternatives considered

- 修改主切分缓存以按开关保存两套分段。放弃，因为会破坏既有缓存容量、投影分配和跨查询复用契约。
- 保留 mask0 golden 中的自动纠错候选。放弃，因为与关闭纠错后的公开候选行为冲突。
