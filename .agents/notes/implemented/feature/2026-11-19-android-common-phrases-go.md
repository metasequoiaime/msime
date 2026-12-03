# Agent Note: Android 常用语入口迁到 Go

Status: implemented

## Problem

Android 的 `common_phrases` 仍由 Rust 处理，Go core 已经承担同一迁移批次中的移动数据入口。常用语文件由设置进程和键盘进程共享，迁移必须保留 `CommonPhrases.json` 的 JSON 兼容性、私有文件权限、旁边的锁文件、原子写入、分类语义和社区短语包限制。

## Decision

在 `core/phrases` 实现与 Rust `CommonPhrasesStore` 对齐的存储层，在 `core/svc` 保留同一个 `{directory, action}` 请求形状和稳定 `common_phrases_*` 错误码。文档读取对旧版缺少 `expanded_category` 的文件补 `all`，显式空字符串继续表示全部收起。社区资源在服务入口校验元数据和 `phrase` 内容，安装时把 CRLF/CR 归一为 LF，再按本地 1000 个 UTF-16 单元上限和包内去重计算 `skipped`。路由表在六个平台把 `common_phrases` 切到 Go，`MSIME_CORE_ROUTE=common_phrases=rust` 仍可逐方法回退。

## Alternatives considered

继续让 Android 走 Rust 能避免新增路由，但会留下已经迁移的共享文件读写和分类逻辑。把存储复制到 Java 会形成第二份锁和持久化实现，无法保证键盘进程与设置进程的字节契约一致，因此没有采用。

## Consequences

Go 与 Rust 共用 `CommonPhrases.json`、`CommonPhrases.json.lock` 和私有目录规则。Go handler 支持加载、增删改移、包安装/卸载、分类、展开状态和分类备份导入，返回整份文档及包安装的跳过计数。新增的资源模型只服务于这个入口，社区其它资源仍由 Rust 处理。操作字段按每个 Rust action 的 `deny_unknown_fields` 形状解码，缺少必需字段仍由业务校验返回对应稳定错误。

## Verification

`go test ./core/...`、目标包 `go test -race`、`go vet` 和 `git diff --check` 通过。Android arm64 `svc`、`router` 测试二进制交叉编译成功，并在 Pixel 3 XL 真机（API 31，serial `8AFY0K0SC`）执行 `TestCommonPhrases` 和 `TestAndroidCommonPhrases`，均通过。未构建完整 APK，未宣称设置界面或键盘 UI 验收。


## 移动端路由扩展

本切片把 `common_phrases` 扩展到 iOS 与 HarmonyOS。请求、锁文件、原子写入和分类语义保持同一份 Go 实现，显式 Rust 回退不变。
