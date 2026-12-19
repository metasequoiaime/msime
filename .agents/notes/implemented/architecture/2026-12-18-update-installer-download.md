# Agent Note: 更新安装包的下载与校验放在共享 Rust

Status: implemented

## Problem

旧 C++ 版 msime-windows 和 macOS 版都能在软件里下载更新并安装，Rust 版的 Windows 只会提醒有新版本，用户要自己到发布页找对版本的安装包、下载、核对 SHA-256。国内直连 GitHub 下载两百多 MB 的安装包常常中断，重来又从头开始。宿主要做「下载并安装」，缺的是一个能续传、能换源、下完一定核对过的下载。

## Decision

- 更新检查的结果多给一项 `installer_size`，取自 GitHub 发布附件的 `size`。nightly 的摘要取自状态块，大小取自同名附件。旧的后台检查记录没有这一项，读成 `None`。
- 新模块 `msime_client_providers::update_download` 负责下载：地址由发布页推出，只认 `github.com/metasequoiaime/msime/releases/tag/<tag>`；文件名、长度、SHA-256 都要合法，缺一个就拒绝，不做没有摘要可核对的下载。
- 换源、断点续传和校验沿用资源包、词库更新已经在用的 `local_models::download_partial`：用户镜像、项目镜像 `dl.msime.app/gh/`、GitHub 原地址依次尝试。没下完的部分在 `<更新目录>/.partial-installer/`，下完的在 `<更新目录>/installers/`，只留最近的一个。已有同一个文件时重新核对摘要，不联网。
- C ABI 为 `msime_client_update_download` 和 `msime_client_update_download_cancel`。请求里的 `update` 原样取自检查结果，宿主不拼地址。同一进程只允许一个下载，跨进程由更新目录里的锁文件挡住。
- 这一层不核对代码签名、不提权、不启动安装程序。这些依赖平台接口，由宿主在拿到路径之后做；宿主启动前要自己再核对一次，因为文件在用户可写的目录里。

## Alternatives considered

- 在 Windows 宿主里用 WinHTTP 下载（旧 C++ 版的做法）：不改 C ABI，但换源、续传、代理设置和校验要在 C++ 里再写一份，以后 Linux 要做时还得重写。
- 宿主传下载地址进来：少一步推导，但地址就成了不受约束的输入；由发布页推出地址，别的仓库和别的站点都进不来。
- 校验完直接把断点文件改名发布：省一次两百多 MB 的本地复制，但 `download_partial` 的约定是读完即删，改名要给它加一条只有这里用的出口。复制只花一两秒。

## Verification

`update_download` 的用例用注入的源覆盖：先试项目镜像再回到 GitHub、内容被换掉后重新下载、摘要不符时不发布、取消后保留已下部分、别的仓库和不合法文件名被拒绝且不发请求、两个下载不能同时写一个目录。FFI 用例覆盖缺字段的请求和联网之前取消。

## Consequences

单独这一步用户看不到变化，界面由各宿主接上。更新目录最多占两份安装包大小的空间：下载时一份断点、一份正在发布的副本，发布后断点删除。

## 历史笔记检索

按 `installer_sha256`、更新检查、`download_partial`、断点续传检索。[更新检查放在 Rust](2026-10-09-update-check-in-rust.md)拥有选择发布和安装包的规则，本篇只消费它的结果；[更新通道](2026-10-25-update-channels-core.md)拥有通道和记录的规则，都不变。
