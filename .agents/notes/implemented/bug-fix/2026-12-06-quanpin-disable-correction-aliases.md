# Agent Note: 全拼关闭纠错时停用自动切分别名

Status: implemented

## Problem

#12067 报告全拼的邻键和乱序纠错开关全部关闭后，输入 `siton`、`xiton` 仍会产出带 `corrected` 标记的「斯通（`si'tong`）」「系统（`xi'tong`）」，同时 `sahng`、`sahnghao`、`zhonguo` 等含静态别名的输入也仍会触发主切分纠错改写。根因是全拼请求构建（`QuanpinScheme`）、辅助码基础段切分（`QuanpinEngine`）、混合大小写字面边界（`Session::literal_raw_boundaries`）以及词典自动切分（`QuanpinDictionary::resolve_segments`）均固定使用 `CutMode::Correction`，其中的静态别名表（如 `on → ong`、`ahng → hang`、`agn → ang`）绕过了 `autocorrect_types == 0`。

## Decision

全拼纠错掩码 `autocorrect_types == 0` 时，整条主切分链路直接改用 `CutMode::Greedy` 字面切分，不再经过 `CutMode::Correction` 的纠错别名表：

1. **会话与请求构建**：为 `QuanpinScheme` 提供 `build_request_into_with_mode` / `build_request_from_raw_into_with_mode`，`ImeEngine` 在 `autocorrect_types == 0` 时直接以 `CutMode::Greedy` 构建全拼请求（含常规输入、光标前缀查询、五笔混输拼音回退与 `z` 引导拼音反查），只切分一次，不额外重切；`Session::literal_raw_boundaries` 同步遵循 `autocorrect_types == 0`。
2. **辅助码基础段**：`QuanpinEngine::query_rows` 在 `types == 0` 时改用 `CutMode::Greedy` 切分辅助码前的基础拼音。
3. **词典自动切分与缓存隔离**：`QuanpinDictionary` 的 `segmentation_cache` 改为按模式隔离的 `CachedSegments { literal, correction }`（借用键原位更新 via `FifoCache::get_mut_by`），`types == 0` 与 `types != 0` 各自读写独立槽位，同时供 `query` 与 `query_filtered_rows` 复用，不互相污染缓存，也不增加命中或未命中分配；模糊音分支传入 `autocorrect_types`，不再在开启模糊音时绕过纠错关闭。
4. **Golden 基准校准**：
   - `bridge_correction_matrix_mask_0` 与 `typo_suppression_mask_off`（均显式 `autocorrect_types: 0`）：`sahnghao`/`sahng` 的主切分、分段边界、本地候选与 `online_query` 统一回到字面切分 `sa'h'n'g'hao` / `sa'h'n'g`，不再发送纠错后的读音。
   - `qp_umlaut_v_syllables`：`jv` 停用纠错别名表中的 `jv → ju` 后主切分为 `jv`（与同用例中的 `qv`/`xv`/`yv` 一致），词典仍经 `normalize_umlaut_aliases` 查出「居」并保持云端 `to_google_spelling` 输出 `ju`。
   - `qp_missing_final_g`：原场景未写 `options`（golden 运行器默认 `autocorrect_types: 0`），因本次关闭纠错时明确停用 `on → ong` 别名，该场景显式设置 `autocorrect_types: 3` 继续覆盖开启纠错时的缺尾 `g` 补全行为，同时由会话回归测试覆盖出厂默认开启与全部关闭两种状态。

本次只修复全部纠错开关关闭后的主切分别名漏网问题；按类型正交拆分纠错开关及多端设置页改动已拆至 #12346 单独推进。`CutMode::Greedy` 同步保留[未完成尾音前的完整字面前缀](2026-12-14-quanpin-complete-prefix-before-unfinished-tail.md)与[拒绝纠错后的完整字面切分](2026-12-14-quanpin-literal-cut-after-refusal.md)，确保关闭纠错后既不走纠错别名，也不退化合法全拼前缀。此前[合法全拼输入的纠错别名层不变](2026-11-30-quanpin-defer-corrections-of-legal-input.md)仍适用于纠错开启路径。

## Alternatives considered

- **保留 `CutMode::Correction` 主切分，只在 `QuanpinDictionary::query` 末尾后置过滤带 `corrected_from` 的候选**：看似改动集中，但存在多处根本缺陷——真实会话传入非空 `segmentation` 且 `reads_as_full_pinyin_while_typing("siton")` 为真时会跳过过滤、`raw_segmentation` 与云端/AI `online_query` 仍发出纠错读音、开启模糊音时无法与纠错关闭解耦，且未真正查询字面切分候选。因此放弃。
- **在本次 PR 一并按纠错类型正交拆分主切分别名与偏好契约**：能覆盖 #12346 的长期需求，但会扩大到偏好契约与六个平台设置页，超出 #12067 已确认的 Bug 修复范围，因此留给 #12346 独立实现。
- **直接删除 `correction_aliases()` 里的规则**：会破坏纠错开启时的既有补全与纠错行为，因此不采用。

## Consequences

- 关闭全部纠错开关后（无论是否开启模糊音），输入 `siton`/`xiton` 按字面切分为 `si'ton`/`xi'ton`，线上查询发送 `si'ton`/`xi'ton`，仅作为正常字面前缀匹配产出不带 `corrected_from` 的候选；输入 `sahng`/`sahnghao`/`zhonguo` 不再命中 `ahng → hang` / `on → ong` 纠错别名，也不产出任何带纠错标记的候选。
- 开启纠错开关时的主切分、别名补全与缓存行为保持不变。
- `autocorrect_types == 0` 路径跳过 `cut_pinyin_with_corrections` 动态规划，全拼会话相关分配预算测试减少 2–9 次堆分配。

## Verification

- 在 Mac Studio（`rbuild`）上运行 `cargo test -p msime-engine --lib` 与 `cargo test -p msime-engine --test golden`（覆盖新增 `QuanpinDictionary` 单测与 `Session` 端到端回归测试、全部词典分配对照测试及 300 条脚本 golden / 真实语句 golden）。
- 运行 `cargo fmt --all -- --check`、`git diff --check` 与 `pnpm run verify-notes`。
