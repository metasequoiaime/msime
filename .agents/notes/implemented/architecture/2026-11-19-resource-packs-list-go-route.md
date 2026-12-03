# Agent Note: 资源包状态列表入口迁到 Go

Status: implemented

## Problem

`resource_packs` 返回设置页需要的资源包状态、下载大小、输入方案和离线导入文件。返回顺序和 `msime-model.json` 的清单匹配规则必须与 `client-providers::resource_packs::list` 一致，资源包根目录和清单不能跟随符号链接。

## Decision

Go 在 macOS、Linux、Windows、Android 和 iOS 默认接管 `resource_packs`。`core/resources` 从编译期锁文件构造固定资源包目录，覆盖日文、语言词库、手写、落定模型、三个已发布语法模型、离线释义、读音、目标读音、Android 语音运行库、五笔、可选的 macOS 语音运行库、Android OCR、手机重排模型和本地翻译模型。Go 复用 `storage` 的安全目录打开，按发布清单和文件类型计算 `missing`、`installed`、`outdated`，归档包的大小和导入文件取整个归档。iOS 的列表 ABI 使用相同的状态根目录契约，保留逐方法 Rust 回退。

## Alternatives considered

只迁移直接 `ResourceSet` 包会让列表漏掉归档、OCR 和语法模型，设置页拿到的资源包数量和顺序会改变。让 Go 路由先调用 Rust 再覆盖部分状态无法移除 Rust 的列表 owner，也不能验证 Go 的清单合同，因此按锁格式把列表元数据完整搬到 Go。

## Consequences

资源包新增或锁格式变化时，必须同步扩展 `resourcePackSpecs` 的解析和列表测试。安装、删除、校验和语法模型更新仍由各自入口负责，`resource_packs` 只读目录属性和清单。iOS 的 `resource_pack_cancel` 和 `resource_pack_install` 也路由到 Go，复用资源包取消与任务安装接口，其它资源包写入口保持现有平台范围。

## Verification

- `go generate ./core/router`
- `go test ./core/resources ./core/svc ./core/router`
- `go test -race ./core/resources ./core/svc ./core/router`
- `go vet ./core/resources ./core/svc ./core/router`
- Windows `CGO_ENABLED=0` 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`
