# Agent Note: 词库资源下载重试

Status: implemented

## Problem

2026-12 的 nightly（run 50393831636）里，`Android nightly / release (zhuyin)` 停在「生成资源」这一步：`cargo run --example install_resources` 下载 `msime-pinyin.db` 时报 `Connect, TimedOut`，整个作业随即失败，同一轮的其他版本都顺利下完了同一个文件。

`scripts/fetch_*.py` 早就通过 `scripts/download_retry.py` 重试这类瞬时失败，`install_resources` 却是每个文件只请求一次。Android、iOS 的发版与 nightly、CodeQL 和 fork 构建都走它。

## Decision

`crates/client-core/examples/install_resources.rs` 每个文件最多请求 8 次，节奏与 `download_retry.py` 一致：第一次重试前等 2 秒，之后每次翻倍，单次最多 60 秒；从第一次请求算起，下一次重试会晚于 600 秒才开始时就放弃。

- 连接失败、超时、响应体中途断开、5xx、408 和 429 重试。其他 HTTP 状态（404、403）立即失败。
- 响应体先写进匿名临时文件，整个下完才交给 `ResourceStore`。这样中途断开可以从头再来，而 `ResourceStore` 仍然只读一遍，长度和 SHA-256 照旧由它核对，对不上就失败，不重试。
- 单次请求的 15 秒连接超时和 300 秒总时长不变。

## Alternatives considered

- **在 workflow 里对整条命令重试**：要改五处 workflow，每次重来都把已下完的文件再校验一遍，也分不清 404 和断线。
- **把重试放进 `ResourceStore::install`**：它也给各平台客户端的在线下载用，那里有自己的进度、取消和错误提示，不该由 CI 的需要决定重试多久。
- **只重试建立连接，不重试响应体**（`download_retry.py` 的做法）：词库有几十 MB，中途断开同样常见；改成先落临时文件后，重试响应体不增加调用方的负担。

## Consequences

网络真的不通时，一个文件最多多等约十分钟才失败。证书错误在 reqwest 里也属于连接失败，会跟着重试到用完次数，最后仍然失败。临时文件多占一份最大词库的磁盘空间，进程退出即释放。

## Verification

用本地 CONNECT 代理丢掉前两次连接、第三次传 3 MB 后掐断，再运行 `install_resources`：日志里三次重试，之后完整下完并通过校验，退出码 0。`cargo clippy -p msime-client-core --examples -- -D warnings` 通过。
