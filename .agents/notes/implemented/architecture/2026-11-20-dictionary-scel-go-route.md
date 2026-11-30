# Agent Note: 细胞词库文本转换入口迁到 Go

Status: implemented

## Problem

`dictionary_scel_text` 是一个无状态的二进制解析入口，Go core 仍把它交给 Rust host-api。继续跨核心传输没有复用价值，也让桌面和 Android 的 Go 路由缺少一个完整的词库导入能力。

## Decision

Go 新增 `core/dictionary/scel`，按既有 SCEL 布局解析魔数、版本、拼音表、词条组、UTF-16LE 标签和扩展字段，输出与 Rust 相同的 `{name, category, entries, text}`。所有大小、越界、版本、损坏、空文件和坏词条错误保持既有稳定码。坏词条仍保留行号，读音或文字无法解析时写出下游必定拒绝的 TSV 行，不静默丢弃。

`dictionary_scel_text` 在 macOS、Linux、Windows 和 Android 默认由 Go 处理。iOS、HarmonyOS 原生 host-api 入口继续由 Rust 持有，`MSIME_CORE_ROUTE` 可逐方法回退。Go 不接触词库状态、Engine 或导入队列，后续入口继续消费生成的标准 TSV。

## Alternatives considered

- 继续让 host-api 解析。行为风险最低，但 Go core 仍保留一个纯函数 Rust 边界，桌面和 Android 请求会重复跨核心。
- 在各宿主分别解析 SCEL。会复制 UTF-16、拼音表、坏行计数和大小上限规则，导致导入报告行号漂移。
- 放宽格式并接受未知版本。现有决策只核实 `DCS` 版本，猜测未核实变体会把损坏文件误转成可导入文本。

## Consequences

Go core 现在独立完成 SCEL 文本转换，Rust 仍保留移动原生直接调用路径和紧急回退。解析器没有新增第三方依赖，所有测试夹具现场生成合成词库。真实第三方 SCEL 样本对照仍沿用原 Rust 笔记的离线样本流程，本切片没有宣称额外样本验收。

## Verification

- `GOTOOLCHAIN=go1.27.4 go test ./core/dictionary/scel ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 go test -race ./core/dictionary/scel ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 go vet ./core/dictionary/scel ./core/svc ./core/router/...`
- Windows 无 cgo 路由测试编译
- `GOTOOLCHAIN=go1.27.4 go test ./core/...`
- `pnpm run verify-notes`
- `git diff --check`

解析协议和跨平台导入边界见 [导入搜狗细胞词库](../feature/2026-10-13-scel-import.md)。
