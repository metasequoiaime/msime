# Agent Note: NSGo 桌面更新检查切到 Go

Status: implemented

## Problem

桌面 NSGo 核心已经承接账号、设置和网络服务，但 `update_check` 仍由 Rust 回答。这样更新选择规则不能继续随 Go 核心一起验证，桌面请求还要跨回退边界才能完成。原有 Rust 规则包括发布通道、版本与运行编号比较、平台和版本 id 的安装包筛选、GitHub 摘要校验以及 nightly 状态块解析，见 [Rust 更新检查](2026-10-09-update-check-in-rust.md)。

## Decision

`core/update` 持有桌面更新检查的发布模型和纯选择规则。它接受稳定、beta、nightly 三个通道，保留 Windows 7 只看正式发布的边界，按版本号和运行编号比较构建，并只接受固定的 GitHub 发布页、合法安装包名和小写 SHA-256 摘要。网络层使用现有 `core/netx`，固定 GitHub API 源站、`User-Agent: msime-client`、十秒总超时和 16 MiB 响应上限。

`core/svc` 的 `update_check` 作为可启动 job 的桌面方法调用这份规则。默认路由覆盖 macOS、Linux 和 Windows，移动平台继续由 Rust 处理。Linux 设置应用的 `update_background_check` 也由 Go 负责，使用同一状态目录里的 `update-check.json` 和 `update-check.lock`，保留成功后一日、失败后六小时的节流、通道变更立即重查、进程间非阻塞锁和同一构建只提醒一次的规则。路由环境变量仍能把桌面方法退回 Rust，因而保留现有的应急开关和旧宿主兼容路径。

`telemetry_clear` 的本地清理路径也由 Go 负责。它在共享的 `telemetry.lock` 下删除队列、会话标记和崩溃目录，重置状态中的排队与授权代次字段并保留匿名安装 id。带 `preferences_directory` 或 `authority_directory` 的持续授权请求仍直接交给 Rust，避免在 Go 侧复制授权代次判定。

`telemetry_end` 由 Go 负责正常结束会话。它在同一把锁下读取会话标记和未结束会话列表，把去重的 `session` 事件追加到有界队列，生成缺失的匿名安装 id，更新状态并只删除仍属于目标会话的标记。

会话标记和队列事件在 Go 侧按 Rust 的 UUID、规范平台、单行版本、事件种类和安装 id 规则过滤。损坏的持久记录会在下一次读写时被丢弃或重写，不会成为新的会话事件。

`telemetry_begin` 在 Go 中完成桌面会话标记、每日 `active` 事件、匿名安装 id 和崩溃采集路径的准备。带 `authority_directory` 的授权发布请求继续回 Rust，避免绕过共享授权所有者。状态目录已有待处理崩溃记录时也回 Rust，由 Rust 完成 `crash` 和 `session_crash` 的归并，Go 路径不接管这类记录。

`telemetry_record_crash` 的普通会话路径由 Go 使用私有目录的独占创建写入首份故障记录。带进程号、系统诊断、授权代次或授权目录的请求继续回 Rust。

`telemetry_flush` 的桌面路径由 Go 记录 active、按顺序向固定遥测接口投递无凭据事件、确认成功或永久拒绝的事件，并记录一分钟退避。授权目录请求仍由 Rust 负责共享授权核验。

发布列表和 nightly 发布分别读取。列表只能解码为 JSON 数组，运行编号保持整数精度。资产出现多个候选时不展示安装包和摘要，nightly 状态引用的附件还必须真实存在且摘要一致。没有安装包时仍返回发布版本，保持页面可以展示发布页的行为。

## Alternatives considered

- **继续让桌面 `update_check` 走 Rust** — 改动最小，也能复用已经过 Rust 测试的实现。但 Go 路由无法覆盖桌面服务的网络出口，更新检查仍是 Go 核心之外的特殊路径，因此没有采用。
- **让 Go 处理请求、再把完整请求转回 Rust** — 可以先改变路由表，却不减少 Rust 的网络和发布选择职责，错误边界也会多一层。纯规则和网络请求一起迁移后，Rust 只作为显式回退保留。
- **把发布列表规则放到设置页面** — 页面已经不应直接访问 GitHub，且 Windows 原生设置和 NSGo 页面会重新出现多份规则，因此没有采用。

## Consequences

- 桌面三平台的 `update_check` 默认在 Go 核心中执行，Linux 的后台检查也在 Go 核心中执行，`telemetry_clear` 的本地清理路径在桌面三平台执行，结果 JSON 保持 Rust 宿主使用的 `status`、`update`、版本、资产、通道和运行编号形状。
- Rust 仍是移动平台和显式回退路径的所有者，本切片没有宣称移动端或真机验收。
- 更新规则现在有 Go 单测覆盖资产、架构、通道、nightly、运行编号和非法文档。网络请求通过 `netx` 复用代理和连接生命周期，真实 GitHub 响应仍依赖运行环境，未在本切片中把远端 CI 结果当成本地验证。
