# Agent Note: 社区词库集合安装迁到 Go

Status: implemented

## Problem

`dictionary_collections` 的普通集合操作、文本与 SCEL 导入已经由 Go 处理，但 `install_community` 仍整条回退 Rust。社区资源已经有 Go 的完整模型校验和共享词条类型，继续把这条路径留在 Rust 会让同一个集合文件与 outbox 维护两份 owner。

## Decision

`core/dictionary/collections.InstallCommunity` 现在负责社区词库的创建和更新。它先复用 `community/resource.Resource.Validate` 校验资源，再把 `SharedWord` 映射为集合词条。`quick` 映射为 `quickPhrase`，其余五种公开词库类型保持同名，编码按 Rust 的 `to_ascii_lowercase` 处理。

首次安装创建启用集合，来源保存为 `community`、资源 UUID 和版本号。再次安装同一资源时复用已有集合 ID，保留集合名称，按新版本内容删除过期词条、追加新增词条并更新来源版本。集合锁、集合文件、`outbox.json`、`preexisting.json` 和个人词库队列仍沿用现有 Go 实现。已在其他启用集合中的词不重复排入加入队列，已有用户词的回执也不会被删除。

资源校验失败、混合词库类型、非法词条和容量超限都返回稳定的 `collections_invalid`、`collections_limit` 等集合错误，不回退 Rust。`synchronize` 继续保留 Rust，因为它需要 Host API 持有 Engine 维护租约并逐批提交直接编辑。

## Alternatives considered

- **继续把安装动作整体交给 Rust**：可以避免重复维护集合变更逻辑，但会让 Go 已经拥有的资源校验和集合存储边界继续出现双 owner，社区词库安装成为唯一未迁移的普通集合变更。
- **在服务层先把社区资源转成标准文本再调用 `Import`**：会丢失 `community` 来源、资源 UUID 和版本，更新时也无法按资源身份复用集合，因此直接复用集合状态变更语义。
- **把 `synchronize` 一起迁到 Go**：表面上可以完成整个动作路由，但 Go 没有 Engine 维护租约与 `CollectionEdit` 批量提交接口，不能证明同步行为等价，所以保留 Rust 边界。

## Consequences

社区词库的本地安装和版本更新在 macOS、Linux、Windows、Android 的 Go 路由中使用同一份集合存储实现，Rust 只保留需要 Engine 的集合同步。Go 需要持续与社区资源模型的词库类型和 Rust 的集合来源格式保持一致。该切片不改变磁盘格式或请求形状。

验证覆盖 Go 集合单测、服务入口测试、资源校验失败不回退 Rust、`go vet`、race 测试、笔记校验和差分回放。未进行原生设置界面或设备验收，因为本切片没有界面和 Android 资源改动。

