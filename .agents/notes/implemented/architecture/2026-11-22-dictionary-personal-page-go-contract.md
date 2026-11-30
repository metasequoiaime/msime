# Agent Note: Go 个人词库分页保持 HostOptions 和来源契约

Status: implemented

## Problem

现有 Go `dictionary` 列表入口只松散读取少数路径，缺少 `preferences` 或传入 `{}` 也会访问 Engine；Engine 的个人页没有 `source`，直接转交会丢掉 Host API 的 `source: user`。固定完整方案集合又阻止精简 edition 迁移。普通快捷短语列表还包含内置行，不能用个人页回答。

## Decision

对已识别的 `list`，Go 使用完整 HostOptions 类型和已有 Preferences 反序列化器，先完成结构校验、edition 校验，再检查 API 版本和偏好有效性，不为缺字段补出厂偏好。无查询的个人页使用 edition 声明的方案集合，允许 `user_only`；Go 为每行补 `source: user`。快捷短语非 `user_only`、非空查询、超大偏移和未迁移动作继续走显式 Rust 过渡边界。

Engine 适配先取得共享租约，再调用 ABI 1.14 个人页原语，结束时释放。此处不升级 ABI，不改变 Rust 原语，也不由 Go 读取 SQLite。错误仅返回原 Host API 的访问不可用、维护忙、读取拒绝和未知种类，不能暴露底层路径或请求。

Go 的行字段按原 Host API `serde_json::Value` 的键序写出；实库对照保留原生信封字节，不把响应先转换为浮点数或只比较部分字段。

## 既有笔记审计

- [Engine 列表路由](../../implemented/architecture/2026-11-20-engine-dictionary-request-go-route.md)：部分重叠，保留原语选择理由；本篇修正路由识别与响应契约。
- [列表去回退](../../implemented/architecture/2026-11-21-dictionary-list-fallback-removal.md)：部分取代。Engine 失败仍不重放 Rust，但错误改为原有封闭错误，不再附底层 `detail`。
- [桌面个人词库](../../implemented/architecture/2026-11-20-desktop-personal-dictionary-go-route.md)和[其去回退决定](../../implemented/architecture/2026-11-21-personal-dictionary-engine-fallback-removal.md)：无关，处理 `personal_dictionary_request`，本片不改变其移动队列或桌面行为。

## Alternatives considered

- 继续直接转发 Engine JSON 可以减少转换，但会丢来源，也会把未来未知种类送到旧宿主，因此采用显式读取和来源适配。
- 把所有列表都当个人页能立即减少回退，但普通快捷短语列表和带编码的目标词库查询包含内置行，会静默漏词，所以保留这些尚未具备原语的边界。
- 同时实现浏览、导出和全部查询可以一次覆盖更多入口，但资源浏览还依赖已下载代次校验，混入本次契约修正不利于定位差分，后续分别完成。

## Testing

- `core/svc/dictionary_request_native_test.go` 在 Linux 上使用实际 ABI 1.18 Engine 与 Rust Host API，对照 310 组完整信封，覆盖各 edition、七类个人词库、默认与 `user_only`、第一页／后页／尾页、空与 null 查询、结构错误、路径错误和错误优先级。额外持有维护锁验证 busy，释放后立即重新读取，证明外层与原语内层共享租约可共存。
- 合成库同时有内置与个人快捷短语：原 Host API 普通列表同时返回两种来源，`user_only` 只返回个人行；Go 仅迁移后一种，前者继续原边界，避免把「只读到个人行」当成成功。
- 缺偏好、空偏好和重复字段的旧非法请求原样保留，断言拒绝；另加真实默认 Preferences 的合法请求。原生 C++ 与实际 Linux 词库命令均验收拒绝和合法读取；未关闭旧出厂测试或更改其期限。
- 本机相关 Go 回归和 race 通过；Linux `20261122-203407` 的相关 race、真实库对照、实际词库二进制／C++ probe 经独立服务与真实 Engine、vet 全部通过。
- Rust C 示例的最小夹具不带快捷短语表；对照测试在自己的合成库补上引擎已有的 `quick_parases`、五笔表，再用同一 Engine 的 `PrepareRuntime` 准备代次。不修改产品表结构，不改原夹具或旧回归前置条件。
- 完整 quick 首轮 `20261122-203544` 以 exit 0 通过。最终字节契约复验轮 `20261122-204244` 的相关 race／实库／原生验证均通过，Linux CTest 128 项零失败、1 项按环境跳过，但安装后 Python 入口验收报「Python 服务未就绪」，整轮 exit 1。该间歇性就绪问题在前序原生切片也出现过，根因尚未确认；不放宽十秒期限或修改断言，保留失败日志 `target/linux-native-gate-personal-page-20261122-204244-failed.log`。
- 最终完整 quick `20261122-204950` 以 exit 0 完成，耗时 5 分 09 秒；Linux CTest 128 项零失败、1 项按环境跳过，full／五笔两套实际安装目录的 Python 八入口验收通过。复跑没有修改旧测试、断言、期限或出厂设置；不据此宣称前一轮就绪问题已修复。

实库对照命令（复用已构建的同源 Engine 和 Host API）：

```sh
MSIME_ENGINE_LIB="$PWD/target/debug/libmsime_engine_capi.so" \
MSIME_DICTIONARY_RUST_LIBRARY="$PWD/target/linux-build-gate/cargo/debug/libmsime_host_api.so" \
GOTOOLCHAIN=go1.27.4 GOEXPERIMENT=none \
mise exec go@1.27.4 -- go test -race -tags engine,bridge ./core/svc -run '^TestDictionary' -count=1
```

## Consequences

默认安装尚未切到 Core，且过滤、浏览、导出等未迁移动作仍依赖 Rust。普通快捷短语列表这次回到其正确的旧实现，不能把个人页的成功当作内置页已迁移。IPC 的单帧上限仍为 1 MiB，大内容交付仍是全量迁移的缺口。

Go `dictionary` handler 的总请求上限与 Rust 一致为 `1 MiB + 1,200,000` 字节；这不放大 IPC 帧上限或原生 CLI 的输入限制。HostOptions 的严格类型由 `list`、`browse`、`export` 复用，其他独立入口的松散路径解析仍须各自迁移，不宣称所有设置方法已经具有同等校验。没有修改出厂偏好或缺字段读取策略。

[词库读取 Go 编排](2026-11-22-dictionary-read-go-orchestration.md)进一步覆盖完整列表、浏览与导出，使用 ABI 1.19 原语和请求范围读取会话，删除本篇的旧 Go 个人页适配器。严格 HostOptions、旧非法输入与 310 组实库字节回归继续保留；其他未迁移动作仍待处理。
