# Agent Note: 不再随词库发布内置快捷短语

Status: implemented

## Problem

随词库发布的示例短语（`addr`、`phone`、`yyds` 这些）不是用户写的，用户却动不了：共享设置列表把 `source: bundled` 的行设为只读，只有 macOS 在[内置快捷短语管理](2026-11-13-macos-bundled-quick-phrase-management.md)之后能删或调权重。这些行照样进入候选、快捷短语混输和 K 模式，占着位置，用户既没有要求它们，也清不掉。真正有用的短语都是用户自己敲进去的。

数据源是 `resources/dictionary-sources/mix/quick_phrases.txt`（11 行示例），由 `msime-dict-build` 的 `QuickPhrases` 阶段写进 `msime-pinyin.db` 的 `quick_parases` 表，随 `dict-v*` release 发到所有平台。

## Decision

`resources/dictionary-sources/mix/quick_phrases.txt` 只留注释，不再有数据行。文件本身必须留着：`crates/dict-builder/src/main.rs` 的 `Stage::QuickPhrases` 用 `self.sources.repository("mix/quick_phrases.txt")?` 取路径，缺文件会直接报错。

空表是正常产物，构建不再拒绝它：`crates/dict-builder/src/msime.rs` 的 `build_quick_phrases` 去掉 `rows == 0` 的判断，只保留 `rows != distinct`（解析出重复行仍说明文件有问题）；`crates/dict-builder/src/product.rs` 的 floors 表把 `quick_parases` 的下限从 1 改成 0，只继续钉「这张表存在」。

其余一律沿用现状。`quick_parases` 的表结构、`QuickPhrases` 表种类、K 模式前缀查询和普通组字的精确匹配查询都不变，用户自己添加的短语照常读写；老词库里的内置行仍是 `source: bundled`，macOS 可删或调权重，其他平台只读。清空仍只删用户行（见[清空走共享事务](../architecture/2026-11-14-quick-phrase-clear-shared-transaction.md)）。

## 生效路径

本仓这次改动只改变下一次构建的产物，用户看到空表要经过四跳：

1. msime-dictionary 开 PR 把 `builder.lock.json` 的 `msime_commit` 升到包含本改动的已合入提交，同一个 PR 里改它 `NOTICE.md` 的 `## 下游影响` 一段。发布构建固定用这个提交的构建器，`release-built-dictionaries.yml` 在 `publish` 时拒绝用 `msime_ref` 指定别的提交，所以不升这个锁，只改 `sources/` 发出去的词库里那 8 条短语还在。升锁前后用 `scripts/dict_artifact_diff.py` 比较全部产物，预期只有 `msime-pinyin.db` 的 `quick_parases` 与 `sqlite_stat1` 两张表变化。
2. 那个 PR 合入后在 `main` 上触发 `release-built-dictionaries.yml`，发出 `quick_parases` 为空的 `dict-vX.Y.Z`。
3. 本仓把 `resources/desktop-dictionary.lock.json` 与 `resources/language-dictionaries.lock.json` 升到这次 release 的文件，并按那次发布的源数据提交重新同步 `resources/licenses/msime-engine-dictionary-NOTICE.md`（副本的同步范围见 `docs/third-party.md`）。
4. 用户更新词库代次。

`resources/dictionary-sources.lock.json` 不锁这个文件，所以在本仓改它不会引起锁校验差异。

平台测试里依赖内置短语的中文断言（`platforms/ios/KeyboardTests/settings/NineKeyKeyboardTests.swift` 的 `yyds` → 「永远滴神」、`platforms/linux/tests/runtime/engine_smoke.cpp` 里的同类断言）跑在锁定的词库 release 上，这次保持不动；锁升级的那次 PR 要一起改。

## Alternatives considered

- **在引擎查询层过滤内置行**：老词库上立刻生效，不用等发版；但 `quick_parases` 表没有 `user_inserted` 列（那是用户日志 `user_dictionary_operations` 的列，内置行靠它标成 `bundled`），要在查询里区分随包行和用户行就得改表结构、写迁移，还会把学习来的行一起挡掉。为一个几乎没人要的候选占位付出这种代价不值得。
- **保留数据行，改成首次启动时导入成个人短语**：用户能删，但要让每个宿主写一次用户词库、处理重复导入和跨设备同步，等于把「用户没要求就别塞」的活干成两遍。不采用。
- **让所有平台的设置都允许删除内置行**：六个平台的界面和安全审计都要改，用户还得每台设备手工删一遍。面太大，而且问题本身是「不该发这些行」。不采用。

## Consequences

- 新词库的 `quick_parases` 是空表；K 模式和快捷短语混输读到的随包候选消失，用户自己的短语不受影响。
- 已经装了老词库的用户仍会看到示例短语，直到词库升级；它们在设置里依旧是 `bundled`，macOS 能删，其他平台只读。
- `msime-dict-build` 的任何一次全新发布构建都会得到空表，包括本地完整构建（`--include-unlicensed`）；想试示例短语就自己往 `quick_phrases.txt` 里加行打一次本地构建。
- 平台清空确认里的「内置短语会保留」仍然成立，用户日志里的内置行还在，不改文案。
- `crates/dict-builder/README.md` 同步写明这个文件有意为空。`resources/licenses/msime-engine-dictionary-NOTICE.md` 的 `## 下游影响` 一段同样要改，但它是 msime-dictionary `NOTICE.md` 的逐字副本，正本在那一边，改动随新 `dict-v*` 升锁时同步进来；在那之前锁定的 `dict-v2.1.2` 确实还带这 8 条短语，本仓这句保持原样不算说错。

## Verification

- `cargo test -p msime-dict-builder`：`build_quick_phrases` 的用例新增「只剩注释的文件按 0 行建表」，重复行与导入计数用例照旧通过。
- `pnpm run verify-notes`。
- 未在设备上验收：空表要等新的 `dict-v*` 发布并升锁才会出现在输入法里。
