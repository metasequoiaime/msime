# Agent Note: 简繁转换入口迁到 Go

Status: implemented

## Problem

`simplified_to_traditional` 和 `convert_to_traditional` 仍通过 Rust host-api 调用 OpenCC 表。它们是候选和上屏路径上的纯业务方法，继续留在 Rust 会让 Go 核心在文本转换边界保留一段独立逻辑。

## Decision

Go 新增 `core/chinese`，按 Rust `chinese_conversion` 的最长正向匹配、兼容汉字规范化、词组优先、台湾字形和台湾词组规则实现 `s2t`、`s2tw`、`s2twp`。OpenCC 固定输入来自 `resources/opencc.lock.json` 对应的已下载目录，并通过 `go:embed` 编进 Go 核心。两个入口在六个平台默认路由到 Go，Rust 回退保留在 `MSIME_CORE_ROUTE`。iOS 与 HarmonyOS 复用同一份嵌入式转换表和边界校验。

## Alternatives considered

调用 Rust engine-go 的转换函数可以避免 Go 携带表，但业务逻辑仍留在 Rust，且每次候选转换增加 ABI 边界。依赖第三方 OpenCC Go 实现会引入与当前固定数据不同的版本和规则，因此采用仓库已固定的 OpenCC 文本和 Go 实现。

## Consequences

Go 核心增加约 1.1 MiB 的 OpenCC 数据，转换表按首次调用懒加载。输入上限、非法 variant、兼容字形、词组优先和台湾配置与 Rust 保持一致。新增的 Go 数据继续使用仓库已有的 OpenCC Apache-2.0 许可证文件。完整 APK 构建和 iOS 真机验收未执行。

## Verification

`core/chinese` 单元测试覆盖多字形词组、台湾配置、非法 variant 和表意文字描述序列。Linux Rust/Go 差分覆盖两个入口、三种 variant、空值、边界和无效参数，`TestRustVsGoChineseConversion` 通过。svc、router 和 Go 核心测试通过。本次 Android 真机验证未完成，验证时 Pixel 3 XL 已从 adb 断开，当前只能记录 arm64 交叉编译未装机验收。


## 移动端路由扩展

本切片把 `convert_to_traditional` 和 `simplified_to_traditional` 的默认 Go 路由扩展到 iOS 与 HarmonyOS。入口不访问平台 API、文件或网络，继续使用现有 OpenCC 数据和显式 Rust 回退。
