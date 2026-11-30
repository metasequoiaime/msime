# Agent Note: 音效与背景音乐包文件入口迁到 Go

Status: implemented

## Problem

`key_sound_pack` 和 `music_pack` 只读已校验插件包的清单与音频文件路径，却仍由 Rust host-api 处理。原生宿主无法在 Go 核心中获取包元信息和可播放文件列表。

## Decision

Go 通过现有 TOML 依赖读取固定内置包和状态目录下的 `plugin.toml`。读取前复刻插件包的 schema 版本、公共字段、权限空数组、未知键、平铺文件、符号链接、文件数量、说明文件大小、包内文件名、音频文件大小、总大小和 WAV/OGG 文件头校验，再返回与 Rust 相同的绝对路径、声音槽位、旋律音符和曲目上限。未知包、相对路径和类型不匹配继续返回稳定失败。`MSIME_CORE_ROUTE=key_sound_pack=rust,music_pack=rust` 仍可逐方法回退。

## Alternatives considered

让宿主自己拼接包目录和音频路径会绕过插件清单校验，可能打开包未声明的文件。只返回清单中的相对文件名则改变了 C ABI 给播放宿主的绝对路径契约，因此在共享层完成解析和文件存在校验。

## Consequences

音效和音乐包的查询编排进入 Go，下载、导入和插件目录管理仍留在 Rust。Go 复用了已有 TOML 依赖，没有新增第三方库。当前读取边界与 Rust 数据包加载器的文件和清单限制保持一致，音频内容的完整解码时长检查仍由播放宿主负责。

## Verification

新增内置音效包、音乐包、绝对路径、坏音频签名和未声明文件测试。`go test ./core/svc ./core/router`、对应 race 测试、`go vet ./core/svc ./core/router` 和 `git diff --check` 通过。完整 Rust/Go 包差分和 Android 真机验收尚未运行。
