# Agent Note: Linux setup area 切到 Go 路由

Status: implemented

## Problem

`core/svc/linux_setup.go` 已经移植 Linux 首次 setup、词库下载清单、配置入口、重启入口和两个 job 的业务逻辑，相关脚本运行器、事件和状态测试也已存在，但路由表仍把整个 area 交给 Rust。

## Decision

在 Linux 上把 `linux.setup_status`、`linux.dictionary_downloads`、`linux.open_fcitx5_configtool`、`linux.open_input_method_settings`、`linux.restart_input_method`、`linux.run_setup` 和 `linux.run_dictionary_update` 一起路由到 Go。其它平台不适用这些方法，继续由各自平台的 Rust 描述或不注册。保留 `MSIME_CORE_ROUTE=<method>=rust` 逐方法回滚开关。

真实 Router 入口测试只发送拒绝参数或缺少 job 的参数，确认默认 Go 路由和逐方法 Rust fallback，不执行 `msime-linux-setup`，不打开系统配置工具，也不重启输入法。完整脚本、事件、超时和状态行为继续由 `core/svc` 与 `core/platform/linux` 的注入式测试覆盖。

## Alternatives considered

逐个迁移会留下同一 setup area 的混合 owner，并让 job 与只读 status 的回滚组合更多。继续保留 Rust 会让已有 Go setup 实现无法服务 Linux 设置页。用真实无参数 Router 调用会触发系统脚本或配置入口，依赖宿主环境且可能改变系统状态，因此入口测试采用参数校验路径。

## Consequences

Linux 设置进程现在由 Go 负责 setup 状态、下载清单、系统配置入口、重启入口和 setup/update job。系统副作用仍由现有 Go platform runner 执行，并保留逐方法回滚。其它平台的路由状态不变。

## Verification

运行 Linux setup、platform runner、core/svc 和 core/router 的 Go vet、race 测试，路由生成测试及 Linux/Windows 交叉 vet。真实 Linux 桌面 setup 脚本和配置工具的设备验收仍需在对应环境运行。
