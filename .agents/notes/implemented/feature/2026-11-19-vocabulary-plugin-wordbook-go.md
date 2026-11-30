# Agent Note: 插件词书读侧迁到 Go

Status: implemented

## Problem

待复习计数的 Go 路由已经能读取直接资源和导入词书，但选中的插件词书仍必须回 Rust。这样同一个计数入口在不同词书来源上使用两套进度读取和词条加载边界，也使带插件目录的桌面和 Android 请求无法完整走 Go。

## Decision

Go 的 `core/vocabulary` 读取器复用[插件包快照加载器](../architecture/2026-11-22-plugin-source-import-go.md)。它只读取 `<plugins>/wordbook/<id>`，先检查无符号链接的包目录、最多 16 个普通文件、`plugin.toml` 的 UTF-8/TOML/公共字段、`kind`、`schema_version`、插件 id、名称、许可证、空权限和 `[wordbook].file`，再读取被清单点名的 `.tsv`。额外文件只允许不超过 64 KiB 的 `.txt` 或 `.md` 说明文件。

TSV 读取一次完成 UTF-8 与 BOM 校验，按行去掉一个 CR，跳过空行和 `#` 开头的行，接受两列或三列，复用 `core/vocabulary/bookdata.Entry.IsValid`（`vocabulary.Entry` 保留类型别名），拒绝重复词、空词表和超过 20,000 条的词表。词表文件上限保持 4 MiB，TOML 解析使用成熟的 `github.com/BurntSushi/toml`，不在 Go 侧手写 TOML 语法。

`VocabularyDueCount` 仅在请求给出绝对 `plugins` 路径时尝试插件词书。选中的 id 不是 `pack-` 前缀时仍走内置或导入词书，插件目录不存在或插件校验失败时按 Rust 的 `load_book` 语义把选中书视为不可用并返回 0。`MSIME_CORE_ROUTE=vocabulary_due_count=rust` 继续保留整方法回退。

这篇笔记局部取代[待复习计数入口迁到 Go](2026-11-19-vocabulary-due-count-go-route.md)中把插件读侧留给 Rust 的阶段性边界，HostOptions 资源根的选择仍按同一笔记记录的规则处理。

## Alternatives considered

继续把插件词书请求交给 Rust 可以暂时避免引入 TOML 依赖，但会保留同一入口的跨语言分叉，也无法验证 Go 对插件目录的安全边界。手写只支持单词表字段的简化 TOML 解析器可以减少依赖，但不能可靠复刻重复键、嵌套表和类型错误的拒绝规则，因此不采用。

## Consequences

插件词书的只读计数路径已经与直接资源和导入词书共用 Go 进度读取、锁和排程计算，词条模型与插件导入共享，避免校验接受集合漂移。通用来源的单词本安装和数据包删除已由 Go 接管，目录扫描和未迁移的插件操作仍由 Rust 负责。完整 APK 和真机菜单验收仍待设备构建切片完成。

## Verification

`go test ./core/vocabulary ./core/svc ./core/router` 通过。测试覆盖合法插件词书、重复词、清单外文件、缺失插件以及经 svc 真实入口计算插件词书的新卡数量。竞态、vet、Android/Windows 目标编译、`pnpm run verify-notes` 和 `git diff --check` 在本切片提交前继续执行。
