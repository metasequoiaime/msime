# Agent Note: 词库读取原语与 Go 查询编排

Status: implemented

## Problem

Go 已接管空查询个人分页，但带编码的列表、普通快捷短语列表、浏览、导出和计数仍依赖 Rust Host API。ABI 1.14 只有个人页，无法提供内置行来源、已学习行导出或语言资源可用性；把这些请求送给个人页会漏词。资源浏览还必须沿用下载代次校验和资源包的路径优先级。

## Decision

追加 ABI 1.19 的 `msime_engine_dictionary_read`，只包装既有 Engine 原语：个人页、码表页、导出页、资源页。返回原始行、`has_more`、`available`，能判定来源时另含 `user_inserted`；导出页不伪造来源。保留 ABI 1.14 的旧符号与拒绝筛选规则。新 Go binding 独立按次版本探测，旧库明确 Unsupported，不尝试降级成无筛选页。

`core/dictionary/query` 持有列表分流、匹配、先筛选后分页的 500 条分块／20,000 条预算、来源标签与两种导出文本。整个请求只持有一份外层共享租约，Engine 原语内部可取得嵌套共享租约。Go 按原 Host API 的顺序校验：`list` 先取租约再验页，`browse`／`export` 先验页再取租约；错误封闭，不回显路径或原请求。

ABI 1.20 在同一读取符号追加 `export_all` 分页原语，显式接收 `include_learned_pinyin`。既有 1.19 请求含义保持，Go 新 binding 通过独立 minor 20 分组检查能力，静态符号继续使用 1.19 表；不假造次版本或回退旧请求。`count` 的业务由 Go 持有：同一外层共享租约内每页 1,000 行，按全库顺序扫描后再筛选种类，最多扫描一百万行；只有预算耗尽且仍有更多行才返回 `complete:false`。`user_only` 走个人原语，否则仅在全库或拼音计数时纳入已学习多字拼音；是否排除单字仍由既有 Engine 原语持有。未知 Engine 种类沿用原计数的跳过规则，不能套用列表的整页拒绝规则。

Go 资源解析保持更新代次 → 已发布资源包 → 记录目录／随包资源的顺序。一次请求内缓存选择与校验，不跨请求缓存；损坏下载目录不能从记录目录重新进入。选择、固定锁、完整校验标记和文件身份继续使用既有资源组件，不由 Go 打开 Engine SQLite。

新 ABI 通过 `dictionary_read_options_for` 只组装选项，不准备代次、不创建目录，由各原语校验实际使用的路径。旧 `dictionary_options_for` 的完整路径和符号链接校验保持原样，ABI 1.14 不变。原 Host API 的只读资源浏览不依赖缓存；在组装阶段额外拒绝缓存符号链接或相对缓存路径会缩窄原有契约。

`Deps.DictionaryRequestEngine` 现在指向请求范围的读取会话端口，daemon、过渡 bridge 与 NSGo 共享同一 Engine 实例。原 Go 个人页适配器与 JSON 来源补丁删除；HostOptions 的严格反序列化继续复用。`list`、`browse`、`export`、`count` 的合法与非法请求均不隐式交给 Rust；其他动作仍保留原边界，不能据此声称整个词库方法已迁完。

## 既有笔记审计

- [个人分页契约](2026-11-22-dictionary-personal-page-go-contract.md)：部分重叠，保留严格 HostOptions 与字节契约；本篇扩展列表、浏览、导出和计数，其余动作仍待迁移。
- [Engine 列表路由](2026-11-20-engine-dictionary-request-go-route.md)与[移除回退](2026-11-21-dictionary-list-fallback-removal.md)：部分重叠，旧 ABI 保持，这四类服务端读操作不再依赖 Host API。
- [全量设计](../../proposed/architecture/2026-11-15-nsgo-go-core.md)：部分重叠，本篇落实其词库冷路径，编辑、同步、默认部署和平台验收仍属后续工作。
- [写入与导入重置](2026-11-22-dictionary-write-go-orchestration.md)：部分重叠，本篇的读取原语、来源选择和只读租约保持；写入维护窗口、导入和重置由那一篇持有。

## Alternatives considered

- 给全库导出另加一个 C 符号能让链接器直接发现能力，但它与 1.19 的读取共享路径、租约和完全相同的原始页形状；因此在 minor 20 追加请求变体，binding 独立按版本门控并复用静态表。1.14 的业务列表与 1.19 的原始页形状不同，仍保持原来单独导出的决定。

- 逐个种类调用既有导出页可以不新增原语，但会把一百万行预算改成每种类独立扫描，未知行、种类分布与全库顺序会改变截断结果，因此追加按全库顺序的原语，统计仍由 Go 完成。

- 扩展旧符号可以少维护一个导出，独立的 minor 分组也能保证旧库拒绝新增操作；但同一函数将同时维护原个人列表与扩展路径、资源可用性等两套契约。因此采用新符号，让 ABI 1.14 完整冻结，新原语的输入与输出单独演进。
- 把筛选和导出文本一起放进 Engine 能复用 Host API 代码，但会把应迁到 Go 的业务再留在 Rust；因此 Rust 只提供数据库和算法原语。
- Go 直接查 SQLite 不需要新增 ABI，但绕过租约、排序、日志回放和个人／内置来源规则，因此不采用。

## Testing

- ABI 1.20 的计数回归覆盖全库后筛选、单次请求共享租约、1,000 行页、百万行全局预算、预算处刚好结束、空页与读取失败不返回部分统计。真实 Rust Host API 对照有 109 组计数信封，另含学习多字／单字、1,504 条英文的跨页结果、路径、缓存别名和维护 busy 顺序；不把逐种类导出当成同等的预算覆盖。
- 冻结真实 ABI 1.19 镜像（48,290,312 字节，SHA-256 `0026d0eb893430b96bf0c932023248f547ef28a6a5031f3d69579fc8d20e7376`），独立进程证明全库导出 binding 明确 Unsupported，原资源读取仍可用。`20261122-224947` exit 0：计数实库、相关 race、动态／静态 archive 和旧 ABI 拒绝均通过；48 项 Rust lib 测试及 clippy 由 `20261122-224818` 的前置阶段通过，正式生成头通过 C11／C++17 检查。首轮计数夹具的重复字段被 Go JSON 序列化器提前拒绝，改为保留原字节的外层组帧，不删除重复字段用例或放宽产品解析。

- 冻结改动前实际 ABI 1.18 镜像（51,501,592 字节，SHA-256 `cf1774e4ce0b24b1109841dffcf8fefa0f52152c9a857457e2ad8a8929ba5d2b`），在独立子进程验证新增方法 Unsupported，原 ABI 1.14 方法仍可读取。新动态加载与静态 archive 链接的读取原语测试均通过。
- 既有 310 组个人分页完整信封保留。另有 3,982 组扩展实库对照，覆盖全部七类个人词库、五类资源、六个 edition、过滤前分页错误的反例、空白／分隔符、枚举对象形式、来源、两种导出、资源可用性与 busy 校验顺序。额外给内置拼音行改权重，验证导出包含已学习的多字词、排除单字，个人列表排除两者。
- 资源选择使用完整版本真实基线，固定在其他上游发布的 `sentence-model.safetensors` 仍用原锁字节（4,486,280 字节，SHA-256 `86ac529510cb3b4968a5e6ade83ec8080f5b34a0a681e75c362accbbd387d1c1`）；不随合成词库更新改其 URL 或摘要。第一份夹具违反这条规则，被 Go 与 Rust 共同拒绝，修正夹具而非放宽校验。缺此外部固定夹具时测试明确跳过，不能把跳过算作验证。
- Go 先写下载代次校验标记，独立 Rust 进程直接复用，文件身份保持不变；验证字节与纳秒精度互通。随后损坏下载文件，依次验证资源包、记录目录和不可用状态；损坏下载不能借记录目录或 `..` 回流。符号链接、目标文件与清单损坏由行为测试覆盖。
- 已发布清单的读取上限统一使用 Rust 的 64 KiB，顺带修复原 Go 资源包状态查询按 1 MiB 读取的差异。超限但语法合法的清单不能提供词库，状态为过期；保留完整文件与原断言，未用删除目标文件规避此回归。
- `core/dictionary/query` 的行为测试覆盖 500 条分块、20,000 条预算、先筛选后分页和单个请求只打开／关闭一份读取租约。真实 Engine 读取会话在两次调用之间仍阻止另一进程取得维护租约，关闭后释放，重复关闭安全，关闭后读取被拒。
- Rust C API 的空指针、超限、非法 UTF-8、重复字段与未知操作不改输出；相关 Rust 测试与 clippy 通过，正式生成头通过 C11／C++17 检查。Go 相关 race 与 daemon／NSGo 传输模块回归通过。
- 额外 30 组原 Host API／Go 路径对照覆盖缓存符号链接和四类相对根目录。修复前 `20261122-220955` 明确失败：六类缓存符号链接读取及两类相对根目录的粤语资源浏览被新 ABI 错拒。保留原请求与断言，修正选项组装边界；不更改冻结 ABI 1.14。
- 修复后 `20261122-221109` exit 0，耗时 3 分 23 秒。48 项 Rust lib 测试、clippy、3,982＋310＋30 组实库字节对照、真实固定模型资源选择、查询／资源／Engine 的 race、动态绑定、冻结 ABI 1.18 的明确 Unsupported，以及真正链接静态 archive 的读取测试均通过。

完整版本资源对照需先把固定模型放进 `target/fixtures/dictionary-read/sentence-model.safetensors`，或用 `MSIME_DICTIONARY_SENTENCE_MODEL` 指定；测试先核对编译进来的长度与摘要。实库命令沿用 [个人分页契约](2026-11-22-dictionary-personal-page-go-contract.md) 的环境，追加 `-run '^TestDictionary'`；静态绑定测试在 `crates/engine-capi/go` 下带 `msime_engine_static,msime_engine_lib` 标签运行。

本机磁盘不足 50 GiB，Rust 构建复用 Ubuntu 已有 `target/`，没有另起构建树。Ubuntu 的 `/tmp` 与库不在同一文件系统，原 Engine 身份回归的硬链接检查先报 `EXDEV`；仅给该组检查把 `TMPDIR` 指向 `target/fixtures/go-native-tmp` 后原检查通过，没有删掉硬链接断言或替换成软链接。

完整 quick `20261122-220133` 在 Linux CTest 的 `linux-python-crash-capture` 失败：`online-http` 子进程在既有十秒期限内未读取请求；此前 Go vet 与真实原生 Core 通道通过。原始记录保留为 `target/linux-native-gate-dictionary-read-20261122-220133-failed.log`、`target/linux-ctest-dictionary-read-20261122-220133-failed.log` 和 `target/dictionary-read-20261122-220133-failed.log`。这与前轮 Python 就绪失败一并保留为未定位问题，不靠复跑宣称已修复，不修改测试期限。

`20261122-221455` 的 Go vet、router、两个 daemon、NSGo 传输模块和真实原生 Core 通道通过；Linux CTest 128 项零失败、1 项按环境跳过，full／五笔两套安装目录 Python 八入口验收也通过。整轮 quick 仍 exit 1：四个 Android Java 宿主用例及 actionlint 调用了尚未配置版本的 mise shim，没有执行到编译或 lint；原日志为 `target/dictionary-read-20261122-221455.log`。复验命令显式使用已安装的 `java@temurin-21.0.13+9.0.LTS`、`actionlint@1.7.12` 和 `go@1.27.4`，不修改全局工具版本、不跳过旧检查。

工具版本固定后的 `20261122-222259` 通过契约检查与 Linux CTest，但安装目录的 Python `provider-session` 在原十秒期限内未就绪，整轮 exit 1；日志为 `target/dictionary-read-20261122-222259-failed.log` 和 `target/linux-native-gate-dictionary-read-20261122-222259-failed.log`。独立诊断副本只增加超时堆栈和 stderr，在同一安装目录连续三次通过（`20261122-222956`），没有捕获阻塞堆栈；不能将诊断副本的成功代替原门禁或宣称修复。原产品与测试文件未改，Python 就绪问题仍未定位。

`20261122-223101` 通过共享 Host API 镜像里的 ABI 1.19 读取、全部 Java 宿主用例、Linux CTest 和两套安装目录 Python 验收；唯一失败为 actionlint 间接调用尚未配置版本的 shellcheck shim。日志为 `target/dictionary-read-20261122-223101.log`，安装验收日志为 `target/linux-native-gate-dictionary-read-20261122-223101-passed.log`。在同一进程环境显式选择 `shellcheck@0.11.0` 后独立 actionlint 通过，后续完整门禁同时固定这四个工具版本。

最终完整 quick `20261122-223706` exit 0，耗时 4 分 06 秒，Linux CTest 128 项零失败、1 项按环境跳过，full／五笔两套实际安装目录的 Python 八入口验收通过。命令如下；没有修改测试、断言、期限或出厂设置，不据此宣称 Python 间歇性就绪问题已经修复。

```sh
GOMAXPROCS=4 GOTOOLCHAIN=go1.27.4 GOEXPERIMENT=none \
mise exec java@temurin-21.0.13+9.0.LTS actionlint@1.7.12 shellcheck@0.11.0 go@1.27.4 \
  -- bash scripts/verify-local.sh --quick
```

最终日志保留在 `target/dictionary-read-20261122-223706-passed.log` 与 `target/linux-native-gate-dictionary-read-20261122-223706-passed.log`。实库、静态 archive、冻结旧库对照及共享 Host API 镜像读取由前述单独命令实际执行，不能用 quick 中因缺少可选输入而跳过的用例替代。

计数迁移的整合轮 `20261122-225110` 已通过原 4,322 组读取对照、新增计数（含空日志）、动态／静态 binding、旧 ABI 1.18／1.19 拒绝、相关 race／vet、两个 daemon、NSGo 传输及真实原生 Core 客户端。完整 quick 在既有 `common-capture-only` 用例失败，原十秒期限内采集器未进入 armed；未修改该用例。原日志保留为 `target/dictionary-count-20261122-225110-failed.log`、`target/linux-native-gate-dictionary-count-20261122-225110-failed.log` 和 `target/linux-ctest-dictionary-count-20261122-225110-failed.log`。该失败不由窄计数测试的成功抵销，根因未确认。

最终整合轮 `20261122-230027` exit 0，耗时 5 分 06 秒：先在同一容器镜像、同一产物上按原条件定向复验 `common-capture-only`（18.31 秒通过），再运行完整 quick，最后在独立进程从实际共享 Host API 镜像调用 ABI 1.20 全库导出。Linux CTest 128 项零失败、1 项按环境跳过；full／五笔两套安装目录 Python 八入口验收通过。全程未改旧测试、断言、期限或出厂设置，未把采集器间歇性失败标成已修复。

本轮记录为 `target/dictionary-count-20261122-230027-passed.log` 与 `target/linux-native-gate-dictionary-count-20261122-230027-passed.log`。Go 实库命令在原读取验证上增加 `^Test(Count|Dictionary)`，binding 验证增加 `^TestDictionaryExportRead` 和 `MSIME_ENGINE_OLD_COUNT_LIB="$PWD/target/fixtures/engine-abi-1.19/libmsime_engine_capi.so"`；完整 quick 继续显式指定上面的四个已安装工具版本。

## Consequences

资源校验标记是派生缓存，但落盘字节和失效规则仍须互通。原安装后 Python 就绪检查存在未定位的间歇性失败，必须保留失败证据，不改期限绕过。默认安装、未迁移词库写动作以及 Android／Windows 真机验证不能由本片读取测试代替。

快照与同步等其他词库动作、五笔查码现有适配器的剩余契约差异，以及原生宿主默认部署仍未完成。Android 应用 UID 下的 Go 文件操作和 Windows 原生运行尚未验收，不声称跨平台设备验证通过。出厂默认值、缺字段读取规则、数据库格式和同步协议不变。
