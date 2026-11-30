# Agent Note: 打字统计读写入口迁到 Go

Status: implemented

## Problem

`typing_statistics` 的统计文档读写仍由 Rust 处理，Go 核心虽然已经承接了相邻的 `typing_statistics_enabled` 入口，却没有覆盖设置页使用的加载、开关和清空动作。跨平台路由因此无法共享同一套目录句柄、锁和有界 JSON 读取边界。

## Decision

Go 在 `core/svc/typing_statistics.go` 注册同名 JSON 请求入口，并在 macOS、Linux、Windows 和 Android 默认路由到 Go，iOS 保留 Rust。`load`、`set_enabled`、`set_retention`、`summary`、`record`、`flush`、`record_voice`、`record_skin`、`record_keys` 和 `reset` 在 Go 中使用私有目录、`typing-statistics.lock` 独占锁、64 MiB 文档上限和 `sjson` 读取。`record` 按 Rust 的扩展字素、字符类别、来源、日、小时和活跃间隔累计，先在进程内攒批，30 秒或 1024 条后写出，`flush` 和其他统计操作会先写出同一目录的批次。状态请求返回统计文档、文件是否已经写过以及文件修改时间的 Unix 毫秒值。上传动作继续逐方法回退 Rust，`MSIME_CORE_ROUTE=typing_statistics=rust` 仍可整体回退。

已有统计文档先用 Go 的类型形状校验核心字段，再保留文档中可由旧版本产生的字段。`summary` 复刻概览、习惯、按键和 16 枚徽章的派生指标，并在统计开启且达到条件时把新解锁徽章写回文档。`set_retention` 按本地日期计算保留边界，同步裁剪每日计数、明细、活跃时间、小时、按键和语音字段，并从累计总数与分类明细中扣除已删除日期。`record_voice` 按日累计语音时长并限制单次和单日上限，`record_skin` 使用安全 ID 或 UUID 并按集合数组去重，`record_keys` 只接受 Rust 固定的 159 个键名并按日累加。未知保留值按 Rust 规则归一为 `forever`。清空保留 `enabled`，其余统计字段恢复到 Rust 新文档的默认形状，并用非零随机 `generation` 丢弃清空前的进程内批次。缺失文件的 `load` 不创建文档，首次写入才发布统计文件。

## Alternatives considered

继续让 `record` 和 `flush` 留在 Rust 可以避免复制进程内批次，但会让实际输入仍跨越两套落盘和锁语义，并且设置页读操作无法保证先看到键盘线程已经交出的上屏。把整个统计模型一次性复制到 Go 会把上传、移动宿主成就音效状态和其他跨宿主能力一起引入，超出本切片范围，因此没有采用。

直接使用 `os.ReadFile` 和路径锁更短，但会绕过仓库已有的符号链接拒绝、私有目录打开、跨语言锁和有界读取约定，因此没有采用。

## Consequences

四个平台的设置页读写和输入宿主的上屏批次共用 Go 实现，macOS 的 `typing_statistics` 后置通知钩子也会在 Go 路由回答后生效。上传动作仍由 Rust 处理，允许按动作逐步迁移并保持回退开关。Go 的 `record` 当前返回空的 `milestone`，成就音效的进程状态仍由 Rust 宿主持有，需在后续迁移成就音效状态时接上。当前切片没有完整 APK 构建，Pixel 3 XL 真机只运行了交叉编译的 Go svc/router 测试二进制，HarmonyOS 和桌面宿主的设备行为仍需后续设备切片验证。

## Verification

svc 测试覆盖新目录读取、开关写入、保留期裁剪、摘要字段、徽章输出、语音时长、皮肤去重、按键白名单、上屏字素分类和进程批次、清空、状态时间戳、损坏文档、路径边界和未迁移动作回退。Router 测试覆盖默认 Go 路由和 `MSIME_CORE_ROUTE` 回退。Linux P2 Rust/Go 差分语料覆盖摘要、语音、皮肤、按键、保留期和错误边界，差分回放通过。已运行 `go test ./core/svc ./core/router -count=1`、对应 `TypingStatistics` 的 race 测试、`go vet ./core/svc` 与 `git diff --check`。完整 APK、设备和宿主 GUI 验证仍待后续平台切片。
