# Agent Note: Unix Core IPC 与独立 Go 守护进程

Status: implemented

## Problem

共享业务已经逐项迁到 Go，但进程边界仍只有依赖 Rust 子进程的差分 stdio bridge，没有给原生宿主和 NSGo 设置应用使用的正式本机服务。继续给库添加适配不能替代进程接线；服务需要独立启动、校验本机身份、隔离连接与请求生命周期，并保留原有 wire 信封、任务、事件和宿主后处理。

## Decision

落实[全平台设计 §3.5](../../proposed/architecture/2026-11-15-nsgo-go-core.md) 的 Unix 部分，提供 `core/ipc`、`cmd/msime-core` 与设置应用的 `MSIME_CORE_SOCKET` 入口。默认启动方式保持，显式选 socket 时直接用远端 Core，不在设置进程再次路由或加载宿主库。守护进程注册 Go 服务和注入的进程唯一 Engine，不连接 Rust dispatcher；未迁移的动作保留明确的不可用错误，不伪装成已完成。

每帧是 u32 小端长度及 UTF-8 JSON，最多 1 MiB。请求为 `{id,method,params}`，回复为 `{id,envelope}`，推送为 `{event,data}`；对象字段严格、id 为非零 U53 且线上严格递增。首个请求必须为 `dispatch.describe`，双方核对 ABI 3／dispatch 1。调用并发复用，取消只放弃应答，不能推断事务已回滚；迟到应答丢弃，不交给另一个 id。普通调用与长轮询分开限额，连接、在途调用及发送队列都有上限；推送消费不过来时关闭连接，不静默漏配置变化。

Unix 目录为当前 uid 的 0700，socket 为 0600。Linux 用 SO_PEERCRED、macOS 用 LOCAL_PEERCRED 校验真实对端 uid，客户端在发送任何 RPC 前也校验服务身份。实例锁为 socket 目录中的 `core.lock`，不删除锁文件；只在持锁且连接确实被拒绝时清理旧 socket，不覆盖普通文件、链接或活跃端点，关闭只移除同一 inode 的 socket。目录沿用共享存储的打开与链接检查，不用 TCP。

独立服务直接使用 wire Core。后处理在真实处理器完成后执行，异步任务在保存结果前执行一次，而非客户端查询结果时重放；任务结果保持完整信封，完成事件的 ok 取最终信封。原没有后处理的 Core 保持行为，设置宿主身份按创建时的值隔离。独立 Core 禁止携带 Rust fallback。

## 既有笔记审计

- 全平台设计为部分重叠，保留其完整阶段和 Windows／移动端目标；本篇记录 Unix 实施，互链，不把全量提案转成 implemented。
- 既有 stdio bridge 路由笔记只处理差分／显式 bridge 的连接与事件归属，目标和协议不同，保留，不扩展成产品 socket 服务。
- 其余 implemented／rejected 没有正式 Core socket 的实现归属。

## Alternatives considered

- 让原生宿主调用现有差分 bridge，可复用 JSON 请求和 Rust 回退。但它依赖 Rust 子进程且生命周期受 stdin 控制，不是最终本机通道，无法据此删除 Rust dispatcher。
- 用现有 router 加一个永远失败的假 Rust fallback，能复用身份和后处理；却把过渡层带进独立守护进程，还要向假的事件环轮询。正式服务直接在 wire 的执行点挂后处理。
- 本机 TCP 容易跨平台调试，但不能提供 Unix 凭据和私有路径边界，且与已定的本机通道约定不同，不采用。

## Testing

macOS 的完整 `core/ipc`、`core/wire`、`core/svc`、`cmd/msime-core` 和 NSGo transport 测试通过。Linux 上上述包与 router、bridge、hostenv 的 race 及相关 vet 通过。NSGo 集成用真实独立 Go 服务验证偏好读写、CAS 冲突和远端事件归属，并设置不存在的宿主库路径证明不会再加载本地库。Linux root 容器中的降权子进程实际验证双向 uid 校验：测试只放开合成路径，让文件权限不再提前挡住连接；客户端在核对内核凭据前不发 RPC。测试子进程不继承宿主环境。

4 KiB 实际 Unix 往返基准每轮 2000 次，macOS arm64／Apple M4 Pro 三轮 p99 为 469.8、1320、374.5 µs。中间一轮超过设计的 1 ms 门槛，因此此切片不能声称性能稳定达标。保留真实波动，未更改阈值或测试前置条件。

Linux amd64／Ryzen 9 3900X 的三轮 p99 为 277.6、273.7、285.7 µs。真实 ABI 1.18 Engine 由 daemon 选定后，经 socket 的词条校验通过。帧解码 fuzz 10 秒执行 578,772 次未失败；Windows amd64 与 macOS arm64 的相关交叉 vet 通过，不能替代 Windows 本机通道或设备验收。

最新 macOS 完整复验中，两个既有打字统计存储测试写合成文件时遇到 `no space left on device`；当时本机仅余约 237 MiB，停止本机编译。前一轮同组测试已通过，最新 Linux race 通过；此环境失败保留，不改测试断言或期限。

完整 quick 首轮 `20261122-184020` 的 Linux CTest 为 128 项、0 失败、1 项按环境跳过，随后实际安装目录的 Python 服务验收遇到原有「Python 服务未就绪」超时。失败日志保存在远端 `target/linux-native-gate-ipc-20261122-184020.log`。未改任何二进制、输入、断言或期限，保留首次失败，根因尚未确认。

第二轮 `20261122-185143` 先按原命令、原期限对 full／五笔实际安装目录定向复跑均通过，完整 quick 的 CTest 仍为 128 项、0 失败，随后安装后 `setup` 子进程在原有十秒期限内未就绪。日志保存在远端 `target/linux-native-gate-ipc-20261122-185143.log`。额外临时诊断仅增加启动阻塞栈采集，未改正式测试；两套安装用例各约 12 秒通过，没有子进程触发八秒诊断阈值，因此根因仍未定位。

最终验证轮 `20261122-190220` 以 exit 0 完成（整轮含诊断约 5 分 05 秒），未经修改的完整 quick 通过，包含 Linux CTest 128 项、0 失败、1 项按环境跳过，以及 full／五笔两套实际安装目录的 Python 入口验收。笔记、清单与 `git diff --check` 通过；两次原超时与 macOS 复验的磁盘不足仍保留为已知验证限制。

## Consequences

原生 IME 的完整切换、Windows named pipe、移动端、systemd/socket activation、空闲退出，以及超过单帧的大内容按路径交付仍需后续实施；本篇不把这些算作已完成。未迁移的服务分支和未注入的 Engine 适配仍会返回不可用，不能据此删除旧产品宿主。新传输显式选择，不改变任何设置出厂值。

新文件归属记录在持久化清单：`core.lock` 为空锁文件、永不删除，只有显式启动的 macOS／Linux Go daemon 使用它；socket 是临时通道，关闭时只清理本实例 inode。偏好条目增加真实 Go daemon 读写者，不把尚未接线的 IME 列成 Go 进程。部署说明见 [`cmd/msime-core`](../../../../cmd/msime-core/README.md)。

原生 C++ 客户端及 Linux 词库命令的显式接线由[原生 CoreClient 实施](2026-11-22-native-unix-core-client.md)继续记录；本篇的原生 IME／部署缺口仍保留。
