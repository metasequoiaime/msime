# WP0-H：core-ipc/v1 往返延迟（Go 服务端、C++ 客户端），macOS、Linux、Windows

设计 3.5 节给本机 IPC 定的门槛是「4 KiB 帧往返 p99 < 1 ms，在每个平台上实测」。本测量用一个一次性的 Go echo 服务端（CGO_ENABLED=0）和一个 C++17 客户端，按 3.5 节的帧格式（`u32 LE` 长度加 UTF-8 JSON，请求 `{"id","method","params"}`，回复 `{"id","envelope"}`，信封与 `crates/host-api/src/lib.rs:3997` 的 `{"ok":true,"value":...}` 相同）测 256 B、4 KiB、64 KiB 三种请求帧的往返，并检查对端身份校验和 macOS 上 socket 路径的取法。代码在 `spikes/ipc-latency/`（独立模块 `msime-spike/ipc`，仓库根没有 `go.mod`，不影响任何现有模块）。

## 结论

| 平台 | 机器与条件 | 4 KiB p99（不加压） | 4 KiB p99（加 `-cpu=4` 负载） | 对 1 ms 门槛 |
|---|---|---|---|---|
| macOS 27.2，M4 Pro 12 核 | 本机，第 2 轮：其他会话的负载降到 load average 20–28 | 85.04 µs | 385.92 µs | 通过 |
| macOS 27.2，M4 Pro 12 核 | 本机，第 1 轮：其他会话的编译把 load average 推到 120–280 | 11684.58 µs | 1455.62 µs | **不通过** |
| Linux（Debian 12 容器，aarch64） | Studio（M1 Max）上 OrbStack 的 Linux VM，**是 macOS 上的 Linux 虚拟机，不是 Linux 机器**；Studio 自身 load average 12–20（CI runner） | 82.54 µs | 92.71 µs | 通过 |
| Windows | 没有机器 | not measured | not measured | not checked |

- 机器没有被打满时，4 KiB 的 p99 在 macOS 和 Linux 上都比门槛低一个数量级，加上 4 个 goroutine 的 CPU 负载后 macOS 是 0.39 ms，仍在门槛内。
- 机器被打满时（第 1 轮，12 核上 load average 120 以上），连 256 B 的 p99 都是 2.3 ms，p999 到 13.8 ms。这是调度延迟，与帧大小和传输方式无关：客户端和服务端都是普通优先级的进程，在 CPU 排队里等。所以「p99 < 1 ms」只在机器没有严重超载时成立。真实输入法进程跑在交互 QoS 下，守护进程的 QoS 和优先级由 P3/P4 决定，本次没有测不同 QoS 下的数字（not checked）。设计 3.5 节已经规定在线行等慢路径不阻塞按键，这一点比门槛数字更要紧。
- 时间主要花在 JSON 上，不在传输上。macOS 第 2 轮同一负载水平下，`BenchmarkEchoHandle` 测得服务端处理一帧（解析请求、解析 params、编码回复，没有 socket）4 KiB 是 30.9 µs，64 KiB 是 487 µs，吞吐约 130 MB/s（载荷里有多字节 UTF-8）；而 C++ 客户端测得的 4 KiB p50 是 40.25 µs。按这个吞吐算，1 MiB 的单帧上限光 JSON 就要 8 ms 左右（这是由测得吞吐算出来的，没有实测 1 MiB 帧）。对设计的影响：按键路径上的帧要保持在几 KiB 以内；`encoding/json` 的两遍解析（先 `json.RawMessage`，再解 params）占了大头，Go core 的 router 如果要压延迟，可以换 3.4 节已批准的 `go-json-experiment/json`，本次没有测它。
- 对端身份校验：macOS 和 Linux 都有测试证明不同 uid 被拒；Windows 的同类测试（不同 SID）写好并交叉编译通过，但没有运行。
- macOS 的 socket 路径：保留设计 3.5 节的 `$TMPDIR/msime-<uid>/core.sock`。在本机是 68 字节，Go 在 macOS 上的上限是 103 字节（实测 103 能 bind，104 返回 EINVAL）；`$TMPDIR` 在 shell、`getconf DARWIN_USER_TEMP_DIR`、两次经 LaunchServices 启动的 background-only `.app`、以及系统拉起的三个正在运行的 IMK 输入法进程里完全相同。证据和附带的两条规则见下文「macOS socket 路径」。

另外两条落到实现上的发现：

- Go 的 `encoding/json` 默认把 `<`、`>`、`&` 转义成 `\u003c` 这类形式，serde_json 不转义。服务端必须用 `Encoder.SetEscapeHTML(false)`，否则回复与 Rust 宿主的输出不是逐字节相同（`TestEchoReplyBytes` 第一次就是这样失败的）。这与 WP0-K2 的 sjson 要处理的是同一类问题。
- Linux 上 Go 能 bind 的 Unix socket 路径最长是 107 字节，不是 `sun_path` 的 108：`syscall.SockaddrUnix` 在 Linux 上总是给地址长度加 1 个 NUL，108 字节时 socklen 变成 111，内核返回 EINVAL（容器里 `TestEchoPathLimit` 第一次就是这样失败的）。设计里的 `$XDG_RUNTIME_DIR/msime-client/core.sock` 以 `/run/user/1000` 计是 37 字节，不受影响。

## 被测的代码

`spikes/ipc-latency/`：

- `frame.go`：`ReadFrame` / `AppendFrame`。长度前缀是 `u32 LE`，单帧上限 1 MiB，读到超长的长度前缀时在分配之前就拒绝。
- `server.go`：`Server.Serve`。每个连接先取对端身份，不等于 `Allowed` 就计数并关闭，一个字节都不回。之后按帧读请求，实现 `dispatch.describe`（回 `{"abi":3,"dispatch":1,...}`）和 `echo`（把 `params.data` 解出来再原样放进信封的 `value`），未知方法回 `{"ok":false,"error":"unknown_method"}`。编码用 `SetEscapeHTML(false)`。
- `transport_unix.go`（macOS 和 Linux）：`Listen` 建 0700 目录（已存在时要求是本 uid 拥有的真目录，不是符号链接，权限不对就改回 0700），删掉残留的 socket，bind，socket 改为 0600；路径超长时给出明确的错误。`PeerIdentity` 在 macOS 用 `unix.GetsockoptXucred(fd, SOL_LOCAL, LOCAL_PEERCRED)`（`peer_darwin.go`，即 getpeereid），在 Linux 用 `unix.GetsockoptUcred(fd, SOL_SOCKET, SO_PEERCRED)`（`peer_linux.go`），取的都是 connect 时对端的有效 uid。
- `transport_windows.go`：named pipe，SDDL `D:P(A;;GA;;;<当前用户 SID>)`（受保护的 DACL，只放行当前用户），`PIPE_REJECT_REMOTE_CLIENTS`，第一个实例带 `FILE_FLAG_FIRST_PIPE_INSTANCE` 防止别的进程抢先占名。实例用 `FILE_FLAG_OVERLAPPED` 打开，连上后交给 `os.NewFile`：Go 1.26 的 `os.newFile` 对 `kindNewFile` 会调 `windows.IsNonblock` 探测重叠句柄并把它注册进运行时的 IOCP（`$GOROOT/src/os/file_windows.go:68-117`），所以读写、超时和 Close 的行为与 socket 一样，不需要自己管 I/O 线程。`Accept` 总是先留好下一个空闲实例，客户端不会在两次 `Accept` 之间撞上 `ERROR_FILE_NOT_FOUND`。客户端用 `SECURITY_SQOS_PRESENT | SECURITY_IDENTIFICATION` 打开，服务端只能识别、不能冒充它。`PeerIdentity` 走 `GetNamedPipeClientProcessId` → `OpenProcess` → `OpenProcessToken` → `GetTokenUser`。只用了 `golang.org/x/sys v0.50.0`（写入时的最新稳定版），没有用 go-winio。
- `client/ipc_client.cpp`：C++17，只用标准库和系统头文件。Unix 上是 `socket(AF_UNIX)` + `send`/`recv`，Windows 上是 `CreateFileA` + `ReadFile`/`WriteFile`。先发 `dispatch.describe` 并检查 abi 3、dispatch 1，再发 warmup 1000 次和计时 N 次 echo。请求帧的 JSON 正文恰好是指定字节数，载荷是整段的「水杉输入法msime-ipc-」（25 字节，含多字节 UTF-8）加 ASCII 补齐。每次回复都与预期字节逐字节比较。计时窗口从写帧开始到整个回复帧读完，构造请求和比较回复不在窗口内。百分位按 nearest-rank 取。客户端把 JSON 当成确定的字节串来拼和比，没有 JSON 解析库；正式的 `core_client` 要用真正的 JSON 库，它的解析开销不在这些数字里。
- `loadgen/load_test.go`：`TestCPULoad` 起 `GOMAXPROCS` 个 goroutine 做 SHA-256，到 `IPC_LOAD_SECONDS` 秒自己结束（默认 1 秒，上限 3600）。`run.sh` 预先 `go test -c` 编好，再用 `-test.cpu 4` 运行，等同 `go test -cpu=4 -run TestCPULoad ./loadgen`，只是编译时间不落在负载窗口里。没有 shell 空转循环。
- `run.sh`：编服务端、客户端和负载测试，socket 放在新的 `mktemp -d` 里，先不加压测三种帧，再在负载下测三种帧；起的所有进程都由 `trap` 收掉并删除临时目录，服务端外面还套了 `timeout 1800`。
- `probe-macos.sh` 与 `cmd/tmpdir-probe`：见下文「macOS socket 路径」。
- `linux-in-docker.sh`：在 Studio 上用 `docker run --rm` 跑 `TestEcho*`（以 root 运行，所以包括切换到 uid 65534 的子测试）和 `run.sh`，源码只读挂载。

## 对端身份校验的测试

`go test -run TestEcho ./...` 里与校验有关的：

- `TestEchoRejectsOtherPeer`（所有平台）：服务端的 `Allowed` 设成别的身份——Unix 上是本进程有效 uid 加 1，Windows 上是 LocalSystem `S-1-5-18`（DACL 仍然放行当前用户，所以连接能到达 SID 检查）。Go 客户端连上后发 `dispatch.describe`，读回复失败，服务端的拒绝计数是 1。macOS 和 Linux 上通过，Windows 上没有运行。
- `TestEchoCppClient`（macOS、Linux）：C++ 客户端对 `Allowed` 为其他 uid 的服务端运行 `--once`，退出码 3（连接被服务端关闭），拒绝计数 1。以 root 运行时（Linux 容器里）还有子测试 `uid_65534`：用 `SysProcAttr.Credential` 以 uid/gid 65534 启动 C++ 客户端，(1) 在 `Listen` 建的 0700 目录下 `connect` 返回 `Permission denied`（退出码 2）；(2) 把目录改成 0711、socket 改成 0666 之后能连上，但被 `SO_PEERCRED` 的检查拒绝（退出码 3）；(3) 随后 root 自己的客户端仍然正常（退出码 0）。这是真正来自另一个 uid 的进程，Linux 容器里通过。
- `TestEchoSocketPermissions`（macOS、Linux）：目录 0700、socket 0600；权限是 0777 的已有目录被改回 0700；用符号链接代替目录时 `Listen` 拒绝。
- `TestEchoPipeFirstInstance`（Windows）：同名的第二个 `Listen` 失败。只交叉编译，没有运行。

Windows 的 PID 路径有一个已知的缺口：`GetNamedPipeClientProcessId` 给的是打开客户端那一端的进程；如果那个进程把句柄传给别人后退出，PID 可能在检查之前被复用。`ImpersonateNamedPipeClient` + `OpenThreadToken` 没有这个缺口，但 `golang.org/x/sys/windows` 没有封装 `ImpersonateNamedPipeClient`（v0.50.0 里只有 `ImpersonateSelf`，`zsyscall_windows.go:971`）。正式实现用已批准的 go-winio 时要确认它怎么取对端身份；这里是 not checked。

## macOS socket 路径

问题：设计 3.5 节写了「not checked：`$TMPDIR` 在 IMK 进程里是否稳定」。

做法：`probe-macos.sh` 把 `cmd/tmpdir-probe`（CGO_ENABLED=0）装进一个 `LSBackgroundOnly` 的 `.app`（bundle id `dev.msime-spike.tmpdir-probe`，与真实输入法一样是 background-only），ad-hoc 签名后用 `open -n` 经 LaunchServices 启动两次，不是从 shell 直接 exec。探针记录拿到的 `$TMPDIR`、`os.TempDir()`、按设计拼出的 `<TMPDIR>/msime-<uid>/core.sock` 和它的长度，并在 `$TMPDIR` 下一个 `msime-<随机数>` 临时目录（比 `msime-501` 长，所以能 bind 就说明真实路径也能）里实际 bind 一次，再测 103 和 104 字节两个边界。之后 `lsregister -u` 注销 bundle 并删除。真实的 `msime-501` 目录没有创建。另外只读地看了正在运行的三个 IMK 进程的 `TMPDIR`（`ps -E -ww -p <pid> -o command=`，只取 `TMPDIR` 和 `XPC_SERVICE_NAME` 两项），没有碰这些进程。

结果：

| 来源 | `TMPDIR` |
|---|---|
| 交互 shell | `/var/folders/rk/nnwp390s41b72k1vbxqbfyvw0000gn/T/` |
| `getconf DARWIN_USER_TEMP_DIR` | `/var/folders/rk/nnwp390s41b72k1vbxqbfyvw0000gn/T/` |
| 探针 `.app` 第 1 次启动（ppid 1，`XPC_SERVICE_NAME=application.dev.msime-spike.tmpdir-probe.…`） | `/var/folders/rk/nnwp390s41b72k1vbxqbfyvw0000gn/T/` |
| 探针 `.app` 第 2 次启动（另一个 pid，ppid 1） | `/var/folders/rk/nnwp390s41b72k1vbxqbfyvw0000gn/T/` |
| 正在运行的水杉输入法 IMK 进程（11 月 13 日由系统拉起，`XPC_SERVICE_NAME=application.app.msime.inputmethod.MetasequoiaIME.…`） | `/var/folders/rk/nnwp390s41b72k1vbxqbfyvw0000gn/T/` |
| 另外两个第三方 IMK 进程（Qingjian、AIME） | `/var/folders/rk/nnwp390s41b72k1vbxqbfyvw0000gn/T/` |

- 拼出的 `/var/folders/rk/nnwp390s41b72k1vbxqbfyvw0000gn/T/msime-501/core.sock` 是 68 字节；75 字节的同形路径 bind 成功；103 字节 bind 成功；104 字节 `bind: invalid argument`。与 `$GOROOT/src/syscall/syscall_bsd.go:191`（`n >= len(sa.raw.Path)` 时返回 EINVAL，`sun_path` 104 字节）一致。C++ 客户端用同样的规则（路径长度必须小于 `sizeof(sun_path)`）。
- 水杉输入法当前的 IMK 没有开沙盒：`platforms/macos/resources/VoiceInput.entitlements` 只有 `com.apple.security.device.audio-input`，所以不会拿到容器里的 `TMPDIR`。

决定：保留 `$TMPDIR/msime-<uid>/core.sock`。同一用户会话里，shell、LaunchServices 启动的 app 和系统拉起的 IMK 拿到的是同一个值，跨两次启动、跨两天前就在运行的进程都不变；长度离上限还有 35 字节。附带两条规则：

1. Go 的 `os.TempDir()` 在 `TMPDIR` 为空时退回 `/tmp`（`$GOROOT/src/os/file_unix.go:389-399`），两端会算出不同的路径。守护进程在 `TMPDIR` 为空时应当报错退出，不能用 `/tmp`；IMK 里的 C++ 客户端用 `confstr(_CS_DARWIN_USER_TEMP_DIR)` 取目录，不依赖环境变量，并在 `posix_spawn` 守护进程时把算好的路径作为参数传过去。
2. 如果将来某个客户端进程开了 App Sandbox，它的 `TMPDIR` 会是容器目录，这条规则就不成立，要另换共享位置（例如 App Group 容器）。

not checked：重启或注销后 `DARWIN_USER_TEMP_DIR` 是否不变（本机已经运行 7 天，没有重启）；系统清理 `/var/folders` 时会不会删掉运行中的 socket；开了沙盒的进程里的值。

## Windows

没有 Windows 机器，延迟 not measured。做了的检查（本机，`/tmp/…` 是 mktemp 目录，已删除）：

```
GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./cmd/ipc-server   -> PE32+ executable (console) x86-64
GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go vet ./...                 -> 无输出
GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go test -c .                 -> 成功
GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build ./cmd/ipc-server   -> PE32+ executable (console) Aarch64
GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go vet ./...                 -> 无输出
GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go test -c .                 -> 成功
x86_64-w64-mingw32-g++ (GCC) 16.2.0: -std=c++17 -O2 -Wall -Wextra -Werror -static client/ipc_client.cpp -> PE32+ executable (console) x86-64
```

named pipe 实现、DACL、SID 校验、`TestEchoServer`、`TestEchoRejectsOtherPeer`、`TestEchoPipeFirstInstance` 都没有在 Windows 上运行过，行为是 not checked。

## 环境

macOS：MacBook Pro，Apple M4 Pro，12 核（8 性能核 + 4 能效核），macOS 27.2（26B123），`go version go1.26.0 darwin/arm64`，Apple clang 21.0.0（clang-2100.4.1.1），`-std=c++17 -O2`。测量时本机同时有多个其他会话在编译和跑测试，load average 记录在下面的原始输出里；没有停掉任何不是自己起的进程。socket 在 `$TMPDIR` 下的 `mktemp -d` 里（77 字节）。

Linux：Mac Studio（Apple M1 Max，10 核）上 OrbStack 的 Linux VM，内核 `7.2.12-orbstack-00394-gbecdd6130068`，Docker 报告 10 CPU、16818995200 字节内存；容器镜像 `golang:1.26.0-bookworm`（Debian 12，aarch64，`go1.26.0 linux/arm64`，g++ 12.2.0），以 root 运行。Studio 同时是 CI 机。镜像是本次拉取的，跑完已 `docker rmi`；容器用 `--rm`，跑完已删除。这是 macOS 上的 Linux 虚拟机，不是 Linux 实体机的数字。

## 命令

```
cd spikes/ipc-latency
GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go test -run TestEcho ./...
GOTOOLCHAIN=go1.26.0 sh run.sh                                            # macOS，两轮
GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go test -run XXX -bench . -benchtime 5000x -count 1 .
GOTOOLCHAIN=go1.26.0 sh probe-macos.sh
ps -E -ww -p <IMK pid> -o command= | tr ' ' '\n' | grep -E '^(TMPDIR|XPC_SERVICE_NAME)='

cd <仓库根>
rbuild sh -c 'docker pull -q golang:1.26.0-bookworm && sh spikes/ipc-latency/linux-in-docker.sh golang:1.26.0-bookworm; rc=$?; docker rmi golang:1.26.0-bookworm; exit $rc'
```

## 原始输出

下面的 `idle` 标签指「不额外加压」，不代表机器空闲。

### macOS 第 1 轮（其他会话负载很高）

```
# uname: Darwin 842f574b78da 27.2.0 Darwin Kernel Version 27.2.0: Wed Oct 14 23:44:56 PDT 2026; root:xnu-13432.41.4~25/RELEASE_ARM64_T6041 arm64 arm Darwin
# go: go version go1.26.0 darwin/arm64
# cxx: Apple clang version 21.0.0 (clang-2100.4.1.1)
# cpus: 12
# iterations: 100000
# socket: /var/folders/rk/nnwp390s41b72k1vbxqbfyvw0000gn/T/tmp.tlqqpIM4QJ/run/core.sock (77 bytes)
# idle: 20:52  up 7 days,  9:59, 12 users, load averages: 171.22 141.24 108.18
{"label":"idle","size":256,"reply_size":262,"iterations":100000,"warmup":1000,"min_us":8.00,"p50_us":21.00,"p99_us":2320.33,"p999_us":13772.54,"max_us":84249.75,"mean_us":128.67}
{"label":"idle","size":4096,"reply_size":4102,"iterations":100000,"warmup":1000,"min_us":44.71,"p50_us":103.50,"p99_us":11684.58,"p999_us":36613.50,"max_us":231512.21,"mean_us":593.23}
{"label":"idle","size":65536,"reply_size":65542,"iterations":100000,"warmup":1000,"min_us":680.62,"p50_us":1871.42,"p99_us":103252.38,"p999_us":199788.92,"max_us":621742.88,"mean_us":7355.30}
# load: 21:06  up 7 days, 10:13, 12 users, load averages: 120.45 217.30 199.88
{"label":"load","size":256,"reply_size":262,"iterations":100000,"warmup":1000,"min_us":6.79,"p50_us":19.88,"p99_us":1289.00,"p999_us":8701.46,"max_us":73966.00,"mean_us":91.18}
{"label":"load","size":4096,"reply_size":4102,"iterations":100000,"warmup":1000,"min_us":42.04,"p50_us":82.04,"p99_us":1455.62,"p999_us":8114.92,"max_us":121786.46,"mean_us":157.56}
{"label":"load","size":65536,"reply_size":65542,"iterations":100000,"warmup":1000,"min_us":542.17,"p50_us":920.17,"p99_us":7253.12,"p999_us":28522.46,"max_us":155902.62,"mean_us":1312.36}
# load end: 21:08  up 7 days, 10:16, 12 users, load averages: 27.72 137.47 170.03
exit=0
```

第 1 轮的「idle」段在 load average 171→233–282 期间跑完，加压段开始时外部负载已经回落到 120，所以加压段反而比不加压段好。这一轮只说明外部超载时的样子，不用来比较加压与否。

### macOS 第 2 轮

```
# uname: Darwin 842f574b78da 27.2.0 Darwin Kernel Version 27.2.0: Wed Oct 14 23:44:56 PDT 2026; root:xnu-13432.41.4~25/RELEASE_ARM64_T6041 arm64 arm Darwin
# go: go version go1.26.0 darwin/arm64
# cxx: Apple clang version 21.0.0 (clang-2100.4.1.1)
# cpus: 12
# iterations: 100000
# socket: /var/folders/rk/nnwp390s41b72k1vbxqbfyvw0000gn/T/tmp.EUX2qMAqdT/run/core.sock (77 bytes)
# idle: 21:08  up 7 days, 10:16, 12 users, load averages: 28.11 133.93 168.40
{"label":"idle","size":256,"reply_size":262,"iterations":100000,"warmup":1000,"min_us":6.12,"p50_us":10.38,"p99_us":30.46,"p999_us":99.88,"max_us":10825.92,"mean_us":11.15}
{"label":"idle","size":4096,"reply_size":4102,"iterations":100000,"warmup":1000,"min_us":33.83,"p50_us":40.25,"p99_us":85.04,"p999_us":169.42,"max_us":554.67,"mean_us":41.51}
{"label":"idle","size":65536,"reply_size":65542,"iterations":100000,"warmup":1000,"min_us":528.71,"p50_us":590.62,"p99_us":4227.21,"p999_us":22113.12,"max_us":137958.75,"mean_us":788.35}
# load: 21:10  up 7 days, 10:17, 12 users, load averages: 19.60 105.80 154.37
{"label":"load","size":256,"reply_size":262,"iterations":100000,"warmup":1000,"min_us":6.33,"p50_us":15.88,"p99_us":161.29,"p999_us":1324.54,"max_us":17697.79,"mean_us":23.78}
{"label":"load","size":4096,"reply_size":4102,"iterations":100000,"warmup":1000,"min_us":34.42,"p50_us":43.38,"p99_us":385.92,"p999_us":1513.00,"max_us":14888.29,"mean_us":65.12}
{"label":"load","size":65536,"reply_size":65542,"iterations":100000,"warmup":1000,"min_us":538.17,"p50_us":752.00,"p99_us":4486.17,"p999_us":14960.75,"max_us":68460.92,"mean_us":977.06}
# load end: 21:12  up 7 days, 10:19, 12 users, load averages: 20.74 79.73 138.22
exit=0
```

### macOS 基准（第 2 轮之后，load average 19）

```
21:12  up 7 days, 10:19, 12 users, load averages: 19.64 78.52 137.45
goos: darwin
goarch: arm64
pkg: msime-spike/ipc
cpu: Apple M4 Pro
BenchmarkEchoHandle/256-12   	    5000	      2492 ns/op	 102.73 MB/s
BenchmarkEchoHandle/4096-12  	    5000	     30910 ns/op	 132.52 MB/s
BenchmarkEchoHandle/65536-12 	    5000	    487140 ns/op	 134.53 MB/s
BenchmarkEchoRoundTrip/256-12         	    5000	      4802 ns/op	  53.31 MB/s
BenchmarkEchoRoundTrip/4096-12        	    5000	     33739 ns/op	 121.40 MB/s
BenchmarkEchoRoundTrip/65536-12       	    5000	    515224 ns/op	 127.20 MB/s
PASS
ok  	msime-spike/ipc	5.623s
21:12  up 7 days, 10:19, 12 users, load averages: 18.95 77.40 136.71
```

`BenchmarkEchoRoundTrip` 是同一个往返由 Go 客户端发起（同一进程里的服务端，经真实 socket），只读回复不比较内容，用来和 C++ 客户端对照。

### Linux（Studio 上的 OrbStack Linux VM）

```
docker.io/library/golang:1.26.0-bookworm
# docker: OrbStack, kernel 7.2.12-orbstack-00394-gbecdd6130068, 10 CPUs, 16818995200 bytes
# host: Darwin 27.2.0 arm64, Apple M1 Max
# host load: 21:18  up 3 days,  6:34, 1 user, load averages: 17.76 20.02 17.63
# container: PRETTY_NAME="Debian GNU/Linux 12 (bookworm)", Linux 7.2.12-orbstack-00394-gbecdd6130068 aarch64, id 0
=== RUN   TestEchoFrame
--- PASS: TestEchoFrame (0.00s)
=== RUN   TestEchoServer
--- PASS: TestEchoServer (0.00s)
=== RUN   TestEchoRejectsOtherPeer
--- PASS: TestEchoRejectsOtherPeer (0.00s)
=== RUN   TestEchoSocketPermissions
--- PASS: TestEchoSocketPermissions (0.00s)
=== RUN   TestEchoPathLimit
--- PASS: TestEchoPathLimit (0.00s)
=== RUN   TestEchoCppClient
=== RUN   TestEchoCppClient/uid_65534
--- PASS: TestEchoCppClient (0.77s)
    --- PASS: TestEchoCppClient/uid_65534 (0.00s)
=== RUN   TestEchoReplyBytes
--- PASS: TestEchoReplyBytes (0.00s)
PASS
ok  	msime-spike/ipc	0.774s
?   	msime-spike/ipc/cmd/ipc-server	[no test files]
testing: warning: no tests to run
PASS
ok  	msime-spike/ipc/loadgen	0.001s [no tests to run]
# uname: Linux 6ac310664e22 7.2.12-orbstack-00394-gbecdd6130068 #1 SMP PREEMPT Thu Oct 22 22:17:17 UTC 2026 aarch64 GNU/Linux
# go: go version go1.26.0 linux/arm64
# cxx: c++ (Debian 12.2.0-14+deb12u1) 12.2.0
# cpus: 10
# iterations: 100000
# socket: /tmp/tmp.02lNwesyJ0/run/core.sock (33 bytes)
# idle:  12:18:43 up  7:41,  0 user,  load average: 5.18, 1.98, 1.14
{"label":"idle","size":256,"reply_size":262,"iterations":100000,"warmup":1000,"min_us":5.88,"p50_us":6.71,"p99_us":16.75,"p999_us":61.58,"max_us":3505.38,"mean_us":7.47}
{"label":"idle","size":4096,"reply_size":4102,"iterations":100000,"warmup":1000,"min_us":42.79,"p50_us":46.17,"p99_us":82.54,"p999_us":301.25,"max_us":4587.29,"mean_us":48.98}
{"label":"idle","size":65536,"reply_size":65542,"iterations":100000,"warmup":1000,"min_us":629.75,"p50_us":676.88,"p99_us":1822.17,"p999_us":4374.79,"max_us":11278.04,"mean_us":718.66}
# load:  12:20:04 up  7:43,  0 user,  load average: 2.83, 1.99, 1.21
{"label":"load","size":256,"reply_size":262,"iterations":100000,"warmup":1000,"min_us":6.04,"p50_us":6.88,"p99_us":14.83,"p999_us":55.29,"max_us":4392.79,"mean_us":7.49}
{"label":"load","size":4096,"reply_size":4102,"iterations":100000,"warmup":1000,"min_us":42.79,"p50_us":46.46,"p99_us":92.71,"p999_us":362.17,"max_us":4805.29,"mean_us":50.39}
{"label":"load","size":65536,"reply_size":65542,"iterations":100000,"warmup":1000,"min_us":630.67,"p50_us":686.83,"p99_us":1214.75,"p999_us":4484.50,"max_us":14882.33,"mean_us":733.52}
# load end:  12:21:25 up  7:44,  0 user,  load average: 5.75, 3.09, 1.67
# host load after: 21:21  up 3 days,  6:37, 1 user, load averages: 20.36 19.32 17.70
Untagged: golang:1.26.0-bookworm
Deleted: sha256:2a0ba12e116687098780d3ce700f9ce3cb340783779646aafbabed748fa6677c
rbuild: 20261115-211817  exit 0      3m09s
```

这一次之前的一次容器运行有两个测试失败，修正后才是上面的结果：`TestEchoPathLimit` 在 108 字节 bind 失败（于是把 Linux 上限改成 107，见结论），`uid_65534` 子测试在放开权限后仍是 `Permission denied`（原因是测试自己的 `os.MkdirTemp` 父目录也是 0700，测试改为先把它放开）。

### macOS 探针

```
# shell TMPDIR: /var/folders/rk/nnwp390s41b72k1vbxqbfyvw0000gn/T/
# getconf DARWIN_USER_TEMP_DIR: /var/folders/rk/nnwp390s41b72k1vbxqbfyvw0000gn/T/
Unable to block on applications (initial call to kevent() failed: No such process)
# launch 1
{
  "pid": 44887,
  "ppid": 1,
  "uid": 501,
  "tmpdir_env": "/var/folders/rk/nnwp390s41b72k1vbxqbfyvw0000gn/T/",
  "os_tempdir": "/var/folders/rk/nnwp390s41b72k1vbxqbfyvw0000gn/T/",
  "cf_bundle_identifier_env": "dev.msime-spike.tmpdir-probe",
  "xpc_service_name_env": "application.dev.msime-spike.tmpdir-probe.1169850179.1169851191.B4DBD28E-14A7-43B3-B3F3-B637F49E3FF3",
  "candidate": "/var/folders/rk/nnwp390s41b72k1vbxqbfyvw0000gn/T/msime-501/core.sock",
  "candidate_bytes": 68,
  "sun_path_limit": 103,
  "bind_at_least_as_long": {
    "path": "/var/folders/rk/nnwp390s41b72k1vbxqbfyvw0000gn/T/msime-2425979757/core.sock",
    "bytes": 75
  },
  "boundary": [
    {
      "path": "/var/folders/rk/nnwp390s41b72k1vbxqbfyvw0000gn/T/msime-2425979757/sssssssssssssssssssssssssssssssssssss",
      "bytes": 103
    },
    {
      "path": "/var/folders/rk/nnwp390s41b72k1vbxqbfyvw0000gn/T/msime-2425979757/ssssssssssssssssssssssssssssssssssssss",
      "bytes": 104,
      "error": "listen unix /var/folders/rk/nnwp390s41b72k1vbxqbfyvw0000gn/T/msime-2425979757/ssssssssssssssssssssssssssssssssssssss: bind: invalid argument"
    }
  ]
}
Unable to block on application (GetProcessPID() returned 18446744073709551016)
# launch 2
{
  "pid": 44960,
  "ppid": 1,
  "uid": 501,
  "tmpdir_env": "/var/folders/rk/nnwp390s41b72k1vbxqbfyvw0000gn/T/",
  "os_tempdir": "/var/folders/rk/nnwp390s41b72k1vbxqbfyvw0000gn/T/",
  "cf_bundle_identifier_env": "dev.msime-spike.tmpdir-probe",
  "xpc_service_name_env": "application.dev.msime-spike.tmpdir-probe.1169850179.1169851191.27BD26E6-C536-455E-A04D-4FCB347D8425",
  "candidate": "/var/folders/rk/nnwp390s41b72k1vbxqbfyvw0000gn/T/msime-501/core.sock",
  "candidate_bytes": 68,
  "sun_path_limit": 103,
  "bind_at_least_as_long": {
    "path": "/var/folders/rk/nnwp390s41b72k1vbxqbfyvw0000gn/T/msime-469564221/core.sock",
    "bytes": 74
  },
  "boundary": [
    {
      "path": "/var/folders/rk/nnwp390s41b72k1vbxqbfyvw0000gn/T/msime-469564221/ssssssssssssssssssssssssssssssssssssss",
      "bytes": 103
    },
    {
      "path": "/var/folders/rk/nnwp390s41b72k1vbxqbfyvw0000gn/T/msime-469564221/sssssssssssssssssssssssssssssssssssssss",
      "bytes": 104,
      "error": "listen unix /var/folders/rk/nnwp390s41b72k1vbxqbfyvw0000gn/T/msime-469564221/sssssssssssssssssssssssssssssssssssssss: bind: invalid argument"
    }
  ]
}
```

「Unable to block on application」是 `open -W` 等不到这么快就退出的 app 时打的提示，探针照常写出了报告；`probe-macos.sh` 因此另外等报告文件出现。

IMK 进程（只读）：

```
32848 TMPDIR=/var/folders/rk/nnwp390s41b72k1vbxqbfyvw0000gn/T/ XPC_SERVICE_NAME=application.app.msime.inputmethod.MetasequoiaIME.1114270903.1114270910
885 TMPDIR=/var/folders/rk/nnwp390s41b72k1vbxqbfyvw0000gn/T/ XPC_SERVICE_NAME=application.app.qingjian.inputmethod.1100215445.1100215450
8207 TMPDIR=/var/folders/rk/nnwp390s41b72k1vbxqbfyvw0000gn/T/ XPC_SERVICE_NAME=application.app.zool.inputmethod.aime.1006385800.1006385815
32848 Fri Nov 13 18:09:03 2026
```

## 没有做的

- Windows 上的任何运行（没有机器）。
- x86_64 Linux（容器是 arm64）和 Linux 实体机。
- Android abstract socket（不在本工作包内）。
- 守护进程不同 QoS / nice 值下的延迟、多客户端并发、`events.commit` 这类单向推送的吞吐。
- `go-json-experiment/json` 替换 `encoding/json` 后的数字。
- 正式 `core_client` 里 JSON 库的解析开销。
