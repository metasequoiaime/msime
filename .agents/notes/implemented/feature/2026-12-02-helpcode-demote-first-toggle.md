# Agent Note: 辅助码原首选后移改为开关，默认关

Status: implemented

## Problem

[辅助码命中时原首选退避](2026-11-13-shuangpin-helpcode-first-candidate-demotion.md)（#11414）的前提是：用户看过首选再打辅助码，就是不要这个首选。所以只要原首选也命中、还有别的命中行，它就退到命中组末尾。双拼的一码重排、两码筛选、模糊候选和句中间接辅助码都这样做，而且没有开关。

这个前提对「打辅助码是为了把同音字缩到一屏里，再按位置选」的用法不成立。例如小鹤双拼打出 `ba`，首选是「吧」，第二是「叭」，两字的辅助码首码都是 `k`。按下 `k` 之后，「叭」到了第一位，命中候选之间不再是词库原有的相对顺序。维护者要求把这个行为做成开关，出厂不退避。

[全拼辅助码保留原首选顺序](../bug-fix/2026-11-18-quanpin-helpcode-order.md)已经把全拼排除在退避之外，所以这次只有双拼的出厂行为会变。

## Decision

`HelpcodePreferences` 新增 `demote_first`。全拼、双拼各存一份（`quanpin_helpcode.demote_first`、`shuangpin_helpcode.demote_first`），和 `strict_filter` 一样按当前方案取那一族的值。出厂值是关；缺键的旧文档读作关，等于关时不写进文档。

宿主经 `EngineOptions::helpcode_demote_first`、`SessionOptions::helpcode_demote_first` 把它交给 `QueryRequest::helpcode_demote_first`，引擎在每个原来固定退避的地方按它选路：

- 共享层：`reorder_single_helpcode_candidates` 和 `filter_double_helpcode_candidates`，开时走原来的退避函数，关时走保留顺序的函数。
- 双拼：缓存生成路径的一码重排（`fill_single_helpcode_order`）、两码筛选，以及句中间接约束（`syllable_helpcode_order::filter_and_demote`），都读词典上的 `helpcode_demote_first`。这个值由 `ShuangpinEngine::query` 每次查询时设进去；值变了，就清掉一码、反向一码、两码三份辅助码缓存，避免读到按另一种顺序排过的答案。
- 全拼：开着时也退避，和双拼语义相同；关着时就是 #11587 之后的行为。

一码严格筛选（`strict_filter`）和退避互不影响：严格筛选只决定排除谁，留下来的行怎么排仍听 `demote_first`。

设置项「辅助码命中时原首选后移」放在各族「一码严格筛选」下面，随该族的辅助码开关变灰，解释收进「?」。这次接上的原生界面有 WinUI、Win7、Android 和 iOS。Win7 的辅助码控件段 980–999 已用满 19 个，这两个复选框改用 970、971（`helpcode_demote_first`），由 `HelpcodeForm::owns` 一起认领。macOS、Linux、HarmonyOS 的辅助码页还是共享 React 页，按 AGENTS.md「`packages/ui` 只修缺陷，不加新设置」不在那里加控件。这几个平台照样读这个偏好，可以在偏好文件里手动打开，从别的设备同步过来的值也生效，但界面上没有开关。

出厂值的授权来自维护者在本任务里的直接要求：「我想做成开关，然后，默认值是不退避」。这推翻了 #11414（2026-11-13）当时定下的双拼固定退避。

## Alternatives considered

- **直接删掉退避，回到 #11414 之前的行为。** 改动最少，也不需要新设置项。但 #11414 和 #11573 都是用户提的需求，句中大写入口还专门为它补过修复；直接删掉，等于把已经交付的行为对那批用户收回。所以保留能力，改成可选。
- **只给双拼加开关，全拼保持固定不退避。** 全拼本来就不退避，这样 UI 也少一行。但 `HelpcodePreferences` 本来就是两族共用的结构，`strict_filter` 也是两族各一份；只在双拼读这个字段，会多出一个「全拼那份不起作用」的特例，和 `component_filter_backtick` 只给全拼一样要单独写文档。两族都接上，规则统一，代价只是全拼多一行开关。
- **出厂值保持开（只加开关，不改默认）。** 这样老双拼用户的手感完全不变，符合 AGENTS.md 里「出厂值属于产品决策」的保守做法。但维护者明确要求默认不退避，理由正是现有行为打乱了命中候选的原有顺序，所以按授权翻转。

## Consequences

双拼用户升级后，打辅助码时原首选不再后移，命中候选保持词库顺序；想要原来行为的人在设置里打开「辅助码命中时原首选后移」。全拼出厂行为不变。

句中间接、模糊候选和缓存三条路径共用同一个开关，不会出现同一输入走不同入口、顺序却不同的情况。代价是双拼词典多了一个随请求设置的状态：它会让辅助码缓存失效，好在设置项很少改动，不会在按键路径上反复清缓存。

`session::tests::helpcode_demotion` 按开、关两种设置跑同一组小鹤输入，关的那一组就是出厂设置。`shuangpin::tests::strict_single_helpcode_filters_direct_triggered_and_fuzzy_rows` 里 `nihcE` 的期望改成了词库顺序：这条测试守的是严格筛选排除了谁，不是谁坐首位。原来的「拟好」在前，是固定退避的副作用。

各平台的出厂值和缺值读法都是关，与 client-core 相同，接续[原生设置页的辅助码触发方式](2026-11-02-native-settings-helpcode-modes.md)里的出厂值差异表：

| 字段 | client-core 出厂值 | 各原生端的缺值读法 |
| --- | --- | --- |
| `demote_first`（两族） | 关 | 关 |
