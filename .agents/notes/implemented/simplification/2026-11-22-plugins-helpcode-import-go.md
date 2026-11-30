# Agent Note: 辅助码表插件导入迁到 Go

Status: implemented

## Problem

移动端设置页选择一个 `.txt` 辅助码表时，`plugins` 的 `import_helpcode_table` 会把整份请求交给 Rust。这个操作只涉及文本规则、插件清单和插件根目录的原子替换，Go 已经具备同一套目录锁和私有存储原语，继续跨语言回退会让移动端本地导入保留不必要的 Rust 依赖。

## Decision

Go 接管 `import_helpcode_table`。导入前按 Rust `helpcode_pack::parse_table` 的规则校验 UTF-8、BOM、CRLF、字符、码长和重复项，生成 `custom-` 可读 id 或 SHA-256 前缀 id，并从 `# name:` 读取清单名称。清单和 `table.txt` 写入插件根目录下的私有暂存目录，取得 `plugins/packs.lock` 与进程内写锁后，以目录重命名整包替换同名包。返回值保留 `PluginSummary` 的字段和八条预览上限。脚本等未迁移类型仍交给 Rust，显式 `MSIME_CORE_ROUTE=plugins=rust` 仍可整方法回退。

## Alternatives considered

- **复用 Rust 的整个插件导入入口。** 这会让一个只含文本和本地目录的移动端操作继续跨语言，无法证明 Go 已覆盖其存储边界。
- **调用 `os.RemoveAll` 后重新创建包目录。** 这会失去目录句柄绑定和整包替换语义，进程中断时可能留下半成品。
- **迁移所有插件导入类型。** 音效、音乐、脚本和其它清单类型各有独立格式校验，当前切片只覆盖辅助码表，避免把未迁移的脚本授权和音频解析混进同一提交。

## Consequences

移动端辅助码表导入不再调用 Rust，重复导入同名文件仍替换原包，错误码和详情字段保持兼容。插件目录扫描和脚本授权仍由 Rust 处理。文本导入与完整包导入共用 `plugins.ParseHelpcodeTable`。[基础数据包导入](../architecture/2026-11-22-plugin-source-import-go.md)接管音效、背景音乐、特效、短语表、辅助码表、单词本和符号集的通用来源；[社区图库](../architecture/2026-11-22-community-plugin-go.md)持有已迁移的远端操作。

## Verification

- `GOTOOLCHAIN=go1.27.4 GOEXPERIMENT=none go test -overlay=/tmp/go-norm-overlay.json ./core/svc -run 'PluginsImportHelpcode|PluginsRemove|PackFiles' -count=1`
- `GOTOOLCHAIN=go1.27.4 GOEXPERIMENT=none go test -race -overlay=/tmp/go-norm-overlay.json ./core/svc -run 'PluginsImportHelpcode' -count=1`
- `GOTOOLCHAIN=go1.27.4 GOEXPERIMENT=none go vet -overlay=/tmp/go-norm-overlay.json ./core/svc`
- `pnpm run verify-notes`
- `git diff --check`

真实移动设备导入尚未在本切片中运行，待 PR 的 Android 设备 job 覆盖。
