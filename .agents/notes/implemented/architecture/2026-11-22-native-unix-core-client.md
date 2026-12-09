# Agent Note: 原生 Unix CoreClient 与 Linux 词库入口

Status: implemented

## Problem

接线前 Go daemon 已有正式 Unix 通道，但 C++ 宿主没有对应客户端；Linux 词库命令仍直接调用 Rust Host API。继续只验证 Go／NSGo 两端不能证明原生调用方会遵守帧、身份、请求代次和关闭协议。

## Decision

提供 `shared/core-ipc/UnixCoreClient`，供 macOS／Linux 的 C++ 宿主复用。客户端用内核凭据和私有端点元数据在 RPC 前校验同一 uid，首调用核对 ABI 3／dispatch 1；一条连接复用有界并发，串行发送保证非零 U53 id 严格递增，独立读取线程分发乱序应答和推送。取消等待／期限只丢弃相应应答，不宣称事务回滚；迟到回复不能交给后续请求。关闭先 shutdown 唤醒 I/O，再等读取线程退出，最后关闭描述符，避免 fd 重用。

Linux `msime-linux-dictionary` 在显式 `MSIME_CORE_SOCKET` 下使用该客户端调用已有 Go `dictionary`；选中后不启动本地 Rust 业务，也不在失败后回退。原安装包尚未分发或激活 daemon，所以默认入口暂时保持；后续完成部署后统一切换并删除旧链接。Go 服务尚未覆盖的动作保持明确不可用，不能把本片当作词库全量迁移。

Linux 的 provider 命令、剪贴板采集命令和准备工具在显式 `MSIME_CORE_SOCKET` 下复用同一客户端调用 Go Core。云词库、云剪贴板、在线候选、翻译、远端手写、远端表情和非流式语音分别调用各自的 `*_provider_request`，剪贴板采集调用 `capture_clipboard_history`，准备工具的云候选偏好读写调用 `load_preferences` 与 `save_preferences`，把请求交给 Go。Core 连接失败或业务失败直接退出，不重放 Rust provider；未配置 daemon 时继续走原有 Host API。`--local` 的本地表情和本地手写、`--stream` 语音仍使用各自的本地或流式路径，不经过 provider daemon。

## 既有笔记审计

- [全量设计](../../proposed/architecture/2026-11-15-nsgo-go-core.md)为部分重叠，保留 P4 的全部宿主、部署和退出条件。
- [Unix Core IPC 实施](2026-11-22-unix-core-ipc-go.md)为部分重叠，继续拥有 Go 服务和 NSGo 接线；本篇记录原生客户端的线程、期限和实际 C++ 入口。
- 其余活跃笔记没有原生 CoreClient 的实现归属。

## Alternatives considered

- 每次调用新建连接的客户端简单，故障隔离直接；但不能承载长期订阅，反复握手会增加原生调用成本，因此采用持久连接和有界并发。
- 复用每个平台既有 provider socket 客户端可以少写代码，但它们是逐行 JSON，协议、身份和事件机制不同，不能直接作为 Core 通道。
- 立即把默认入口改成 daemon 能更快移除一个 Rust 调用，但安装包还没有分发和启动服务，现有安装会直接失效。先接真实显式入口，部署切换仍是必须完成的工作。

## Testing

macOS 与 Linux 的实际 C++ 客户端均与真实 Go wire Core 完成并发、原始重复字段与 U64、期限、在途取消及迟到回复、推送、关闭、64 个待答名额、坏版本／控制帧、严格 1 MiB 边界、截断和路径权限测试。Linux 上地址／未定义行为检测、C++ ThreadSanitizer、Go race 和 vet 通过。Linux root 容器实际运行其他 uid 的监听进程，再把文件元数据改成本用户，以 C++ 客户端在 RPC 前拒绝该服务，证明内核身份校验独立于路径元数据。

实际构建的 `msime-linux-dictionary` 经 socket 到达 Go handler，保留重复字段与内部空白；Go 返回错误以及端点缺失时均失败退出，不重放 Rust 请求。进一步以真实 Engine 库、Go `svc.NewStandalone` 和此 Linux 命令完成合成词库列表读取。旧入口、默认设置和原有 Rust 链接没有删除，不据此声称词库所有动作或宿主全量迁移已完成。

provider CoreClient 的新增 C++ translation unit、七个 provider 入口、剪贴板采集入口和准备工具已用 AppleClang C++17、`-Wall -Wextra -Werror` 和仓库的 nlohmann-json 头完成语法检查。Linux CMake 完整配置在当前 macOS 因缺少 `ibus-1.0` 开发包未能启动，真实 Linux 构建未检查。

每轮先预热 100 次，再测 2000 次 4 KiB 业务 JSON 往返。未优化 C++（`-O0`）macOS p99 为 641.4、658.8、625.3 µs，Linux 为 3161.5、1924.0、1441.4 µs，Linux 三次均超过 1 ms。保留这些结果，检查脚本默认仍为 `-O0`。显式 `-O2` 不改断言、请求、期限或阈值，Linux p99 为 246.0、243.9、258.8 µs；不能用该结果抹去未优化构建的缺口。macOS `-O2` 的三轮 p99 为 207.5、272.0、194.0 µs。

原采集和词库烟测清除新增的 `MSIME_CORE_SOCKET` 环境变量：该变量过去被旧命令忽略，现在会实际选传输；清除后仍验证原来的出厂入口，避免继承开发者通道而遗漏旧基准。原业务请求、偏好值、断言和期限保持不变。新模式由独立原生用例显式设置通道，并测试拒绝和断连不回退，不能用新模式的绿灯替代旧回归。

首轮 quick `20261122-194414` 在 Host API 调用方清单的旧行号和安装后 Python `provider-session` 就绪超时处失败；用生成器更新既有调用方行号后，清单校验通过。原生产品的旧调用仍在清单里，不因显式新通道可用就删除它。Python 超时根因尚未确认，原始日志保存在远端 `target/linux-native-gate-native-client-20261122-194414.log`。

最终验证轮 `20261122-195550` 以 exit 0 完成（含额外 native／sanitizer 验证共 4 分 56 秒），完整 quick、Linux CTest 128 项（0 失败，1 项按环境跳过）与 full／五笔两套实际安装目录 Python 入口通过。实际词库二进制、Go 独立服务、真实 Engine、出厂入口及其他 uid 的用例在同轮通过。未改任何旧断言或期限。公共错误枚举用 `Ok` 避免 X11 的 `None`／`Success` 宏污染；有 X11 SDK 时原生 probe 按宿主包含顺序编译。

## Consequences

原生 IME 还没有整体切换；Windows、移动端、部署／按需启动、配置订阅和脚本安全点仍待实施。不能把 transport 可用当成这些行为已落地。客户端不在读线程执行用户回调，推送由调用方主动取走；慢消费者溢出关闭连接，不能默默丢配置变化。发送阶段失败／取消可能留下半帧，因此关闭连接；等应答时取消只撤销当前等待。等待期限明确限制在大于零至 24 小时，握手与写入各不超过五秒，避免时长转换溢出和无限发送。

[`scripts/test-native-core-ipc.py`](../../../../scripts/test-native-core-ipc.py) 由 contracts 发现机制在 quick／Core CI 调用，缺少 Go、编译器、JSON 头或 SDK 时会明确跳过；完整原生产品与真实 Engine 的验收需要显式传入已构建产物，不能把跳过视为设备验证。调用约定与命令见[原生客户端说明](../../../../shared/core-ipc/README.md)。

显式 Core 分支在 Rust 采集器构造前返回；尚未接入的原生 crash spool 仍是迁移缺口，不能宣称新分支的本地崩溃采集已对齐。默认旧入口的采集行为由原回归保留。
