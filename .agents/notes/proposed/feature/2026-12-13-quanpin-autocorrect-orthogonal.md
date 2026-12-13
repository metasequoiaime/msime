<<<<<<< HEAD
# Agent Note: 全拼纠错类型正交拆分

Status: proposed

## Problem

#12346 要求全拼纠错按类型独立配置。当前 `QuanpinPreferences` 只有 `autocorrect_transposition` 和 `autocorrect_neighbor` 两个字段，`crates/engine/src/types.rs::request_autocorrect_mask` 在任一字段开启时隐式加入 `DELETION | INSERTION`，因此漏打与多打无法分别关闭。主切分 `crates/engine/src/pinyin/segment.rs` 的 `CutMode::Correction` 还无视纠错掩码，固定别名（例如 `agn`、`ahng`、`on`）只在两项开关全部关闭、由调用方改用 `CutMode::Greedy` 时整体停用。#12269 只处理了全关场景，不能满足按类别组合。

## Proposal

拆成共享契约、引擎和宿主三层，保持现有两个字段的默认值为开启，不翻转已有用户的手感。

1. 在 `shared/contracts/preferences/typing-fields.json` 与 `crates/engine-runtime/src/prefs/types.rs` 增加漏打和多打两个独立字段。建议字段名为 `autocorrect_missing` 与 `autocorrect_extra`，缺字段按开启迁移，兼容旧偏好；是否提供总开关留待产品评审，暂不通过缺字段改变现有行为。
2. 将 `crates/engine/src/types.rs::request_autocorrect_mask` 改为接收四个布尔值，分别映射 `TRANSPOSITION`、`NEIGHBOR`、`DELETION`、`INSERTION`。删掉“任一前两项自动带上后两项”的隐式耦合。双拼目前只有前两类，仍由 `SHUANGPIN_TYPO_TYPES` 过滤，不能把全拼的漏打/多打字段误接到双拼。
3. 为主切分别名建立类型归属表并让 `cut_pinyin_by_mode` 接受掩码。`agn→ang`、`ahng→hang` 等换位别名只在 `TRANSPOSITION` 位开启时加入，`on→ong` 等漏打别名只在 `DELETION` 位开启时加入，邻键和多打别名分别归入对应位。`jv→ju` 是规范化别名，不应当被当成纠错开关控制。未启用的别名必须回退到字面贪心切分，避免只取消标记而仍改变读音。
4. 由 `QuanpinScheme`、`QuanpinEngine`、辅助码基础查询和个人词典重切分入口统一传递同一掩码。请求缓存键继续包含完整掩码，避免四类组合互相复用结果。`#12269` 的全零路径保留，并改由掩码为空的类型化切分覆盖。
5. 设置页面和原生宿主在引擎接线完成后再逐平台补控件。共享契约先落地，平台默认值仍保持开启；每个平台的缺字段回退、保存和重启读回均需有测试。界面文字使用标题旁帮助，不新增常驻说明。

## Alternatives considered

- 只增加两个偏好字段而继续在主切分中统一开关：不采用。这样 `on→ong` 等别名仍会绕过对应类型，无法满足 issue 的正交语义。
- 让主切分永远保留别名、只清除 `corrected` 标记：不采用。用户关闭某类纠错时读音仍被静态别名改变，且会与词典纠错候选的掩码语义不一致。
- 一次性在六个平台同时改完再验证：不采用。共享契约和引擎应先形成可测试的切片，随后按平台分别补 UI 和真实宿主验收，避免把未完成的设备验证带进一个大 PR。

## Acceptance criteria

- 四个字段可在偏好契约中独立读写，旧文件缺字段仍按开启读取，默认值不变。
- 引擎对四类掩码组合分别生成候选，关闭某一类后对应主切分别名和词典纠错边均不生效。
- 双拼、五笔混输及无纠错路径的既有行为保持，缓存键不跨掩码复用。
- 共享 Rust 与宿主测试覆盖字段映射、重启读回和代表性输入，平台 UI 验收按各自设备要求完成。

## Risks

- 主切分别名的历史优先级与词典纠错边可能交叉，同一输入在拆分后会改变首选，必须冻结每类顺序并做完整候选对照。
- 新字段会触及偏好序列化 golden 和六个平台宿主，漏接任何一端会出现设置保存但引擎仍使用旧掩码。
- 双拼和五笔共享 `quanpin` 字段，字段语义若直接复用会把全拼漏打/多打开关错误带入其他方案。

## Consequences

旧偏好文件缺少新字段时按开启读取，现有用户行为不变。四类纠错组合会扩大缓存键空间，也要求所有创建请求、辅助码查询、在线候选回写和纠错抑制路径传递完整掩码。主切分别名的历史排序必须冻结为每一类内部顺序，新增类型表时补回归测试，避免只验证候选是否存在而遗漏首选变化。双拼和五笔混输继续使用各自已有的两开关语义，不能因为共享字段新增而静默改变。

## Verification

本笔记只记录设计，未宣称功能已实现。落地时至少需要运行 `pnpm run verify-notes`、Rust 引擎与 runtime 单测、偏好契约 golden，以及六个平台保存/重启读回测试；改动设置界面或 Android 资源时按仓库约定补真实宿主或模拟器验收。
||||||| parent of 4d11ccf0d8 (docs(engine): 记录全拼纠错正交拆分方案)
=======
# Agent Note: 全拼纠错类型正交拆分

Status: proposed

## Problem

#12346 要求全拼纠错按类型独立配置。当前 `QuanpinPreferences` 只有 `autocorrect_transposition` 和 `autocorrect_neighbor` 两个字段，`crates/engine/src/types.rs::request_autocorrect_mask` 在任一字段开启时隐式加入 `DELETION | INSERTION`，因此漏打与多打无法分别关闭。主切分 `crates/engine/src/pinyin/segment.rs` 的 `CutMode::Correction` 还无视纠错掩码，固定别名（例如 `agn`、`ahng`、`on`）只在两项开关全部关闭、由调用方改用 `CutMode::Greedy` 时整体停用。#12269 只处理了全关场景，不能满足按类别组合。

## Decision

拆成共享契约、引擎和宿主三层，保持现有两个字段的默认值为开启，不翻转已有用户的手感。

1. 在 `shared/contracts/preferences/typing-fields.json` 与 `crates/engine-runtime/src/prefs/types.rs` 增加漏打和多打两个独立字段。建议字段名为 `autocorrect_missing` 与 `autocorrect_extra`，缺字段按开启迁移，兼容旧偏好；是否提供总开关留待产品评审，暂不通过缺字段改变现有行为。
2. 将 `crates/engine/src/types.rs::request_autocorrect_mask` 改为接收四个布尔值，分别映射 `TRANSPOSITION`、`NEIGHBOR`、`DELETION`、`INSERTION`。删掉“任一前两项自动带上后两项”的隐式耦合。双拼目前只有前两类，仍由 `SHUANGPIN_TYPO_TYPES` 过滤，不能把全拼的漏打/多打字段误接到双拼。
3. 为主切分别名建立类型归属表并让 `cut_pinyin_by_mode` 接受掩码。`agn→ang`、`ahng→hang` 等换位别名只在 `TRANSPOSITION` 位开启时加入，`on→ong` 等漏打别名只在 `DELETION` 位开启时加入，邻键和多打别名分别归入对应位。`jv→ju` 是规范化别名，不应当被当成纠错开关控制。未启用的别名必须回退到字面贪心切分，避免只取消标记而仍改变读音。
4. 由 `QuanpinScheme`、`QuanpinEngine`、辅助码基础查询和个人词典重切分入口统一传递同一掩码。请求缓存键继续包含完整掩码，避免四类组合互相复用结果。`#12269` 的全零路径保留，并改由掩码为空的类型化切分覆盖。
5. 设置页面和原生宿主在引擎接线完成后再逐平台补控件。共享契约先落地，平台默认值仍保持开启；每个平台的缺字段回退、保存和重启读回均需有测试。界面文字使用标题旁帮助，不新增常驻说明。

## Alternatives considered

- 只增加两个偏好字段而继续在主切分中统一开关：不采用。这样 `on→ong` 等别名仍会绕过对应类型，无法满足 issue 的正交语义。
- 让主切分永远保留别名、只清除 `corrected` 标记：不采用。用户关闭某类纠错时读音仍被静态别名改变，且会与词典纠错候选的掩码语义不一致。
- 一次性在六个平台同时改完再验证：不采用。共享契约和引擎应先形成可测试的切片，随后按平台分别补 UI 和真实宿主验收，避免把未完成的设备验证带进一个大 PR。

## Consequences

旧偏好文件缺少新字段时按开启读取，现有用户行为不变。四类纠错组合会扩大缓存键空间，也要求所有创建请求、辅助码查询、在线候选回写和纠错抑制路径传递完整掩码。主切分别名的历史排序必须冻结为每一类内部顺序，新增类型表时补回归测试，避免只验证候选是否存在而遗漏首选变化。双拼和五笔混输继续使用各自已有的两开关语义，不能因为共享字段新增而静默改变。

## Verification

本笔记只记录设计，未宣称功能已实现。落地时至少需要运行 `pnpm run verify-notes`、Rust 引擎与 runtime 单测、偏好契约 golden，以及六个平台保存/重启读回测试；改动设置界面或 Android 资源时按仓库约定补真实宿主或模拟器验收。
>>>>>>> 4d11ccf0d8 (docs(engine): 记录全拼纠错正交拆分方案)
