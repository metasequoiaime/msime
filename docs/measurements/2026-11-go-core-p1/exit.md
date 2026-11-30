# P1 退出验收

状态：P1C-41 的退出运行完成。生产代码与验收修复为 `428269af61813a9b07fa974c4829d8d3576e364e`；完整 workspace 在其上的文档分支 `5b43ea43be79794ffdca1548946545ead65dcd3b` 验证。P1C-43 仍按其 P2-50 前置条件交付，本记录不表示 settings-host 已删除，也不表示 P2 的网络迁移已完成。

实验只推送私有 `nsgo/go-core`，不创建 PR、issue、评论、发布或上传，不安装维护者日常输入法。Windows MSVC 和实际 Windows 输入法运行仍为 `needs_user`；iOS archive 构建不代表真机运行。HarmonyOS 与 Win7 不在本次范围。

## 运行与回归

Studio 为 Mac13,1 / Apple M1 Max / macOS 27.2.1，工具链为 rustc 1.97.1，Go 专项固定 1.27.4。本机图形验收为 macOS 27.2。构建通常限制 `CARGO_BUILD_JOBS=2`、`GOMAXPROCS=2`、CMake 并发 1；容器限制两个 CPU。文件句柄上限显式设为 8192。

| 检查 | 提交、命令与运行 | 实际结果 |
| --- | --- | --- |
| 完整 Rust workspace、真实神经模型 | `5b43ea43`，Studio run `20261117-234952`；`MSIME_NEURAL_MODEL_DIR=<已校验模型目录> RUST_TEST_THREADS=2 cargo test --locked --no-fail-fast --workspace --exclude msime-desktop` | 退出 0；121 组结果，9034 passed、0 failed、79 原有 ignored。保留所有用例，真实模型的开关挂载用例也通过 |
| client-services 全量及 Clippy | 修复切片，Ubuntu run `20261117-232408`；Studio 集成 run `20261117-233232`；`cargo test --locked -p msime-client-services --lib`，`cargo clippy --locked -p msime-client-services --all-targets -- -D warnings` | Linux 1634 passed / 0 failed / 1 ignored；macOS 1632 / 0 / 1；Clippy 无警告。平台条件导致数量不同 |
| 桌面设置包 Rust 单测 | `c7c4c778`，Studio run `20261117-233232`；按正式 staging 流程准备词库及原生 IME bundle 后 `cargo test --locked -p msime-desktop --no-fail-fast` | 285 passed、0 failed、2 原有 ignored；没有启动 Tauri 工程作为产品验收 |
| 集成 quick | `428269af`，Studio run `20261117-235129`；`bash scripts/verify-local.sh --quick` | 退出 0；包括 Linux 桌面壳检查、Linux 原生容器 128 项测试、Windows GNU 链接及桌面壳交叉检查、macOS、Apple bridge 与 x86_64/i686 pipe-only 构建 |
| P1 layer 门禁 | 同一集成运行，`timeout 1200 bash scripts/p1-layer-checks.sh`，没有 `--allow` | 退出 0；全部 contract checks 通过，临时生成的 inventory 已恢复 |
| C / C++ 示例、头文件、SONAME | `5b43ea43`，Studio run `20261118-000752`；`bash crates/engine-capi/tests/c-example.sh` | 动态、静态、静态与系统 SQLite 共存三种示例均通过，均读回真实学习的“你好世界”；提交头文件与 cargo-c 生成结果一致，pkg-config 为 1.2.0，install name 主版本为 1 |
| 双导出 | 同一运行，`bash scripts/test-dual-export.sh` | 独立 CAPI、宿主 dylib、宿主 archive 的引擎导出集合一致；旧客户端导出保持固定基线。过渡期 settings-host 含 82 个引擎导出 |
| 核心及正式 G1 golden | P1C-37 已集成，完整 workspace 再执行 | 原 Core 300、旧 v1 240 保持；G1 300 个场景全部尝试，192 严格对齐、108 项逐项审阅差异，0 项未解释；50 项 CAPI 集成测试通过，不扩大例外 |
| 原宿主与逐字节 View | P1C-38 与完整 workspace | 宿主 233 个场景回放通过；220 个正式边界可达场景、2508 个 View 逐字节一致，13 个精确列出的 G2 场景延期；三个字节对照测试通过 |
| Go SDK | P1C-40，生产输入链路为 `97131d9a`，Mac 与 Linux 的两种库、动态/静态、normal/race，另有 vet | 两个平台各八组组合均通过；每组实际回放 220 场景两次，13 个延期集合与 P38 相同；夹具缺失会失败，不能静默跳过 |
| Rust crate 单实例 | P1C-39/40 及平台产品重建 | iOS device、iOS simulator archive 与两个 Go 静态测试程序中，engine、runtime、rusqlite、libsqlite3_sys 均各一份 |

Go 夹具由 Rust `stage_golden` 在空目录铺设，SQL 由 Rust 执行，Go 只复制真实 SQLite 文件。录制上下文明确为 macOS/full，采用权威完整偏好及实际初始代次；只归一化根目录和数字 session 标识，保留整数精度。normal 的动态调用为 CGO_ENABLED=0，race 为 CGO_ENABLED=1；静态链接参数来自 rustc 的实际 native-static-libs。

## 全量门禁的发现与修复

首次 Studio 全量运行 `20261117-220135` 的 workspace 阶段为 9033 passed / 0 failed / 79 ignored，后续完整 `verify-local.sh` 整轮退出 1，不能把它写成全量脚本通过。新增失败及后续证据如下。

- 桌面包缺少 `target/macos/EngineResources`。冷工作树在前面的 workspace 编译阶段按资源前置条件排除了 desktop，后面的逐包单测仍尝试构建它。随后按 `MSIME_EDITION=full MSIME_MACOS_OMIT_ON_DEMAND=1 platforms/macos/stage-resources.sh <已验证 dict-v2.1.2>` 暂存资源，并复制已经构建的原生 bundle；原包 285 项测试通过，没有占位目录或删测试。
- 真实模型的 `keyboard_reranker_follows_the_keyboard_model_switch` 首轮未挂载。失败输出没有当时的校准值，因此不声称已证明该轮超预算。迁移前 `0211e78a` 的同一用例、同一模型实际通过；原失败二进制独立运行也通过并报告 page 9.8 ms / limit 15.0 ms。最终整个 workspace 在真实模型、每程序两个测试线程的条件下通过；没有关闭增强、替换小模型或改默认值，后面的延迟测量也确认真实开启臂挂载。
- `preference-coverage` 漏扫搬到 `engine-runtime/src/session/options.rs`、`session/state.rs` 的实际读取方。只补这两个路径，不扫描定义全部偏好的 `prefs/types.rs`，不增加豁免；恢复为 472 项中 400 项可达、72 项按原说明不适用，包含 283 个嵌套字段。

另外修复两项既有测试时序前提：升级会话连续两次刷新会落在同一毫秒，旧断言却要求第二份过期时间严格更晚；现在仅测试构建可指定相差 1 毫秒的签发时刻，固定 15 分钟有效期及原有同时间不采用规则不变，新增登录/匿名会话两个方向的同时间覆盖，原失败用例连续 50 次通过。macOS 的 accept 会继承非阻塞状态，遥测测试接受连接后显式切回阻塞，继续保留原 5 秒读取超时、无凭据断言和重定向陷阱。正式遥测客户端未改。

私有 fork 没有 `origin/develop`，原脚本的 changed-files fmt 阶段因此未检查文件。独立按固定 P1 基线 `4384f7f2` 列出全部改动 Rust 文件，以同版本 rustfmt 逐文件、`skip_children=true` 核对并格式化六个文件，不递归重排未改模块；最终检查通过。没有伪造远端分支或修改失败基线。

## 延迟

使用同一 Mac13,1、同一锁定的 dict-v2.1.2、同一九键语料：81 个场景、每臂 1791 键，先执行五个 warm-up 场景。旧宿主计时包含 `character + string_free`，character 内部已经序列化 View；G1 包含 `key + view_json + string_free`。两条入口都测完整的实际调用，不把调用序列说成相同。

第一组在旧基线测完后插入了当前版本 release 重编译，不满足相邻配对条件；该组保留在下表和附录，未据其更快的数值验收。随后先固定全部构建，再顺序执行基线、当前宿主和既有 G1 程序：运行期间没有 Cargo Compiling，宿主库及 G1 程序的测前/测后 SHA-256 完全相同。第二组基线 run `20261118-002908`，当前宿主及 G1 run `20261118-002945`，源码分别为 `0211e78a` 与 `428269af`。

| 记录（毫秒） | 关闭 p50 | 关闭 p95 | 开启 p50 | 开启 p95 |
| --- | ---: | ---: | ---: | ---: |
| 原 WP0-J 基线 | 3.94 | 7.53 | 5.08 | 13.65 |
| 首组基线，未配对 | 3.57 | 7.01 | 4.55 | 12.90 |
| 首组当前宿主，未配对 | 3.42 | 6.58 | 4.32 | 12.32 |
| 首组 G1，未配对 | 3.43 | 6.64 | 4.34 | 12.40 |
| 第二组相邻基线 | 4.09 | 7.96 | 5.30 | 14.23 |
| 第二组当前宿主 | 3.94 | 7.59 | 4.98 | 13.54 |
| 第二组 G1 | 3.53 | 6.77 | 4.60 | 12.60 |

验收使用第二组：当前宿主、G1 各自四项指标对原 WP0-J 基线及相邻基线均不超过 105%，0 项越界。不据这些单轮数据宣称稳定加速。三次开启臂均实际挂载 bundled model，校准为基线 10.9 ms、当前宿主 10.4 ms、G1 10.4 ms，均低于 15.0 ms，没有用关闭模型后的低延迟充当开启臂。

第二组 load（1/5/15 分钟）依次为基线 6.10/22.78/37.52 → 6.13/21.46/36.62，当前宿主 5.58/20.84/36.22 → 5.68/19.64/35.34，G1 5.68/19.64/35.34 → 4.98/18.58/34.60。原始基线为 22.79/18.76/17.70 → 17.38/17.83/17.39，因此保留相邻基线校验。当前两份完整记录在 [宿主测量](../../../tools/host-golden/latency-after-p1.txt) 和 [G1 测量](../../../tools/host-golden/input-latency-after-p1.txt)。

## 平台产物

Studio run `20261117-220826` 退出 0，七个产品均按 [原命令](packages-baseline/README.md) 重建，并执行 `check-platform-packages-unchanged.py --make`、`--compare`。实际构建提交为 `553b7a08`，与 P1 完成输入迁移的 `97131d9a` 生产代码相同；后续修复提交的来源与单测另行列出，不把旧产物写成在新提交上重编。所有旧客户端导出、依赖库、install name/SONAME、文件列表及 APK entries 保持；宿主库只追加 82 个引擎导出，大小只报告。

| 产品 | 基线字节数 → 当前字节数 | 实际核对 |
| --- | --- | --- |
| macOS release | 191019024 → 200126392 | dylib、archive，客户端导出各 297 项 |
| iOS device | 161153016 → 166602960 | archive，客户端导出 297 项，四个关键 Rust crate 各一份 |
| iOS simulator | 160958568 → 166432000 | archive，客户端导出 297 项，四个关键 Rust crate 各一份 |
| Android arm64-v8a | 274408864 → 285704656 | 五个原生库，客户端导出 296 项 |
| Android APK | 245454296 → 247305688 | 1451 个 entry 名称完全相同 |
| Windows GNU x64 | 181934809 → 185758125 | DLL，客户端导出 287 项；TSF、Server、原生测试已链接，不代表 Windows 上执行 |
| Linux container | 146033160 → 149668192 | 宿主库客户端导出 297 项；后续集成 quick 另实际通过 128 项原生测试 |

## Android 与本地图形会话

Studio run `20261117-230724` 退出 0，用本任务新建的 `msime-api35`（API 35 default/arm64-v8a，emulator-5568）验收 `553b7a08` 产品 APK。模拟器限制两个核、2560 MiB、最长 2700 秒；退出 trap 停机后再次确认 adb 设备为空，没有本任务 emulator/qemu/netsimd 残留。不操作实体手机、不启动本机模拟器。

旧宿主从 `d8aabb0b` 重建：相对测试提交 `03afefad` 只修正构建脚本 EXIT trap 的局部变量失效并更新 README，没有 crates、Cargo 文件或工具链变化。原文档引用的 out 未入库，故重新构建实际基线，而非据 README 宣布历史验收通过。41 个场景仅 source 元数据由 input-runtime 改为 engine-runtime；SQL、操作、原 expected 和六个已发布偏好夹具字节不变。

基线及当前各运行两次，完整比较 44 个 engine-options 快照、233 个宿主场景 JSON、两个程序状态；base-repeat、head-repeat、base-head 三组 diff 均空。四轮原生状态都是 options 0、对照旧 macOS golden 101：Android 实际产出一致，未把平台原始 golden 的失败状态改称通过。

现有 DeviceSmoke 实际通过 26 键短语上屏、繁体显示/上屏、删除和密码直输；现有 NineKeyPanelDeviceSmoke 的 partial-selection true 实际逐字选择你/好/你/好，检查组字范围、候选和面板，最终编辑器为“你好你好”，finally 还原原偏好。smoke.sh 的 AVD 名称守卫与任务允许名称不同，因此没有改守卫；私有调度按原代码复用相同安装、引导等待、输入法确认及 instrumentation 入口。

本机完整 shortcut-test 退出 0。Studio run `20261117-234705` 在 `428269af` 上构建 Rust host 与原生 shortcut-test，再用 rbuild --pull 拉回；远端与本地 SHA-256 均为 `5ff231380039197866ebe1a61c7d71809b8462130316685ab6f5f7926cae109b`。在原生规定目录 `target/macos-isolated`、隔离的 CFFIXED_USER_HOME、固定 Sparkle 2.9.6 与 MSIME_HOST_TEST_REPO 下运行。日文夹具复用宿主 golden 的显式仓库根约定，未指定时仍沿用 __FILE__；不伪造编译机路径、不删测试、不编译或安装本机日常产品。

## 真实词库与 Linux 差异

没有 MSIME_EVAL_RESOURCES 时，四个 Core real 与一个 CAPI real 测试会直接返回，所以 workspace 的 passed 数不能单独证明真实词库覆盖。补充使用官方提交 `a42356724c597e051f360b41e308e51b4d12dda7` 的 desktop-dictionary.lock.json 固定 dict-v2.0.1 八个文件，逐项校验大小及 SHA-256；旧基线和当前使用逐字节相同的资源副本。

- CAPI real 真正执行四个集合，共 4477 行，全部产生候选，0 差异：sentences-v1 60、neutral-v1 1105、sentences-v2 312、quanpin words 3000。
- Core 四个历史 C++ reference 集在当前及 d8aabb0b 基线均失败，差异总数分别为 words 2801、neutral 530、sentences-v2 191、sentences-v1 31；报告的前 50 项及后缀逐项相同。harness 只打印前 50 项，不能据日志说完整数组相同。更强的源码核对 `git diff --exit-code d8aabb0b 553b7a08 -- crates/engine` 为 0，整个 engine crate 未改，不修改原历史金文件。
- Linux 原 engine-options 快照有 8 个文件、91 行差异，仅为 Windows/macOS 开、其他平台关的 mixed_emoji 默认值及取反补丁对应标签；全部 44 文件逐行核对。原规则在 4384f7f2 的 client-core 与当前 runtime 中相同，不翻转默认值或重录 expected。旧宿主另有 17 项 AI 平台录制差异；Go/P38 按原 macOS/full 录制上下文回放。
- Linux settings-host 两项失败分别在 d8aabb0b 基线实测复现，归属旧宿主环境检查；后续移除归 P2-51，不在本退出文档中更改规则。账号升级时序失败已由独立修复切片解决，Linux 当前服务全量为 1634 / 0 / 1。

## 契约与文档

- `msime_client.h` 相对固定基线 4384f7f2 字节不变；`test-host-api-no-runtime-dispatch.py` 通过，lib.rs 无 runtime.dispatch，其余非测试宿主代码无直接调用。
- ABI 1.2 实际追加 44 个函数，加原 38 个共 82 个；README 逐项匹配提交头文件的参数类型、个数、生命周期、线程、错误及保留阶段，scripts_enable 参数为 uint32_t。1.2 为本实验未发布接口，下载示例仍明确指向已发布 1.1。
- 引擎头文件严格的“只删除次版本行”文字配方没有通过：日志回调注释及 typedef 由 cbindgen 移位。排除 minor 宏后，固定基线的每条非空行及其出现次数都保留，两行原文只移动；C/C++ 头文件和动态/静态示例实际通过。这是保留记录的文本偏离，不能标成严格 diff 通过。
- engine-runtime 在 normal/build/dev 依赖边中，即使启用 onnx、scripts-test-support、test-support 也没有 msime-client-*；最终 run `20261118-003421` 通过。
- Cargo.lock 相对 4384f7f2 没有新增第三方 package name，仅新增 workspace 的 engine-runtime；桌面脚本复用经批准且已锁定的 getrandom 0.4.3 与 time 0.3.55。
- 最终 host-api inventory 为 301 导出、persisted-state 为 646 调用点，两个 --check 通过；本文与 ABI README 不增删持久化调用点。验收修复、拒绝的放宽方式与边界在既有决策笔记中原地记录，verify-notes 通过。

## 配对基线原始 stdout

```text
host-level latency baseline (design 2026-11-15-nsgo-go-core.md section 7 item 10), recorded before P1 through today's msime_client_*
command: tools/host-golden/latency.sh <verified-resources>  (recorder: host_golden_recorder latency <copy> <state> resources/eval/sentences-nine-key-v1.tsv --warmup 5)
commit: 0211e78a1c7bbcc44c8599ea4dd90342c74af17e
library: libmsime_host_api, cargo build --release --locked -p msime-host-api, default features (no onnx-rerank: the keyboard model is the bundled sentence-model.safetensors, the model latency-3 measured)
resource lock: resources/desktop-dictionary.lock.json source_commit=24852caa38e76f316cac69fd3fdba0d428d4d249
machine: Mac13,1, Apple M1 Max, macOS 27.2.1
load before: 6.10 22.78 37.52
rustc: rustc 1.97.1 (8bab26f4f 2026-07-14)
session: msime_client_prepare_host on the copied resources, then preferences scheme quanpin, default_ime_mode chinese, learning false; msime_client_set_key_grid(1) nine-key; cases alternate which arm types first; one msime_client_command(CANCEL) before each case

81 cases, 1791 keystrokes per arm, 5 warm-up cases discarded
milliseconds per keystroke (msime_client_character + msime_client_string_free, nine-key grid):
  keyboard model off   mean    4.07  p50    4.09  p95    7.96  p99    9.64  max   11.69
  keyboard model on    mean    6.19  p50    5.30  p95   14.23  p99   18.21  max   22.80
slowest keystroke by case (keyboard model on):
     22.80  nk-071 (woyebuzhidaonishuodeshishenme)
     22.74  nk-020 (wanfanxiangchishenme)
     22.54  nk-059 (zhecikaoshidetimuyoudiannan)
     22.37  nk-070 (wohaiyiweiniyijinghuidaojiale)
     21.02  nk-029 (zhejianyifuhenhaokan)

load after: 6.13 21.46 36.62
```

<details>
<summary>首组未配对记录（全部保留，未用于选快）</summary>

旧基线

```text
host-level latency baseline (design 2026-11-15-nsgo-go-core.md section 7 item 10), recorded before P1 through today's msime_client_*
command: tools/host-golden/latency.sh <verified-resources>  (recorder: host_golden_recorder latency <copy> <state> resources/eval/sentences-nine-key-v1.tsv --warmup 5)
commit: 0211e78a1c7bbcc44c8599ea4dd90342c74af17e
library: libmsime_host_api, cargo build --release --locked -p msime-host-api, default features (no onnx-rerank: the keyboard model is the bundled sentence-model.safetensors, the model latency-3 measured)
resource lock: resources/desktop-dictionary.lock.json source_commit=24852caa38e76f316cac69fd3fdba0d428d4d249
machine: arm64, , macOS 27.2.1
load before: 4.42 27.84 29.66
rustc: rustc 1.97.1 (8bab26f4f 2026-07-14)
session: msime_client_prepare_host on the copied resources, then preferences scheme quanpin, default_ime_mode chinese, learning false; msime_client_set_key_grid(1) nine-key; cases alternate which arm types first; one msime_client_command(CANCEL) before each case

81 cases, 1791 keystrokes per arm, 5 warm-up cases discarded
milliseconds per keystroke (msime_client_character + msime_client_string_free, nine-key grid):
  keyboard model off   mean    3.58  p50    3.57  p95    7.01  p99    8.84  max   11.53
  keyboard model on    mean    5.56  p50    4.55  p95   12.90  p99   16.88  max   20.97
slowest keystroke by case (keyboard model on):
     20.97  nk-020 (wanfanxiangchishenme)
     20.94  nk-059 (zhecikaoshidetimuyoudiannan)
     20.84  nk-071 (woyebuzhidaonishuodeshishenme)
     20.73  nk-070 (wohaiyiweiniyijinghuidaojiale)
     19.56  nk-029 (zhejianyifuhenhaokan)

load after: 3.93 26.21 29.03
```

当前宿主

```text
P1 退出测量；下方保留原 harness 的历史基线标题，以 commit 字段为准。
host-level latency baseline (design 2026-11-15-nsgo-go-core.md section 7 item 10), recorded before P1 through today's msime_client_*
command: tools/host-golden/latency.sh <verified-resources>  (recorder: host_golden_recorder latency <copy> <state> resources/eval/sentences-nine-key-v1.tsv --warmup 5)
commit: 428269af61813a9b07fa974c4829d8d3576e364e
library: libmsime_host_api, cargo build --release --locked -p msime-host-api, default features (no onnx-rerank: the keyboard model is the bundled sentence-model.safetensors, the model latency-3 measured)
resource lock: resources/desktop-dictionary.lock.json source_commit=24852caa38e76f316cac69fd3fdba0d428d4d249
machine: Mac13,1, Apple M1 Max, macOS 27.2.1
load before: 21.33 76.00 58.16
rustc: rustc 1.97.1 (8bab26f4f 2026-07-14)
session: msime_client_prepare_host on the copied resources, then preferences scheme quanpin, default_ime_mode chinese, learning false; msime_client_set_key_grid(1) nine-key; cases alternate which arm types first; one msime_client_command(CANCEL) before each case

msime: keyboard reranker bundled model: <copied-resources>/sentence-model.safetensors (page 10.1 ms, limit 15.0 ms)
81 cases, 1791 keystrokes per arm, 5 warm-up cases discarded
milliseconds per keystroke (msime_client_character + msime_client_string_free, nine-key grid):
  keyboard model off   mean    3.41  p50    3.42  p95    6.58  p99    7.90  max    9.54
  keyboard model on    mean    5.34  p50    4.32  p95   12.32  p99   16.26  max   20.82
slowest keystroke by case (keyboard model on):
     20.82  nk-071 (woyebuzhidaonishuodeshishenme)
     20.67  nk-070 (wohaiyiweiniyijinghuidaojiale)
     19.61  nk-020 (wanfanxiangchishenme)
     19.23  nk-059 (zhecikaoshidetimuyoudiannan)
     17.89  nk-060 (nikebukeyibangwonayixia)

load after: 16.20 71.29 56.88
```

G1

```text
P1 exit G1 latency
command: target/release/examples/input_latency <verified-resources>
build: cargo build --locked --release -p msime-engine-capi --example input_latency
commit: 428269af61813a9b07fa974c4829d8d3576e364e
machine: Mac13,1
rustc: rustc 1.97.1 (8bab26f4f 2026-07-14)
load before:  0:22  up 5 days,  9:38, 1 user, load averages: 16.20 71.29 56.88
msime: keyboard reranker bundled model: <copied-resources>/sentence-model.safetensors (page 10.1 ms, limit 15.0 ms)
81 cases, 1791 keystrokes per arm, 5 warm-up cases discarded
milliseconds per keystroke (msime_engine_input_key + msime_engine_input_view_json + msime_engine_string_free, nine-key grid):
  keyboard model off   mean    3.42  p50    3.43  p95    6.64  p99    7.97  max    9.89
  keyboard model on    mean    5.34  p50    4.34  p95   12.40  p99   16.28  max   21.49
slowest keystroke by case (keyboard model on):
     21.49  nk-071 (woyebuzhidaonishuodeshishenme)
     20.71  nk-070 (wohaiyiweiniyijinghuidaojiale)
     19.77  nk-020 (wanfanxiangchishenme)
     19.23  nk-059 (zhecikaoshidetimuyoudiannan)
     17.96  nk-060 (nikebukeyibangwonayixia)
load after:  0:23  up 5 days,  9:39, 1 user, load averages: 12.15 66.80 55.61
```

</details>
